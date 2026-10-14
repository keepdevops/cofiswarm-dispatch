package hostmem

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// swapFieldRE matches one "name = 1234.56M" field of `sysctl -n vm.swapusage`
// ("total = 3072.00M  used = 1718.81M  free = 1353.19M  (encrypted)").
var swapFieldRE = regexp.MustCompile(`(total|used) = ([0-9.]+)([KMGT])`)

var swapUnit = map[string]float64{"K": 1 << 10, "M": 1 << 20, "G": 1 << 30, "T": 1 << 40}

// parseSwapUsage returns swap total and used bytes from macOS vm.swapusage output.
func parseSwapUsage(s string) (total, used uint64, err error) {
	found := map[string]uint64{}
	for _, m := range swapFieldRE.FindAllStringSubmatch(s, -1) {
		v, perr := strconv.ParseFloat(m[2], 64)
		if perr != nil {
			return 0, 0, fmt.Errorf("vm.swapusage: bad %s %q: %w", m[1], m[2], perr)
		}
		found[m[1]] = uint64(v * swapUnit[m[3]])
	}
	t, okT := found["total"]
	u, okU := found["used"]
	if !okT || !okU {
		return 0, 0, fmt.Errorf("vm.swapusage: unrecognised output %q", strings.TrimSpace(s))
	}
	return t, u, nil
}
