package router

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/fernsehheft/Luxo-Wings/config"
)

// GET /api/system/utilization liefert die Auslastung im Pelican-Format (Werte > 0 auf einem echten Rechner).
func TestGetSystemUtilization(t *testing.T) {
	cfg, err := config.NewAtPath(filepath.Join(t.TempDir(), "config.yml"))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("WINGS_TOKEN_ID", "")
	t.Setenv("WINGS_TOKEN", "")
	cfg.AuthenticationTokenId = "id"
	cfg.AuthenticationToken = "token"
	if err := cfg.ResolveToken(false); err != nil {
		t.Fatal(err)
	}
	cfg.System.Data = t.TempDir()
	config.Set(cfg)

	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest("GET", "/api/system/utilization", nil)
	getSystemUtilization(c)

	if rec.Code != 200 {
		t.Fatalf("Status %d", rec.Code)
	}
	var body struct {
		MemoryTotal uint64 `json:"memory_total"`
		DiskTotal   uint64 `json:"disk_total"`
		CpuThreads  int    `json:"cpu_threads"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.MemoryTotal == 0 || body.DiskTotal == 0 {
		t.Fatalf("Auslastung unplausibel: %s", rec.Body.String())
	}
}
