package compat

import (
	"encoding/json"
	"log"
	"math"
	"net/http"
	"os"
	"sort"
	"time"

	"github.com/keepdevops/cofiswarm-dispatch/internal/hostmem"
	"github.com/keepdevops/cofiswarm-dispatch/internal/modelmem"
	"github.com/keepdevops/cofiswarm-dispatch/internal/registry"
)

const gib = 1 << 30

func round1(b uint64) float64 { return math.Round(float64(b)/gib*10) / 10 }

func round1s(b int64) float64 { return math.Round(float64(b)/gib*10) / 10 }

// Swappable in tests: the live roster is memoized package-wide, so tests inject their own.
var (
	weightCache = &modelmem.Cached{TTL: 30 * time.Second}
	rosterFn    = registry.Roster
	pinnedFn    = hostmem.Pinned
)

// llamaPorts lists the distinct model-server ports of the roster's non-MLX agents (MLX keeps
// its weights in private memory, already inside Used). ok is false when no roster is known.
func llamaPorts() (ports []int, ok bool) {
	roster := rosterFn()
	seen := map[int]bool{}
	for _, a := range roster {
		if a.Port > 0 && a.Engine != "mlx" && a.Backend != "mlx" && !seen[a.Port] {
			seen[a.Port] = true
			ports = append(ports, a.Port)
		}
	}
	sort.Ints(ports)
	return ports, len(roster) > 0
}

// serveMemory reports host memory for the UI's RAM badge — and the demand behind it, which
// the OS "used" figure hides:
//
//	used_gb           app + wired + compressed (hostmem)
//	swap_used_gb      process memory pushed out to swap
//	model_weights_gb  GGUF files the running llama servers mmap
//	weights_in_used_gb  the part of those weights already inside used: min(weights, pinned),
//	                  pinned = GPU-wired pool (macOS) or Mlocked (Linux) — see hostmem.Pinned
//	demand_gb         used + swap + weights not already in used — what must fit in RAM to
//	                  run without swapping or re-reading weights from disk
//	headroom_gb       total - demand (negative = over-committed)
//	demand_complete   false when part of the demand could not be measured (see errors)
//
// On a host read failure it answers ok:false (logged) so the UI falls back to its estimate.
func serveMemory(w http.ResponseWriter, _ *http.Request) {
	cors(w)
	w.Header().Set("Content-Type", "application/json")
	m, err := hostmem.Read()
	if err != nil {
		log.Printf("compat: /api/memory: %v", err)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "source": "host", "error": err.Error()})
		return
	}
	var errs []string
	ports, haveRoster := llamaPorts()
	if !haveRoster {
		errs = append(errs, "agent roster unavailable: model weights not counted")
	}
	host := os.Getenv("COFISWARM_AGENT_HOST")
	if host == "" {
		host = "127.0.0.1"
	}
	wts := weightCache.Get(host, ports)
	errs = append(errs, wts.Errors...)
	if len(errs) > 0 {
		log.Printf("compat: /api/memory: demand incomplete: %v", errs)
	}
	models := make([]map[string]any, 0, len(wts.Models))
	for _, mm := range wts.Models {
		models = append(models, map[string]any{"port": mm.Port, "path": mm.Path, "gb": round1s(mm.Bytes)})
	}
	// Weights wired by the GPU (or mlocked) are already in Used; add only the rest. Without
	// the pinned figure, count them all — an overstatement, flagged via demand_complete.
	var inUsed int64
	pinned, perr := pinnedFn()
	if perr != nil {
		errs = append(errs, "pinned memory unknown, weights may be counted twice: "+perr.Error())
		log.Printf("compat: /api/memory: %v", perr)
	} else {
		inUsed = min(int64(pinned), wts.Bytes)
	}
	demand := int64(m.Used) + int64(m.SwapUsed) + wts.Bytes - inUsed
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok": true, "source": "host",
		"total_gb": round1(m.Total), "used_gb": round1(m.Used), "free_gb": round1(m.Free),
		"swap_total_gb": round1(m.SwapTotal), "swap_used_gb": round1(m.SwapUsed),
		"model_weights_gb": round1s(wts.Bytes), "models": models, "models_down": wts.Down,
		"pinned_gb": round1(pinned), "weights_in_used_gb": round1s(inUsed),
		"demand_gb": round1s(demand), "headroom_gb": round1s(int64(m.Total) - demand),
		"demand_complete": len(errs) == 0, "errors": errs,
	})
}
