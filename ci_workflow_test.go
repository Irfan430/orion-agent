// ci_workflow_test.go — F-07: pin the minimal GitHub Actions CI
// workflow. The audit found no CI at all: gofmt/vet/build/test ran
// only when a human remembered, so a red tree could land unnoticed.
// This test pins the workflow's contract — triggers, least-privilege
// permissions, Go version sourced from go.mod, and the four gate
// commands — so deleting or weakening a step fails the suite instead
// of silently dropping the gate. It also pins "no secrets": the
// project has zero external dependencies and CI must stay that way.
//
// Fix round 1 (review P2): plain substring pins passed vacuously on
// weakenings that keep the needle — `go test … || true`,
// `continue-on-error: true`, gofmt `exit 1` → `exit 0`, an extra
// `id-token: write`, and `push:` narrowed to a nonexistent branch.
// The pins are therefore anchored: exact full lines for the gate
// commands, contiguous exact blocks for the triggers, permissions
// and the gofmt step, and an explicit forbidden list for the
// weakening spellings. Any of those edits now fails this test.
package orion_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCIWorkflow(t *testing.T) {
	repoRoot := installTestRepoRoot(t)
	raw, err := os.ReadFile(filepath.Join(repoRoot, ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("read .github/workflows/ci.yml: %v (F-07: minimal CI workflow must exist)", err)
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")

	// Contiguous exact blocks: adjacency is part of the pin, so
	// inserting a trigger filter, an extra permission or a weakened
	// gofmt line inside the block breaks it.
	blocks := []struct {
		block string
		why   string
	}{
		{"on:\n  push:\n  pull_request:\n",
			"CI must run on every push and pull request, with no branch/path filter narrowing the triggers"},
		{"permissions:\n  contents: read\n",
			"permissions must be exactly least-privilege contents: read, nothing more"},
		{"        run: |\n" +
			"          unformatted=\"$(gofmt -l .)\"\n" +
			"          if [ -n \"$unformatted\" ]; then\n" +
			"            echo \"gofmt: these files need formatting:\"\n" +
			"            echo \"$unformatted\"\n" +
			"            exit 1\n" +
			"          fi\n",
			"the gofmt step must list unformatted files and fail (exit 1) when any exist"},
	}
	for _, b := range blocks {
		if !strings.Contains(text, b.block) {
			t.Errorf("ci.yml is missing the exact block:\n%s%s", b.block, b.why)
		}
	}

	// Exact full lines (anchored both ends): a gate command with
	// anything appended — `|| true`, a narrower package list, a
	// shorter timeout — is a different line and fails the pin.
	lines := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		lines[line] = true
	}
	exactLines := []struct {
		line string
		why  string
	}{
		{"          go-version-file: go.mod", "Go version must come from go.mod so CI cannot drift from the module"},
		{"        run: go vet ./...", "CI must run go vet over all packages, as the whole step command"},
		{"        run: go build ./...", "CI must build all packages, as the whole step command"},
		{"        run: go test -timeout 20m ./...", "CI must run the full suite with a generous timeout (tools package is slow), as the whole step command"},
	}
	for _, r := range exactLines {
		if !lines[r.line] {
			t.Errorf("ci.yml is missing the exact line %q: %s", r.line, r.why)
		}
	}
	// Action pins keep their version suffix free (a bump is fine)
	// but must start the step line, not appear in a comment.
	for _, prefix := range []string{"      - uses: actions/checkout@", "      - uses: actions/setup-go@"} {
		found := false
		for line := range lines {
			if strings.HasPrefix(line, prefix) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("ci.yml has no step line starting %q: the workflow must check out the repo and set up Go", prefix)
		}
	}

	// Forbidden weakenings, wherever they appear: each one makes a
	// gate advisory or skips it while every pin above still reads
	// present.
	forbidden := []struct {
		needle string
		why    string
	}{
		{"|| true", "a gate command must not swallow its own failure with `|| true`"},
		{"continue-on-error", "no step may be advisory; a red gate must fail the workflow"},
		{"if: false", "no step may be disabled with `if: false`"},
		{": write", "CI must stay read-only; no permission may grant write (contents, id-token, …)"},
		{"write-all", "CI must stay read-only; write-all is not least-privilege"},
		{"read-all", "permissions must be exactly contents: read, not read-all"},
		{"exit 0", "the gofmt step must fail on unformatted files, not exit 0"},
		{"branches:", "triggers must not be narrowed to specific branches"},
		{"paths:", "triggers must not be narrowed to specific paths"},
		{"secrets.", "minimal CI needs no secrets (zero external deps) — keep it secret-free"},
	}
	for _, f := range forbidden {
		if strings.Contains(text, f.needle) {
			t.Errorf("ci.yml contains forbidden %q: %s", f.needle, f.why)
		}
	}
	// No conditional steps at all: any `if:` can skip a gate, and
	// minimal CI needs none. (The gofmt shell `if [ … ]` is not a
	// YAML `if:` key and does not match.)
	for line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "if:") {
			t.Errorf("ci.yml has a conditional step %q: minimal CI gates must run unconditionally", strings.TrimSpace(line))
		}
	}
}
