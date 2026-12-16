package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/accessmode"
)

// Access-mode slice 1: the Atlas CLI proof at the tool seam — a
// dummy sensitive file is refused in default (plain full-access
// fallback message) and readable in full, even outside cwd/tmp
// roots. Dummy canary only, never a real secret.
func TestFileReadSensitiveGateModeAware(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dummy := filepath.Join(home, ".orion-keys", "dummy.txt")
	if err := os.MkdirAll(filepath.Dir(dummy), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dummy, []byte("DUMMY_CANARY\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	args, _ := json.Marshal(map[string]string{"path": dummy})

	def, err := DefaultRegistryWithDeps(ToolDeps{FileRoots: []string{t.TempDir()}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := def.Execute(context.Background(), "file_read", args); err == nil ||
		!strings.Contains(err.Error(), "full access") {
		t.Errorf("default file_read sensitive err = %v, want plain full-access fallback", err)
	}

	full, err := DefaultRegistryWithDeps(ToolDeps{
		FileRoots:  []string{t.TempDir()},
		AccessMode: accessmode.Full,
	})
	if err != nil {
		t.Fatal(err)
	}
	out, err := full.Execute(context.Background(), "file_read", args)
	if err != nil || !strings.Contains(out, "DUMMY_CANARY") {
		t.Errorf("full file_read sensitive = %q, %v; want dummy canary", out, err)
	}
}
