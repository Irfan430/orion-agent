package tools

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestFileEditGrowingPastCapDuringReadNeverTruncates (P0 #2):
// readFileBounded caps its read at maxFileRead+1 bytes, but file_edit
// only checked the fstat size taken before the read. A file that was
// under the cap at fstat and grew past it during the read was edited
// from the truncated buffer and written back, silently losing every
// byte past the cap (the shorter new_text kept the result under the
// write cap, so that guard did not fire either).
//
// The growth race cannot be triggered deterministically through the
// tool, so this sweeps append delays across many attempts and asserts
// the invariant on every one: an edit either fails (file intact,
// appended tail included) or succeeds on the full pre-append content
// (exact expected size). A success at the truncated size
// (maxFileRead+1-len(old)+len(new)) is the data-loss signature.
func TestFileEditGrowingPastCapDuringReadNeverTruncates(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	edit := &fileEditTool{roots: []string{dir}}
	p := filepath.Join(dir, "grow.txt")

	oldText := strings.Repeat("A", 1000)
	// Pre-append size is maxFileRead-5000, so a full-content edit
	// lands at maxFileRead-5000-1000+1 and a truncated-buffer edit
	// lands at maxFileRead+1-1000+1: sizes far enough apart to tell
	// the two apart exactly.
	base := oldText + strings.Repeat("b", maxFileRead-5000-len(oldText))
	fullEditedSize := len(base) - len(oldText) + 1
	truncatedSize := maxFileRead + 1 - len(oldText) + 1
	tail := strings.Repeat("T", 2*1024*1024)

	for attempt := 0; attempt < 150; attempt++ {
		if err := os.WriteFile(p, []byte(base), 0o600); err != nil {
			t.Fatalf("attempt %d: WriteFile: %v", attempt, err)
		}
		f, err := os.OpenFile(p, os.O_WRONLY|os.O_APPEND, 0)
		if err != nil {
			t.Fatalf("attempt %d: OpenFile: %v", attempt, err)
		}
		done := make(chan struct{})
		delay := time.Duration(attempt%150) * 2 * time.Microsecond
		go func() {
			defer close(done)
			if delay > 0 {
				time.Sleep(delay)
			}
			_, _ = f.WriteString(tail)
			_ = f.Close()
		}()
		_, editErr := edit.Execute(ctx, mustJSON(t, map[string]any{
			"path": p, "old_text": oldText, "new_text": "x",
		}))
		<-done

		info, err := os.Stat(p)
		if err != nil {
			t.Fatalf("attempt %d: stat after edit: %v", attempt, err)
		}
		if editErr == nil && info.Size() == int64(truncatedSize) {
			t.Fatalf("attempt %d: edit succeeded from a truncated read: size %d (truncated signature), appended tail lost", attempt, info.Size())
		}
		if editErr == nil && info.Size() != int64(fullEditedSize) && info.Size() != int64(fullEditedSize+len(tail)) {
			t.Fatalf("attempt %d: edit succeeded with unexpected size %d, want %d (pre-append) or %d (append landed after)", attempt, info.Size(), fullEditedSize, fullEditedSize+len(tail))
		}
		if editErr != nil && info.Size() != int64(len(base)+len(tail)) && info.Size() != int64(len(base)) {
			// A refused edit must leave the file as it was (the
			// append may or may not have landed before the refusal
			// was decided, but nothing may be cut).
			t.Fatalf("attempt %d: refused edit (%v) left size %d, want %d or %d", attempt, editErr, info.Size(), len(base), len(base)+len(tail))
		}
	}
}

// TestFileEditSourceOverCapRefusedIntact pins the plain over-cap
// source case: a file already over the read cap at fstat is refused
// and left byte-identical, even when a shorter new_text would bring
// the truncated buffer under the write cap.
func TestFileEditSourceOverCapRefusedIntact(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	edit := &fileEditTool{roots: []string{dir}}
	p := filepath.Join(dir, "big.txt")
	oldText := strings.Repeat("A", 1000)
	content := oldText + strings.Repeat("b", maxFileRead)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if _, err := edit.Execute(ctx, mustJSON(t, map[string]any{
		"path": p, "old_text": oldText, "new_text": "x",
	})); err == nil {
		t.Fatal("file_edit on over-cap file: expected refusal, got success")
	}
	data, err := os.ReadFile(p)
	if err != nil || string(data) != content {
		t.Fatalf("refused edit changed the file: len %d, err %v", len(data), err)
	}
}

// TestFileEditConcurrentEditsNoLostUpdate (P0 #6): concurrent
// file_edit calls on the same file each read-modify-write the whole
// content; without a per-path lock (or CAS) they read the same base
// and the last rename silently discards every other edit. All edits
// here touch distinct tokens, so with serialization every one must
// succeed and every replacement must be present at the end.
func TestFileEditConcurrentEditsNoLostUpdate(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	edit := &fileEditTool{roots: []string{dir}}
	p := filepath.Join(dir, "shared.txt")
	const n = 16
	var sb strings.Builder
	for i := 0; i < n; i++ {
		sb.WriteString(tokenFor(i))
		sb.WriteString("\n")
	}
	// Padding widens the read-modify-write window so an unlocked
	// implementation reliably overlaps.
	sb.WriteString(strings.Repeat("p", 512*1024))
	if err := os.WriteFile(p, []byte(sb.String()), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	start := make(chan struct{})
	errs := make([]error, n)
	args := make([][]byte, n)
	for i := 0; i < n; i++ {
		args[i] = mustJSON(t, map[string]any{
			"path": p, "old_text": tokenFor(i), "new_text": "DONE-" + tokenFor(i),
		})
	}
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			_, errs[i] = edit.Execute(ctx, args[i])
		}(i)
	}
	close(start)
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("concurrent edit %d: %v", i, err)
		}
	}
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	for i := 0; i < n; i++ {
		if !strings.Contains(string(data), "DONE-"+tokenFor(i)) {
			t.Fatalf("edit %d lost: final file missing DONE-%s (lost update)", i, tokenFor(i))
		}
	}
}

func tokenFor(i int) string {
	return "TOKEN-" + string(rune('A'+i)) + "-UNIQUE"
}

// TestEditContentGuardDetectsExternalChange (P0 #6): the pre-rename
// CAS guard passes on the exact bytes the edit was computed from and
// fails once the file changes underneath it, so an external
// modification between file_edit's read and rename is refused
// instead of overwritten.
func TestEditContentGuardDetectsExternalChange(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	p := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(p, []byte("original"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	guard := editContentGuard(ctx, p, p, []byte("original"))
	if err := guard(); err != nil {
		t.Fatalf("guard on unchanged file: %v, want nil", err)
	}
	if err := os.WriteFile(p, []byte("external change"), 0o600); err != nil {
		t.Fatalf("WriteFile external: %v", err)
	}
	if err := guard(); err == nil {
		t.Fatal("guard after external change: want error, got nil")
	}
	// A same-length in-place change is caught by the hash, not size.
	if err := os.WriteFile(p, []byte("ORIGINAL"), 0o600); err != nil {
		t.Fatalf("WriteFile same-length: %v", err)
	}
	if err := guard(); err == nil {
		t.Fatal("guard after same-length change: want error, got nil")
	}
}

// TestAtomicWriteGuardRefusesChangedTarget (P0 #6): file_write's
// identity guard refuses the rename when the target was created or
// modified after capture, leaving the intervening file intact; an
// unchanged target writes normally.
func TestAtomicWriteGuardRefusesChangedTarget(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f.txt")

	// Absent at capture, created before the rename: refuse.
	absent, err := captureWriteTarget(p)
	if err != nil {
		t.Fatalf("capture absent: %v", err)
	}
	if err := os.WriteFile(p, []byte("someone else"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := atomicWriteFileGuarded(p, []byte("mine"), 0o600, absent.guard(p)); err == nil {
		t.Fatal("guarded write over intervening creation: want error, got nil")
	}
	if data, _ := os.ReadFile(p); string(data) != "someone else" {
		t.Fatalf("refused write clobbered intervening file: %q", data)
	}

	// Present at capture, modified before the rename: refuse.
	present, err := captureWriteTarget(p)
	if err != nil {
		t.Fatalf("capture present: %v", err)
	}
	if err := os.WriteFile(p, []byte("modified elsewhere, longer"), 0o600); err != nil {
		t.Fatalf("WriteFile modify: %v", err)
	}
	if err := atomicWriteFileGuarded(p, []byte("mine"), 0o600, present.guard(p)); err == nil {
		t.Fatal("guarded write over intervening modification: want error, got nil")
	}
	if data, _ := os.ReadFile(p); string(data) != "modified elsewhere, longer" {
		t.Fatalf("refused write clobbered modification: %q", data)
	}

	// Unchanged since capture: write lands.
	stable, err := captureWriteTarget(p)
	if err != nil {
		t.Fatalf("capture stable: %v", err)
	}
	if err := atomicWriteFileGuarded(p, []byte("mine"), 0o600, stable.guard(p)); err != nil {
		t.Fatalf("guarded write on unchanged target: %v", err)
	}
	if data, _ := os.ReadFile(p); string(data) != "mine" {
		t.Fatalf("guarded write content = %q, want %q", data, "mine")
	}
	// No temp files left behind by refused writes.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".orion-") {
			t.Fatalf("temp file left behind: %s", e.Name())
		}
	}
}

// TestVerifyFailureLeavesWrittenFileInPlace (P0 #6): a post-write
// verification failure must never delete the written file — after
// the rename it is the only copy of the new content. The mismatch
// is forced by verifying against a different confined path.
func TestVerifyFailureLeavesWrittenFileInPlace(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(p, []byte("precious"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	other := filepath.Join(dir, "elsewhere.txt")
	if err := verifyWrittenFileKept(p, other); err == nil {
		t.Fatal("verify against wrong confined path: want error, got nil")
	}
	data, err := os.ReadFile(p)
	if err != nil || string(data) != "precious" {
		t.Fatalf("verify failure deleted/changed the file: %q, err %v", data, err)
	}
	if err := verifyWrittenFileKept(p, p); err != nil {
		t.Fatalf("verify against correct confined path: %v, want nil", err)
	}
}

// TestLockFilePathSerializesAndHonoursContext (P0 #6): the same
// path blocks (until ctx is done) while held, a different path is
// independent, and releasing frees the path.
func TestLockFilePathSerializesAndHonoursContext(t *testing.T) {
	ctx := context.Background()
	unlock, err := lockFilePath(ctx, "/tmp/orion-lock-test-a")
	if err != nil {
		t.Fatalf("first lock: %v", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := lockFilePath(cancelled, "/tmp/orion-lock-test-a"); err == nil {
		t.Fatal("second lock on held path with cancelled ctx: want error, got nil")
	}
	unlockOther, err := lockFilePath(ctx, "/tmp/orion-lock-test-b")
	if err != nil {
		t.Fatalf("lock on different path while first held: %v", err)
	}
	unlockOther()
	unlock()
	unlock() // idempotent
	unlockAgain, err := lockFilePath(ctx, "/tmp/orion-lock-test-a")
	if err != nil {
		t.Fatalf("lock after release: %v", err)
	}
	unlockAgain()
}

// TestLockFilePathCancelledContextFreeLockNeverAcquires (P0 #6
// review fix): with ctx already cancelled AND the semaphore free,
// both select cases in lockFilePath are ready and Go picks one at
// random — half the time the cancelled caller acquired the lock
// and (file_write having no ctx re-check after acquiring) could
// proceed to rename. A pre-cancelled ctx must never acquire a
// free lock, and the failed attempt must hand the token back so
// the next caller is not blocked. The loop beats the select
// randomness: pre-fix, 50 free-lock attempts all choosing the
// ctx.Done branch has probability 2^-50.
func TestLockFilePathCancelledContextFreeLockNeverAcquires(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	for i := 0; i < 50; i++ {
		unlock, err := lockFilePath(cancelled, "/tmp/orion-lock-test-cancelled-free")
		if err == nil {
			unlock()
			t.Fatalf("attempt %d: cancelled ctx acquired a free lock, want context.Canceled", i)
		}
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("attempt %d: err = %v, want context.Canceled", i, err)
		}
	}
	// The refused attempts must not have consumed the token: a
	// live caller acquires immediately.
	live, stop := context.WithTimeout(context.Background(), 2*time.Second)
	defer stop()
	unlock, err := lockFilePath(live, "/tmp/orion-lock-test-cancelled-free")
	if err != nil {
		t.Fatalf("lock after cancelled attempts: %v (token not handed back?)", err)
	}
	unlock()

	// End to end: a cancelled file_write/file_edit leaves the file
	// byte-identical.
	dir := t.TempDir()
	p := filepath.Join(dir, "f.txt")
	if err := os.WriteFile(p, []byte("original"), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	write := &fileWriteTool{roots: []string{dir}}
	if _, err := write.Execute(cancelled, mustJSON(t, map[string]any{
		"path": p, "content": "overwritten",
	})); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled file_write: err = %v, want context.Canceled", err)
	}
	edit := &fileEditTool{roots: []string{dir}}
	if _, err := edit.Execute(cancelled, mustJSON(t, map[string]any{
		"path": p, "old_text": "original", "new_text": "edited",
	})); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled file_edit: err = %v, want context.Canceled", err)
	}
	if data, err := os.ReadFile(p); err != nil || string(data) != "original" {
		t.Fatalf("cancelled write/edit changed the file: %q, err %v", data, err)
	}
}
