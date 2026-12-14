// F-A16-9 (rc22): the denylist must block plain reads of
// sensitive paths (~/.orion, ~/.ssh, ~/.gnupg) in shell_exec,
// so running with the sandbox off cannot re-open P0-O1.
// Tests call IsBlockedCommand directly with strings only —
// never run a live command.
package security

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRC22SensitivePathReadsBlocked(t *testing.T) {
	// Point HOME at a scratch dir so the rule is tested
	// against a known home, not the operator's real one.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(home)

	// Home-joined forms (need the scratch HOME) plus the shared
	// static secret-path table, which is also fuzz corpus
	// (fuzz_test.go) — one table, no drift between the two.
	blocked := []string{
		"cat " + filepath.Join(home, ".orion", "config.json"),
		"cat " + filepath.Join(home, ".ssh", "id_ed25519"),
		// Inline interpreter code naming the path.
		`python3 -c "print(open('` + filepath.Join(home, ".orion", "config.json") + `').read())"`,
		`node -e "require('fs').readFileSync('` + filepath.Join(home, ".ssh", "id_ed25519") + `')"`,
	}
	blocked = append(blocked, secretPathBlockedCommands...)
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (sensitive-path read)", cmd)
		}
	}

	// Shared static allowed table (also fuzz corpus) plus the
	// home-named near-miss that only makes sense against a
	// known home.
	allowed := []string{
		"cat " + filepath.Join(home, ".orion-backup", "x"),
	}
	allowed = append(allowed, secretPathAllowedCommands...)
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (ordinary read must stay allowed)", cmd)
		}
	}
}

// TestRC22SensitivePathReadsRelative checks relative paths,
// resolved against the working directory: .orion/config.json
// under $HOME is sensitive, the same relative path under a
// subdirectory is not.
func TestRC22SensitivePathReadsRelative(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	sub := filepath.Join(home, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}

	t.Chdir(home)
	for _, cmd := range []string{
		"cat .orion/config.json",
		"cat .ssh/id_ed25519",
		"cat sub/../.orion/config.json",
	} {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (relative path into a sensitive dir from $HOME)", cmd)
		}
	}

	t.Chdir(sub)
	for _, cmd := range []string{
		// sub/.ssh is not $HOME/.ssh.
		"cat .ssh/config",
		"cat ../notes.txt",
		"cat ../sub/notes.txt",
	} {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (relative path outside the sensitive dirs)", cmd)
		}
	}
	// But .. from the subdirectory reaches the home sensitive dir.
	if !IsBlockedCommand("cat ../.orion/config.json") {
		t.Errorf("IsBlockedCommand(%q) = false, want true (relative path climbing into $HOME/.orion)", "cat ../.orion/config.json")
	}
}
