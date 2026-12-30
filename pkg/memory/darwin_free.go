package memory

// Darwin free-RAM helpers live here (not in a *_darwin.go file) so the package
// still type-checks on Linux: freeGB() in memory.go references darwinFreeGB in
// a GOOS switch that the compiler always resolves.

import (
	"log"
	"os/exec"
	"regexp"
	"strconv"
)

var darwinFreeRE = regexp.MustCompile(`(?s)Pages free:\s+(\d+).*?Pages inactive:\s+(\d+).*?Pages speculative:\s+(\d+)`)
var darwinPurgeRE = regexp.MustCompile(`Pages purgeable:\s+(\d+)`)
var darwinPageRE = regexp.MustCompile(`page size of (\d+) bytes`)
var darwinPressureRE = regexp.MustCompile(`System-wide memory free percentage:\s+(\d+)%`)

func darwinFreeGB() (float64, bool) {
	totalBytes := totalBytesFn()
	if totalBytes <= 0 {
		log.Printf("darwin memory snapshot failed: hw.memsize")
		return 0, false
	}
	vm, err := exec.Command("vm_stat").Output()
	if err != nil {
		log.Printf("darwin vm_stat failed: %v", err)
		return 0, false
	}
	// Unified memory: free % × installed RAM. vm_stat "Pages free" under-counts
	// reclaimable Metal-resident weight.
	if pct, ok := parsePressurePct(outPressure()); ok {
		return roundGB(float64(totalBytes) * pct / 100), true
	}
	return parseDarwinVMStat(vm)
}

func outPressure() []byte {
	out, err := exec.Command("memory_pressure", "-Q").Output()
	if err != nil {
		return nil
	}
	return out
}

func parsePressurePct(out []byte) (float64, bool) {
	m := darwinPressureRE.FindSubmatch(out)
	if m == nil {
		return 0, false
	}
	n, err := strconv.ParseFloat(string(m[1]), 64)
	if err != nil || n < 0 || n > 100 {
		return 0, false
	}
	return n, true
}

func parseDarwinVMStat(vm []byte) (float64, bool) {
	pageSize := int64(4096)
	if m := darwinPageRE.FindSubmatch(vm); m != nil {
		if ps, err := strconv.ParseInt(string(m[1]), 10, 64); err == nil {
			pageSize = ps
		}
	}
	m := darwinFreeRE.FindSubmatch(vm)
	if m == nil {
		return 0, false
	}
	var pages int64
	for i := 1; i <= 3; i++ {
		n, _ := strconv.ParseInt(string(m[i]), 10, 64)
		pages += n
	}
	if p := darwinPurgeRE.FindSubmatch(vm); p != nil {
		n, _ := strconv.ParseInt(string(p[1]), 10, 64)
		pages += n
	}
	return roundGB(float64(pages * pageSize)), true
}
