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
