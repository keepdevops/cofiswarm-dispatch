package compat

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestServeModelsNeedsManifest(t *testing.T) {
	t.Setenv("COFISWARM_MODELS_MANIFEST", "")
	rr := httptest.NewRecorder()
	serveModels(rr, httptest.NewRequest(http.MethodGet, "/api/models", nil))
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("unset manifest: want 503, got %d %s", rr.Code, rr.Body)
	}

	t.Setenv("COFISWARM_MODELS_MANIFEST", filepath.Join(t.TempDir(), "missing.json"))
	rr = httptest.NewRecorder()
	serveModels(rr, httptest.NewRequest(http.MethodGet, "/api/models", nil))
	if rr.Code != http.StatusInternalServerError {
		t.Fatalf("missing manifest: want 500, got %d", rr.Code)
	}
}

func TestServeModelsListsCatalog(t *testing.T) {
	p := filepath.Join(t.TempDir(), "manifest.json")
	body := `{"server_groups":[{"engine":"llama","model":"/m/a.gguf"},{"engine":"mlx","model":"/m/B-4bit"},{"engine":"llama","model":"/m/a.gguf"}]}`
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("COFISWARM_MODELS_MANIFEST", p)
	rr := httptest.NewRecorder()
	serveModels(rr, httptest.NewRequest(http.MethodGet, "/api/models", nil))
	var got []map[string]string
	if rr.Code != http.StatusOK || json.Unmarshal(rr.Body.Bytes(), &got) != nil || len(got) != 2 {
		t.Fatalf("got %d %s", rr.Code, rr.Body)
	}
	want := []map[string]string{
		{"name": "a", "path": "/m/a.gguf", "backend": "llama"},
		{"name": "B-4bit", "path": "/m/B-4bit", "backend": "mlx"},
	}
	for i := range want {
		for k, v := range want[i] {
			if got[i][k] != v {
				t.Errorf("model %d %s = %q, want %q", i, k, got[i][k], v)
			}
		}
	}
}

func TestServeModelsReportsCatalogSlots(t *testing.T) {
	p := filepath.Join(t.TempDir(), "manifest.json")
	body := `{"server_groups":[{"engine":"llama","model":"/m/a.gguf","server":{"parallel":5,"ctx_per_slot":1024,"ctx_cap":6144}},{"engine":"mlx","model":"/m/b"}]}`
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("COFISWARM_MODELS_MANIFEST", p)
	rr := httptest.NewRecorder()
	serveModels(rr, httptest.NewRequest(http.MethodGet, "/api/models", nil))
	var got []struct {
		Slots int `json:"slots"`
		Ctx   int `json:"ctx"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &got); err != nil || len(got) != 2 {
		t.Fatalf("got %d %s", rr.Code, rr.Body)
	}
	if got[0].Slots != 5 || got[1].Slots != 0 {
		t.Fatalf("slots = %d, %d; want 5, 0", got[0].Slots, got[1].Slots)
	}
	if got[0].Ctx != 5120 || got[1].Ctx != 0 {
		t.Fatalf("ctx = %d, %d; want 5120, 0", got[0].Ctx, got[1].Ctx)
	}
}
