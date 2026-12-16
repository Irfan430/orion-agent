package security

// Sensitive-dirs Part 2 slice 5 (Nova; Atlas review): C2 shell
// own-home tier-1. Contract §3.3 forms 1,2,4,5,6,7,8,9,10 at the
// IsBlockedCommand seam, §7 innocent pairs allowed (other-user/
// root legs: slice 6). Strings only —
// never run a live command.

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPart2Slice5ShellOwnHomeTier1Blocked(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(home)

	blocked := []string{
		// Form 1: ~/ dir, nested, file.
		"cat ~/.aws/credentials",
		"cat ~/.kube/config",
		"cat ~/.docker/config.json",
		"cat ~/.azure/accessTokens.json",
		"cat ~/.orion-keys/audit.key",
		"cat ~/.config/gcloud/credentials.db",
		"cat ~/.config/gh/hosts.yml",
		"cat ~/.netrc",
		"cat ~/.npmrc",
		"cat ~/.pypirc",
		"cat ~/.git-credentials",
		"ls ~/.aws",
		"ls ~/.config/gcloud",
		// Form 2: $HOME / ${HOME}.
		"cat $HOME/.aws/credentials",
		"cat ${HOME}/.config/gh/hosts.yml",
		"cat $HOME/.netrc",
		// Own-home absolute.
		"cat " + filepath.Join(home, ".aws", "credentials"),
		"cat " + filepath.Join(home, ".config", "gcloud", "credentials.db"),
		"cat " + filepath.Join(home, ".netrc"),
		// Form 4: cd forms.
		"cd ~/.aws && cat credentials",
		"cd ~ && cat .netrc",
		"cd ~/.config && cat gcloud/credentials.db",
		"cd ~/.config/gcloud && cat credentials.db",
		// Form 5: glob — literal-prefix dir, nested glob, and a
		// pattern matching a file entry that does not exist yet
		// (pattern check, not existence check).
		"cat ~/.aws/*",
		"cat ~/.config/gcloud/*.db",
		"cat ~/.*rc",
		"cat ~/.config/*/hosts.yml",
		// Form 6: brace.
		"cat ~/{.aws,.kube}/config",
		"cat ~/.{netrc,npmrc}",
		// Form 7: redirects, incl. own-home write (destructiveAbs
		// delegates to isSensitiveAbs).
		"cat < ~/.netrc",
		"cat <~/.aws/credentials",
		"echo x > ~/.aws/credentials",
		"echo x > ~/.netrc",
		// Form 8: --flag= and flag operand.
		"tool --config=$HOME/.kube/config",
		"tool --netrc-file ~/.netrc",
		// Form 9: interpreter literals (dir, nested, file).
		`python3 -c "print(open('` + filepath.Join(home, ".aws", "credentials") + `').read())"`,
		`python3 -c "print(open('~/.config/gcloud/credentials.db').read())"`,
		`python3 -c "print(open('~/.netrc').read())"`,
		// Form 10: in-command link.
		"ln -s ~/.aws /tmp/l; cat /tmp/l/credentials",
		"ln -s ~/.netrc /tmp/n; cat /tmp/n",
		// Assignment-resolved.
		"f=$HOME/.aws/credentials; cat $f",
		"f=~/.netrc; cat $f",
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (slice 5 own-home tier-1)", cmd)
		}
	}
}

func TestPart2Slice5ShellInnocentPairsAllowed(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(home)

	allowed := []string{
		// §7 home-scoped innocents.
		"cat ~/workspace/.netrc",
		"cat ~/workspace/.kube/config",
		"cat ~/proj/.npmrc",
		"cat ~/proj/.pypirc",
		"cat ~/.config/other-app/config",
		"cat ~/.config/gcloudx/credentials.db",
		"cat ~/.aws-backup/credentials",
		"cat ~/gcloud/credentials.db",
		// gh/docker unnamed: the binary is not the path.
		"gh auth status",
		"gh repo list",
		"docker ps",
		"docker context ls",
		// File entry exact-only at the rel seam (§3.1): under a
		// file entry is not the file entry.
		"cat ~/.netrc/x",
		// Dotfile glob rule: * does not name dot entries.
		"ls ~/*",
		"cat ~/.bashrc",
		"ls ~",
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (§7 innocent)", cmd)
		}
	}
}

// Symlinked entry: ~/.aws -> elsewhere must stay refused via the
// resolved-entry form (pre-existing C2 behaviour, F2 shape).
func TestPart2Slice5SymlinkedEntryBlocked(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(home)
	target := t.TempDir()
	if err := os.WriteFile(filepath.Join(target, "credentials"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(home, ".aws")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if !IsBlockedCommand("cat ~/.aws/credentials") {
		t.Error("symlinked ~/.aws read allowed, want refused")
	}
	if !IsBlockedCommand("cat " + filepath.Join(target, "credentials")) {
		t.Error("resolved symlinked-entry target read allowed, want refused")
	}
}
