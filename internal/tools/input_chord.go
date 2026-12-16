// Package tools — input key chords (M-E3, P2-15).
//
// The key op originally pressed one allowlisted key: no
// modifiers, no combinations. M-E3 adds chords — up to
// inputMaxChordModifiers modifiers (ctrl/alt/shift/super) plus
// one base key — under the same guards as key/type
// (sensitive-window refusal, focus re-check, ClassDestructive
// approval, unattended ban: all in input.go, unchanged).
//
// Beyond Orion Core (broad unsandboxed computer-use input): names
// only, never raw keycodes; a bare letter/digit stays refused
// (the type op owns text); and a documented deny list refuses
// session-level chords whose parts are individually
// allowlisted. A chord that fails mid-sequence releases every
// key on a cancellation-detached context (input.go), so a
// modifier can never be left held silently.
package tools

import (
	"fmt"
	"strconv"
	"strings"
)

// inputModifierCodes maps chord modifier names to Linux input
// codes (KEY_LEFTCTRL 29, KEY_LEFTSHIFT 42, KEY_LEFTALT 56,
// KEY_LEFTMETA 125). Left-side modifiers only: the model names
// the modifier, never a side or a raw code.
var inputModifierCodes = map[string]struct {
	canonical string
	code      int
}{
	"ctrl": {"ctrl", 29}, "control": {"ctrl", 29},
	"shift": {"shift", 42},
	"alt":   {"alt", 56},
	"super": {"super", 125}, "meta": {"super", 125}, "win": {"super", 125},
}

// inputChordBaseCodes is the chord base-key allowlist beyond
// inputKeyCodes: letters and digits (input-event-codes.h:
// KEY_1 2 … KEY_0 11, KEY_Q 16 …, KEY_A 30 …, KEY_Z 44 …) and
// "del" as a Delete alias so ctrl+alt+del is recognised and
// denied by name. A letter/digit base is chord-only: bare, it
// stays refused (the type op owns text entry).
var inputChordBaseCodes = map[string]int{
	"1": 2, "2": 3, "3": 4, "4": 5, "5": 6, "6": 7, "7": 8, "8": 9, "9": 10, "0": 11,
	"q": 16, "w": 17, "e": 18, "r": 19, "t": 20, "y": 21, "u": 22, "i": 23, "o": 24, "p": 25,
	"a": 30, "s": 31, "d": 32, "f": 33, "g": 34, "h": 35, "j": 36, "k": 37, "l": 38,
	"z": 44, "x": 45, "c": 46, "v": 47, "b": 48, "n": 49, "m": 50,
	"del": 111,
}

// inputMaxChordModifiers bounds a chord: three modifiers cover
// every ordinary shortcut (ctrl+shift+t, ctrl+alt+arrow);
// four-modifier chords are WM-internal, not app input.
const inputMaxChordModifiers = 3

// deniedChords is the M-E3 deny list: chords whose parts are
// allowlisted but whose effect is session-level, not app-level.
// A chord is denied when its modifier set is a SUPERSET of a
// denied entry's (ctrl+alt+shift+delete still contains
// ctrl+alt+delete) with the same canonical base. Rationale,
// by class — the known default run-command / app-launch /
// lock / close / move-resize doors are denied, because each
// bypasses a gated, grounded path (shell_exec, snapshot
// click/drag) or is the owner's act alone. This is a denylist
// of known defaults, not a proof that no custom WM binding
// opens such a door; a custom binding is the owner's own
// configuration, still under the same approval gate:
//   - ctrl+alt+delete / ctrl+alt+backspace / ctrl+alt+escape:
//     secure-attention / session-kill territory;
//   - ctrl+alt+f1–f12: virtual-terminal switch (checked by
//     pattern in parseKeyChord, not listed twelve times);
//   - super+l, ctrl+alt+l: lock the screen (input then refuses
//     anyway, and locking is the owner's act, not the agent's);
//   - alt+f4: close the focused window — can discard unsaved
//     work, and the snapshot-gated click on the close button
//     is the reviewed path for closing;
//   - ctrl+alt+t, super+return: spawn a terminal — a shell is
//     shell_exec's gated territory, never a keystroke side
//     door around it;
//   - alt+f2 (GNOME run-command / KDE KRunner), ctrl+escape
//     (KDE launcher), alt+space (KDE KRunner; elsewhere the
//     window menu with close/move/resize entries), super+e
//     (file-manager launch), super+a (GNOME app grid),
//     alt+f1 (GNOME Activities / KDE Kickoff launcher),
//     super+<digit> (dock launch/focus
//     by position — pattern-checked in parseKeyChord),
//     ctrl+shift+escape (system monitor, can kill processes):
//     launch doors — what they open is ungrounded and, for a
//     terminal or monitor, a side door around shell_exec;
//   - alt+f7 / alt+f8: keyboard move/resize — the window ends
//     up wherever later keys drop it, ungrounded; the
//     snapshot-gated drag is the reviewed path for moving.
//
// Decided ALLOWED, not allowed by omission: super+d (show
// desktop) — a reversible visibility toggle that launches,
// closes, locks and moves nothing, under the same approval
// gate as every chord, and the next click re-grounds anyway.
// Ordinary app/WM navigation that neither launches nor
// destroys (alt+tab, ctrl+<digit> tab switch, tiling) stays
// allowed on the same reasoning.
var deniedChords = []struct {
	mods []string
	base string
	why  string
}{
	{[]string{"ctrl", "alt"}, "delete", "secure-attention / session control"},
	{[]string{"ctrl", "alt"}, "backspace", "kills the graphical session"},
	{[]string{"ctrl", "alt"}, "escape", "session control"},
	{[]string{"ctrl", "shift"}, "escape", "opens the system monitor (process control goes through shell_exec)"},
	{[]string{"ctrl"}, "escape", "opens the app launcher (launching goes through gated, grounded paths)"},
	{[]string{"super"}, "l", "locks the screen"},
	{[]string{"ctrl", "alt"}, "l", "locks the screen"},
	{[]string{"alt"}, "f4", "closes the focused window (use the snapshot-gated close button)"},
	{[]string{"ctrl", "alt"}, "t", "spawns a terminal (shell access goes through shell_exec)"},
	{[]string{"super"}, "return", "spawns a terminal (shell access goes through shell_exec)"},
	{[]string{"alt"}, "f2", "opens the run-command prompt (shell access goes through shell_exec)"},
	{[]string{"alt"}, "space", "opens the launcher / window menu (launching and closing go through gated, grounded paths)"},
	{[]string{"super"}, "e", "launches the file manager (launching goes through gated, grounded paths)"},
	{[]string{"super"}, "a", "opens the app grid / launcher (launching goes through gated, grounded paths)"},
	{[]string{"alt"}, "f1", "opens the Activities / app launcher (launching goes through gated, grounded paths)"},
	{[]string{"alt"}, "f7", "starts a keyboard window move (moving goes through the snapshot-gated drag)"},
	{[]string{"alt"}, "f8", "starts a keyboard window resize (moving goes through the snapshot-gated drag)"},
}

// keyChord is one parsed key op: the normalised name for the
// summary, and the ydotool KEYCODE:PRESSED sequence (modifiers
// down in order, base down/up, modifiers up in reverse) plus
// the all-up release sequence for the failure path.
type keyChord struct {
	name    string
	press   []string
	release []string
}

// parseKeyChord parses a key-op value: a single allowlisted key
// (exactly the pre-M-E3 behaviour, summary name = the lowercased
// input) or a chord modifier+…+base. Anything else — unknown
// names, raw keycodes, bare letters, modifier-only, two base
// keys, duplicate modifiers, over-bound modifier counts — is
// refused as not-in-the-allowlist, and a denied chord is
// refused as denied with its reason.
func parseKeyChord(raw string) (keyChord, error) {
	allowlist := fmt.Errorf("key %q is not in the allowlist (single keys: Return, Escape, Tab, BackSpace, Delete, Home, End, PageUp, PageDown, Up, Down, Left, Right, Space, F1–F12; chords: up to %d of ctrl/alt/shift/super + one of those keys, a letter, or a digit — e.g. ctrl+c, ctrl+shift+t, alt+tab; no raw keycodes)", raw, inputMaxChordModifiers)
	parts := strings.Split(strings.ToLower(strings.TrimSpace(raw)), "+")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
		if parts[i] == "" {
			return keyChord{}, allowlist
		}
	}
	if len(parts) == 1 {
		code, ok := inputKeyCodes[parts[0]]
		if !ok {
			return keyChord{}, allowlist
		}
		c := strconv.Itoa(code)
		return keyChord{name: parts[0], press: []string{c + ":1", c + ":0"}, release: []string{c + ":0"}}, nil
	}
	mods := parts[:len(parts)-1]
	base := parts[len(parts)-1]
	if len(mods) > inputMaxChordModifiers {
		return keyChord{}, fmt.Errorf("key chord %q has %d modifiers: at most %d (ctrl/alt/shift/super) per chord", raw, len(mods), inputMaxChordModifiers)
	}
	seen := make(map[string]bool, len(mods))
	canonMods := make([]string, 0, len(mods))
	modCodes := make([]int, 0, len(mods))
	for _, m := range mods {
		mod, ok := inputModifierCodes[m]
		if !ok {
			return keyChord{}, allowlist
		}
		if seen[mod.canonical] {
			return keyChord{}, fmt.Errorf("key chord %q repeats the %s modifier: duplicate modifiers are refused", raw, mod.canonical)
		}
		seen[mod.canonical] = true
		canonMods = append(canonMods, mod.canonical)
		modCodes = append(modCodes, mod.code)
	}
	baseCode, ok := inputKeyCodes[base]
	if !ok {
		baseCode, ok = inputChordBaseCodes[base]
	}
	if !ok {
		return keyChord{}, allowlist
	}
	// Canonical base for the deny check: aliases name the same
	// physical key (enter=return, esc=escape, del=delete).
	canonBase := base
	switch base {
	case "enter":
		canonBase = "return"
	case "esc":
		canonBase = "escape"
	case "del":
		canonBase = "delete"
	}
	denied := func(why string) (keyChord, error) {
		return keyChord{}, fmt.Errorf("key chord %q is denied: it %s", raw, why)
	}
	// ctrl+alt+f1–f12 switches virtual terminal.
	if seen["ctrl"] && seen["alt"] && len(canonBase) >= 2 && canonBase[0] == 'f' {
		if n, err := strconv.Atoi(canonBase[1:]); err == nil && n >= 1 && n <= 12 {
			return denied("switches virtual terminal")
		}
	}
	// super+<digit> launches/focuses a dock app by position
	// (shifted variants launch a new instance or move the
	// window) — an ungrounded launch door.
	if seen["super"] && len(canonBase) == 1 && canonBase[0] >= '0' && canonBase[0] <= '9' {
		return denied("launches or focuses a dock app by position (launching goes through gated, grounded paths)")
	}
	for _, d := range deniedChords {
		if d.base != canonBase {
			continue
		}
		subset := true
		for _, m := range d.mods {
			if !seen[m] {
				subset = false
				break
			}
		}
		if subset {
			return denied(d.why)
		}
	}
	press := make([]string, 0, 2*len(modCodes)+2)
	for _, c := range modCodes {
		press = append(press, strconv.Itoa(c)+":1")
	}
	press = append(press, strconv.Itoa(baseCode)+":1", strconv.Itoa(baseCode)+":0")
	release := []string{strconv.Itoa(baseCode) + ":0"}
	for i := len(modCodes) - 1; i >= 0; i-- {
		press = append(press, strconv.Itoa(modCodes[i])+":0")
		release = append(release, strconv.Itoa(modCodes[i])+":0")
	}
	return keyChord{
		name:    strings.Join(append(canonMods, base), "+"),
		press:   press,
		release: release,
	}, nil
}
