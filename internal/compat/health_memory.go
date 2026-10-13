package compat

import (
	"encoding/json"
	"io"
	"log"
	"math"
	"net/http"
	"time"

	"github.com/keepdevops/cofiswarm-dispatch/internal/hostmem"
	"github.com/keepdevops/cofiswarm-dispatch/internal/registry"
)

const gib = 1 << 30

func round1(b uint64) float64 { return math.Round(float64(b)/gib*10) / 10 }

// serveMemory reports real host memory for the UI's RAM badge. On failure it answers
// ok:false (logged here) so the UI falls back to its labelled estimate.
func serveMemory(w http.ResponseWriter, _ *http.Request) {
	cors(w)
	w.Header().Set("Content-Type", "application/json")
	m, err := hostmem.Read()
	if err != nil {
		log.Printf("compat: /api/memory: %v", err)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "source": "host", "error": err.Error()})
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok": true, "source": "host",
		"total_gb": round1(m.Total), "used_gb": round1(m.Used), "free_gb": round1(m.Free),
	})
}

var healthClient = &http.Client{Timeout: 3 * time.Second}

// proxyAgentHealth serves GET /api/health/agents from agent-registry's breaker snapshot
// (GET /api/agents/health), the one source of agent health.
func proxyAgentHealth(w http.ResponseWriter, r *http.Request) {
	cors(w)
	if r.Method != http.MethodGet {
		http.Error(w, "GET only", http.StatusMethodNotAllowed)
		return
	}
	url := registry.URL() + "/api/agents/health"
	resp, err := healthClient.Get(url)
	if err != nil {
		log.Printf("compat: /api/health/agents: %v", err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "agent-registry unreachable: " + err.Error()})
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		log.Printf("compat: /api/health/agents: %s returned %s", url, resp.Status)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	if _, err := io.Copy(w, io.LimitReader(resp.Body, 1<<20)); err != nil {
		log.Printf("compat: /api/health/agents: copy body: %v", err)
	}
}
