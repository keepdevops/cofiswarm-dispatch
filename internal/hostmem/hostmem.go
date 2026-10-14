// Package hostmem reads the host's real memory use for the UI's RAM badge (GET /api/memory),
// replacing the old stub that made the UI fall back to a per-agent estimate.
//
// "Used" follows what the OS reports as memory in use, not a sum over agents:
//   - macOS: app memory + wired + compressed, i.e. (anonymous − purgeable + wired +
//     compressor-occupied) pages — the Activity Monitor "Memory Used" figure.
//   - Linux: MemTotal − MemAvailable (host RAM only; discrete VRAM is a
//     different pool and is not added here).
//
// Used is NOT the whole demand. llama.cpp memory-maps model files, and where those pages
// sit depends on the server's activity: on Apple Silicon a working server's weights are wired
// by the Metal driver (inside Used) and an idle one's are file cache (outside Used); on Linux
// they are page cache unless --mlock'ed. Swap is outside Used too. /api/memory (see compat)
// adds swap and the weights not already inside Used — Pinned measures that overlap.
package hostmem

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

// Mem is a host memory snapshot in bytes.
type Mem struct {
	Total, Used, Free   uint64
	SwapTotal, SwapUsed uint64 // swap file usage; not part of Used
}

// Read returns the current host memory snapshot.
func Read() (Mem, error) {
	switch runtime.GOOS {
	case "darwin":
		return readDarwin()
	case "linux":
		f, err := os.ReadFile("/proc/meminfo")
		if err != nil {
			return Mem{}, fmt.Errorf("read /proc/meminfo: %w", err)
		}
		return parseMeminfo(string(f))
	default:
		return Mem{}, fmt.Errorf("host memory not supported on %s", runtime.GOOS)
	}
}

func readDarwin() (Mem, error) {
	out, err := exec.Command("sysctl", "-n", "hw.memsize").Output()
	if err != nil {
		return Mem{}, fmt.Errorf("sysctl hw.memsize: %w", err)
	}
	total, err := strconv.ParseUint(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		return Mem{}, fmt.Errorf("parse hw.memsize %q: %w", out, err)
	}
	vm, err := exec.Command("vm_stat").Output()
	if err != nil {
		return Mem{}, fmt.Errorf("vm_stat: %w", err)
	}
	m, err := parseVMStat(string(vm), total)
	if err != nil {
		return Mem{}, err
	}
	sw, err := exec.Command("sysctl", "-n", "vm.swapusage").Output()
	if err != nil {
		return Mem{}, fmt.Errorf("sysctl vm.swapusage: %w", err)
	}
	if m.SwapTotal, m.SwapUsed, err = parseSwapUsage(string(sw)); err != nil {
		return Mem{}, err
	}
	return m, nil
}

var pageSizeRE = regexp.MustCompile(`page size of (\d+) bytes`)

// parseVMStat derives used/free from vm_stat output and the total from hw.memsize.
func parseVMStat(out string, total uint64) (Mem, error) {
	m := pageSizeRE.FindStringSubmatch(out)
	if m == nil {
		return Mem{}, fmt.Errorf("vm_stat: no page size in output")
	}
	page, _ := strconv.ParseUint(m[1], 10, 64)
	pages := map[string]uint64{}
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), ":")
		if !ok {
			continue
		}
		n, err := strconv.ParseUint(strings.TrimSuffix(strings.TrimSpace(v), "."), 10, 64)
		if err == nil {
			pages[strings.Trim(strings.TrimSpace(k), `"`)] = n
		}
	}
	for _, k := range []string{"Anonymous pages", "Pages purgeable", "Pages wired down", "Pages occupied by compressor"} {
		if _, ok := pages[k]; !ok {
			return Mem{}, fmt.Errorf("vm_stat: missing %q", k)
		}
	}
	app := pages["Anonymous pages"]
	if p := pages["Pages purgeable"]; p < app {
		app -= p
	}
	used := (app + pages["Pages wired down"] + pages["Pages occupied by compressor"]) * page
	if used > total {
		used = total
	}
	return Mem{Total: total, Used: used, Free: total - used}, nil
}

// parseMeminfo derives used/free from /proc/meminfo (values in kB).
func parseMeminfo(s string) (Mem, error) {
	vals := map[string]uint64{}
	sc := bufio.NewScanner(strings.NewReader(s))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) >= 2 {
			if n, err := strconv.ParseUint(f[1], 10, 64); err == nil {
				vals[strings.TrimSuffix(f[0], ":")] = n * 1024
			}
		}
	}
	total, okT := vals["MemTotal"]
	avail, okA := vals["MemAvailable"]
	if !okT || !okA || avail > total {
		return Mem{}, fmt.Errorf("/proc/meminfo: missing or inconsistent MemTotal/MemAvailable")
	}
	swapTotal, swapFree := vals["SwapTotal"], vals["SwapFree"]
	if swapFree > swapTotal {
		swapFree = swapTotal
	}
	return Mem{Total: total, Used: total - avail, Free: avail,
		SwapTotal: swapTotal, SwapUsed: swapTotal - swapFree}, nil
}
