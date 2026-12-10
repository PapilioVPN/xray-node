package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBackendStatsNotConfigured(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/v1/instances/test/backend-stats", nil)
	req.SetPathValue("id", "test")
	rec := httptest.NewRecorder()
	instanceRoute("test", backendStats(nil)).ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable || strings.TrimSpace(rec.Body.String()) != `{"code":"stats_not_configured"}` {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
}
