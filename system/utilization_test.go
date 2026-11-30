package system

import "testing"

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
