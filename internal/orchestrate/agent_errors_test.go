package orchestrate

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/keepdevops/cofiswarm-orchestrate/pkg/manager"
)

// A model server that rejects every request (as llama-server does when the prompt exceeds
// its context) must surface as 502 with the agent errors — not 200 with an empty result.
func TestEveryAgentFailingIsA502(t *testing.T) {
	tooLong := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			return
		}
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"code":400,"type":"exceed_context_size_error"}}`))
	}))
	defer tooLong.Close()
	swarm := map[string]manager.AgentConfig{
		"gen":    {AgentID: "gen", Name: "gen", SystemPrompt: "G", MaxTokens: 32, Engine: ptrS("llama"), Port: ptrI(portOf(tooLong))},
		"critic": {AgentID: "critic", Name: "critic", SystemPrompt: "C", MaxTokens: 32, Engine: ptrS("llama"), Port: ptrI(portOf(tooLong))},
	}
	svc := NewService(swarm)
	defer svc.Close()
	mux := http.NewServeMux()
	svc.Register(mux)
	body := `{"mode":"critic_debate","prompt":"do it","params":{"generator":"gen","critic":"critic","max_rounds":1}}`
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/orchestrate", strings.NewReader(body)))
	if rec.Code != http.StatusBadGateway || !strings.Contains(rec.Body.String(), "exceed_context_size_error") {
		t.Fatalf("want 502 carrying the agent error, got %d %s", rec.Code, rec.Body)
	}
}
