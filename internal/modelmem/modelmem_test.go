package modelmem

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func llamaProps(t *testing.T, modelPath string) int {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/props" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		fmt.Fprintf(w, `{"model_path":%q,"total_slots":4}`, modelPath)
	}))
	t.Cleanup(ts.Close)
	_, p, _ := net.SplitHostPort(strings.TrimPrefix(ts.URL, "http://"))
	port, _ := strconv.Atoi(p)
	return port
}

func file(t *testing.T, size int) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "model.gguf")
	if err := os.WriteFile(p, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestMeasureSumsDistinctFiles(t *testing.T) {
	a, b := file(t, 1000), file(t, 250)
	p1, p2, p3 := llamaProps(t, a), llamaProps(t, b), llamaProps(t, a) // p3 shares a's file
	r := Measure("127.0.0.1", []int{p1, p2, p3})
	if r.Bytes != 1250 || len(r.Models) != 2 || len(r.Errors) != 0 {
		t.Fatalf("want 1250 bytes over 2 distinct files, got %+v", r)
	}
}

func TestMeasureReportsUnmeasurablePorts(t *testing.T) {
	ok := llamaProps(t, file(t, 10))
	missing := llamaProps(t, "/nonexistent/model.gguf")
	r := Measure("127.0.0.1", []int{ok, missing, 1})
	if r.Bytes != 10 || len(r.Errors) != 1 || len(r.Down) != 1 || r.Down[0] != 1 {
		t.Fatalf("missing file must be an error and a refused port must be down: %+v", r)
	}
}

func TestCachedReusesWithinTTL(t *testing.T) {
	calls := 0
	c := &Cached{TTL: time.Hour, measure: func(string, []int) Result { calls++; return Result{Bytes: 7} }}
	c.Get("h", []int{1})
	c.Get("h", []int{1})
	if calls != 1 {
		t.Fatalf("measured %d times within TTL", calls)
	}
	c.Get("h", []int{1, 2}) // different port set → re-measure
	if calls != 2 {
		t.Fatalf("a changed port set must re-measure, calls=%d", calls)
	}
}
