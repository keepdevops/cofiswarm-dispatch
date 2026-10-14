package compat

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/keepdevops/cofiswarm-dispatch/internal/xdgpath"
)

func Register(mux *http.ServeMux) {
	mux.HandleFunc("/api/swarm-config", serveSwarmConfig)
	mux.HandleFunc("/api/models", serveModels)
	mux.HandleFunc("/api/memory", serveMemory)
	mux.HandleFunc("/api/health/agents", proxyAgentHealth)
	mux.HandleFunc("/api/mlx/pressure", serveMlxPressure)
	mux.HandleFunc("/api/mlx/session/clear", notImplemented("MLX session clear"))
	mux.HandleFunc("/api/clear-cache", serveClearCache)
	mux.HandleFunc("/api/cache", serveCache)
	mux.HandleFunc("/api/cache/clear", notImplemented("response-cache clear"))
	mux.HandleFunc("/api/cache/config", notImplemented("response-cache configuration"))
	mux.HandleFunc("/api/rag/health", proxyRagHealth)
	mux.HandleFunc("/api/logs", serveLogs)
}

func cors(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
}

func serveSwarmConfig(w http.ResponseWriter, r *http.Request) {
	cors(w)
	if r.Method != http.MethodGet {
		http.Error(w, "GET only", http.StatusMethodNotAllowed)
		return
	}
	path := os.Getenv("COFISWARM_SWARM_CONFIG")
	if path == "" {
		path = xdgpath.Config("config", "swarm-config.json")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(b)
}

func serveModels(w http.ResponseWriter, r *http.Request) {
	cors(w)
	if r.Method != http.MethodGet {
		http.Error(w, "GET only", http.StatusMethodNotAllowed)
		return
	}
	// The deploy renders the catalog with this host's model paths; there is no default location.
	manifest := os.Getenv("COFISWARM_MODELS_MANIFEST")
	if manifest == "" {
		log.Printf("dispatch: /api/models: COFISWARM_MODELS_MANIFEST is not set")
		http.Error(w, "COFISWARM_MODELS_MANIFEST is not set", http.StatusServiceUnavailable)
		return
	}
	var mf struct {
		ServerGroups []struct {
			Engine string `json:"engine"`
			Model  string `json:"model"`
			Server struct {
				Parallel   int `json:"parallel"`
				CtxPerSlot int `json:"ctx_per_slot"`
				CtxCap     int `json:"ctx_cap"`
			} `json:"server"`
		} `json:"server_groups"`
	}
	b, err := os.ReadFile(manifest)
	if err == nil {
		err = json.Unmarshal(b, &mf)
	}
	if err != nil {
		log.Printf("dispatch: /api/models: models catalog %s: %v", manifest, err)
		http.Error(w, "models catalog unreadable: "+err.Error(), http.StatusInternalServerError)
		return
	}
	// The UI's model picker shape: name, weights path, and the engine that serves it.
	type model struct {
		Name    string `json:"name"`
		Path    string `json:"path"`
		Backend string `json:"backend"`
		Slots   int    `json:"slots,omitempty"` // catalog server.parallel; 0 when the group has none
		Ctx     int    `json:"ctx,omitempty"`   // catalog -c: ctx_per_slot×parallel, capped
	}
	models := []model{}
	seen := map[string]bool{}
	for _, g := range mf.ServerGroups {
		if g.Model != "" && !seen[g.Model] {
			seen[g.Model] = true
			name := strings.TrimSuffix(filepath.Base(g.Model), ".gguf")
			models = append(models, model{Name: name, Path: g.Model, Backend: g.Engine,
				Slots: g.Server.Parallel, Ctx: catalogCtx(g.Server.Parallel, g.Server.CtxPerSlot, g.Server.CtxCap)})
		}
	}
	_ = json.NewEncoder(w).Encode(models)
}

func catalogCtx(parallel, ctxPerSlot, ctxCap int) int {
	if parallel <= 0 || ctxPerSlot <= 0 {
		return 0
	}
	ctx := ctxPerSlot * parallel
	if ctxCap > 0 && ctx > ctxCap {
		return ctxCap
	}
	return ctx
}

func serveMlxPressure(w http.ResponseWriter, r *http.Request) {
	cors(w)
	upstream := os.Getenv("COFISWARM_SLOT_MANAGER_URL")
	if upstream == "" {
		upstream = "http://127.0.0.1:8013"
	}
	resp, err := http.Get(strings.TrimRight(upstream, "/") + "/api/pressure")
	if err != nil {
		_ = json.NewEncoder(w).Encode(map[string]any{"endpoints": []any{}, "unified_memory": nil})
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var endpoints []any
	_ = json.Unmarshal(body, &endpoints)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"endpoints": endpoints, "unified_memory": nil, "source": "slot-manager",
	})
}

func serveCache(w http.ResponseWriter, r *http.Request) {
	cors(w)
	_ = json.NewEncoder(w).Encode(map[string]any{"enabled": false, "entries": 0})
}

func proxyRagHealth(w http.ResponseWriter, r *http.Request) {
	cors(w)
	base := os.Getenv("COFISWARM_RAG_URL")
	if base == "" {
		base = "http://127.0.0.1:8019"
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(strings.TrimRight(base, "/") + "/health")
	if err != nil {
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": err.Error()})
		return
	}
	defer resp.Body.Close()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func serveLogs(w http.ResponseWriter, r *http.Request) {
	cors(w)
	_ = json.NewEncoder(w).Encode(map[string]any{"logs": []any{}})
}
