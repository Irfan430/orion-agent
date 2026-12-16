package sandbox

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDocsTruthSeccompCount (docs-truth slice A, item 16): the
// SECURITY.md seccomp paragraph derives its counts and enumeration
// from seccompTables, read directly in-package — no export added
// for a doc pin. Written red-first against the pre-fix paragraph
// ("46 on amd64", io_uring/modify_ldt omitted).
func TestDocsTruthSeccompCount(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "SECURITY.md"))
	if err != nil {
		t.Fatalf("read SECURITY.md: %v", err)
	}
	doc := strings.Join(strings.Fields(string(raw)), " ")

	amd64, ok := seccompTableFor("amd64")
	if !ok {
		t.Fatal("no amd64 seccomp table")
	}
	arm64, ok := seccompTableFor("arm64")
	if !ok {
		t.Fatal("no arm64 seccomp table")
	}

	for _, want := range []string{
		fmt.Sprintf("(%d on amd64", len(amd64.blocked)),
		fmt.Sprintf("arm64 %d", len(arm64.blocked)),
		fmt.Sprintf("%d denied in total on amd64", len(amd64.blocked)+len(amd64.blockedENOSYS)),
		"clone3",
		"ENOSYS",
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("SECURITY.md seccomp paragraph does not state %q (derived from seccompTables)", want)
		}
	}
	if strings.Contains(doc, "46 on amd64") {
		t.Errorf("SECURITY.md still states stale %q", "46 on amd64")
	}
	// Enumeration: every amd64 EPERM-blocked name is named in the doc.
	for _, s := range amd64.blocked {
		if !strings.Contains(doc, s.name) {
			t.Errorf("SECURITY.md seccomp enumeration omits %q", s.name)
		}
	}
}
