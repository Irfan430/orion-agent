package permissions

// Egress slice 4 (r201) S8 file-card seeds: file_write/file_edit
// cards carry labelled hashes (contract r61 D6 exact operands).

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

func TestEgressS4FileWriteCardHash(t *testing.T) {
	content := "print('hi')\n"
	sum := sha256.Sum256([]byte(content))
	want := hex.EncodeToString(sum[:])
	s := RequestSummary("file_write", `{"path":"/tmp/x/hello.py","content":"print('hi')\n"}`)
	if !strings.Contains(s, "sha256:"+want[:16]) {
		t.Errorf("file_write summary = %q, want sha256:%s", s, want[:16])
	}
	if !strings.Contains(s, "hello.py") || !strings.Contains(s, "12") {
		t.Errorf("file_write summary = %q, want path and byte count 12", s)
	}
}

func TestEgressS4FileEditCardLabelledHashes(t *testing.T) {
	oldSum := sha256.Sum256([]byte("old text"))
	newSum := sha256.Sum256([]byte("new text!"))
	s := RequestSummary("file_edit", `{"path":"/tmp/x/a.py","old_text":"old text","new_text":"new text!"}`)
	if !strings.Contains(s, "old sha256:"+hex.EncodeToString(oldSum[:])[:16]) {
		t.Errorf("file_edit summary = %q, want labelled old hash", s)
	}
	if !strings.Contains(s, "new sha256:"+hex.EncodeToString(newSum[:])[:16]) {
		t.Errorf("file_edit summary = %q, want labelled new hash", s)
	}
	if strings.Contains(s, "resulting") && !strings.Contains(s, "not") {
		t.Errorf("file_edit summary = %q must not claim a resulting-file hash", s)
	}
}
