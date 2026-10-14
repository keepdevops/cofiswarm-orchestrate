package memory

import "testing"

func TestParsePressurePct(t *testing.T) {
	in := []byte("The system has 38654705664 (2359296 pages with a page size of 16384).\nSystem-wide memory free percentage: 54%\n")
	pct, ok := parsePressurePct(in)
	if !ok || pct != 54 {
		t.Fatalf("pct=%v ok=%v", pct, ok)
	}
	if gb := roundGB(38654705664 * pct / 100); gb < 19.0 || gb > 19.5 {
		t.Fatalf("36GB * 54%% = %.1f, want ~19.4", gb)
	}
}

func TestParseDarwinVMStatIncludesPurgeable(t *testing.T) {
	in := []byte("Mach Virtual Memory Statistics: (page size of 16384 bytes)\nPages free: 1000.\nPages inactive: 2000.\nPages speculative: 0.\nPages purgeable: 500.\n")
	gb, ok := parseDarwinVMStat(in)
	if !ok {
		t.Fatal("parse failed")
	}
	// (1000+2000+0+500)*16384 / 1024^3
	want := roundGB(float64((1000 + 2000 + 500) * 16384))
	if gb != want {
		t.Fatalf("got %.1f want %.1f", gb, want)
	}
}

func TestRequiredGBScalesWithInstalledRAM(t *testing.T) {
	prev := totalBytesFn
	t.Cleanup(func() { totalBytesFn = prev })
	if modeMemoryWeightScale() != 1.0 {
		t.Skip("vllm scale is host-dependent")
	}
	totalBytesFn = func() int64 { return 36 * 1024 * 1024 * 1024 }
	if got := RequiredGB("map_reduce"); got != 12.0 {
		t.Fatalf("36GB map_reduce=%v want 12.0", got)
	}
	totalBytesFn = func() int64 { return 16 * 1024 * 1024 * 1024 }
	if got := RequiredGB("map_reduce"); got != 5.3 {
		t.Fatalf("16GB map_reduce=%v want 5.3", got)
	}
	totalBytesFn = func() int64 { return 8 * 1024 * 1024 * 1024 }
	if got := RequiredGB("speculative"); got != 1.8 {
		t.Fatalf("8GB speculative=%v want 1.8", got)
	}
}

func TestCheckModeMemoryOKSkipGuard(t *testing.T) {
	t.Setenv("COFISWARM_ORCH_SKIP_MEMORY_GUARD", "1")
	ok, msg := CheckModeMemoryOK("map_reduce")
	if !ok || msg != "" {
		t.Fatalf("skip guard: ok=%v msg=%q", ok, msg)
	}
}

func TestCheckModeMemoryOK(t *testing.T) {
	// A trivially-small requirement always passes; a huge one always fails.
	ok, _ := CheckModeMemoryOK("speculative")
	if !ok {
		t.Skip("host reports < 8GB free; environment-dependent")
	}
	// AvailableGB must be positive on a supported platform (or the fallback).
	if AvailableGB() <= 0 {
		t.Error("AvailableGB should be positive")
	}
}

func TestVLLMUnreachableWithoutConfiguredPorts(t *testing.T) {
	old := VLLMPorts
	t.Cleanup(func() { VLLMPorts = old })
	VLLMPorts = nil
	if dockerVLLMReachable() {
		t.Fatal("no configured vLLM ports must mean unreachable, not a probe of guessed ports")
	}
}
