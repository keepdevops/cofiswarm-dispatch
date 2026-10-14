package hostmem

import (
	"runtime"
	"testing"
)

const vmStat = `Mach Virtual Memory Statistics: (page size of 16384 bytes)
Pages free:                                    25031.
Pages wired down:                             189796.
Pages purgeable:                               15291.
"Translation faults":                      192887562.
Anonymous pages:                              932199.
Pages occupied by compressor:                 138952.
`

func TestParseVMStat(t *testing.T) {
	const total = 38654705664 // 36 GiB
	m, err := parseVMStat(vmStat, total)
	if err != nil {
		t.Fatal(err)
	}
	want := uint64(932199-15291+189796+138952) * 16384
	if m.Used != want || m.Total != total || m.Free != total-want {
		t.Fatalf("got %+v, want used=%d", m, want)
	}
}

func TestParseVMStatMissingField(t *testing.T) {
	if _, err := parseVMStat("Mach Virtual Memory Statistics: (page size of 4096 bytes)\n", 1<<30); err == nil {
		t.Fatal("expected an error for incomplete vm_stat output")
	}
}

func TestParseMeminfo(t *testing.T) {
	m, err := parseMeminfo("MemTotal:       16000000 kB\nMemFree:  1000000 kB\nMemAvailable:    6000000 kB\n")
	if err != nil {
		t.Fatal(err)
	}
	if m.Total != 16000000*1024 || m.Used != 10000000*1024 || m.Free != 6000000*1024 {
		t.Fatalf("got %+v", m)
	}
	if _, err := parseMeminfo("MemTotal: 1 kB\n"); err == nil {
		t.Fatal("expected an error without MemAvailable")
	}
}

func TestReadOnThisHost(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("unsupported OS")
	}
	m, err := Read()
	if err != nil {
		t.Fatal(err)
	}
	if m.Total == 0 || m.Used == 0 || m.Used > m.Total || m.Used+m.Free != m.Total {
		t.Fatalf("implausible snapshot %+v", m)
	}
}

func TestParseSwapUsage(t *testing.T) {
	total, used, err := parseSwapUsage("total = 3072.00M  used = 1718.81M  free = 1353.19M  (encrypted)\n")
	if err != nil {
		t.Fatal(err)
	}
	usedMiB := 1718.81 // a variable: a non-integer constant can't convert to uint64
	if total != 3072<<20 || used != uint64(usedMiB*(1<<20)) {
		t.Fatalf("total=%d used=%d", total, used)
	}
	if _, _, err := parseSwapUsage("total = 0.00M  used = 0.00M  free = 0.00M"); err != nil {
		t.Fatalf("no swap must parse as zero: %v", err)
	}
	if _, _, err := parseSwapUsage("garbage"); err == nil {
		t.Fatal("expected an error for unrecognised output")
	}
}

func TestParseMeminfoSwap(t *testing.T) {
	m, err := parseMeminfo("MemTotal: 16000000 kB\nMemAvailable: 6000000 kB\nSwapTotal: 2000000 kB\nSwapFree: 500000 kB\n")
	if err != nil {
		t.Fatal(err)
	}
	if m.SwapTotal != 2000000*1024 || m.SwapUsed != 1500000*1024 {
		t.Fatalf("got %+v", m)
	}
}

func TestParseGPUInUse(t *testing.T) {
	out := `+-o AGXAcceleratorG15X  <class AGXAcceleratorG15X>
    "PerformanceStatistics" = {"In use system memory (driver)"=0,"Alloc system memory"=27449147392,"In use system memory"=12931629056}`
	if n, err := parseGPUInUse(out); err != nil || n != 12931629056 {
		t.Fatalf("got %d, %v", n, err)
	}
	if _, err := parseGPUInUse(`"In use system memory (driver)"=5`); err == nil {
		t.Fatal("want an error when only the (driver) statistic is present")
	}
}

func TestParseMlocked(t *testing.T) {
	if n, err := parseMlocked("MemTotal: 100 kB\nMlocked:        2048 kB\n"); err != nil || n != 2048*1024 {
		t.Fatalf("got %d, %v", n, err)
	}
	if _, err := parseMlocked("MemTotal: 100 kB\n"); err == nil {
		t.Fatal("want an error without an Mlocked line")
	}
}

// Pinned must read on both supported OSes and never exceed physical memory.
func TestPinnedOnThisHost(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("unsupported OS")
	}
	p, err := Pinned()
	if err != nil {
		t.Fatal(err)
	}
	m, err := Read()
	if err != nil {
		t.Fatal(err)
	}
	if p > m.Total {
		t.Fatalf("pinned %d exceeds total %d", p, m.Total)
	}
	t.Logf("pinned %.2f GB of %.2f GB", float64(p)/1e9, float64(m.Total)/1e9)
}
