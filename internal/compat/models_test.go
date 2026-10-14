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
	body := `{"server_groups":[{"model":"/m/a.gguf"},{"model":"/m/b.gguf"},{"model":"/m/a.gguf"}]}`
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("COFISWARM_MODELS_MANIFEST", p)
	rr := httptest.NewRecorder()
	serveModels(rr, httptest.NewRequest(http.MethodGet, "/api/models", nil))
	var got []string
	if rr.Code != http.StatusOK || json.Unmarshal(rr.Body.Bytes(), &got) != nil || len(got) != 2 {
		t.Fatalf("got %d %s", rr.Code, rr.Body)
	}
}
