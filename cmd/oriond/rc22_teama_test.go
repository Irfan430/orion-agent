// F-A17-2 (rc23, W2; supersedes the F-A16-1 exit-0 rule) / F-A16-5
// (rc22, Team A), as conformed by M-B2b: the single shipped systemd
// unit is deploy/systemd/orion.service and its restart policy is the
// winning policy — Restart=always + SuccessExitStatus=42 +
// RestartSec=5s. The legacy policy (Restart=on-failure +
// RestartForceExitStatus=42, shipped as oriond.service at the repo
// root and systemd/oriond.service) was retired in M-B2b: it is
// correct for /restart but cannot satisfy the SIGTERM kill test
// (SIGTERM is a clean signal, which on-failure does not restart),
// while always does (NRestarts=1 observed live). The legacy files
// must not exist anymore, and the drift-guard test reads the live
// unit — it previously read only the two legacy files, which is how
// the repo disagreed with itself while the suite stayed green.
package main

import (
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/irfan/orion/internal/messaging"
)

// rc22UnitValue reads a systemd unit file and returns the value of
// the first "key=value" line for key, or "" when absent.
func rc22UnitValue(t *testing.T, path, key string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok && strings.TrimSpace(k) == key {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func TestSignalName(t *testing.T) {
	// F-A16-5: the shutdown log must name the signal the way an
	// operator reads it — os.Signal's String() ("terminated")
	// reads like a crash, not a signal.
	for _, tc := range []struct {
		sig  os.Signal
		want string
	}{
		{os.Interrupt, "SIGINT"},
		{syscall.SIGTERM, "SIGTERM"},
		{syscall.SIGHUP, "SIGHUP"},
	} {
		if got := signalName(tc.sig); got != tc.want {
			t.Errorf("signalName(%v) = %q, want %q", tc.sig, got, tc.want)
		}
	}
}

func TestShippedUnitRestartsOnRestartRequest(t *testing.T) {
	// F-A17-2 as conformed by M-B2b (coordinator decision on the
	// M-B2 reviewer's §3c evidence): /restart exits 42
	// (exitRestartRequested), and the unit restarts it with
	// Restart=always + SuccessExitStatus=42. The legacy
	// Restart=on-failure + RestartForceExitStatus=42 policy is
	// retired: it restarts on exit 42 too, but it does NOT restart
	// on a clean signal — a SIGTERM kill leaves the bot down under
	// on-failure, while always restarts it (NRestarts=1 observed
	// live on the laptop). For an always-up daemon, restarting on
	// a spontaneous clean exit is the safer failure mode. (The
	// check looks at directive lines only: the header comment
	// discusses the retired policy by name, which is fine.)
	//
	// The burst is 12-in-60s either way, and /restart cycles are
	// operator-paced, so /restart cannot "burn the burst" — the
	// old F-A17-2 "burns the burst" reasoning was wrong and is
	// corrected in the main.go comment. No claim is made here
	// about SuccessExitStatus and burst counting: that claim is
	// UNVERIFIED (M-B2 review) and must not be asserted as fact.
	const unit = "../../deploy/systemd/orion.service"
	if got := rc22UnitValue(t, unit, "Restart"); got != "always" {
		t.Errorf("shipped orion.service Restart = %q, want %q (always restarts on /restart exit 42 AND on a clean-signal kill)", got, "always")
	}
	if got := rc22UnitValue(t, unit, "SuccessExitStatus"); got != "42" {
		t.Errorf("shipped orion.service SuccessExitStatus = %q, want %q (/restart exit code)", got, "42")
	}
	if got := rc22UnitValue(t, unit, "RestartSec"); got != "5s" {
		t.Errorf("shipped orion.service RestartSec = %q, want %q", got, "5s")
	}
	if got := rc22UnitValue(t, unit, "RestartForceExitStatus"); got != "" {
		t.Errorf("shipped orion.service RestartForceExitStatus = %q, want unset — the legacy on-failure policy was retired in M-B2b", got)
	}
	if got := rc22UnitValue(t, unit, "Restart"); got == "on-failure" {
		t.Errorf("shipped orion.service Restart = %q — Restart=on-failure does not restart on a clean-signal kill (SIGTERM), so the bot stays down; the winning policy is Restart=always (M-B2b)", got)
	}
	// F-A16-6: the start-limit burst was raised 5 -> 12 (matching
	// the live unit) so a burst of transient failures does not
	// park the daemon in failed state after ~25s.
	if got := rc22UnitValue(t, unit, "StartLimitBurst"); got != "12" {
		t.Errorf("shipped orion.service StartLimitBurst = %q, want %q", got, "12")
	}
	// M-B2b: the legacy unit files are retired — exactly one
	// shipped unit (deploy/systemd/orion.service) must remain.
	// The drift-guard gap was that this test read only the legacy
	// files; pinning their absence closes it from the other side.
	for _, legacy := range []string{"../../oriond.service", "../../systemd/oriond.service"} {
		if _, err := os.Stat(legacy); !os.IsNotExist(err) {
			t.Errorf("legacy unit %s still exists (err=%v) — retired in M-B2b; the single shipped unit is deploy/systemd/orion.service", legacy, err)
		}
	}
}

func TestShippedUnitHardeningDirectives(t *testing.T) {
	// F-A18-4 (rc24) as conformed by M-B2b: the single shipped
	// user unit (deploy/systemd/orion.service) carries ONLY
	// NoNewPrivileges=true. ProtectSystem and PrivateTmp are
	// ABSENT — they were in the retired legacy unit, but on this
	// host (Ubuntu 26.04, kernel.apparmor_restrict_unprivileged_
	// userns=1) both create a mount namespace inside which a
	// process cannot create a nested unprivileged user namespace,
	// so the bwrap sandbox probe fails ("No permissions to create
	// a new namespace") and oriond reports "sandbox unavailable".
	// Isolated with systemd-run --user on 2026-12-11: the probe
	// passes plain and under NoNewPrivileges=true alone, and fails
	// under PrivateTmp=true alone and under ProtectSystem=true
	// alone. Do NOT re-impose them.
	//
	// Why NoNewPrivileges is safe: oriond never needs to gain
	// privileges. The two must-NOTs are pinned too: ProtectHome
	// would hide the data dir, and any CapabilityBoundingSet
	// breaks the sandbox's `unshare --user --map-root-user`
	// uid_map write (see the unit's header for the 9-unit matrix
	// in docs/capability-matrix/ that proved it).
	const path = "../../deploy/systemd/orion.service"
	if got := rc22UnitValue(t, path, "NoNewPrivileges"); got != "true" {
		t.Errorf("%s NoNewPrivileges = %q, want %q (F-A18-4 hardening)", path, got, "true")
	}
	for _, key := range []string{"ProtectSystem", "PrivateTmp"} {
		if got := rc22UnitValue(t, path, key); got != "" {
			t.Errorf("%s %s = %q, want unset — it breaks the bwrap sandbox probe on this host (M-B2 host caveat, do NOT re-impose)", path, key, got)
		}
	}
	if got := rc22UnitValue(t, path, "ProtectHome"); got != "" {
		t.Errorf("%s ProtectHome = %q, want unset — the data dir lives in $HOME (F-A18-4)", path, got)
	}
	if got := rc22UnitValue(t, path, "CapabilityBoundingSet"); got != "" {
		t.Errorf("%s CapabilityBoundingSet = %q, want unset — any restriction breaks the sandbox unshare uid_map write (F-A18-4)", path, got)
	}
}

func TestDaemonRestartCommentIsAccurate(t *testing.T) {
	// F-A17-2 as conformed by M-B2b: the /restart comment must
	// name the winning policy — exit 42 with Restart=always +
	// SuccessExitStatus=42 — and the old "Restart=on-success"
	// claim (which existed nowhere) must stay gone. The retired
	// policy names (RestartForceExitStatus, Restart=on-failure)
	// must not appear as the live policy either: a comment
	// prescribing them would be the F-A16-1 misunderstanding all
	// over again. A comment claiming exit 0 restarts the daemon
	// would be the same misunderstanding.
	raw, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "on-success") {
		t.Errorf("cmd/oriond/main.go still mentions Restart=on-success, which no unit file sets")
	}
	for _, want := range []string{"Restart=always", "SuccessExitStatus=42", "exitRestartRequested"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("cmd/oriond/main.go does not mention %q — the /restart comment must name the winning policy", want)
		}
	}
	for _, retired := range []string{"RestartForceExitStatus", "Restart=on-failure"} {
		if strings.Contains(string(raw), retired) {
			t.Errorf("cmd/oriond/main.go still mentions %q — the on-failure policy was retired in M-B2b; the winning policy is Restart=always + SuccessExitStatus=42", retired)
		}
	}
}

func TestDaemonShutdownLogsSignal(t *testing.T) {
	// F-A16-5: a SIGTERM stop must log which signal stopped the
	// daemon (exit 0, with a shutdown line) instead of dying
	// silently. Reuses the Audit 3 fake-Bot-API harness.
	scratchHome(t)
	home := os.Getenv("HOME")
	cfg := `{"default_provider":"ollama","providers":{"ollama":{"name":"ollama","base_url":"http://localhost:11434","model":"llama3.1"}},"telegram_token":"123456:AAAAAAAAAAAAAAAAAAAA","telegram_allowed_chats":[42],"data_dir":"` + home + `/.orion"}`
	if err := os.MkdirAll(home+"/.orion", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(home+"/.orion/config.json", []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := fakeBotAPI(t)
	defer srv.Close()
	// fakeBotAPI is served on srv.URL; point the daemon at it via
	// the same package-level override the Audit 3 test uses.
	messaging.SetDefaultBaseURL(srv.URL)
	defer messaging.SetDefaultBaseURL("")

	codeCh, out := startDaemon(t)
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatalf("SIGTERM: %v", err)
	}
	select {
	case code := <-codeCh:
		if code != 0 {
			t.Errorf("SIGTERM exit code = %d, want 0", code)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("daemon did not exit within 30s of SIGTERM")
	}
	logged := out.String()
	for _, want := range []string{
		"oriond: ignoring SIGHUP",
		"oriond: shutting down on SIGTERM",
		"oriond: shutdown complete",
	} {
		if !strings.Contains(logged, want) {
			t.Errorf("daemon output missing %q; output:\n%s", want, logged)
		}
	}
}
