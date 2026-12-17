package memory

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// Locks slice 4 (contract r58 S8 + §5 S8 pairs): Append and Clear
// take the shared filelock flock around read+append+trim+write /
// remove, so daemon + CLI processes cannot lose each other's
// entries or resurrect cleared ones. The external holder below is
// a raw flock on a separate open-file-description — the
// other-process shape (filelock_test.go precedent).

func holdSessionFlock(t *testing.T, l *SessionLog) func() {
	t.Helper()
	f, err := os.OpenFile(l.Path()+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		t.Fatal(err)
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}
}

func TestSessionLogAppendWaitsForFlockAndReadsFresh(t *testing.T) {
	dir := t.TempDir()
	l, err := NewSessionLog(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Append("seed entry"); err != nil {
		t.Fatal(err)
	}
	release := holdSessionFlock(t, l)
	done := make(chan error, 1)
	go func() { done <- l.Append("waiter entry") }()
	select {
	case err := <-done:
		release()
		t.Fatalf("Append completed (err %v) while another process held the flock; want it to wait", err)
	case <-time.After(250 * time.Millisecond):
	}
	// The holder lands its own entry before releasing; the waiter
	// must read fresh under the flock, not a stale pre-lock read.
	holder := "## 2026-12-17 00:00:00 UTC\nholder entry\n"
	seed, err := os.ReadFile(l.Path())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(l.Path(), append(seed, []byte("\n"+holder)...), 0o600); err != nil {
		t.Fatal(err)
	}
	release()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Append after flock release: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Append did not complete after flock release")
	}
	got, err := l.Read()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"seed entry", "holder entry", "waiter entry"} {
		if !strings.Contains(got, want) {
			t.Errorf("log lost %q:\n%s", want, got)
		}
	}
}

func TestSessionLogClearWaitsForFlock(t *testing.T) {
	l, err := NewSessionLog(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Append("to be cleared"); err != nil {
		t.Fatal(err)
	}
	release := holdSessionFlock(t, l)
	done := make(chan error, 1)
	go func() { done <- l.Clear() }()
	select {
	case err := <-done:
		release()
		t.Fatalf("Clear completed (err %v) while another process held the flock; want it to wait", err)
	case <-time.After(250 * time.Millisecond):
	}
	if _, err := os.Stat(l.Path()); err != nil {
		release()
		t.Fatalf("file removed while flock held: %v", err)
	}
	release()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Clear after flock release: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Clear did not complete after flock release")
	}
	if _, err := os.Stat(l.Path()); !os.IsNotExist(err) {
		t.Fatalf("file should be gone after Clear, stat err %v", err)
	}
	// Lock file is never deleted (flock identity), 0600.
	info, err := os.Stat(l.Path() + ".lock")
	if err != nil {
		t.Fatalf("lock file gone after Clear: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("lock file mode = %o, want 600", info.Mode().Perm())
	}
	if err := l.Append("fresh after clear"); err != nil {
		t.Fatalf("Append after Clear: %v", err)
	}
}

func TestSessionLogConcurrentAppendsTwoInstancesTrimKeepsNewest(t *testing.T) {
	dir := t.TempDir()
	a, err := NewSessionLog(dir)
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewSessionLog(dir)
	if err != nil {
		t.Fatal(err)
	}
	// Prefill near the cap so concurrent appends force trimming.
	old := strings.Repeat("o", 900)
	for i := 0; i < 60; i++ {
		if err := a.Append(fmt.Sprintf("old %03d %s", i, old)); err != nil {
			t.Fatal(err)
		}
	}
	const per = 20
	var wg sync.WaitGroup
	errs := make(chan error, 2*per)
	for i := 0; i < per; i++ {
		for _, inst := range []struct {
			l   *SessionLog
			tag string
		}{{a, "alpha"}, {b, "beta"}} {
			wg.Add(1)
			go func(l *SessionLog, tag string, i int) {
				defer wg.Done()
				errs <- l.Append(fmt.Sprintf("new-%s-%02d %s", tag, i, strings.Repeat("n", 400)))
			}(inst.l, inst.tag, i)
		}
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent Append: %v", err)
		}
	}
	got, err := a.Read()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) > MaxSessionMemoryBytes {
		t.Errorf("log size %d exceeds cap %d", len(got), MaxSessionMemoryBytes)
	}
	for i := 0; i < per; i++ {
		for _, tag := range []string{"alpha", "beta"} {
			if want := fmt.Sprintf("new-%s-%02d", tag, i); !strings.Contains(got, want) {
				t.Errorf("concurrent appends lost %q", want)
			}
		}
	}
	if strings.Contains(got, "old 000") {
		t.Error("cap trim kept the oldest entry; want oldest trimmed first")
	}
}
