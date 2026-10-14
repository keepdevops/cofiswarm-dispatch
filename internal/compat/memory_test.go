package compat

import (
	"encoding/json"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/keepdevops/cofiswarm-dispatch/internal/agent"
	"github.com/keepdevops/cofiswarm-dispatch/internal/modelmem"
)

// stubRoster replaces the live roster and gives the test a fresh weight cache.
func stubRoster(t *testing.T, roster []agent.Agent) {
	t.Helper()
	oldR, oldC := rosterFn, weightCache
	rosterFn = func() []agent.Agent { return roster }
	weightCache = &modelmem.Cached{TTL: time.Minute}
	t.Cleanup(func() { rosterFn, weightCache = oldR, oldC })
}

// stubPinned replaces the host's pinned-memory reading.
func stubPinned(t *testing.T, n uint64, err error) {
	t.Helper()
	old := pinnedFn
	pinnedFn = func() (uint64, error) { return n, err }
	t.Cleanup(func() { pinnedFn = old })
}

// fakeWeights serves a fake agent-registry roster and a fake llama server whose model file is
// real (0.75 GiB), shared by two llama agents, plus an MLX agent whose weights are not counted.
func fakeWeights(t *testing.T) {
	t.Helper()
	model := filepath.Join(t.TempDir(), "m.gguf")
	if err := os.WriteFile(model, make([]byte, 3<<28), 0o644); err != nil { // 0.75 GiB, sparse-ish
		t.Fatal(err)
	}
	llama := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"model_path":%q}`, model)
	}))
	t.Cleanup(llama.Close)
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(llama.URL, "http://"))
	p, _ := strconv.Atoi(port)
	stubRoster(t, []agent.Agent{
		{Name: "a", Engine: "llama", Port: p}, {Name: "b", Engine: "llama", Port: p}, // share one file
		{Name: "m", Engine: "mlx", Port: 1}, // MLX weights are private memory, already in used
	})
	t.Setenv("COFISWARM_AGENT_HOST", "127.0.0.1")

}

// getMemory calls /api/memory and returns the decoded body and a numeric-field accessor.
func getMemory(t *testing.T) (map[string]any, func(string) float64) {
	t.Helper()
	rr := httptest.NewRecorder()
	serveMemory(rr, httptest.NewRequest(http.MethodGet, "/api/memory", nil))
	var got map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatalf("%v: %s", err, rr.Body)
	}
	return got, func(k string) float64 { v, _ := got[k].(float64); return v }
}

// TestServeMemoryCountsModelWeightsAndSwap: with nothing pinned (idle Metal servers, or Linux
// without --mlock) every weight byte is outside used, so demand = used + swap + weights.
func TestServeMemoryCountsModelWeightsAndSwap(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("unsupported OS")
	}
	fakeWeights(t)
	stubPinned(t, 0, nil)
	got, f := getMemory(t)
	if got["ok"] != true || got["demand_complete"] != true {
		t.Fatalf("want ok and a complete demand: %v", got)
	}
	if f("model_weights_gb") != 0.8 { // 0.75 GiB rounded to 0.1
		t.Fatalf("model weights = %v, want 0.8 (two agents share one file, MLX excluded)", got["model_weights_gb"])
	}
	want := f("used_gb") + f("swap_used_gb") + f("model_weights_gb")
	if math.Abs(f("demand_gb")-want) > 0.15 { // three independently rounded terms
		t.Fatalf("demand %v != used+swap+weights %v: %v", f("demand_gb"), want, got)
	}
	if math.Abs(f("headroom_gb")-(f("total_gb")-f("demand_gb"))) > 0.15 {
		t.Fatalf("headroom %v != total-demand", got["headroom_gb"])
	}
}
