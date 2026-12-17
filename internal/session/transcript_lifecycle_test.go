// Per-chat S6 (F-05c): openTranscripts lifecycle legs —
// refcount, delete-at-zero, double-Close idempotent,
// reopen-after-close. Sharing one handle per path is the design
// (one file, one seq counter, flock across processes); these
// tests pin that the registry entry lives exactly as long as
// the last Open reference.
package session

import (
	"path/filepath"
	"testing"

	"github.com/irfan/orion/internal/model"
)

func registeredTranscripts() int {
	openTranscriptsMu.Lock()
	defer openTranscriptsMu.Unlock()
	return len(openTranscripts)
}

// Refcount: two Opens share one handle; closing one reference
// leaves it registered and appendable; closing the last
// reference deletes it from the registry and appends fail.
func TestTranscriptRefcountDeleteAtZero(t *testing.T) {
	root := t.TempDir()
	id := NewID()
	before := registeredTranscripts()
	tr1 := mustOpen(t, root, id)
	tr2 := mustOpen(t, root, id)
	if tr2 != tr1 {
		t.Fatal("second Open returned a different handle, want shared")
	}
	if got := registeredTranscripts(); got != before+1 {
		t.Fatalf("registered = %d, want %d (one entry for two Opens)", got, before+1)
	}
	if err := tr1.Close(); err != nil {
		t.Fatalf("Close first reference: %v", err)
	}
	if got := registeredTranscripts(); got != before+1 {
		t.Errorf("registered after one Close = %d, want %d (still one reference)", got, before+1)
	}
	if err := tr2.AppendMessage(model.Message{Role: "user", Content: "still open"}); err != nil {
		t.Errorf("AppendMessage with one reference left: %v", err)
	}
	if err := tr2.Close(); err != nil {
		t.Fatalf("Close last reference: %v", err)
	}
	if got := registeredTranscripts(); got != before {
		t.Errorf("registered after final Close = %d, want %d (delete-at-zero)", got, before)
	}
	abs, err := filepath.Abs(tr1.Path())
	if err != nil {
		t.Fatalf("Abs: %v", err)
	}
	openTranscriptsMu.Lock()
	_, ok := openTranscripts[abs]
	openTranscriptsMu.Unlock()
	if ok {
		t.Error("transcript still in openTranscripts after final Close, want deleted")
	}
	if err := tr1.AppendMessage(model.Message{Role: "user", Content: "too late"}); err == nil {
		t.Error("AppendMessage after final Close succeeded, want error")
	}
}

// Double-Close is idempotent: repeat closes after the final
// reference (and on a nil transcript) return nil and do not
// disturb the registry.
func TestTranscriptDoubleCloseIdempotent(t *testing.T) {
	root := t.TempDir()
	before := registeredTranscripts()
	tr := mustOpen(t, root, NewID())
	for i := 0; i < 3; i++ {
		if err := tr.Close(); err != nil {
			t.Errorf("Close #%d: %v, want nil", i+1, err)
		}
	}
	var nilTr *Transcript
	if err := nilTr.Close(); err != nil {
		t.Errorf("nil Close: %v, want nil", err)
	}
	if got := registeredTranscripts(); got != before {
		t.Errorf("registered after double Close = %d, want %d", got, before)
	}
}

// Reopen-after-close: a fresh Open after the final Close returns
// a new handle, re-registers, and the sequence continues where
// the closed handle left off.
func TestTranscriptReopenAfterClose(t *testing.T) {
	root := t.TempDir()
	id := NewID()
	before := registeredTranscripts()
	tr := mustOpen(t, root, id)
	if err := tr.AppendMessage(model.Message{Role: "user", Content: "one"}); err != nil {
		t.Fatalf("AppendMessage: %v", err)
	}
	if err := tr.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	tr2 := mustOpen(t, root, id)
	defer tr2.Close()
	if tr2 == tr {
		t.Error("reopen after close returned the closed handle, want a new handle")
	}
	if got := registeredTranscripts(); got != before+1 {
		t.Errorf("registered after reopen = %d, want %d", got, before+1)
	}
	if err := tr2.AppendMessage(model.Message{Role: "assistant", Content: "two"}); err != nil {
		t.Fatalf("AppendMessage after reopen: %v", err)
	}
	recs, err := tr2.Records()
	if err != nil {
		t.Fatalf("Records: %v", err)
	}
	if len(recs) != 2 || recs[0].Seq != 1 || recs[1].Seq != 2 {
		t.Errorf("records after reopen = %d recs, want 2 with seqs [1 2]", len(recs))
	}
}
