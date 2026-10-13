package bus

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/keepdevops/cofiswarm-observer-sdk/pkg/servicecomponent"
)

func portOf(t *testing.T, url string) (string, int) {
	t.Helper()
	host, p, err := net.SplitHostPort(strings.TrimPrefix(url, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	n, _ := strconv.Atoi(p)
	return host, n
}

func healthOf(t *testing.T, check func() error) healthReply {
	t.Helper()
	h := InferMLXRoutes(check)[servicecomponent.Prefix+".infer.mlx.health"]
	v, err := h(nil)
	if err != nil {
		t.Fatal(err)
	}
	return v.(healthReply)
}

func TestInferMLXHealthReflectsServer(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer up.Close()
	host, port := portOf(t, up.URL)
	if r := healthOf(t, MLXCheck(host, []int{port, port})); !r.OK || r.Status != "ok" {
		t.Fatalf("healthy MLX reported %+v", r)
	}

	down := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	_, downPort := portOf(t, down.URL)
	down.Close()
	r := healthOf(t, MLXCheck(host, []int{port, downPort}))
	if r.OK || r.Status != "down" || !strings.Contains(r.Error, strconv.Itoa(downPort)) {
		t.Fatalf("a down MLX server must fail health (was hardcoded ok): %+v", r)
	}
}

func TestMLXCheckFallsBackToModels(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer srv.Close()
	host, port := portOf(t, srv.URL)
	if err := MLXCheck(host, []int{port})(); err != nil {
		t.Fatalf("server with only /v1/models should pass: %v", err)
	}
}

func TestMLXCheckWithoutAgentsFails(t *testing.T) {
	if r := healthOf(t, MLXCheck("127.0.0.1", nil)); r.OK {
		t.Fatalf("no MLX agents must not report healthy: %+v", r)
	}
}
