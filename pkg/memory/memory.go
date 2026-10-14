// Package memory is the Go port of cofiswarm_orchestrate.memory_utils: the host
// RAM snapshot and per-mode memory cap used to guard mode startup (MS-25).
package memory

import (
	"bufio"
	"fmt"
	"log"
	"math"
	"net"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// totalBytesFn is the installed-RAM probe. Tests replace it.
var totalBytesFn = detectTotalBytes

// TotalGB is installed host RAM. On Apple Silicon this is the unified pool
// (CPU + Metal share hw.memsize). Never add a GPU/VRAM figure to this.
func TotalGB() float64 {
	b := totalBytesFn()
	if b <= 0 {
		return 0
	}
	return roundGB(float64(b))
}

func detectTotalBytes() int64 {
	switch runtime.GOOS {
	case "darwin":
		out, err := exec.Command("sysctl", "-n", "hw.memsize").Output()
		if err != nil {
			return 0
		}
		n, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
		if err != nil || n <= 0 {
			return 0
		}
		return n
	case "linux":
		b, ok := linuxMemTotalBytes()
		if !ok {
			return 0
		}
		return b
	default:
		return 0
	}
}

// roundGB matches Python round(bytes/1024^3, 1).
func roundGB(bytesVal float64) float64 {
	return math.Round(bytesVal/(1024*1024*1024)*10) / 10
}

// AvailableGB returns available host RAM in GB for memory-cap checks, with a
// conservative fallback when detection fails.
func AvailableGB() float64 {
	if free, ok := freeGB(); ok {
		return free
	}
	if t := TotalGB(); t > 0 {
		log.Printf("host free-memory probe failed on %s — using 25%% of %.1f GB installed", runtime.GOOS, t)
		return math.Round(t*0.25*10) / 10
	}
	log.Printf("host memory unavailable on %s", runtime.GOOS)
	return 0
}

func freeGB() (float64, bool) {
	switch runtime.GOOS {
	case "darwin":
		return darwinFreeGB()
	case "linux":
		return linuxFreeGB()
	default:
		return 0, false
	}
}

var meminfoRE = regexp.MustCompile(`^(\w+):\s+(\d+)\s+kB$`)

func linuxFreeGB() (float64, bool) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		log.Printf("linux meminfo read failed: %v", err)
		return 0, false
	}
	defer f.Close()
	var totalKB, availKB, freeKB, buffersKB, cachedKB int64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		m := meminfoRE.FindStringSubmatch(strings.TrimSpace(sc.Text()))
		if m == nil {
			continue
		}
		kb, _ := strconv.ParseInt(m[2], 10, 64)
		switch m[1] {
		case "MemTotal":
			totalKB = kb
		case "MemAvailable":
			availKB = kb
		case "MemFree":
			freeKB = kb
		case "Buffers":
			buffersKB = kb
		case "Cached":
			cachedKB = kb
		}
	}
	if totalKB <= 0 {
		return 0, false
	}
	if availKB <= 0 {
		availKB = freeKB + buffersKB + cachedKB
	}
	return roundGB(float64(availKB * 1024)), true
}

func linuxMemTotalBytes() (int64, bool) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		m := meminfoRE.FindStringSubmatch(strings.TrimSpace(sc.Text()))
		if m == nil || m[1] != "MemTotal" {
			continue
		}
		kb, err := strconv.ParseInt(m[2], 10, 64)
		if err != nil || kb <= 0 {
			return 0, false
		}
		return kb * 1024, true
	}
	return 0, false
}

// preferredBackend mirrors memory_utils.preferred_backend (only the scale need).
func preferredBackend() string {
	switch runtime.GOOS {
	case "darwin":
		return "mlx"
	case "linux":
		if which("nvidia-smi") && dockerVLLMReachable() {
			return "vllm"
		}
		if which("llama-server") {
			return "llama.cpp"
		}
		return "vllm"
	default:
		return "llama.cpp"
	}
}

func modeMemoryWeightScale() float64 {
	if runtime.GOOS == "darwin" {
		return 1.0
	}
	if preferredBackend() == "vllm" {
		return 1.15
	}
	return 1.0
}

// Mirror src/utils/modeManifestData.js python-mode memoryWeight values.
var modeMemoryWeight = map[string]float64{
	"map_reduce":      3.0,
	"speculative":     2.0,
	"critic_debate":   2.0,
	"tree_of_thought": 3.0,
}

// RequiredGB is a fraction of *this* machine's installed RAM. Weight 3
// (map_reduce, tree_of_thought) is 1/3 of the box; weight 2 is 2/9.
func RequiredGB(modeID string) float64 {
	weight, ok := modeMemoryWeight[modeID]
	if !ok {
		weight = 2.0
	}
	total := TotalGB()
	if total <= 0 {
		return 0
	}
	return math.Round(weight/9.0*total*modeMemoryWeightScale()*10) / 10
}

// CheckModeMemoryOK returns (ok, errMessage) using a live snapshot.
// COFISWARM_ORCH_SKIP_MEMORY_GUARD=1 disables the check so unit tests that
// drive map_reduce through httptest do not fail when host inference is loaded.
func CheckModeMemoryOK(modeID string) (bool, string) {
	if os.Getenv("COFISWARM_ORCH_SKIP_MEMORY_GUARD") == "1" {
		return true, ""
	}
	required := RequiredGB(modeID)
	free := AvailableGB()
	if free < required {
		return false, fmt.Sprintf("insufficient host memory for %q: %.1f GB free, ~%.1f GB required",
			modeID, free, required)
	}
	return true, ""
}

func which(bin string) bool {
	_, err := exec.LookPath(bin)
	return err == nil
}

// VLLMPorts are the configured vLLM servers' ports — set from the swarm config (agents whose
// engine is vllm) by the caller. It replaces a hardcoded 8080–8083 list, whose 8083 is the MLX
// server's port: any MLX listener made vLLM look reachable.
var VLLMPorts []int

// dockerVLLMReachable is true when at least one configured vLLM port responds.
func dockerVLLMReachable() bool {
	for _, p := range VLLMPorts {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", p), 400*time.Millisecond)
		if err == nil {
			conn.Close()
			return true
		}
	}
	return false
}
