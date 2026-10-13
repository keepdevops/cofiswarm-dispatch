package presets

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/keepdevops/cofiswarm-dispatch/internal/modes"
)

var knownModes = map[string]bool{"flat": true, "pipeline": true, "cascade": true, "router": true}

// ValidName accepts a name that maps to a single file directly inside the presets dir.
func ValidName(name string) error {
	switch {
	case strings.TrimSpace(name) == "":
		return errors.New("preset name is empty")
	case len(name) > 128:
		return errors.New("preset name longer than 128 characters")
	case name == "." || name == ".." || strings.HasPrefix(name, "."):
		return fmt.Errorf("preset name %q may not start with '.'", name)
	case strings.ContainsAny(name, "/\\\x00"):
		return fmt.Errorf("preset name %q contains a path separator", name)
	}
	return nil
}

// Normalize validates a preset body and keeps only the fields a preset carries (as the C++
// proxy did): mode (required, a known mode), agents (array), synthesizer (non-empty string)
// and max_select (integer). Unknown fields are dropped.
func Normalize(body map[string]any) (Bundle, error) {
	mode, _ := body["mode"].(string)
	if strings.TrimSpace(mode) == "" {
		return nil, errors.New("missing 'mode'")
	}
	canon := modes.Normalize(mode)
	if !knownModes[canon] {
		return nil, fmt.Errorf("unknown mode %q (want flat, pipeline, cascade or router)", mode)
	}
	out := Bundle{"mode": canon}
	if v, ok := body["agents"]; ok {
		agents, isArr := v.([]any)
		if !isArr {
			return nil, errors.New("'agents' must be an array")
		}
		out["agents"] = agents
	}
	if v, ok := body["synthesizer"].(string); ok && strings.TrimSpace(v) != "" {
		out["synthesizer"] = v
	}
	if v, ok := body["max_select"]; ok {
		n, isNum := v.(float64)
		if !isNum || n != math.Trunc(n) || n < 0 {
			return nil, errors.New("'max_select' must be a non-negative integer")
		}
		out["max_select"] = int(n)
	}
	return out, nil
}
