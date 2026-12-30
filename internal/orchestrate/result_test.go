package orchestrate

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/keepdevops/cofiswarm-orchestrate/pkg/manager"
	"github.com/keepdevops/cofiswarm-tools/pkg/mode"
)

func TestResolveResultPrefersResultText(t *testing.T) {
	got := resolveResult("synth only", []string{"worker-a", "worker-b", "synth only"})
	if got != "synth only" {
		t.Fatalf("got %q, want synthesizer-only result text", got)
	}
}

func TestResolveResultFallsBackToJoinedTokens(t *testing.T) {
	got := resolveResult("", []string{"worker-a", "synth"})
	if got != "worker-asynth" {
		t.Fatalf("got %q, want joined tokens when result Text is empty", got)
	}
	if got := resolveResult("", nil); got != "" {
		t.Fatalf("empty inputs → %q, want empty", got)
	}
}

// stubMode emits fixed token/result events so handlers can be tested without backends.
type stubMode struct {
	id     string
	events []mode.Event
}

func (m stubMode) ModeID() string { return m.id }

func (m stubMode) Execute(_ context.Context, _ *mode.ModeContext, _ string, emit func(mode.Event) error) error {
	for _, e := range m.events {
		if err := emit(e); err != nil {
			return err
		}
	}
	return nil
}

func serviceWithStub(m mode.OrchestrationMode) *Service {
	svc := NewService(map[string]manager.AgentConfig{
		"a1": {AgentID: "a1", Name: "a1", SystemPrompt: "S", MaxTokens: 32, Engine: ptrS("e1"), Port: ptrI(9001)},
	})
	svc.modes = map[string]mode.OrchestrationMode{m.ModeID(): m}
	return svc
}

func TestOrchestrateResultTextBecomesHTTPResult(t *testing.T) {
	svc := serviceWithStub(stubMode{
		id: "map_reduce",
		events: []mode.Event{
			{Kind: "token", AgentID: "w", Text: "worker finding"},
			{Kind: "token", AgentID: "s", Text: "final answer"},
			{Kind: "result", Text: "final answer", Meta: map[string]any{"mode": "map_reduce"}},
		},
	})
	defer svc.Close()
	mux := http.NewServeMux()
	svc.Register(mux)

	body := `{"mode":"map_reduce","prompt":"q","params":{"chunks":["c0"]}}`
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/orchestrate", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("json: %v", err)
	}
	if out["result"] != "final answer" {
		t.Fatalf("result=%v, want synth-only final answer (not joined tokens)", out["result"])
	}
	if strings.Contains(rec.Body.String(), "worker finding") {
		t.Fatalf("HTTP result must not mix worker tokens: %s", rec.Body.String())
	}
}

func TestOrchestrateEmptyResultTextFallsBackToTokens(t *testing.T) {
	svc := serviceWithStub(stubMode{
		id: "map_reduce",
		events: []mode.Event{
			{Kind: "token", AgentID: "w", Text: "joined-"},
			{Kind: "token", AgentID: "s", Text: "tokens"},
			{Kind: "result", Text: "", Meta: map[string]any{"mode": "map_reduce"}},
		},
	})
	defer svc.Close()
	mux := http.NewServeMux()
	svc.Register(mux)

	body := `{"mode":"map_reduce","prompt":"q","params":{"chunks":["c0"]}}`
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/orchestrate", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("json: %v", err)
	}
	if out["result"] != "joined-tokens" {
		t.Fatalf("result=%v, want joined-tokens fallback", out["result"])
	}
}

func TestOrchestrateStreamDoneUsesResultText(t *testing.T) {
	svc := serviceWithStub(stubMode{
		id: "map_reduce",
		events: []mode.Event{
			{Kind: "token", AgentID: "w", Text: "worker finding"},
			{Kind: "token", AgentID: "s", Text: "final answer"},
			{Kind: "result", Text: "final answer", Meta: map[string]any{"mode": "map_reduce"}},
		},
	})
	defer svc.Close()
	mux := http.NewServeMux()
	svc.Register(mux)

	body := `{"mode":"map_reduce","prompt":"q","params":{"chunks":["c0"]}}`
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/orchestrate/stream", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}

	var sawWorkerToken, sawDone bool
	var doneResult string
	sc := bufio.NewScanner(strings.NewReader(rec.Body.String()))
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "event: token") {
			if !sc.Scan() {
				t.Fatal("token event missing data line")
			}
			if strings.Contains(sc.Text(), "worker finding") {
				sawWorkerToken = true
			}
			continue
		}
		if strings.HasPrefix(line, "event: done") {
			sawDone = true
			if !sc.Scan() {
				t.Fatal("done event missing data line")
			}
			data := strings.TrimPrefix(sc.Text(), "data: ")
			var payload map[string]any
			if err := json.Unmarshal([]byte(data), &payload); err != nil {
				t.Fatalf("done json: %v (%s)", err, data)
			}
			doneResult, _ = payload["result"].(string)
		}
	}
	if !sawWorkerToken {
		t.Fatalf("expected live worker token events to still stream:\n%s", rec.Body.String())
	}
	if !sawDone {
		t.Fatalf("missing done event:\n%s", rec.Body.String())
	}
	if doneResult != "final answer" {
		t.Fatalf("SSE done result=%q, want synth-only final answer", doneResult)
	}
}
