package compat

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/keepdevops/cofiswarm-dispatch/internal/registry"
)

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
