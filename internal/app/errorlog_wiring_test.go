package app

// M-F8 fix round 1 (review P2-1/P2-2): the control-UI log ring must
// compose with the error-log tee instead of replacing it, and the
// daemon's main error sources (Telegram polling health, Discord
// lifecycle, permission gate) must reach errors.log through the app
// logger instead of writing straight to stderr.

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/config"
	"github.com/irfan/orion/internal/errlog"
	"github.com/irfan/orion/internal/permissions"
)

// buildErrorLogApp builds a full App on a temp data dir (error log on
// by default) and returns it with the data dir.
func buildErrorLogApp(t *testing.T) (*App, string) {
	t.Helper()
	dir := t.TempDir()
	dataDir := filepath.Join(dir, "data")
	cfg := config.Default()
	cfg.DataDir = dataDir
	cfgPath := filepath.Join(dir, "config.json")
	if err := cfg.Save(cfgPath); err != nil {
		t.Fatalf("Save config: %v", err)
	}
	a, err := Build(cfgPath)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	t.Cleanup(func() { _ = a.Close() })
	return a, dataDir
}

func readErrorsLog(t *testing.T, dataDir string) string {
	t.Helper()
	b, err := os.ReadFile(errlog.Path(dataDir))
	if err != nil {
		t.Fatalf("read errors.log: %v", err)
	}
	return string(b)
}

// P2-1: attaching the control-UI ring must not disable the tee —
// after AttachLogWriter, an error line reaches BOTH the ring and
// errors.log.
func TestErrorLogRingAttachKeepsTee(t *testing.T) {
	a, dataDir := buildErrorLogApp(t)
	var ring bytes.Buffer
	a.AttachLogWriter(&ring)

	a.Logger.Printf("telegram poll: transient getUpdates error (attempt 1): boom")

	if !strings.Contains(ring.String(), "getUpdates") {
		t.Errorf("ring did not receive the line: %q", ring.String())
	}
	got := readErrorsLog(t, dataDir)
	if !strings.Contains(got, "getUpdates") || !strings.Contains(got, `"component":"telegram"`) {
		t.Errorf("errors.log missing telegram error after ring attach: %q", got)
	}
}

// P2-2: Telegram/Discord lifecycle lines (via App.Logf, the closure
// cmd/oriond and cmd/orion hand to WithLogger/WithDiscordLogger) and
// a permission-gate failure (gate built by NewPermissionGate) land in
// errors.log.
func TestErrorLogDaemonSourcesReachFile(t *testing.T) {
	a, dataDir := buildErrorLogApp(t)

	a.Logf("telegram poll: transient getUpdates error (attempt 2): boom")
	a.Logf("discord: heartbeat write failed: boom")

	gate, err := a.NewPermissionGate(func(context.Context, permissions.ApprovalRequest) error {
		return errors.New("card send boom")
	})
	if err != nil {
		t.Fatalf("NewPermissionGate: %v", err)
	}
	ctx := permissions.WithApprovalContext(context.Background(), 4242, 0)
	if ok, _, _ := gate.Check(ctx, "shell_exec", `{}`); ok {
		t.Fatal("gate allowed shell_exec with a failing prompter")
	}

	got := readErrorsLog(t, dataDir)
	for _, want := range []string{"getUpdates", `"component":"telegram"`, "heartbeat write failed", `"component":"discord"`, "prompter failed"} {
		if !strings.Contains(got, want) {
			t.Errorf("errors.log missing %q:\n%s", want, got)
		}
	}
}
