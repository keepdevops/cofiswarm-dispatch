package compat

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClearCacheRelaysSlotManagerEvict(t *testing.T) {
	status, body := http.StatusOK, `{"ok":true,"cleared":4,"endpoints":2}`
	sm := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/pressure/evict" || r.Method != http.MethodPost {
			t.Errorf("slot-manager got %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	defer sm.Close()
	t.Setenv("COFISWARM_SLOT_MANAGER_URL", sm.URL)

	for _, path := range []string{"/api/clear-cache"} {
		rr := httptest.NewRecorder()
		serveClearCache(rr, httptest.NewRequest(http.MethodPost, path, nil))
		if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"cleared":4`) {
			t.Fatalf("%s = %d %s", path, rr.Code, rr.Body)
		}
	}

	status, body = http.StatusServiceUnavailable, `{"ok":false,"error":"no reachable llama endpoint"}`
	rr := httptest.NewRecorder()
	serveClearCache(rr, httptest.NewRequest(http.MethodPost, "/api/clear-cache", nil))
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("slot-manager 503 must reach the UI, got %d", rr.Code)
	}

	sm.Close()
	rr = httptest.NewRecorder()
	serveClearCache(rr, httptest.NewRequest(http.MethodPost, "/api/clear-cache", nil))
	if rr.Code != http.StatusBadGateway {
		t.Fatalf("unreachable slot-manager must be 502, got %d", rr.Code)
	}
}

func TestUnbackedCacheActionsAre501(t *testing.T) {
	rr := httptest.NewRecorder()
	notImplemented("x")(rr, httptest.NewRequest(http.MethodPost, "/api/cache/config", nil))
	if rr.Code != http.StatusNotImplemented || !strings.Contains(rr.Body.String(), "not implemented") {
		t.Fatalf("got %d %s", rr.Code, rr.Body)
	}
}
