// Package modelmem measures the model weights that running llama servers keep memory-mapped.
//
// llama.cpp mmaps its GGUF file, so on macOS the weights the GPU reads are file-backed pages
// ("file cache"): they are not in hostmem's Used, yet a model needs them resident to answer at
// speed — evicted, they are re-read from disk on the next request. /api/memory adds this to
// report real demand. MLX servers load weights into private memory, which Used already counts.
package modelmem

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"sort"
	"sync"
	"syscall"
	"time"
)

// Model is one distinct mapped model file.
type Model struct {
	Port  int    `json:"port"`
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"`
}

// Result is the mapped weight total plus what could not be measured.
type Result struct {
	Bytes  int64
	Models []Model
	Down   []int    // ports with no server listening: nothing mapped, correctly counted as 0
	Errors []string // servers that are up but could not be measured; their weights are missing
}

var client = &http.Client{Timeout: 3 * time.Second}

// Measure asks each llama server (GET /props → model_path) which file it serves and sums the
// file sizes, counting a file shared by several servers once.
func Measure(host string, ports []int) Result {
	var r Result
	seen := map[string]bool{}
	sorted := append([]int(nil), ports...)
	sort.Ints(sorted)
	for _, port := range sorted {
		path, err := modelPath(host, port)
		if errors.Is(err, syscall.ECONNREFUSED) {
			r.Down = append(r.Down, port)
			continue
		}
		if err != nil {
			r.Errors = append(r.Errors, fmt.Sprintf(":%d %v", port, err))
			continue
		}
		if seen[path] {
			continue
		}
		seen[path] = true
		fi, err := os.Stat(path)
		if err != nil {
			r.Errors = append(r.Errors, fmt.Sprintf(":%d stat %v", port, err))
			continue
		}
		r.Bytes += fi.Size()
		r.Models = append(r.Models, Model{Port: port, Path: path, Bytes: fi.Size()})
	}
	return r
}

func modelPath(host string, port int) (string, error) {
	resp, err := client.Get(fmt.Sprintf("http://%s:%d/props", host, port))
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GET /props: %s", resp.Status)
	}
	var props struct {
		ModelPath string `json:"model_path"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&props); err != nil {
		return "", fmt.Errorf("decode /props: %w", err)
	}
	if props.ModelPath == "" {
		return "", fmt.Errorf("/props has no model_path")
	}
	return props.ModelPath, nil
}

// Cached memoizes Measure for ttl: the UI polls /api/memory every few seconds and the model
// set changes only when a server starts or stops.
type Cached struct {
	TTL     time.Duration
	mu      sync.Mutex
	at      time.Time
	key     string
	last    Result
	measure func(host string, ports []int) Result
}

// Get returns a cached Result for (host, ports) younger than TTL, else measures again.
func (c *Cached) Get(host string, ports []int) Result {
	key := fmt.Sprint(host, ports)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.key == key && time.Since(c.at) < c.TTL {
		return c.last
	}
	m := c.measure
	if m == nil {
		m = Measure
	}
	c.last, c.key, c.at = m(host, ports), key, time.Now()
	return c.last
}
