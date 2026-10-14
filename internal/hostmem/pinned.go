package hostmem

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
)

// Pinned returns the bytes of non-evictable memory that memory-mapped model weights can occupy.
// That memory is already inside Used, so /api/memory must not add those weights a second time.
//
//   - macOS: the GPU driver's wired pool (IOAccelerator "In use system memory", summed over
//     accelerators). llama.cpp's Metal backend wires a model's mmapped weights through a
//     residency set while the server is working, and releases them after
//     GGML_METAL_RESIDENCY_KEEP_ALIVE_S (default 180 s) idle — so hot weights sit in Used
//     (wired) and idle ones in the file cache. Measured: loading a 2.39 GB GGUF raised both
//     wired and this figure by ~3 GB; stopping it returned both.
//   - Linux: Mlocked from /proc/meminfo. Unlocked mmapped weights are page cache, which
//     MemAvailable counts as available, so only --mlock'ed weights are inside Used.
//
// The pool can also hold non-weight memory (KV caches, other GPU apps), so callers cap the
// overlap at the weights they counted.
func Pinned() (uint64, error) {
	switch runtime.GOOS {
	case "darwin":
		out, err := exec.Command("ioreg", "-r", "-c", "IOAccelerator", "-d", "1", "-w", "0").Output()
		if err != nil {
			return 0, fmt.Errorf("ioreg IOAccelerator: %w", err)
		}
		return parseGPUInUse(string(out))
	case "linux":
		f, err := os.ReadFile("/proc/meminfo")
		if err != nil {
			return 0, fmt.Errorf("read /proc/meminfo: %w", err)
		}
		return parseMlocked(string(f))
	default:
		return 0, fmt.Errorf("pinned memory not supported on %s", runtime.GOOS)
	}
}

var gpuInUseRE = regexp.MustCompile(`"In use system memory"=(\d+)`)

// parseGPUInUse sums "In use system memory" over the IOAccelerator entries in ioreg output.
func parseGPUInUse(out string) (uint64, error) {
	ms := gpuInUseRE.FindAllStringSubmatch(out, -1)
	if len(ms) == 0 {
		return 0, fmt.Errorf("ioreg: no IOAccelerator \"In use system memory\" statistic")
	}
	var sum uint64
	for _, m := range ms {
		n, err := strconv.ParseUint(m[1], 10, 64)
		if err != nil {
			return 0, fmt.Errorf("ioreg: bad \"In use system memory\" %q: %w", m[1], err)
		}
		sum += n
	}
	return sum, nil
}

var mlockedRE = regexp.MustCompile(`(?m)^Mlocked:\s+(\d+) kB`)

// parseMlocked returns /proc/meminfo's Mlocked in bytes.
func parseMlocked(s string) (uint64, error) {
	m := mlockedRE.FindStringSubmatch(s)
	if m == nil {
		return 0, fmt.Errorf("/proc/meminfo: no Mlocked line")
	}
	n, err := strconv.ParseUint(m[1], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("/proc/meminfo: bad Mlocked %q: %w", m[1], err)
	}
	return n * 1024, nil
}
