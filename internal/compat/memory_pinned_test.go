package compat

import (
	"errors"
	"math"
	"runtime"
	"testing"
)

// Wired (macOS) or mlocked (Linux) weights are already inside used: they must not be added
// again. The overlap is capped at the weights — a pinned pool larger than them (KV caches,
// other GPU apps) must not shrink demand below used + swap.
func TestServeMemoryDoesNotCountPinnedWeightsTwice(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("unsupported OS")
	}
	fakeWeights(t)
	cases := map[string]struct {
		pinned uint64
		inUsed float64 // expected weights_in_used_gb
	}{
		"weights partly pinned":    {pinned: 1 << 28, inUsed: 0.3},  // 0.25 GiB of 0.75
		"pool larger than weights": {pinned: 40 << 30, inUsed: 0.8}, // capped at the weights
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			stubPinned(t, c.pinned, nil)
			got, f := getMemory(t)
			if got["demand_complete"] != true || f("weights_in_used_gb") != c.inUsed {
				t.Fatalf("weights_in_used = %v, want %v: %v", got["weights_in_used_gb"], c.inUsed, got)
			}
			want := f("used_gb") + f("swap_used_gb") + f("model_weights_gb") - f("weights_in_used_gb")
			if math.Abs(f("demand_gb")-want) > 0.2 {
				t.Fatalf("demand %v != used+swap+weights-in_used %v: %v", f("demand_gb"), want, got)
			}
		})
	}
}

// An unreadable pinned figure counts every weight (an overstatement) and says so.
func TestServeMemoryPinnedUnknownIsFlagged(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("unsupported OS")
	}
	fakeWeights(t)
	stubPinned(t, 0, errors.New("no ioreg"))
	got, f := getMemory(t)
	if got["demand_complete"] != false || f("weights_in_used_gb") != 0 {
		t.Fatalf("want an incomplete demand counting all weights: %v", got)
	}
}
