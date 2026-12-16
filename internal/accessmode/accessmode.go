// Package accessmode is the one shared owner security mode
// (owner orders 2026-12-14/15, Atlas eb4c0563): default is the
// strong-security mode (sensitive paths blocked/gated, plain
// fallback message); full is full access — Orion acts as the
// laptop's main user, sensitive paths enter, critical actions
// still ask through the permission gate. Surface-agnostic: CLI,
// Telegram and future UI are thin adapters over this one setting
// (config access_mode). It is a leaf package so config, tools,
// security and permissions can all read it without cycles.
package accessmode

import (
	"fmt"
	"strings"
)

// Mode is the access mode. The zero value is Default: a config,
// registry or gate that was never wired with a mode is secure.
type Mode string

const (
	Default Mode = "default"
	Full    Mode = "full"
)

// Parse resolves a config/command value: empty means Default,
// "default"/"full" (any case, trimmed) are the only values, and
// anything else is an error — never silently full, never
// silently default when the owner typed something.
func Parse(s string) (Mode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "default":
		return Default, nil
	case "full":
		return Full, nil
	default:
		return Default, fmt.Errorf("access_mode must be \"default\" or \"full\", got %q", s)
	}
}

// Normalize folds a stored value to canonical form, failing
// closed to Default on anything unrecognised.
func (m Mode) Normalize() Mode {
	parsed, err := Parse(string(m))
	if err != nil {
		return Default
	}
	return parsed
}

// Full reports whether m is full access. Only an explicit full
// counts; zero, default and bogus values are not full.
func (m Mode) Full() bool { return m.Normalize() == Full }

// String renders the canonical mode name.
func (m Mode) String() string { return string(m.Normalize()) }
