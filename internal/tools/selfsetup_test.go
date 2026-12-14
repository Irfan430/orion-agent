package tools

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// fakeProbes builds injectable probes: present binaries, writable
// paths and existing sockets are named explicitly per test.
func fakeProbes(binaries []string, writable []string, sockets []string) capabilityProbes {
	in := func(list []string, s string) bool {
		for _, v := range list {
			if v == s {
				return true
			}
		}
		return false
	}
	return capabilityProbes{
		lookPath: func(name string) (string, error) {
			if in(binaries, name) {
				return "/usr/bin/" + name, nil
			}
			return "", errors.New("not found")
		},
		writable: func(path string) bool { return in(writable, path) },
		stat: func(path string) (os.FileInfo, error) {
			if in(sockets, path) {
				return fakeSocketInfo{}, nil
			}
			return nil, os.ErrNotExist
		},
		socketPath: func() (string, error) { return "/run/user/1000/.ydotool_socket", nil },
		getenv: func(k string) string {
			if k == "WAYLAND_DISPLAY" {
				return "wayland-0"
			}
			return ""
		},
		username: func() string { return "irfan" },
	}
}

type fakeSocketInfo struct{}

func (fakeSocketInfo) Name() string       { return ".ydotool_socket" }
func (fakeSocketInfo) Size() int64        { return 0 }
func (fakeSocketInfo) Mode() os.FileMode  { return os.ModeSocket | 0600 }
func (fakeSocketInfo) ModTime() time.Time { return time.Time{} }
func (fakeSocketInfo) IsDir() bool        { return false }
func (fakeSocketInfo) Sys() any           { return nil }

func statusByID(t *testing.T, statuses []capabilityStatus, id string) capabilityStatus {
	t.Helper()
	for _, s := range statuses {
		if s.ID == id {
			return s
		}
	}
	t.Fatalf("capability %q missing from %v", id, statuses)
	return capabilityStatus{}
}

func proposalByCap(t *testing.T, props []setupProposal, id string) setupProposal {
	t.Helper()
	for _, pr := range props {
		if pr.Capability == id {
			return pr
		}
	}
	t.Fatalf("no proposal for %q in %+v", id, props)
	return setupProposal{}
}

func TestProbeCapabilitiesAllPresent(t *testing.T) {
	p := fakeProbes(
		[]string{"gnome-screenshot", "ydotool"},
		[]string{"/dev/uinput"},
		[]string{"/run/user/1000/.ydotool_socket"},
	)
	statuses := probeCapabilities(p)
	if len(statuses) != 3 {
		t.Fatalf("want 3 capabilities, got %d: %v", len(statuses), statuses)
	}
	for _, s := range statuses {
		if !s.Present {
			t.Errorf("%s should be present, detail %q", s.ID, s.Detail)
		}
	}
	if got := statusByID(t, statuses, capScreenshotBackend).Detail; !strings.Contains(got, "gnome-screenshot") {
		t.Errorf("screenshot detail should name the backend, got %q", got)
	}
}

func TestProbeCapabilitiesAllMissing(t *testing.T) {
	statuses := probeCapabilities(fakeProbes(nil, nil, nil))
	for _, s := range statuses {
		if s.Present {
			t.Errorf("%s should be missing", s.ID)
		}
		if s.Detail == "" {
			t.Errorf("%s missing detail must explain what was checked", s.ID)
		}
	}
}

// P2-3: the probe must mirror the real capture chain's session
// filtering (screenshot.go captureBackends): scrot cannot capture
// Wayland, grim cannot capture X11, and with no graphical session
// nothing can — present-on-PATH alone is not present.
func TestProbeScreenshotMirrorsSessionFiltering(t *testing.T) {
	cases := []struct {
		name    string
		env     map[string]string
		bin     string
		present bool
	}{
		{"wayland grim", map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, "grim", true},
		{"wayland gnome", map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, "gnome-screenshot", true},
		{"wayland spectacle", map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, "spectacle", true},
		{"wayland scrot-only", map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, "scrot", false},
		{"wayland+xwayland scrot-only", map[string]string{"WAYLAND_DISPLAY": "wayland-0", "DISPLAY": ":0"}, "scrot", false},
		{"x11 scrot", map[string]string{"DISPLAY": ":0"}, "scrot", true},
		{"x11 gnome", map[string]string{"DISPLAY": ":0"}, "gnome-screenshot", true},
		{"x11 spectacle", map[string]string{"DISPLAY": ":0"}, "spectacle", true},
		{"x11 grim-only", map[string]string{"DISPLAY": ":0"}, "grim", false},
		{"no session gnome", map[string]string{}, "gnome-screenshot", false},
		{"no session scrot", map[string]string{}, "scrot", false},
	}
	for _, c := range cases {
		p := fakeProbes([]string{c.bin}, nil, nil)
		p.getenv = func(k string) string { return c.env[k] }
		st := statusByID(t, probeCapabilities(p), capScreenshotBackend)
		if st.Present != c.present {
			t.Errorf("%s: present=%v want %v (detail %q)", c.name, st.Present, c.present, st.Detail)
		}
		if !c.present && st.Detail == "" {
			t.Errorf("%s: missing detail must explain the session mismatch", c.name)
		}
	}
	// The mismatch detail names the installed-but-unusable tool.
	p := fakeProbes([]string{"scrot"}, nil, nil) // wayland by default
	st := statusByID(t, probeCapabilities(p), capScreenshotBackend)
	if !strings.Contains(st.Detail, "scrot") || !strings.Contains(st.Detail, "wayland") {
		t.Errorf("detail should name scrot as unusable on wayland, got %q", st.Detail)
	}
}

// Fix round 2 P3: with no graphical session, installing a package
// cannot fix anything — the screenshot proposal must not propose
// apt (owner command or sudoers alternative); it must point at
// getting a graphical session. With a session but no backend, the
// apt proposal remains.
func TestScreenshotProposalNoSessionDoesNotProposeApt(t *testing.T) {
	for _, bins := range [][]string{nil, {"gnome-screenshot"}} {
		p := fakeProbes(bins, nil, nil)
		p.getenv = func(string) string { return "" }
		pr := proposalByCap(t, setupProposals(probeCapabilities(p), p), capScreenshotBackend)
		if strings.Contains(pr.OwnerCommand, "apt install") || strings.Contains(pr.OwnerCommand, "apt-get") ||
			strings.Contains(pr.SudoersAlternative, "apt install") || strings.Contains(pr.SudoersAlternative, "apt-get") ||
			strings.Contains(pr.SudoersAlternative, "NOPASSWD") {
			t.Errorf("bins %v: no-session proposal must not propose apt/sudoers, got cmd %q alt %q",
				bins, pr.OwnerCommand, pr.SudoersAlternative)
		}
		blob := strings.ToLower(pr.OwnerCommand + " " + pr.SudoersAlternative)
		if !strings.Contains(blob, "graphical") || !strings.Contains(blob, "session") {
			t.Errorf("bins %v: no-session proposal must point at a graphical session, got cmd %q alt %q",
				bins, pr.OwnerCommand, pr.SudoersAlternative)
		}
	}
	// Contrast: session present, backend missing → apt proposal.
	p := fakeProbes(nil, nil, nil) // wayland by default
	pr := proposalByCap(t, setupProposals(probeCapabilities(p), p), capScreenshotBackend)
	if !strings.Contains(pr.OwnerCommand, "apt install") {
		t.Errorf("wayland no-backend proposal should still propose apt install, got %q", pr.OwnerCommand)
	}
}

// P1-2: writability is access(W_OK), so a POSIX ACL grant
// (uaccess) registers even when mode bits deny, an ACL deny wins
// over permissive bits, and root is reported truthfully. The
// injected access seam carries the ACL/root shapes a unit test
// cannot create on disk.
func TestAccessWritableHonoursACLAndRootShapes(t *testing.T) {
	var gotMode uint32
	grant := func(_ string, mode uint32) error { gotMode = mode; return nil }
	if !accessWritable("/dev/uinput", grant) {
		t.Error("access() grant (ACL uaccess / root) must read writable regardless of mode bits")
	}
	if gotMode != 0x2 { // W_OK
		t.Errorf("access mode = %#x, want W_OK (0x2)", gotMode)
	}
	deny := func(string, uint32) error { return os.ErrPermission }
	if accessWritable("/dev/uinput", deny) {
		t.Error("access() deny must read not-writable even if mode bits look permissive")
	}
	missing := func(string, uint32) error { return os.ErrNotExist }
	if accessWritable("/dev/uinput", missing) {
		t.Error("missing device must read not-writable")
	}
}

func TestDefaultWritableRealFiles(t *testing.T) {
	dir := t.TempDir()
	rw := filepath.Join(dir, "rw")
	if err := os.WriteFile(rw, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if !defaultWritable(rw) {
		t.Error("0600 own file must be writable")
	}
	if defaultWritable(filepath.Join(dir, "absent")) {
		t.Error("absent path must not be writable")
	}
	ro := filepath.Join(dir, "ro")
	if err := os.WriteFile(ro, nil, 0400); err != nil {
		t.Fatal(err)
	}
	// access(W_OK) truth: root bypasses mode bits, a normal user
	// does not. Either way the probe must match the kernel.
	if want := os.Geteuid() == 0; defaultWritable(ro) != want {
		t.Errorf("0400 file writable=%v, want %v for euid %d", defaultWritable(ro), want, os.Geteuid())
	}
}

// P3: a socket FILE existing is not proof the daemon answers;
// the detail must not overclaim connectability.
func TestYdotoolSocketDetailDoesNotOverclaim(t *testing.T) {
	p := fakeProbes([]string{"ydotool"}, nil, []string{"/run/user/1000/.ydotool_socket"})
	st := statusByID(t, probeCapabilities(p), capYdotoolSocket)
	if !st.Present {
		t.Fatalf("socket present should read present: %q", st.Detail)
	}
	if !strings.Contains(st.Detail, "not connect-tested") {
		t.Errorf("detail must admit existence-only probing, got %q", st.Detail)
	}
}

func TestSetupProposalsOnlyForMissing(t *testing.T) {
	p := fakeProbes([]string{"grim"}, nil, nil) // screenshot ok; uinput+ydotool missing
	props := setupProposals(probeCapabilities(p), p)
	if len(props) != 2 {
		t.Fatalf("want proposals for the 2 missing capabilities, got %d: %+v", len(props), props)
	}
	for _, pr := range props {
		if pr.Capability == capScreenshotBackend {
			t.Errorf("present capability must not get a proposal")
		}
		if pr.Missing == "" || pr.Why == "" || pr.OwnerCommand == "" {
			t.Errorf("proposal incomplete: %+v", pr)
		}
	}
}

func TestSetupProposalScreenshotCommandMatchesDesktop(t *testing.T) {
	cases := []struct{ desktop, want string }{
		{"GNOME", "sudo apt install -y xdg-desktop-portal xdg-desktop-portal-gnome libglib2.0-bin"},
		{"KDE", "sudo apt install -y spectacle"},
		{"sway", "sudo apt install -y grim"},
		{"", "sudo apt install -y xdg-desktop-portal xdg-desktop-portal-gnome libglib2.0-bin"},
	}
	for _, c := range cases {
		p := fakeProbes(nil, nil, nil)
		p.getenv = func(k string) string {
			switch k {
			case "XDG_CURRENT_DESKTOP":
				return c.desktop
			case "WAYLAND_DISPLAY":
				return "wayland-0" // session present: backend-missing proposal
			}
			return ""
		}
		props := setupProposals(probeCapabilities(p), p)
		var got string
		for _, pr := range props {
			if pr.Capability == capScreenshotBackend {
				got = pr.OwnerCommand
			}
		}
		if got != c.want {
			t.Errorf("desktop %q: owner command = %q, want %q", c.desktop, got, c.want)
		}
	}
}

func TestSetupProposalUinputUsesUaccessRule(t *testing.T) {
	p := fakeProbes(nil, nil, nil)
	for _, pr := range setupProposals(probeCapabilities(p), p) {
		if pr.Capability != capUinput {
			continue
		}
		if !strings.Contains(pr.OwnerCommand, `KERNEL=="uinput"`) ||
			!strings.Contains(pr.OwnerCommand, `TAG+="uaccess"`) ||
			!strings.Contains(pr.OwnerCommand, "/etc/udev/rules.d/") {
			t.Errorf("uinput owner command must install a uaccess udev rule, got %q", pr.OwnerCommand)
		}
		return
	}
	t.Fatal("no uinput proposal")
}

func TestSetupProposalYdotoolDistinguishesBinaryFromDaemon(t *testing.T) {
	// Binary present, socket missing: just start the user daemon, no sudo.
	p := fakeProbes([]string{"ydotool"}, nil, nil)
	for _, pr := range setupProposals(probeCapabilities(p), p) {
		if pr.Capability == capYdotoolSocket {
			if pr.OwnerCommand != "systemctl --user enable --now ydotoold" {
				t.Errorf("daemon-down command = %q", pr.OwnerCommand)
			}
		}
	}
	// Binary missing: install first, then enable the daemon.
	p = fakeProbes(nil, nil, nil)
	for _, pr := range setupProposals(probeCapabilities(p), p) {
		if pr.Capability == capYdotoolSocket {
			if !strings.Contains(pr.OwnerCommand, "apt install -y ydotool") ||
				!strings.Contains(pr.OwnerCommand, "systemctl --user enable --now ydotoold") {
				t.Errorf("binary-missing command = %q", pr.OwnerCommand)
			}
		}
	}
}

func TestSetupProposalsNeverAskForPasswordAndSudoersOnlyWhereScoped(t *testing.T) {
	p := fakeProbes(nil, nil, nil)
	props := setupProposals(probeCapabilities(p), p)
	if len(props) != 3 {
		t.Fatalf("want 3 proposals, got %d", len(props))
	}
	for _, pr := range props {
		blob := strings.ToLower(pr.Missing + pr.Why + pr.OwnerCommand + pr.SudoersAlternative)
		for _, banned := range []string{"enter your password", "type your password", "send me your password", "password:"} {
			if strings.Contains(blob, banned) {
				t.Errorf("%s proposal must never collect a password, found %q", pr.Capability, banned)
			}
		}
		if pr.SudoersAlternative == "" {
			t.Errorf("%s: sudoers field must explain the alternative or why there is none", pr.Capability)
		}
		if strings.Contains(pr.SudoersAlternative, "NOPASSWD: ALL") {
			t.Errorf("%s: sudoers alternative must never be blanket ALL", pr.Capability)
		}
		if strings.Contains(pr.SudoersAlternative, "<your-username>") {
			t.Errorf("%s: installable sudoers text must never carry a placeholder username", pr.Capability)
		}
	}
	// apt installs keep a sudoers alternative, scoped to the owner
	// user and the exact command, breadth disclosed.
	for _, id := range []string{capScreenshotBackend, capYdotoolSocket} {
		alt := proposalByCap(t, props, id).SudoersAlternative
		if !strings.Contains(alt, "irfan ALL=(root) NOPASSWD: /usr/bin/apt-get install -y ") {
			t.Errorf("%s: sudoers alternative must name the exact apt command, got %q", id, alt)
		}
		if !strings.Contains(alt, "visudo -cf") {
			t.Errorf("%s: sudoers alternative must validate with visudo -cf, got %q", id, alt)
		}
	}
}

// P1-1: a NOPASSWD tee into /etc/udev/rules.d plus udevadm trigger
// is root-equivalent (tee writes caller-chosen content; a udev
// RUN+= rule executes as root), so uinput must be owner-command
// ONLY and the consent text must say why, not claim it is scoped.
func TestUinputProposalOwnerCommandOnlyNoSudoers(t *testing.T) {
	p := fakeProbes(nil, nil, nil)
	pr := proposalByCap(t, setupProposals(probeCapabilities(p), p), capUinput)
	if strings.Contains(pr.SudoersAlternative, "NOPASSWD") ||
		strings.Contains(pr.SudoersAlternative, "/etc/sudoers.d/") {
		t.Errorf("uinput must offer NO sudoers rule (tee+udevadm is root-equivalent), got %q", pr.SudoersAlternative)
	}
	if !strings.Contains(strings.ToLower(pr.SudoersAlternative), "owner") ||
		!strings.Contains(strings.ToLower(pr.SudoersAlternative), "root") {
		t.Errorf("uinput text must explain owner-only because a sudoers version would be root-equivalent, got %q", pr.SudoersAlternative)
	}
	if strings.Contains(strings.ToLower(pr.SudoersAlternative), "scoped to") {
		t.Errorf("uinput consent text must not claim a scope it does not have, got %q", pr.SudoersAlternative)
	}
}

// P2-1: the sudoers user field must never admit the reserved ALL,
// a leading digit/dash (option-shaped), or exotic characters.
func TestSanitiseUsernameRejectsReservedAndExotic(t *testing.T) {
	for _, bad := range []string{"", "ALL", "9lives", "-rf", "a b", "a;rm", "a:b", "<your-username>", strings.Repeat("a", 33)} {
		if got := sanitiseUsername(bad); got != "" {
			t.Errorf("sanitiseUsername(%q) = %q, want unresolvable (\"\")", bad, got)
		}
	}
	for _, good := range []string{"irfan", "a_b-1", "_svc", "root"} {
		if got := sanitiseUsername(good); got != good {
			t.Errorf("sanitiseUsername(%q) = %q, want unchanged", good, got)
		}
	}
}

// P2-1: $USER is caller-controlled; the name must come from the
// passwd entry for our uid, never the environment.
func TestDefaultUsernameIgnoresUserEnvSpoof(t *testing.T) {
	t.Setenv("USER", "ALL")
	got := defaultUsername()
	if got == "ALL" {
		t.Fatal("defaultUsername trusted $USER=ALL; must resolve via uid/passwd")
	}
	if u, err := user.LookupId(strconv.Itoa(os.Getuid())); err == nil {
		if want := sanitiseUsername(u.Username); got != want {
			t.Errorf("defaultUsername = %q, want passwd name %q for uid %d", got, want, os.Getuid())
		}
	}
}

// P2-2 + P3: validate with visudo BEFORE anything lands in
// /etc/sudoers.d, install atomically at 0440, and give each
// capability its own file so approving one cannot overwrite
// another. Never tee straight into sudoers.d.
func TestSudoersTextValidatesBeforeAtomicInstall(t *testing.T) {
	p := fakeProbes(nil, nil, nil)
	props := setupProposals(probeCapabilities(p), p)
	seen := map[string]string{}
	for _, id := range []string{capScreenshotBackend, capYdotoolSocket} {
		alt := proposalByCap(t, props, id).SudoersAlternative
		if strings.Contains(alt, "tee /etc/sudoers.d/") {
			t.Errorf("%s: must not tee directly into /etc/sudoers.d: %q", id, alt)
		}
		visudo := strings.Index(alt, "visudo -cf")
		install := strings.Index(alt, "install -o root -g root -m 0440")
		mv := strings.Index(alt, "mv /etc/sudoers.d/.")
		if visudo < 0 || install < 0 || mv < 0 || !(visudo < install && install < mv) {
			t.Errorf("%s: want visudo -cf temp, then install -m 0440 to a dot-temp, then atomic mv; got %q", id, alt)
		}
		for _, frag := range strings.FieldsFunc(alt, func(r rune) bool { return r == ' ' || r == '\'' }) {
			if strings.HasPrefix(frag, "/etc/sudoers.d/orion-selfsetup") {
				if prev, dup := seen[frag]; dup && prev != id {
					t.Errorf("sudoers file %s shared by %s and %s: second approval would overwrite the first", frag, prev, id)
				}
				seen[frag] = id
			}
		}
	}
	if len(seen) < 2 {
		t.Errorf("each capability needs its own sudoers file, saw %v", seen)
	}
}

// Fix round 2 P2: the installable text must never stage the rule
// in a predictable owner-writable /tmp file — a pre-planted symlink
// redirects the owner's printf, and swapping the file between
// visudo -cf and sudo install installs unvalidated content as
// root, defeating validate-then-install. The rule travels by stdin
// from a single shell variable, so the validated bytes and the
// installed bytes are the same by construction.
func TestSudoersTextNoPredictableTmpFileStdinOnly(t *testing.T) {
	p := fakeProbes(nil, nil, nil)
	props := setupProposals(probeCapabilities(p), p)
	for _, id := range []string{capScreenshotBackend, capYdotoolSocket} {
		alt := proposalByCap(t, props, id).SudoersAlternative
		if strings.Contains(alt, "/tmp/") {
			t.Errorf("%s: installable text must contain no predictable /tmp path: %q", id, alt)
		}
		if !strings.Contains(alt, "| visudo -cf -") {
			t.Errorf("%s: rule must be validated via stdin (visudo -cf -): %q", id, alt)
		}
		if !strings.Contains(alt, "| sudo install -o root -g root -m 0440 /dev/stdin /etc/sudoers.d/.") {
			t.Errorf("%s: rule must be installed from /dev/stdin to the dot-temp: %q", id, alt)
		}
		if n := strings.Count(alt, "irfan ALL=(root) NOPASSWD:"); n != 1 {
			t.Errorf("%s: rule literal must appear exactly once (single source for validate+install), saw %d: %q", id, n, alt)
		}
	}
}

// P2-2: when the username cannot be resolved, omit the sudoers
// alternative entirely — a placeholder in an installed rule breaks
// sudo for everyone.
func TestSudoersAlternativeOmittedWhenUsernameUnresolvable(t *testing.T) {
	for _, name := range []string{"", "ALL", "-rf", "<your-username>"} {
		p := fakeProbes(nil, nil, nil)
		p.username = func() string { return name }
		for _, pr := range setupProposals(probeCapabilities(p), p) {
			if strings.Contains(pr.SudoersAlternative, "NOPASSWD") ||
				strings.Contains(pr.SudoersAlternative, "<your-username>") {
				t.Errorf("username %q: %s must omit the sudoers rule, got %q", name, pr.Capability, pr.SudoersAlternative)
			}
			if pr.OwnerCommand == "" {
				t.Errorf("username %q: %s owner command must remain", name, pr.Capability)
			}
		}
	}
}

func TestSelfSetupToolReportsMissingWithProposalJSON(t *testing.T) {
	tool := &selfSetupTool{probes: fakeProbes(nil, nil, nil)}
	out, err := tool.Execute(context.Background(), json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	var report selfSetupReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatalf("tool output must be JSON: %v\n%s", err, out)
	}
	if report.AllPresent {
		t.Error("all_present must be false when capabilities are missing")
	}
	if len(report.Proposals) != 3 || len(report.Capabilities) != 3 {
		t.Errorf("want 3 capabilities + 3 proposals, got %d/%d", len(report.Capabilities), len(report.Proposals))
	}
	if !strings.Contains(report.NextStep, "ask_user_question") {
		t.Errorf("next_step must route permission through the approval card, got %q", report.NextStep)
	}
	if !strings.Contains(strings.ToLower(report.NextStep), "never ask") ||
		!strings.Contains(strings.ToLower(report.NextStep), "password") {
		t.Errorf("next_step must forbid asking for a password, got %q", report.NextStep)
	}
}

func TestSelfSetupToolAllPresentHasNoProposals(t *testing.T) {
	tool := &selfSetupTool{probes: fakeProbes(
		[]string{"spectacle", "ydotool"},
		[]string{"/dev/uinput"},
		[]string{"/run/user/1000/.ydotool_socket"},
	)}
	out, err := tool.Execute(context.Background(), json.RawMessage(`{"capability":"uinput"}`))
	if err != nil {
		t.Fatal(err)
	}
	var report selfSetupReport
	if err := json.Unmarshal([]byte(out), &report); err != nil {
		t.Fatal(err)
	}
	if !report.AllPresent || len(report.Proposals) != 0 {
		t.Errorf("present capability: all_present=%v proposals=%d", report.AllPresent, len(report.Proposals))
	}
	if len(report.Capabilities) != 1 || report.Capabilities[0].ID != capUinput {
		t.Errorf("capability filter must narrow the report, got %+v", report.Capabilities)
	}
}

func TestSelfSetupToolRejectsUnknownCapability(t *testing.T) {
	tool := &selfSetupTool{probes: fakeProbes(nil, nil, nil)}
	if _, err := tool.Execute(context.Background(), json.RawMessage(`{"capability":"teleport"}`)); err == nil {
		t.Fatal("unknown capability must be an error, not a silent empty report")
	}
}

func TestSelfSetupToolIsSafeAndRegistered(t *testing.T) {
	tool := &selfSetupTool{probes: fakeProbes(nil, nil, nil)}
	if tool.Name() != "self_setup" {
		t.Errorf("name = %q", tool.Name())
	}
	// Read-only probe + proposal text: it executes nothing, so it
	// must not need an approval card itself.
	if got := tool.RiskClass().String(); got != "safe" {
		t.Errorf("risk class = %q, want safe", got)
	}
	if !strings.Contains(tool.Description(), "never") ||
		!strings.Contains(strings.ToLower(tool.Description()), "password") {
		t.Errorf("description must carry the never-ask-password rule: %q", tool.Description())
	}
}
