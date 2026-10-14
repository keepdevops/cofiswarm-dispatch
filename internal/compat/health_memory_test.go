package compat

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime"
	"testing"
)

func TestServeMemoryReportsHost(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("unsupported OS")
	}
	stubRoster(t, nil) // no roster: weights uncounted, but host numbers must still be real
	rr := httptest.NewRecorder()
	serveMemory(rr, httptest.NewRequest(http.MethodGet, "/api/memory", nil))
	var got map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	total, _ := got["total_gb"].(float64)
	used, _ := got["used_gb"].(float64)
	if got["ok"] != true || got["source"] != "host" || total <= 0 || used <= 0 || used > total ||
		got["demand_complete"] != false {
		t.Fatalf("implausible /api/memory: %v", got)
	}
}

func TestProxyAgentHealth(t *testing.T) {
	reg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/agents/health" {
			t.Errorf("registry hit %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"architect":{"tripped":true,"cooldown_remaining_ms":1000},"__config":{}}`))
	}))
	defer reg.Close()
	t.Setenv("COFISWARM_AGENT_REGISTRY_URL", reg.URL)

	rr := httptest.NewRecorder()
	proxyAgentHealth(rr, httptest.NewRequest(http.MethodGet, "/api/health/agents", nil))
	var got map[string]map[string]any
	if rr.Code != http.StatusOK || json.Unmarshal(rr.Body.Bytes(), &got) != nil || got["architect"]["tripped"] != true {
		t.Fatalf("proxy = %d %s", rr.Code, rr.Body)
	}

	reg.Close() // unreachable registry → 502, not a silent empty body
	rr = httptest.NewRecorder()
	proxyAgentHealth(rr, httptest.NewRequest(http.MethodGet, "/api/health/agents", nil))
	if rr.Code != http.StatusBadGateway {
		t.Fatalf("want 502 when registry is down, got %d", rr.Code)
	}
}
