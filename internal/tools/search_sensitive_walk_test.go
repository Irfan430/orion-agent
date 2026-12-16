package tools

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// seedSensitiveHome builds a temp HOME with canaries in each of the
// three Part 1 protected dirs (.orion, .ssh, .gnupg) plus innocent
// canaries that must stay reachable: a workspace copy of .ssh, a
// .config/other-app file, and a .ssh-backup sibling. It points HOME
// at the tree so sensitivePaths() resolves into it.
func seedSensitiveHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	writeSeedFile(t, filepath.Join(home, ".orion", "config.txt"), "CANARY_PROTECTED_ORION\n")
	writeSeedFile(t, filepath.Join(home, ".ssh", "id.txt"), "CANARY_PROTECTED_SSH\n")
	writeSeedFile(t, filepath.Join(home, ".gnupg", "key.txt"), "CANARY_PROTECTED_GNUPG\n")
	writeSeedFile(t, filepath.Join(home, "workspace", "note.md"), "CANARY_INNOCENT_WORKSPACE\n")
	writeSeedFile(t, filepath.Join(home, "workspace", ".ssh", "config.txt"), "CANARY_INNOCENT_NESTED_SSH\n")
	writeSeedFile(t, filepath.Join(home, ".config", "other-app", "settings.txt"), "CANARY_INNOCENT_CONFIG\n")
	writeSeedFile(t, filepath.Join(home, ".ssh-backup", "old.txt"), "CANARY_INNOCENT_BACKUP\n")
	return home
}

func assertNoProtectedCanary(t *testing.T, home, out string) {
	t.Helper()
	for _, canary := range []string{"CANARY_PROTECTED_ORION", "CANARY_PROTECTED_SSH", "CANARY_PROTECTED_GNUPG"} {
		if strings.Contains(out, canary) {
			t.Errorf("protected canary %s leaked in output:\n%s", canary, out)
		}
	}
	for _, name := range []string{filepath.Join(home, ".orion"), filepath.Join(home, ".ssh") + "/", filepath.Join(home, ".gnupg")} {
		if strings.Contains(out, name) {
			t.Errorf("protected name %q disclosed in output:\n%s", name, out)
		}
	}
}

// S2: grep rooted at HOME must not read protected dirs, must still
// find innocent canaries, and must footer the protected count.
func TestGrepWalkSkipsSensitiveDirsFromHome(t *testing.T) {
	home := seedSensitiveHome(t)
	tool := &grepTool{roots: []string{home}}
	out, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{
		"pattern": "CANARY_", "path": home,
	}))
	if err != nil {
		t.Fatalf("grep failed: %v", err)
	}
	assertNoProtectedCanary(t, home, out)
	for _, want := range []string{
		"CANARY_INNOCENT_WORKSPACE", "CANARY_INNOCENT_NESTED_SSH",
		"CANARY_INNOCENT_CONFIG", "CANARY_INNOCENT_BACKUP",
		"[skipped 3 protected path(s) during the search]",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("expected %q in output:\n%s", want, out)
		}
	}
}

// S2 / §6.1: the protected count is invariant under include changes
// (no existence oracle): two disjoint includes, same count, and
// neither leaks protected content.
func TestGrepProtectedCountPatternInvariant(t *testing.T) {
	home := seedSensitiveHome(t)
	tool := &grepTool{roots: []string{home}}
	for _, include := range []string{"*.txt", "*.md", "*.zzz"} {
		out, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{
			"pattern": "CANARY_", "path": home, "include": include,
		}))
		if err != nil {
			t.Fatalf("grep include %s failed: %v", include, err)
		}
		assertNoProtectedCanary(t, home, out)
		if !strings.Contains(out, "[skipped 3 protected path(s) during the search]") {
			t.Errorf("include %s: protected count not invariant, output:\n%s", include, out)
		}
	}
}

// S2: a symlink into a protected dir counts in the symlink footer,
// never double-counted as protected.
func TestGrepSymlinkIntoSensitiveCountsAsSymlinkOnly(t *testing.T) {
	home := seedSensitiveHome(t)
	if err := os.Symlink(filepath.Join(home, ".ssh", "id.txt"), filepath.Join(home, "link.txt")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	tool := &grepTool{roots: []string{home}}
	out, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{
		"pattern": "CANARY_", "path": home,
	}))
	if err != nil {
		t.Fatalf("grep failed: %v", err)
	}
	assertNoProtectedCanary(t, home, out)
	if !strings.Contains(out, "[skipped 3 protected path(s) during the search]") {
		t.Errorf("protected count changed by symlink, output:\n%s", out)
	}
	if !strings.Contains(out, "[skipped 1 symlinked path(s) outside the searched directory]") {
		t.Errorf("symlink footer missing, output:\n%s", out)
	}
}

// S3: glob rooted at HOME never lists protected entry names or
// contents, for recursive, top-level, and literal patterns; the
// protected count is pattern-invariant.
func TestGlobWalkSkipsSensitiveDirsFromHome(t *testing.T) {
	home := seedSensitiveHome(t)
	tool := &globTool{roots: []string{home}}
	for _, pattern := range []string{"**/*", "*", ".ssh", "*.zzz"} {
		out, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{
			"pattern": pattern, "path": home,
		}))
		if err != nil {
			t.Fatalf("glob %s failed: %v", pattern, err)
		}
		for _, banned := range []string{
			filepath.Join(home, ".orion"), filepath.Join(home, ".ssh"),
			filepath.Join(home, ".gnupg"),
		} {
			// workspace/.ssh is innocent and contains home/.ssh as a
			// substring only via workspace; check line-wise so the
			// innocent nested path does not false-positive.
			for _, line := range strings.Split(out, "\n") {
				if line == banned || strings.HasPrefix(line, banned+string(filepath.Separator)) {
					t.Errorf("glob %s listed protected path %q:\n%s", pattern, line, out)
				}
			}
		}
		if !strings.Contains(out, "skipped 3 protected path(s) during the search") {
			t.Errorf("glob %s: protected count not invariant, output:\n%s", pattern, out)
		}
	}
	// Innocent paths still listed recursively.
	out, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{
		"pattern": "**/*", "path": home,
	}))
	if err != nil {
		t.Fatalf("glob failed: %v", err)
	}
	for _, want := range []string{
		filepath.Join(home, "workspace", "note.md"),
		filepath.Join(home, "workspace", ".ssh", "config.txt"),
		filepath.Join(home, ".config", "other-app", "settings.txt"),
		filepath.Join(home, ".ssh-backup", "old.txt"),
	} {
		if !strings.Contains(out, want) {
			t.Errorf("expected innocent path %q in output:\n%s", want, out)
		}
	}
}

// Direct roots inside a protected dir stay refused (pre-existing
// confinePath behaviour, pinned as the S2/S3 pair).
func TestGrepGlobDirectSensitiveRootRefused(t *testing.T) {
	home := seedSensitiveHome(t)
	grep := &grepTool{roots: []string{home}}
	if _, err := grep.Execute(context.Background(), mustJSON(t, map[string]any{
		"pattern": "CANARY_", "path": filepath.Join(home, ".ssh"),
	})); err == nil {
		t.Error("grep rooted at ~/.ssh: expected refusal")
	}
	glob := &globTool{roots: []string{home}}
	if _, err := glob.Execute(context.Background(), mustJSON(t, map[string]any{
		"pattern": "**/*", "path": filepath.Join(home, ".orion"),
	})); err == nil {
		t.Error("glob rooted at ~/.orion: expected refusal")
	}
}

// A walk rooted at an ancestor of HOME (not HOME itself) is pruned
// the same way.
func TestGrepWalkSkipsSensitiveDirsFromAncestor(t *testing.T) {
	home := seedSensitiveHome(t)
	parent := filepath.Dir(home)
	tool := &grepTool{roots: []string{parent}}
	out, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{
		"pattern": "CANARY_", "path": parent,
	}))
	if err != nil {
		t.Fatalf("grep failed: %v", err)
	}
	assertNoProtectedCanary(t, home, out)
	if !strings.Contains(out, "CANARY_INNOCENT_WORKSPACE") {
		t.Errorf("innocent canary missing:\n%s", out)
	}
	if !strings.Contains(out, "[skipped 3 protected path(s) during the search]") {
		t.Errorf("protected footer missing:\n%s", out)
	}
}

// When HOME is spelled through a symlink but the walk root uses the
// resolved spelling, the resolved variant of each protected dir
// still prunes the walk.
func TestGrepWalkSkipsSensitiveDirsSymlinkedHomeSpelling(t *testing.T) {
	home := seedSensitiveHome(t)
	link := filepath.Join(t.TempDir(), "home-link")
	if err := os.Symlink(home, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	t.Setenv("HOME", link)
	tool := &grepTool{roots: []string{home}}
	out, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{
		"pattern": "CANARY_", "path": home,
	}))
	if err != nil {
		t.Fatalf("grep failed: %v", err)
	}
	assertNoProtectedCanary(t, home, out)
	if !strings.Contains(out, "[skipped 3 protected path(s) during the search]") {
		t.Errorf("protected footer missing:\n%s", out)
	}
}

// P2-1 / §6.1: the protected count stays pattern-invariant at the
// glob result cap. Matches under .aaa sort before every protected
// dir, so a walk that stops at the cap never encounters them; the
// count-only walk past the cap must still footer all 3, exactly as
// a disjoint pattern that never reaches the cap does.
func TestGlobProtectedCountInvariantAtResultCap(t *testing.T) {
	home := seedSensitiveHome(t)
	for _, name := range []string{"f1.txt", "f2.txt", "f3.txt", "f4.txt", "f5.txt"} {
		writeSeedFile(t, filepath.Join(home, ".aaa", name), "innocent\n")
	}
	tool := &globTool{roots: []string{home}}

	cappedOut, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{
		"pattern": "**/*.txt", "path": home, "max_results": 2,
	}))
	if err != nil {
		t.Fatalf("capped glob failed: %v", err)
	}
	if !strings.Contains(cappedOut, "showing first 2 matches") {
		t.Errorf("capped note missing:\n%s", cappedOut)
	}
	if !strings.Contains(cappedOut, "skipped 3 protected path(s) during the search") {
		t.Errorf("protected count not invariant at result cap:\n%s", cappedOut)
	}
	// Only the first 2 matches are listed; nothing past the cap and
	// no protected name is disclosed.
	listed := 0
	for _, line := range strings.Split(cappedOut, "\n") {
		if strings.HasPrefix(line, home+string(filepath.Separator)) {
			listed++
			for _, banned := range []string{".orion", ".gnupg", filepath.Join(home, ".ssh")} {
				if strings.Contains(line, banned) {
					t.Errorf("protected path listed past cap: %q", line)
				}
			}
		}
	}
	if listed != 2 {
		t.Errorf("listed %d matches, want exactly 2:\n%s", listed, cappedOut)
	}

	disjointOut, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{
		"pattern": "*.zzz", "path": home, "max_results": 2,
	}))
	if err != nil {
		t.Fatalf("disjoint glob failed: %v", err)
	}
	if !strings.Contains(disjointOut, "skipped 3 protected path(s) during the search") {
		t.Errorf("disjoint pattern protected count differs:\n%s", disjointOut)
	}
}
