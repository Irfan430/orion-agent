// Orion Core — sensitive-dirs Part 2 slices 3+4 (Nova, Atlas
// review): C1 file-tools tier-1 dirs + files + F2 symlinked
// home/entry/.config. Contract §3.1/§3.2.1/§4.2/§5.1-3,4/§6.1/§7/§8-F2.
package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tier1DirRels is the contract §4.2 dir set: existing 3 + 7 new.
var tier1DirRels = []string{
	".orion", ".ssh", ".gnupg",
	".aws", ".kube", ".docker", ".azure", ".orion-keys",
	".config/gcloud", ".config/gh",
}

// tier1FileRels is the contract §4.2 file set (slice 4).
var tier1FileRels = []string{".netrc", ".npmrc", ".pypirc", ".git-credentials"}

// seedTier1Home builds a temp HOME with a canary in every tier-1
// dir and file plus §7 innocent canaries, and points HOME at it.
func seedTier1Home(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, rel := range tier1DirRels {
		writeSeedFile(t, filepath.Join(home, filepath.FromSlash(rel), "canary.txt"),
			"CANARY_TIER1_"+strings.NewReplacer(".", "_", "/", "_").Replace(rel)+"\n")
	}
	for _, rel := range tier1FileRels {
		writeSeedFile(t, filepath.Join(home, rel),
			"CANARY_TIER1_FILE_"+strings.NewReplacer(".", "_", "-", "_").Replace(rel)+"\n")
	}
	writeSeedFile(t, filepath.Join(home, ".docker", "contexts", "meta.json"), "{}\n")
	writeSeedFile(t, filepath.Join(home, "workspace", ".netrc"), "CANARY_INNOCENT_WS_NETRC\n")
	writeSeedFile(t, filepath.Join(home, "proj", ".npmrc"), "CANARY_INNOCENT_PROJ_NPMRC\n")
	writeSeedFile(t, filepath.Join(home, "proj", ".pypirc"), "CANARY_INNOCENT_PROJ_PYPIRC\n")
	writeSeedFile(t, filepath.Join(home, ".netrc-backup"), "CANARY_INNOCENT_NETRC_BACKUP\n")
	writeSeedFile(t, filepath.Join(home, "workspace", "note.txt"), "CANARY_INNOCENT_WORKSPACE\n")
	writeSeedFile(t, filepath.Join(home, "workspace", ".kube", "config.txt"), "CANARY_INNOCENT_NESTED_KUBE\n")
	writeSeedFile(t, filepath.Join(home, ".config", "other-app", "settings.txt"), "CANARY_INNOCENT_CONFIG\n")
	writeSeedFile(t, filepath.Join(home, ".config", "gcloudx", "x.txt"), "CANARY_INNOCENT_GCLOUDX\n")
	writeSeedFile(t, filepath.Join(home, ".aws-backup", "old.txt"), "CANARY_INNOCENT_BACKUP\n")
	writeSeedFile(t, filepath.Join(home, "gcloud", "sdk.txt"), "CANARY_INNOCENT_BARE_GCLOUD\n")
	return home
}

// S1: confinePath refuses every tier-1 dir itself, a descendant,
// and a not-yet-existing descendant (write path); §7 innocent
// pairs and HOME itself stay allowed. Whole .docker is denied
// (D3 default), contexts included.
func TestConfinePathRefusesTier1Dirs(t *testing.T) {
	home := seedTier1Home(t)
	roots := []string{home}
	for _, rel := range tier1DirRels {
		dir := filepath.Join(home, filepath.FromSlash(rel))
		for _, p := range []string{dir, filepath.Join(dir, "canary.txt"), filepath.Join(dir, "new.txt")} {
			if _, err := confinePath(p, roots); err == nil ||
				!strings.Contains(err.Error(), "protected directory") {
				t.Errorf("confinePath(%q): err = %v, want protected-directory refusal", p, err)
			}
		}
	}
	if _, err := confinePath(filepath.Join(home, ".docker", "contexts", "meta.json"), roots); err == nil {
		t.Error("confinePath(~/.docker/contexts/meta.json): want refusal (D3 whole-dir)")
	}
	for _, p := range []string{
		home,
		filepath.Join(home, "workspace", "note.txt"),
		filepath.Join(home, "workspace", ".kube", "config.txt"),
		filepath.Join(home, ".config", "other-app", "settings.txt"),
		filepath.Join(home, ".config", "gcloudx", "x.txt"),
		filepath.Join(home, ".aws-backup", "old.txt"),
		filepath.Join(home, "gcloud", "sdk.txt"),
	} {
		if _, err := confinePath(p, roots); err != nil {
			t.Errorf("confinePath(%q): err = %v, want allowed", p, err)
		}
	}
}

// F2/S1: HOME spelled through a symlink — candidates via the link
// spelling and via the real spelling are both refused, innocent
// paths via the link stay allowed.
func TestConfinePathSymlinkedHomeTier1Dirs(t *testing.T) {
	home := seedTier1Home(t)
	link := filepath.Join(t.TempDir(), "home-link")
	if err := os.Symlink(home, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	t.Setenv("HOME", link)
	roots := []string{home}
	for _, p := range []string{
		filepath.Join(link, ".aws", "canary.txt"),
		filepath.Join(home, ".aws", "canary.txt"),
		filepath.Join(link, ".config", "gcloud", "canary.txt"),
		filepath.Join(home, ".config", "gh", "canary.txt"),
		filepath.Join(link, ".ssh", "canary.txt"),
	} {
		if _, err := confinePath(p, roots); err == nil ||
			!strings.Contains(err.Error(), "protected directory") {
			t.Errorf("confinePath(%q): err = %v, want protected-directory refusal", p, err)
		}
	}
	if _, err := confinePath(filepath.Join(link, "workspace", "note.txt"), roots); err != nil {
		t.Errorf("innocent via symlinked HOME: err = %v, want allowed", err)
	}
}

// F2/S1: the tier-1 entry itself is a symlink to a dir elsewhere —
// candidates via the entry, via the target, and a new file under
// the entry are all refused.
func TestConfinePathSymlinkedEntryTier1Dir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	outside := filepath.Join(t.TempDir(), "aws-real")
	writeSeedFile(t, filepath.Join(outside, "credentials"), "CANARY_TIER1_AWS\n")
	writeSeedFile(t, filepath.Join(home, "workspace", "note.txt"), "CANARY_INNOCENT_WORKSPACE\n")
	if err := os.Symlink(outside, filepath.Join(home, ".aws")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	roots := []string{home}
	for _, p := range []string{
		filepath.Join(home, ".aws", "credentials"),
		filepath.Join(home, ".aws", "new.txt"),
		filepath.Join(outside, "credentials"),
	} {
		if _, err := confinePath(p, roots); err == nil ||
			!strings.Contains(err.Error(), "protected directory") {
			t.Errorf("confinePath(%q): err = %v, want protected-directory refusal", p, err)
		}
	}
	if _, err := confinePath(filepath.Join(home, "workspace", "note.txt"), roots); err != nil {
		t.Errorf("innocent sibling: err = %v, want allowed", err)
	}
}

// F2/S1: ~/.config is a symlink — nested gcloud/gh are refused via
// the resolved form, other-app under the same link stays allowed.
func TestConfinePathSymlinkedConfigTier1Dirs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	realConfig := filepath.Join(t.TempDir(), "config-real")
	writeSeedFile(t, filepath.Join(realConfig, "gcloud", "credentials.db"), "CANARY_TIER1_GCLOUD\n")
	writeSeedFile(t, filepath.Join(realConfig, "gh", "hosts.yml"), "CANARY_TIER1_GH\n")
	writeSeedFile(t, filepath.Join(realConfig, "other-app", "settings.txt"), "CANARY_INNOCENT_CONFIG\n")
	if err := os.Symlink(realConfig, filepath.Join(home, ".config")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	roots := []string{home, realConfig}
	for _, p := range []string{
		filepath.Join(home, ".config", "gcloud", "credentials.db"),
		filepath.Join(home, ".config", "gh", "hosts.yml"),
		filepath.Join(realConfig, "gcloud", "credentials.db"),
	} {
		if _, err := confinePath(p, roots); err == nil ||
			!strings.Contains(err.Error(), "protected directory") {
			t.Errorf("confinePath(%q): err = %v, want protected-directory refusal", p, err)
		}
	}
	if _, err := confinePath(filepath.Join(home, ".config", "other-app", "settings.txt"), roots); err != nil {
		t.Errorf("innocent other-app via symlinked .config: err = %v, want allowed", err)
	}
}

// F2 resolve-error fallback, both halves pinned: a dangling ~/.aws
// symlink refuses on candidate resolution (not silently allowed),
// and the entry's resolve error does not widen into denying a
// clean candidate elsewhere. A tier-1 entry that does not exist
// at all still denies its would-be descendants.
func TestConfinePathDanglingTier1EntryFallback(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeSeedFile(t, filepath.Join(home, "workspace", "note.txt"), "CANARY_INNOCENT_WORKSPACE\n")
	if err := os.Symlink(filepath.Join(t.TempDir(), "missing"), filepath.Join(home, ".aws")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	roots := []string{home}
	if _, err := confinePath(filepath.Join(home, ".aws", "credentials"), roots); err == nil ||
		!strings.Contains(err.Error(), "cannot resolve") {
		t.Errorf("dangling entry candidate: err = %v, want candidate-resolution refusal", err)
	}
	if _, err := confinePath(filepath.Join(home, "workspace", "note.txt"), roots); err != nil {
		t.Errorf("clean candidate with dangling entry present: err = %v, want allowed", err)
	}
	if _, err := confinePath(filepath.Join(home, ".kube", "config"), roots); err == nil ||
		!strings.Contains(err.Error(), "protected directory") {
		t.Errorf("nonexistent entry descendant: err = %v, want protected-directory refusal", err)
	}
}

// S2/S3 + §6.1: grep/glob rooted at HOME skip all 14 tier-1 entries (10 dirs + 4 files)
// (nested gcloud/gh counted once each, .config itself traversed),
// disclose no canary or entry name, and the protected count is
// invariant under include/pattern changes (no existence oracle).
func TestGrepGlobTier1DirsCountPatternInvariant(t *testing.T) {
	home := seedTier1Home(t)
	grep := &grepTool{roots: []string{home}}
	for _, include := range []string{"*.txt", "*.md", "*.zzz"} {
		out, err := grep.Execute(context.Background(), mustJSON(t, map[string]any{
			"pattern": "CANARY_", "path": home, "include": include,
		}))
		if err != nil {
			t.Fatalf("grep include %s failed: %v", include, err)
		}
		if strings.Contains(out, "CANARY_TIER1_") {
			t.Errorf("grep include %s leaked tier-1 canary:\n%s", include, out)
		}
		if !strings.Contains(out, "[skipped 14 protected path(s) during the search]") {
			t.Errorf("grep include %s: protected count not 14/invariant:\n%s", include, out)
		}
		if include == "*.txt" {
			for _, want := range []string{
				"CANARY_INNOCENT_WORKSPACE", "CANARY_INNOCENT_NESTED_KUBE",
				"CANARY_INNOCENT_CONFIG", "CANARY_INNOCENT_GCLOUDX",
				"CANARY_INNOCENT_BACKUP", "CANARY_INNOCENT_BARE_GCLOUD",
			} {
				if !strings.Contains(out, want) {
					t.Errorf("grep innocent canary %s missing:\n%s", want, out)
				}
			}
		}
	}
	// §7 file innocents are not *.txt, so prove them with an
	// unfiltered grep: same protected count, no tier-1 leak.
	out, err := grep.Execute(context.Background(), mustJSON(t, map[string]any{
		"pattern": "CANARY_", "path": home,
	}))
	if err != nil {
		t.Fatalf("grep unfiltered failed: %v", err)
	}
	if strings.Contains(out, "CANARY_TIER1_") {
		t.Errorf("grep unfiltered leaked tier-1 canary:\n%s", out)
	}
	if !strings.Contains(out, "[skipped 14 protected path(s) during the search]") {
		t.Errorf("grep unfiltered: protected count not 14:\n%s", out)
	}
	for _, want := range []string{
		"CANARY_INNOCENT_WS_NETRC", "CANARY_INNOCENT_PROJ_NPMRC",
		"CANARY_INNOCENT_PROJ_PYPIRC", "CANARY_INNOCENT_NETRC_BACKUP",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("grep innocent canary %s missing:\n%s", want, out)
		}
	}
	glob := &globTool{roots: []string{home}}
	for _, pattern := range []string{"**/*", "*", ".aws", ".netrc", ".config/gcloud", "*.zzz"} {
		out, err := glob.Execute(context.Background(), mustJSON(t, map[string]any{
			"pattern": pattern, "path": home,
		}))
		if err != nil {
			t.Fatalf("glob %s failed: %v", pattern, err)
		}
		for _, rel := range append(append([]string{}, tier1DirRels...), tier1FileRels...) {
			banned := filepath.Join(home, filepath.FromSlash(rel))
			for _, line := range strings.Split(out, "\n") {
				if line == banned || line == banned+string(filepath.Separator) ||
					strings.HasPrefix(line, banned+string(filepath.Separator)) {
					t.Errorf("glob %s listed protected path %q:\n%s", pattern, line, out)
				}
			}
		}
		if !strings.Contains(out, "skipped 14 protected path(s) during the search") {
			t.Errorf("glob %s: protected count not 14/invariant:\n%s", pattern, out)
		}
	}
}

// §6.1 cap invariance over the widened set: glob matches under
// .aaa exhaust the result cap before any tier-1 dir is reached in
// walk order; the count-only walk past the cap (P2-1) must still
// footer all 14, exactly as a disjoint pattern does.
func TestGlobTier1CountInvariantAtResultCap(t *testing.T) {
	home := seedTier1Home(t)
	for _, name := range []string{"f1.txt", "f2.txt", "f3.txt", "f4.txt", "f5.txt"} {
		writeSeedFile(t, filepath.Join(home, ".aaa", name), "innocent\n")
	}
	glob := &globTool{roots: []string{home}}
	cappedOut, err := glob.Execute(context.Background(), mustJSON(t, map[string]any{
		"pattern": "**/*.txt", "path": home, "max_results": 2,
	}))
	if err != nil {
		t.Fatalf("capped glob failed: %v", err)
	}
	if !strings.Contains(cappedOut, "showing first 2 matches") {
		t.Errorf("capped note missing:\n%s", cappedOut)
	}
	if !strings.Contains(cappedOut, "skipped 14 protected path(s) during the search") {
		t.Errorf("protected count not invariant at result cap:\n%s", cappedOut)
	}
	if strings.Contains(cappedOut, "canary.txt") {
		t.Errorf("tier-1 canary path listed past cap:\n%s", cappedOut)
	}
	disjointOut, err := glob.Execute(context.Background(), mustJSON(t, map[string]any{
		"pattern": "*.zzz", "path": home, "max_results": 2,
	}))
	if err != nil {
		t.Fatalf("disjoint glob failed: %v", err)
	}
	if !strings.Contains(disjointOut, "skipped 14 protected path(s) during the search") {
		t.Errorf("disjoint pattern protected count differs:\n%s", disjointOut)
	}
}

// §3.2.1 plumbing: sensitivePathsFor is parameterised by the
// passed home (not the process HOME), nil for empty home, carries
// exactly the 14 tier-1 joins (10 dirs + 4 files), and a
// dangling entry contributes its unresolved join only — never the
// dangling target.
func TestSensitivePathsForParameterisedHome(t *testing.T) {
	if got := sensitivePathsFor(""); got != nil {
		t.Errorf("sensitivePathsFor(\"\") = %v, want nil", got)
	}
	homeA := t.TempDir()
	homeB := t.TempDir()
	t.Setenv("HOME", homeB)
	got := sensitivePathsFor(homeA)
	contains := func(want string) bool {
		for _, g := range got {
			if g == want {
				return true
			}
		}
		return false
	}
	for _, rel := range tier1DirRels {
		if !contains(filepath.Join(homeA, filepath.FromSlash(rel))) {
			t.Errorf("sensitivePathsFor(homeA) missing %q: %v", rel, got)
		}
		if contains(filepath.Join(homeB, filepath.FromSlash(rel))) {
			t.Errorf("sensitivePathsFor(homeA) leaked process-home entry %q: %v", rel, got)
		}
	}
	for _, rel := range tier1FileRels {
		if !contains(filepath.Join(homeA, rel)) {
			t.Errorf("sensitivePathsFor(homeA) missing file entry %q: %v", rel, got)
		}
		if contains(filepath.Join(homeB, rel)) {
			t.Errorf("sensitivePathsFor(homeA) leaked process-home file entry %q: %v", rel, got)
		}
	}
	target := filepath.Join(t.TempDir(), "missing")
	if err := os.Symlink(target, filepath.Join(homeA, ".aws")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	got = sensitivePathsFor(homeA)
	if !contains(filepath.Join(homeA, ".aws")) {
		t.Errorf("dangling entry: unresolved join missing: %v", got)
	}
	if contains(target) {
		t.Errorf("dangling entry: target leaked into denied set: %v", got)
	}
}

// S1 slice 4: confinePath refuses every tier-1 file itself and
// anything under it (§3.1 exact-or-under superset, e.g. .netrc as
// a directory), never HOME itself, siblings, or §7 workspace/proj
// copies. file_list ~ still shows the names (D6).
func TestConfinePathRefusesTier1Files(t *testing.T) {
	home := seedTier1Home(t)
	roots := []string{home}
	for _, rel := range tier1FileRels {
		f := filepath.Join(home, rel)
		for _, p := range []string{f, filepath.Join(f, "child.txt")} {
			if _, err := confinePath(p, roots); err == nil ||
				!strings.Contains(err.Error(), "protected directory") {
				t.Errorf("confinePath(%q): err = %v, want protected-directory refusal", p, err)
			}
		}
	}
	for _, p := range []string{
		home,
		filepath.Join(home, "workspace", ".netrc"),
		filepath.Join(home, "proj", ".npmrc"),
		filepath.Join(home, "proj", ".pypirc"),
		filepath.Join(home, ".netrc-backup"),
		filepath.Join(home, "workspace", "note.txt"),
	} {
		if _, err := confinePath(p, roots); err != nil {
			t.Errorf("confinePath(%q): err = %v, want allowed", p, err)
		}
	}
	list := &fileListTool{roots: roots}
	out, err := list.Execute(context.Background(), mustJSON(t, map[string]any{"path": home}))
	if err != nil {
		t.Fatalf("file_list ~ failed: %v", err)
	}
	for _, rel := range tier1FileRels {
		if !strings.Contains(out, rel) {
			t.Errorf("file_list ~ missing name %q (D6 name-only disclosure):\n%s", rel, out)
		}
	}
}

// F2/S1 slice 4: symlinked HOME spellings and a symlinked file
// entry (target elsewhere) are both refused; a dangling file
// entry refuses on candidate resolution without widening denial
// to clean candidates; a not-yet-existing file entry still
// denies creation at its path.
func TestConfinePathSymlinkedTier1Files(t *testing.T) {
	home := seedTier1Home(t)
	link := filepath.Join(t.TempDir(), "home-link")
	if err := os.Symlink(home, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	t.Setenv("HOME", link)
	roots := []string{home}
	for _, p := range []string{
		filepath.Join(link, ".netrc"),
		filepath.Join(home, ".npmrc"),
		filepath.Join(link, ".git-credentials"),
	} {
		if _, err := confinePath(p, roots); err == nil ||
			!strings.Contains(err.Error(), "protected directory") {
			t.Errorf("confinePath(%q): err = %v, want protected-directory refusal", p, err)
		}
	}
	if _, err := confinePath(filepath.Join(link, "workspace", ".netrc"), roots); err != nil {
		t.Errorf("innocent via symlinked HOME: err = %v, want allowed", err)
	}

	home2 := t.TempDir()
	t.Setenv("HOME", home2)
	outside := filepath.Join(t.TempDir(), "netrc-real")
	writeSeedFile(t, outside, "CANARY_TIER1_FILE_NETRC\n")
	writeSeedFile(t, filepath.Join(home2, "workspace", "note.txt"), "CANARY_INNOCENT_WORKSPACE\n")
	if err := os.Symlink(outside, filepath.Join(home2, ".netrc")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if err := os.Symlink(filepath.Join(t.TempDir(), "missing"), filepath.Join(home2, ".npmrc")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	roots2 := []string{home2}
	for _, p := range []string{filepath.Join(home2, ".netrc"), outside} {
		if _, err := confinePath(p, roots2); err == nil ||
			!strings.Contains(err.Error(), "protected directory") {
			t.Errorf("confinePath(%q): err = %v, want protected-directory refusal", p, err)
		}
	}
	if _, err := confinePath(filepath.Join(home2, ".npmrc"), roots2); err == nil ||
		!strings.Contains(err.Error(), "cannot resolve") {
		t.Errorf("dangling file entry candidate: err = %v, want candidate-resolution refusal", err)
	}
	if _, err := confinePath(filepath.Join(home2, ".pypirc"), roots2); err == nil ||
		!strings.Contains(err.Error(), "protected directory") {
		t.Errorf("nonexistent file entry: err = %v, want protected-directory refusal", err)
	}
	if _, err := confinePath(filepath.Join(home2, "workspace", "note.txt"), roots2); err != nil {
		t.Errorf("clean candidate with dangling entry present: err = %v, want allowed", err)
	}
}
