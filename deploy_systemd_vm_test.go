// deploy_systemd_vm_test.go — M-G7: pin the VM system-unit template
// (deploy/systemd/orion-vm.service) to the directive set proven
// against the real sandbox in throwaway units on 2026-12-12
// (docs/vm-systemd-hardening.md).
//
// This is an EXACT active-directive-set allowlist, not a presence
// check (fix round 1, P2-2): the parsed directives of every section
// must equal the expected map exactly — same names, same values,
// same occurrence count and order. That is what catches the
// mutation classes a substring check misses:
//
//   - an appended override (ProtectSystem=false after =full;
//     systemd is last-wins for scalar directives),
//   - an appended accumulating directive (a second
//     CapabilityBoundingSet= line MERGES into the bounding set;
//     likewise RestrictAddressFamilies=, Environment=),
//   - a rejected directive smuggled in a variant spelling
//     (MemoryDenyWriteExecute = yes, PrivateUsers=on, ...),
//   - an override hidden behind a comment line ending in a
//     backslash ("# comment \" / "; comment \" then
//     ProtectSystem=false): systemd does not continue comment
//     lines, so it honours the override — the parser must too
//     (fix round 2; regression subtests below),
//   - a proven directive padded with NBSP instead of ASCII
//     whitespace ("ProtectSystem\u00a0=\u00a0full" or a leading
//     NBSP): Go's TrimSpace/Fields treat NBSP as whitespace but
//     systemd's whitespace is ASCII-only, so systemd ignores the
//     line while a Unicode-aware parser sees the proven set
//     (fix round 3; regression subtests below),
//   - a CR anywhere but the line boundary
//     ("ProtectSystem\r=full", "ProtectSystem=\rfull", a CR
//     inside a list value): systemd honours CR only as part of
//     a CRLF line ending, so those lines are ignored / parsed
//     as a different set, while a parser trimming CR as general
//     whitespace sees the proven set (fix round 4; regression
//     subtests below — a whole-file CRLF copy still passes),
//   - whitespace inside section brackets ("[ Service ]",
//     "[Service\t]", "[Service\r]"): systemd does not trim
//     there and refuses to load the unit, so the section name
//     must match exactly (fix round 4).
//
// Normalisation before comparison: ASCII whitespace (space/tab
// only — see trimUnitSpace; a single trailing CR per physical
// line is stripped as part of a CRLF ending) around name/value
// and inside the
// value is collapsed, and boolean spellings
// (yes/on/1, no/off/0) are folded to true/false, so a variant
// spelling of a REJECTED directive still shows up as an unexpected
// directive, while a variant spelling of an approved boolean is
// recognised as the same directive. Anything else — unknown
// directive, changed value, missing directive, extra occurrence —
// fails. Changing the proven set means updating this map AND
// re-running the throwaway-unit proof in the doc.
//
// This test reads the template only; it never touches /etc or the
// live unit.
package orion_test

import (
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// vmUnitExpectedDirectives is the proven set, keyed
// "Section.Directive" with values in file order. Occurrence count
// matters: systemd merges some directives across lines and takes
// the last value for others, so a second occurrence is a different
// unit even when the first line is untouched.
var vmUnitExpectedDirectives = map[string][]string{
	"Unit.Description": {"Orion Telegram bot (oriond)"},
	"Unit.After":       {"network.target"},

	"Service.Type":        {"simple"},
	"Service.ExecStart":   {"/home/hatch/.orion/run-oriond.sh"},
	"Service.Environment": {"HOME=/home/hatch"},
	"Service.Restart":     {"always"},
	"Service.RestartSec":  {"2"},

	// --- M-G7 hardening (proven set, 2026-12-12) ---
	"Service.NoNewPrivileges":       {"true"},
	"Service.ProtectSystem":         {"full"},
	"Service.PrivateTmp":            {"true"},
	"Service.PrivateDevices":        {"true"},
	"Service.ProtectKernelTunables": {"true"},
	"Service.ProtectKernelModules":  {"true"},
	"Service.ProtectKernelLogs":     {"true"},
	"Service.ProtectControlGroups":  {"true"},
	"Service.ProtectHostname":       {"true"},
	"Service.ProtectClock":          {"true"},
	"Service.PrivateMounts":         {"true"},
	// The M-G7 decision: only cgroup namespaces are restricted;
	// user/mnt/pid/net/uts/ipc are the sandbox itself.
	"Service.RestrictNamespaces":      {"~cgroup"},
	"Service.RestrictSUIDSGID":        {"true"},
	"Service.LockPersonality":         {"true"},
	"Service.RestrictRealtime":        {"true"},
	"Service.SystemCallArchitectures": {"native"},
	"Service.SystemCallFilter":        {"~@clock @cpu-emulation @debug @module @obsolete @raw-io @reboot @swap"},
	"Service.SystemCallErrorNumber":   {"EPERM"},
	"Service.RestrictAddressFamilies": {"AF_UNIX AF_INET AF_INET6 AF_NETLINK"},
	"Service.CapabilityBoundingSet":   {"CAP_SYS_ADMIN CAP_SETFCAP CAP_DAC_OVERRIDE CAP_FOWNER CAP_CHOWN CAP_KILL"},
	"Service.AmbientCapabilities":     {""},
	"Service.UMask":                   {"0077"},

	"Install.WantedBy": {"multi-user.target"},
}

// Deliberately absent (exact-set equality enforces this; listed for
// the reader — each breaks the sandbox or a tool, see the doc):
// ProtectProc (breaks process_list), PrivateUsers,
// MemoryDenyWriteExecute, ProcSubset, ProtectHome, PrivateNetwork,
// User, DynamicUser, RootDirectory, and any second occurrence of
// the directives above.

func TestVMUnitHardeningDirectives(t *testing.T) {
	raw, err := os.ReadFile("deploy/systemd/orion-vm.service")
	if err != nil {
		t.Fatalf("read VM unit template: %v", err)
	}
	got, err := parseUnitDirectives(string(raw))
	if err != nil {
		t.Fatalf("parse VM unit template: %v", err)
	}
	if !reflect.DeepEqual(got, vmUnitExpectedDirectives) {
		reportVMUnitDrift(t, got)
	}

	// Regression (fix round 2): systemd does NOT continue comment
	// lines. A comment ending in a backslash followed by
	// ProtectSystem=false is honoured by systemd as an override
	// (systemd-analyze security: 4.0 vs the template's 3.8), so
	// the parser must surface that directive, not swallow it into
	// the comment. The old parser joined backslash continuations
	// globally before skipping comments and accepted both forms.
	for name, marker := range map[string]string{"hash": "#", "semicolon": ";"} {
		t.Run("comment-continuation-"+name, func(t *testing.T) {
			mutated := strings.Replace(string(raw),
				"ProtectSystem=full\n",
				"ProtectSystem=full\n"+marker+" comment \\\nProtectSystem=false\n", 1)
			if mutated == string(raw) {
				t.Fatal("mutation anchor ProtectSystem=full not found in template")
			}
			got, err := parseUnitDirectives(mutated)
			if err != nil {
				t.Fatalf("parse mutated unit: %v", err)
			}
			if reflect.DeepEqual(got, vmUnitExpectedDirectives) {
				t.Errorf("drift guard accepted %s-comment continuation bypass: ProtectSystem=false after %q comment was swallowed", name, marker)
			}
			if want := []string{"full", "false"}; !reflect.DeepEqual(got["Service.ProtectSystem"], want) {
				t.Errorf("Service.ProtectSystem = %q, want %q (systemd honours the line after a %s comment; the parser must too)", got["Service.ProtectSystem"], want, name)
			}
		})
	}

	// Regression (fix round 3): systemd whitespace is ASCII-only,
	// but Go's strings.TrimSpace/Fields also treat NBSP (and other
	// Unicode spaces) as whitespace. A ProtectSystem line padded
	// with NBSP was normalised to the proven directive and passed
	// the guard, while systemd does not recognise the directive
	// name and ignores the line entirely (systemd-analyze
	// security: 4.0 vs the template's 3.8). The parser must trim
	// and split on ASCII space/tab only, so both NBSP forms
	// surface as unknown directives and fail exact-set equality.
	for name, mutatedLine := range map[string]string{
		"nbsp-around-equals": "ProtectSystem\u00a0=\u00a0full\n",
		"nbsp-leading":       "\u00a0ProtectSystem=full\n",
	} {
		t.Run(name, func(t *testing.T) {
			mutated := strings.Replace(string(raw),
				"ProtectSystem=full\n", mutatedLine, 1)
			if mutated == string(raw) {
				t.Fatal("mutation anchor ProtectSystem=full not found in template")
			}
			got, err := parseUnitDirectives(mutated)
			if err != nil {
				t.Fatalf("parse mutated unit: %v", err)
			}
			if reflect.DeepEqual(got, vmUnitExpectedDirectives) {
				t.Errorf("drift guard accepted NBSP bypass %q: systemd ignores that line, so ProtectSystem is not in effect", mutatedLine)
			}
			if _, ok := got["Service.ProtectSystem"]; ok {
				t.Errorf("Service.ProtectSystem = %q, want absent: the NBSP form is not a directive systemd honours", got["Service.ProtectSystem"])
			}
		})
	}

	// Regression (fix round 4): CR is not general whitespace to
	// systemd — it is honoured only at a line boundary (CRLF).
	// The fix-round-3 trim/split set included CR everywhere, so
	// "ProtectSystem\r=full" and "ProtectSystem=\rfull" normalised
	// to the proven directive and passed the guard while systemd
	// ignores both lines (systemd-analyze security: 4.0 vs the
	// template's 3.8). CR must stay part of the name/value and
	// fail exact-set equality.
	for name, mutatedLine := range map[string]string{
		"cr-before-equals": "ProtectSystem\r=full\n",
		"cr-after-equals":  "ProtectSystem=\rfull\n",
	} {
		t.Run(name, func(t *testing.T) {
			mutated := strings.Replace(string(raw),
				"ProtectSystem=full\n", mutatedLine, 1)
			if mutated == string(raw) {
				t.Fatal("mutation anchor ProtectSystem=full not found in template")
			}
			got, err := parseUnitDirectives(mutated)
			if err != nil {
				t.Fatalf("parse mutated unit: %v", err)
			}
			if reflect.DeepEqual(got, vmUnitExpectedDirectives) {
				t.Errorf("drift guard accepted CR bypass %q: systemd ignores that line, so ProtectSystem is not in effect", mutatedLine)
			}
			if reflect.DeepEqual(got["Service.ProtectSystem"], []string{"full"}) {
				t.Errorf("Service.ProtectSystem = %q, want absent or changed: the CR form is not a directive systemd honours", got["Service.ProtectSystem"])
			}
		})
	}

	// Same class inside a list value: a CR where the space
	// between two capabilities belongs was split away by the
	// fix-round-3 field splitter, so the guard saw the proven
	// CapabilityBoundingSet while systemd parses a different
	// (smaller) set (score 3.4 vs 3.8). The CR must stay in the
	// value and fail exact-set equality.
	t.Run("cr-in-list-value", func(t *testing.T) {
		mutated := strings.Replace(string(raw),
			"CapabilityBoundingSet=CAP_SYS_ADMIN CAP_SETFCAP",
			"CapabilityBoundingSet=CAP_SYS_ADMIN\rCAP_SETFCAP", 1)
		if mutated == string(raw) {
			t.Fatal("mutation anchor CapabilityBoundingSet not found in template")
		}
		got, err := parseUnitDirectives(mutated)
		if err != nil {
			t.Fatalf("parse mutated unit: %v", err)
		}
		if reflect.DeepEqual(got, vmUnitExpectedDirectives) {
			t.Errorf("drift guard accepted CR-in-list bypass: CapabilityBoundingSet = %q, systemd parses a different set", got["Service.CapabilityBoundingSet"])
		}
		if reflect.DeepEqual(got["Service.CapabilityBoundingSet"], vmUnitExpectedDirectives["Service.CapabilityBoundingSet"]) {
			t.Errorf("Service.CapabilityBoundingSet = %q, want it to differ from the proven set: the CR must not split fields", got["Service.CapabilityBoundingSet"])
		}
	})

	// Regression (fix round 4, secondary): systemd does not trim
	// inside section brackets — "[ Service ]", "[Service\t]" and
	// "[Service\r]" are not the Service section (systemd refuses
	// to load the unit), but the parser trimmed the bracket
	// contents and accepted them as the proven set. The section
	// name must match exactly.
	for name, header := range map[string]string{
		"section-space-inside-brackets": "[ Service ]\n",
		"section-tab-inside-brackets":   "[Service\t]\n",
		"section-cr-inside-brackets":    "[Service\r]\n",
	} {
		t.Run(name, func(t *testing.T) {
			mutated := strings.Replace(string(raw), "[Service]\n", header, 1)
			if mutated == string(raw) {
				t.Fatal("mutation anchor [Service] not found in template")
			}
			got, err := parseUnitDirectives(mutated)
			if err != nil {
				t.Fatalf("parse mutated unit: %v", err)
			}
			if reflect.DeepEqual(got, vmUnitExpectedDirectives) {
				t.Errorf("drift guard accepted section header %q: systemd refuses to load that unit", header)
			}
			if _, ok := got["Service.ProtectSystem"]; ok {
				t.Errorf("Service.ProtectSystem = %q, want absent: %q is not the Service section", got["Service.ProtectSystem"], header)
			}
		})
	}

	// The one place CR is honoured: at a line boundary. A CRLF
	// copy of the whole template is the same unit to systemd and
	// must still pass — the parser strips a single trailing CR
	// per physical line before anything else.
	t.Run("crlf-whole-file-still-passes", func(t *testing.T) {
		mutated := strings.ReplaceAll(string(raw), "\n", "\r\n")
		got, err := parseUnitDirectives(mutated)
		if err != nil {
			t.Fatalf("parse CRLF unit: %v", err)
		}
		if !reflect.DeepEqual(got, vmUnitExpectedDirectives) {
			t.Errorf("CRLF template no longer recognised as the proven set: ProtectSystem=%q CapabilityBoundingSet=%q",
				got["Service.ProtectSystem"], got["Service.CapabilityBoundingSet"])
		}
	})

	// ASCII whitespace is still whitespace to systemd, so padding
	// an approved directive with spaces/tabs (and spelling an
	// approved boolean =yes) is the same unit and must pass.
	t.Run("ascii-whitespace-variant-still-passes", func(t *testing.T) {
		mutated := strings.Replace(string(raw),
			"ProtectSystem=full\n", "\tProtectSystem\t=\tfull \t\n", 1)
		mutated = strings.Replace(mutated,
			"PrivateTmp=true\n", "PrivateTmp = yes\n", 1)
		if mutated == string(raw) {
			t.Fatal("variant anchors ProtectSystem=full / PrivateTmp=true not found in template")
		}
		got, err := parseUnitDirectives(mutated)
		if err != nil {
			t.Fatalf("parse variant unit: %v", err)
		}
		if !reflect.DeepEqual(got, vmUnitExpectedDirectives) {
			t.Errorf("ASCII-whitespace/boolean variant no longer recognised as the proven set: ProtectSystem=%q PrivateTmp=%q",
				got["Service.ProtectSystem"], got["Service.PrivateTmp"])
		}
	})

	// The other half of the semantics: a backslash continuation
	// on a DIRECTIVE line still joins, as systemd joins it, so
	// splitting an approved value across lines is the same unit.
	t.Run("directive-continuation-still-joins", func(t *testing.T) {
		mutated := strings.Replace(string(raw),
			"CapabilityBoundingSet=CAP_SYS_ADMIN CAP_SETFCAP",
			"CapabilityBoundingSet=CAP_SYS_ADMIN \\\nCAP_SETFCAP", 1)
		if mutated == string(raw) {
			t.Fatal("continuation anchor CapabilityBoundingSet not found in template")
		}
		got, err := parseUnitDirectives(mutated)
		if err != nil {
			t.Fatalf("parse mutated unit: %v", err)
		}
		if !reflect.DeepEqual(got, vmUnitExpectedDirectives) {
			t.Errorf("directive continuation no longer joins: CapabilityBoundingSet = %q, want the proven set", got["Service.CapabilityBoundingSet"])
		}
	})
}

// reportVMUnitDrift reports the exact drift between the parsed
// template and the proven set: missing, unexpected, or changed.
func reportVMUnitDrift(t *testing.T, got map[string][]string) {
	t.Helper()
	keys := map[string]bool{}
	for k := range vmUnitExpectedDirectives {
		keys[k] = true
	}
	for k := range got {
		keys[k] = true
	}
	sorted := make([]string, 0, len(keys))
	for k := range keys {
		sorted = append(sorted, k)
	}
	sort.Strings(sorted)
	for _, k := range sorted {
		want, wok := vmUnitExpectedDirectives[k]
		have, hok := got[k]
		switch {
		case wok && !hok:
			t.Errorf("VM unit template missing proven directive %s=%q", k, want)
		case !wok && hok:
			t.Errorf("VM unit template carries unapproved directive %s=%q (see docs/vm-systemd-hardening.md)", k, have)
		case !reflect.DeepEqual(want, have):
			t.Errorf("VM unit template directive %s = %q, want exactly %q", k, have, want)
		}
	}
}

// parseUnitDirectives parses systemd unit syntax into
// "Section.Directive" -> ordered normalised values. Comments (#
// and ;) and blank lines are skipped, backslash continuations are
// joined (non-comment lines only — see logicalUnitLines), ASCII
// whitespace is collapsed, and boolean spellings are folded. A
// directive outside a section or without '=' is an error:
// silently ignoring a line systemd would honour (or reject the
// unit over) is how drift guards get bypassed.
func parseUnitDirectives(raw string) (map[string][]string, error) {
	out := map[string][]string{}
	section := ""
	for _, line := range logicalUnitLines(raw) {
		line = trimUnitSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			// No trim inside the brackets: systemd does not
			// trim there either — "[ Service ]", "[Service\t]"
			// and "[Service\r]" are not the Service section
			// and systemd refuses to load the unit (fix
			// round 4). The section name must match exactly.
			section = line[1 : len(line)-1]
			continue
		}
		name, value, ok := strings.Cut(line, "=")
		if !ok {
			return nil, &unitParseError{line: line}
		}
		if section == "" {
			return nil, &unitParseError{line: line}
		}
		name = trimUnitSpace(name)
		value = strings.Join(splitUnitFields(value), " ")
		value = foldBoolean(value)
		key := section + "." + name
		out[key] = append(out[key], value)
	}
	return out, nil
}

// logicalUnitLines joins backslash-newline continuations the way
// systemd does: only for non-comment lines. systemd does not
// continue a comment line, so "# comment \" (or "; comment \")
// ends at the newline and the following line is parsed on its
// own. Joining continuations globally before skipping comments
// (the fix-round-1 parser) swallowed that following line into
// the comment — a ProtectSystem=false override systemd honours
// (score 4.0 vs 3.8) passed the guard unseen. Whether a logical
// line is a comment is decided by its first physical line, as in
// systemd; continuation lines of a directive are joined whatever
// they start with. The backslash must be the last character of
// the physical line, matching systemd (and the old parser).
func logicalUnitLines(raw string) []string {
	var lines []string
	pending := ""
	continuing := false
	for _, physical := range strings.Split(raw, "\n") {
		// CRLF: a single CR at the line boundary is part of the
		// line ending, not the line. Strip exactly one, before
		// continuation/comment handling, so a CRLF template (and
		// a CRLF continuation) parses as the same unit. A CR
		// anywhere else stays in the line (fix round 4).
		physical = strings.TrimSuffix(physical, "\r")
		if continuing {
			pending += " " + physical
		} else {
			pending = physical
		}
		continuing = false
		trimmed := trimUnitSpace(pending)
		isComment := strings.HasPrefix(trimmed, "#") || strings.HasPrefix(trimmed, ";")
		if !isComment && strings.HasSuffix(pending, "\\") {
			pending = strings.TrimSuffix(pending, "\\")
			continuing = true
			continue
		}
		lines = append(lines, pending)
		pending = ""
	}
	if continuing {
		// File ends mid-continuation: emit what was accumulated
		// so it is parsed (and drift-checked), never dropped.
		lines = append(lines, pending)
	}
	return lines
}

// trimUnitSpace and splitUnitFields are the ASCII-only
// equivalents of strings.TrimSpace / strings.Fields, and the
// set is space/tab ONLY. systemd treats only ASCII whitespace
// as whitespace; the Go functions also strip/split on NBSP and
// other Unicode spaces, which let
// "ProtectSystem\u00a0=\u00a0full" and "\u00a0ProtectSystem=full"
// parse as the proven directive while systemd ignores those
// lines entirely (fix round 3). CR is excluded too (fix
// round 4): systemd honours CR only at a line boundary, so
// including it here let "ProtectSystem\r=full",
// "ProtectSystem=\rfull" and a CR inside a list value
// normalise to the proven set while systemd ignores /
// re-parses those lines. The single trailing CR of a CRLF
// ending is stripped per physical line in logicalUnitLines,
// before any of this runs. With space/tab-only handling the
// NBSP/CR stays part of the directive name or value, the line
// surfaces as an unknown/changed directive, and exact-set
// equality fails. This is deliberately NOT a blanket
// non-ASCII rejection: the template header comments contain
// em-dashes, and comment text (skipped before any of this)
// may carry any bytes.
func trimUnitSpace(s string) string {
	return strings.Trim(s, " \t")
}

func splitUnitFields(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool {
		return r == ' ' || r == '\t'
	})
}

type unitParseError struct{ line string }

func (e *unitParseError) Error() string {
	return "unparseable unit line: " + e.line
}

// foldBoolean folds systemd boolean spellings to true/false. Only
// whole-value matches fold, so values like "always" or "~cgroup"
// are untouched. A rejected directive spelled =yes therefore
// normalises to =true and is caught as an unapproved directive
// instead of slipping past a substring ban list.
func foldBoolean(value string) string {
	switch strings.ToLower(value) {
	case "yes", "on", "1", "true":
		return "true"
	case "no", "off", "0", "false":
		return "false"
	}
	return value
}
