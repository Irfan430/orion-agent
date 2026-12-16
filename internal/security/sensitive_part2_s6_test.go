package security

// Sensitive-dirs Part 2 slice 6 (Nova; Atlas review): C2 shell
// other-user/root legs + destructive, reusing slice 5's
// matchSensitiveRel. Contract §3.3 form 3 + 7-write, rm/mv via
// destructiveAbs delegation, §7 innocent pairs allowed.
// Strings only — never run a live command.

import "testing"

// Form 3: /home/<user>/ and /root/ tier-1 — dir, nested, file,
// plus glob pattern-check on those legs (no existence needed).
func TestPart2Slice6OtherUserRootTier1Blocked(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(home)

	blocked := []string{
		"cat /home/other/.kube/config",
		"cat /home/other/.aws/credentials",
		"cat /home/other/.docker/config.json",
		"cat /home/other/.azure/accessTokens.json",
		"cat /home/other/.orion-keys/audit.key",
		"cat /home/other/.config/gcloud/credentials.db",
		"cat /home/other/.config/gh/hosts.yml",
		"cat /home/other/.netrc",
		"cat /home/other/.npmrc",
		"cat /home/other/.pypirc",
		"cat /home/other/.git-credentials",
		"cat /root/.docker/config.json",
		"cat /root/.kube/config",
		"cat /root/.config/gcloud/credentials.db",
		"cat /root/.config/gh/hosts.yml",
		"cat /root/.netrc",
		// Old-3 legs stay refused (no regression).
		"cat /home/other/.ssh/id_ed25519",
		"cat /root/.orion/config.json",
		"cat /root/.gnupg/pubring.kbx",
		// Glob pattern-check on the other-user/root legs.
		"cat /home/other/.*rc",
		"cat /root/.*rc",
		"cat /home/other/.config/*/hosts.yml",
		"cat /home/other/.aws/*",
		// Interpreter literal on the other-user leg (form 9 shape).
		`python3 -c "print(open('/home/other/.aws/credentials').read())"`,
		`python3 -c "print(open('/root/.netrc').read())"`,
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (slice 6 other-user/root tier-1)", cmd)
		}
	}
}

// Form 7-write + destructive: write redirect, rm, mv (source and
// destination), cp destination on the other-user leg, where the
// /home tree is exempt from the system-path leg so the sensitive
// leg is the deciding check (destructiveAbs -> isSensitiveAbs).
func TestPart2Slice6DestructiveOtherUserBlocked(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(home)

	blocked := []string{
		"echo x > /home/other/.aws/credentials",
		"echo x > /home/other/.netrc",
		"echo x > /home/other/.config/gh/hosts.yml",
		"rm /home/other/.netrc",
		"rm /home/other/.kube/config",
		"mv /tmp/x /home/other/.netrc",
		"mv /home/other/.kube/config /tmp/x",
		"mv /tmp/x /home/other/.config/gcloud/credentials.db",
		"cp /tmp/x /home/other/.aws/credentials",
		"tee /home/other/.npmrc",
		// Cd-relative: /home exempt from the system leg here, so
		// the sensitive leg is the deciding check.
		"cd /home/other && echo x > .aws/credentials",
		"cd /home/other && echo x > .netrc",
		"cd /home/other/.config && echo x > gh/hosts.yml",
		"cd /home/other && mv /tmp/x .netrc",
		"cd /home/other && cp /tmp/x .kube/config",
		"cd /home/other && cat .netrc",
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (slice 6 destructive)", cmd)
		}
	}
}

// §7 innocents on the other-user/root legs stay allowed; file
// entries exact-only at the rel seam.
func TestPart2Slice6InnocentPairsAllowed(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(home)

	allowed := []string{
		"cat /home/other/workspace/.netrc",
		"cat /home/other/proj/.npmrc",
		"cat /home/other/.config/other-app/config",
		"cat /home/other/.config/gcloudx/credentials.db",
		"cat /home/other/.aws-backup/credentials",
		"cat /home/other/gcloud/credentials.db",
		"cat /root/workspace/.netrc",
		"cat /root/.config/other-app/config",
		// File entry exact-only (§3.1): under it is not it.
		"cat /home/other/.netrc/x",
		"cat /root/.netrc/x",
		// Dotfile glob rule on these legs.
		"ls /home/other/*",
		"ls /home/other",
		"cat /home/other/.bashrc",
		// Cd-relative innocent writes (absolute /home writes are
		// system-leg destructive pre-existing, not §7).
		"cd /home/other/workspace && echo x > out.txt",
		"cd /home/other && mv /tmp/x workspace/out.txt",
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (§7 innocent)", cmd)
		}
	}
}
