package presets

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newMux(t *testing.T, dir string) *http.ServeMux {
	t.Helper()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	Register(mux, s)
	return mux
}

func call(mux *http.ServeMux, method, path, body string) *httptest.ResponseRecorder {
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(method, path, strings.NewReader(body)))
	return rr
}

func TestSaveListExportDeleteRoundTrip(t *testing.T) {
	dir := t.TempDir()
	mux := newMux(t, dir)
	body := `{"mode":"mode-router","agents":["architect","scout"],"max_select":2,"junk":1}`
	if rr := call(mux, http.MethodPut, "/api/presets/fast%20pair", body); rr.Code != http.StatusOK {
		t.Fatalf("PUT = %d %s", rr.Code, rr.Body)
	}
	if _, err := os.Stat(filepath.Join(dir, "fast pair.json")); err != nil {
		t.Fatalf("preset file not written: %v", err)
	}

	var all map[string]map[string]any
	if err := json.Unmarshal(call(mux, http.MethodGet, "/api/presets", "").Body.Bytes(), &all); err != nil {
		t.Fatal(err)
	}
	p := all["fast pair"]
	if p["mode"] != "router" || p["max_select"] != float64(2) || p["junk"] != nil {
		t.Fatalf("stored bundle not normalized: %v", p)
	}

	rr := call(mux, http.MethodGet, "/api/presets/fast%20pair/export", "")
	if rr.Code != http.StatusOK || !strings.Contains(rr.Header().Get("Content-Disposition"), "fast pair.json") {
		t.Fatalf("export = %d %v", rr.Code, rr.Header())
	}

	// A restart reloads from disk.
	if all2 := newMux(t, dir); call(all2, http.MethodGet, "/api/presets/fast%20pair/export", "").Code != http.StatusOK {
		t.Fatal("preset not reloaded from disk")
	}

	rr = call(mux, http.MethodDelete, "/api/presets/fast%20pair", "")
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"removed":true`) {
		t.Fatalf("DELETE = %d %s", rr.Code, rr.Body)
	}
	if _, err := os.Stat(filepath.Join(dir, "fast pair.json")); !os.IsNotExist(err) {
		t.Fatal("preset file still on disk after delete")
	}
	if rr := call(mux, http.MethodGet, "/api/presets/fast%20pair/export", ""); rr.Code != http.StatusNotFound {
		t.Fatalf("export after delete = %d", rr.Code)
	}
}

func TestRejectsBadInput(t *testing.T) {
	mux := newMux(t, t.TempDir())
	cases := map[string]struct{ path, body string }{
		"no mode":         {"/api/presets/a", `{"agents":[]}`},
		"unknown mode":    {"/api/presets/a", `{"mode":"swarmageddon"}`},
		"agents not list": {"/api/presets/a", `{"mode":"flat","agents":"x"}`},
		"bad max_select":  {"/api/presets/a", `{"mode":"flat","max_select":1.5}`},
		"not json":        {"/api/presets/a", `mode=flat`},
		"dot name":        {"/api/presets/..hidden", `{"mode":"flat"}`},
		"traversal name":  {"/api/presets/a%2F..%2Fb", `{"mode":"flat"}`},
	}
	for label, c := range cases {
		if rr := call(mux, http.MethodPut, c.path, c.body); rr.Code != http.StatusBadRequest {
			t.Errorf("%s: PUT %s = %d, want 400 (%s)", label, c.path, rr.Code, rr.Body)
		}
	}
}

func TestOpenSkipsCorruptFiles(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "good.json"), []byte(`{"mode":"flat"}`), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "bad.json"), []byte(`{not json`), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "nomode.json"), []byte(`{"agents":[]}`), 0o644)
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.List(); len(got) != 1 || got["good"] == nil {
		t.Fatalf("want only the valid preset loaded, got %v", got)
	}
}
