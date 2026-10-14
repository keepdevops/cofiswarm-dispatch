package httpapi

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/keepdevops/cofiswarm-dispatch/internal/session"
)

func agentStreamServer(t *testing.T) *http.ServeMux {
	t.Helper()
	store, err := session.New(filepath.Join(t.TempDir(), "sessions.json"))
	if err != nil {
		t.Fatalf("session store: %v", err)
	}
	mux := http.NewServeMux()
	New(store, nil, nil).registerAgentRoutes(mux)
	return mux
}

func postStream(mux *http.ServeMux, port int) *httptest.ResponseRecorder {
	body := `{"agent":{"name":"scout","engine":"llama","model":"m.gguf","port":` + strconv.Itoa(port) + `},"prompt":"hi"}`
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/agent/stream", strings.NewReader(body)))
	return rec
}

// A model server that is down answers 502 JSON — not a 200 stream whose "delta" is the error.
func TestAgentStreamDownServerIs502(t *testing.T) {
	t.Setenv("COFISWARM_AGENT_HOST", "127.0.0.1")
	rec := postStream(agentStreamServer(t), 1)
	var got map[string]any
	if rec.Code != http.StatusBadGateway || json.Unmarshal(rec.Body.Bytes(), &got) != nil ||
		got["ok"] != false || !strings.Contains(got["error"].(string), "not responding") {
		t.Fatalf("want 502 {ok:false, error:not responding}, got %d %s", rec.Code, rec.Body)
	}
}

// A working server still streams deltas then [DONE].
func TestAgentStreamHappyPath(t *testing.T) {
	llama := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"pong\"}}]}\n\ndata: [DONE]\n\n"))
	}))
	defer llama.Close()
	_, p, _ := net.SplitHostPort(strings.TrimPrefix(llama.URL, "http://"))
	port, _ := strconv.Atoi(p)
	t.Setenv("COFISWARM_AGENT_HOST", "127.0.0.1")
	rec := postStream(agentStreamServer(t), port)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `{"delta":"pong"}`) ||
		!strings.HasSuffix(rec.Body.String(), "data: [DONE]\n\n") ||
		rec.Header().Get("Content-Type") != "text/event-stream" {
		t.Fatalf("got %d %q (%s)", rec.Code, rec.Body, rec.Header().Get("Content-Type"))
	}
}
