package system

import (
	"encoding/json"
	"testing"
	"time"
)

func TestGetUtilization(t *testing.T) {
	u := GetUtilization("/")
	if u.MemoryTotal == 0 || u.MemoryUsed > u.MemoryTotal {
		t.Fatalf("RAM unplausibel: %+v", u)
	}
	if u.DiskTotal == 0 || u.DiskUsed > u.DiskTotal {
		t.Fatalf("Speicher unplausibel: %+v", u)
	}
	if u.CpuPercent < 0 || u.CpuPercent > 100 {
		t.Fatalf("CPU unplausibel: %v", u.CpuPercent)
	}
}

// Das Panel liest genau diese Feldnamen (Pelican-Format von /api/system/utilization).
func TestUtilizationJsonFormat(t *testing.T) {
	b, err := json.Marshal(GetUtilization("/"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{
		"memory_total", "memory_used", "swap_total", "swap_used",
		"load_average1", "load_average5", "load_average15",
		"cpu_percent", "cpu_threads", "disk_total", "disk_used",
	} {
		if _, ok := m[k]; !ok {
			t.Errorf("Feld %q fehlt in %s", k, b)
		}
	}
	if len(m) != 11 {
		t.Errorf("unerwartete Felder: %s", b)
	}
}

// Zweiter Aufruf kurz danach nutzt den gemerkten Wert (blockiert nicht erneut 250 ms).
func TestCpuPercentCached(t *testing.T) {
	first := cpuPercent()
	start := time.Now()
	second := cpuPercent()
	if time.Since(start) > 100*time.Millisecond {
		t.Fatalf("zweite Messung hat zu lange gedauert: %v", time.Since(start))
	}
	if first < 0 || first > 100 || second < 0 || second > 100 {
		t.Fatalf("CPU unplausibel: %v / %v", first, second)
	}
}

// Fehlender Daten-Ordner: Speicher bleibt 0, kein Absturz.
func TestUtilizationMissingDataDir(t *testing.T) {
	u := GetUtilization("/gibt/es/nicht")
	if u.DiskTotal != 0 || u.DiskUsed != 0 {
		t.Fatalf("Speicher sollte 0 sein: %+v", u)
	}
	if u.MemoryTotal == 0 {
		t.Fatal("RAM sollte trotzdem gemessen werden")
	}
}
