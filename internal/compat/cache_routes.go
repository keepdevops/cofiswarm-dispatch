package compat

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

// These routes used to answer {"status":"ok"} without doing anything, so the UI's CLEAR KV
// button reported success while no cache was touched. They now either act or say they can't.

var evictClient = &http.Client{Timeout: 30 * time.Second} // erases slots on every endpoint

func slotManagerURL() string {
	if v := os.Getenv("COFISWARM_SLOT_MANAGER_URL"); v != "" {
		return strings.TrimRight(v, "/")
	}
	return "http://127.0.0.1:8013"
}

// serveClearCache (POST /api/clear-cache — the UI's CLEAR KV) erases llama KV slots through
// slot-manager's /api/pressure/evict and passes its result and status through unchanged.
func serveClearCache(w http.ResponseWriter, r *http.Request) {
	cors(w)
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	url := slotManagerURL() + "/api/pressure/evict"
	resp, err := evictClient.Post(url, "application/json", r.Body)
	if err != nil {
		log.Printf("compat: clear-cache: %v", err)
		w.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "slot-manager unreachable: " + err.Error()})
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		log.Printf("compat: clear-cache: %s returned %s", url, resp.Status)
	}
	w.WriteHeader(resp.StatusCode)
	if _, err := io.Copy(w, io.LimitReader(resp.Body, 1<<20)); err != nil {
		log.Printf("compat: clear-cache: copy body: %v", err)
	}
}

// notImplemented answers 501 for UI actions that have no Go backend yet, instead of a
// success that did nothing: the response cache (/api/cache/clear, /api/cache/config — Go has
// none; /api/cache reports it disabled) and MLX session clear.
func notImplemented(what string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cors(w)
		log.Printf("compat: %s %s: not implemented", r.Method, r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotImplemented)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": what + " is not implemented"})
	}
}
