package bus

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"time"
)

// mlxProbePaths are tried in order; mlx_lm.server serves both.
var mlxProbePaths = []string{"/health", "/v1/models"}

// MLXCheck returns a check that probes every MLX server port (deduplicated) on host and
// fails if none is configured or any one does not answer a health route with a 2xx.
// It backs .infer.mlx.health so the bus reports the engine's real state.
func MLXCheck(host string, ports []int) func() error {
	uniq := map[int]bool{}
	for _, p := range ports {
		if p > 0 {
			uniq[p] = true
		}
	}
	sorted := make([]int, 0, len(uniq))
	for p := range uniq {
		sorted = append(sorted, p)
	}
	sort.Ints(sorted)
	client := &http.Client{Timeout: 3 * time.Second}
	return func() error {
		if len(sorted) == 0 {
			return errors.New("no mlx agents configured")
		}
		var errs []error
		for _, port := range sorted {
			if err := probeMLX(client, fmt.Sprintf("http://%s:%d", host, port)); err != nil {
				errs = append(errs, fmt.Errorf("mlx :%d: %w", port, err))
			}
		}
		return errors.Join(errs...)
	}
}

func probeMLX(client *http.Client, base string) error {
	var last error
	for _, p := range mlxProbePaths {
		resp, err := client.Get(base + p)
		if err != nil {
			last = err
			continue
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<16))
		resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode <= 299 {
			return nil
		}
		last = fmt.Errorf("GET %s%s: %s", base, p, resp.Status)
	}
	return last
}
