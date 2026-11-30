package remote

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Absturz-Meldung: richtiger Pfad, Methode, Anmeldung und JSON-Felder, die das Panel erwartet.
func TestReportCrash(t *testing.T) {
	var got map[string]any
	c, s := createTestClient(func(rw http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/servers/abc-123/crash", r.URL.Path)
		assert.Equal(t, "Bearer testid.testtoken", r.Header.Get("Authorization"))
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &got)
		rw.WriteHeader(http.StatusNoContent)
	})
	defer s.Close()

	err := c.ReportCrash(context.Background(), "abc-123", CrashReport{ExitCode: 137, OomKilled: true, Restarted: false})
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"exit_code": float64(137), "oom_killed": true, "restarted": false}, got)
}

// Pterodactyl-/Pelican-Panels kennen den Endpunkt nicht (404) – das ist kein Fehler.
func TestReportCrashIgnoresOldPanel(t *testing.T) {
	c, s := createTestClient(func(rw http.ResponseWriter, r *http.Request) {
		rw.WriteHeader(http.StatusNotFound)
	})
	defer s.Close()
	assert.NoError(t, c.ReportCrash(context.Background(), "abc-123", CrashReport{}))
}

// Andere Fehler (z. B. Token abgelehnt) werden gemeldet.
func TestReportCrashReturnsOtherErrors(t *testing.T) {
	c, s := createTestClient(func(rw http.ResponseWriter, r *http.Request) {
		rw.WriteHeader(http.StatusForbidden)
	})
	defer s.Close()
	assert.Error(t, c.ReportCrash(context.Background(), "abc-123", CrashReport{}))
}
