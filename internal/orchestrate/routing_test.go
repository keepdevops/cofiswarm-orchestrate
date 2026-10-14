package orchestrate

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/keepdevops/cofiswarm-orchestrate/pkg/manager"
)

// Agents sharing an engine (as all llama agents do) must still reach their own servers.
// Keyed by engine, both resolved to one backend, so the critic never saw its own server.
func TestAgentsOnOneEngineKeepTheirOwnServers(t *testing.T) {
	gen := fakeMLX("a draft answer")
	defer gen.Close()
	critic := fakeMLX("SHIP")
	defer critic.Close()

	swarm := map[string]manager.AgentConfig{
		"gen":    {AgentID: "gen", Name: "gen", SystemPrompt: "G", MaxTokens: 32, Engine: ptrS("llama"), Port: ptrI(portOf(gen))},
		"critic": {AgentID: "critic", Name: "critic", SystemPrompt: "C", MaxTokens: 32, Engine: ptrS("llama"), Port: ptrI(portOf(critic))},
	}
	for i := 0; i < 5; i++ { // map order varied which agent won; repeat to catch it
		svc := NewService(swarm)
		mux := http.NewServeMux()
		svc.Register(mux)
		body := `{"mode":"critic_debate","prompt":"do it","params":{"generator":"gen","critic":"critic","max_rounds":1}}`
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/orchestrate", strings.NewReader(body)))
		svc.Close()
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "draft") ||
			!strings.Contains(rec.Body.String(), `"verdict":"SHIP"`) {
			t.Fatalf("run %d: generator and critic did not reach their own servers: %d %s", i, rec.Code, rec.Body)
		}
	}
}
