package system

// Luxo Wings: Auslastung des ganzen Rechners (CPU, RAM, Swap, Last, Speicherplatz).
// Liest direkt aus /proc und statfs – keine zusätzlichen Abhängigkeiten.
// Das JSON-Format entspricht dem von Pelican-Wings (GET /api/system/utilization),
// damit Panels beide Varianten gleich auswerten können.

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Utilization struct {
	MemoryTotal uint64  `json:"memory_total"`
	MemoryUsed  uint64  `json:"memory_used"`
	SwapTotal   uint64  `json:"swap_total"`
	SwapUsed    uint64  `json:"swap_used"`
	LoadAvg1    float64 `json:"load_average1"`
	LoadAvg5    float64 `json:"load_average5"`
	LoadAvg15   float64 `json:"load_average15"`
	CpuPercent  float64 `json:"cpu_percent"`
	CpuThreads  int     `json:"cpu_threads"`
	DiskTotal   uint64  `json:"disk_total"`
	DiskUsed    uint64  `json:"disk_used"`
}

// CPU-Zähler aus /proc/stat (gesamt, davon untätig)
type cpuSample struct{ total, idle uint64 }

var (
	cpuMu   sync.Mutex
	lastCpu cpuSample
	lastPct float64
	lastAt  time.Time
)

func readCpu() (cpuSample, error) {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return cpuSample{}, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 5 || fields[0] != "cpu" {
			continue
		}
		var s cpuSample
		for i, v := range fields[1:] {
			n, _ := strconv.ParseUint(v, 10, 64)
			s.total += n
			// idle (4.) und iowait (5.) zählen als untätig
			if i == 3 || i == 4 {
				s.idle += n
			}
		}
		return s, nil
	}
	return cpuSample{}, sc.Err()
}

// cpuPercent liefert die CPU-Auslastung seit der letzten Messung. Ist die letzte Messung
// fehlt oder älter als eine Minute, wird kurz 250 ms gemessen.
func cpuPercent() float64 {
	cpuMu.Lock()
	defer cpuMu.Unlock()
	if lastAt.IsZero() || time.Since(lastAt) > time.Minute {
		s, err := readCpu()
		if err != nil {
			return 0
		}
		lastCpu = s
		time.Sleep(250 * time.Millisecond)
	} else if time.Since(lastAt) < 500*time.Millisecond {
		return lastPct // zu kurz für eine sinnvolle Messung
	}
	cur, err := readCpu()
	if err != nil {
		return 0
	}
	if dt := cur.total - lastCpu.total; dt > 0 {
		lastPct = float64(dt-(cur.idle-lastCpu.idle)) / float64(dt) * 100
	}
	lastCpu = cur
	lastAt = time.Now()
	return lastPct
}

func readMeminfo() map[string]uint64 {
	out := map[string]uint64{}
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return out
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 {
			continue
		}
		n, _ := strconv.ParseUint(fields[1], 10, 64)
		out[strings.TrimSuffix(fields[0], ":")] = n * 1024 // Angaben sind in kB
	}
	return out
}

func readLoad() (float64, float64, float64) {
	b, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return 0, 0, 0
	}
	f := strings.Fields(string(b))
	if len(f) < 3 {
		return 0, 0, 0
	}
	a, _ := strconv.ParseFloat(f[0], 64)
	c, _ := strconv.ParseFloat(f[1], 64)
	d, _ := strconv.ParseFloat(f[2], 64)
	return a, c, d
}

// GetUtilization misst den Rechner. dataDir = Ordner der Server-Daten (für den Speicherplatz).
func GetUtilization(dataDir string) Utilization {
	m := readMeminfo()
	u := Utilization{
		MemoryTotal: m["MemTotal"],
		SwapTotal:   m["SwapTotal"],
		CpuPercent:  cpuPercent(),
	}
	if avail, ok := m["MemAvailable"]; ok && avail <= u.MemoryTotal {
		u.MemoryUsed = u.MemoryTotal - avail
	}
	if m["SwapFree"] <= u.SwapTotal {
		u.SwapUsed = u.SwapTotal - m["SwapFree"]
	}
	u.LoadAvg1, u.LoadAvg5, u.LoadAvg15 = readLoad()
	if info, err := GetSystemInformation(); err == nil {
		u.CpuThreads = info.System.CPUThreads
	}
	var st syscall.Statfs_t
	if err := syscall.Statfs(dataDir, &st); err == nil {
		u.DiskTotal = st.Blocks * uint64(st.Bsize)
		u.DiskUsed = (st.Blocks - st.Bfree) * uint64(st.Bsize)
	}
	return u
}
