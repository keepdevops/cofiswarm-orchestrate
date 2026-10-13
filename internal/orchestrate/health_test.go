package orchestrate

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/keepdevops/cofiswarm-orchestrate/pkg/manager"
)

func TestHealthRoutes(t *testing.T) {
	svc := NewService(map[string]manager.AgentConfig{})
	defer svc.Close()
	mux := http.NewServeMux()
	svc.Register(mux)
	for _, p := range []string{"/healthz", "/health"} {
		rr := httptest.NewRecorder()
		mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, p, nil))
		if rr.Code != http.StatusOK || rr.Body.String() != "ok" {
			t.Errorf("GET %s = %d %q, want 200 \"ok\"", p, rr.Code, rr.Body.String())
		}
	}
}
