package messaging

import (
	"encoding/json"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Locks slice 7b (contract r58 S3, §5 S3 pairs): persisted setters
// rebase per-field onto fresh disk state under flock and AddUsage
// delta-adds, so a stale instance cannot erase a concurrent field
// or undercount usage, and a setter whose persist fails not-landed
// rolls back in memory.

func diskSessions(t *testing.T, path string) map[int64]*Session {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read sessions file: %v", err)
	}
	var p persistedSessions
	if err := json.Unmarshal(data, &p); err != nil {
		t.Fatalf("parse sessions file %q: %v", data, err)
	}
	return p.Sessions
}

// Negative (§5 S3 field race): A SetTitle, stale B SetFooter —
// both persist, and B's memory refreshes to the merged state.
func TestSessionStoreRebaseFieldRaceTitleFooter(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sessions.json")
	a := NewSessionStore(path, true)
	b := NewSessionStore(path, true) // stale: loaded before A's write
	if err := a.SetTitle(42, "from-a"); err != nil {
		t.Fatal(err)
	}
	if err := b.SetFooter(42, false); err != nil {
		t.Fatal(err)
	}
	got := diskSessions(t, path)[42]
	if got == nil || got.Title != "from-a" || got.FooterEnabled {
		t.Fatalf("field race lost a write: %+v", got)
	}
	if sess := b.Get(42); sess.Title != "from-a" || sess.FooterEnabled {
		t.Fatalf("stale instance not refreshed from merged state: %+v", sess)
	}
}

// Negative (§5 S3): AddUsage deltas from stale instances sum.
func TestSessionStoreRebaseAddUsageDeltasSum(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sessions.json")
	a := NewSessionStore(path, true)
	b := NewSessionStore(path, true)
	if err := a.AddUsage(42, 100); err != nil {
		t.Fatal(err)
	}
	if err := b.AddUsage(42, 50); err != nil {
		t.Fatal(err)
	}
	got := diskSessions(t, path)[42]
	if got == nil || got.TotalTokens != 150 || got.Turns != 2 {
		t.Fatalf("usage deltas did not sum: %+v, want 150 tokens/2 turns", got)
	}
	if sess := b.Get(42); sess.TotalTokens != 150 || sess.Turns != 2 {
		t.Fatalf("stale instance usage not refreshed: %+v", sess)
	}
}

// Negative: SetPaused/SetBusyMode/SetVoiceReply each rebase
// per-field against a concurrent title.
func TestSessionStoreRebasePerFieldSetters(t *testing.T) {
	cases := []struct {
		name  string
		apply func(b *SessionStore) error
		check func(t *testing.T, b *SessionStore, got *Session)
	}{
		{"paused", func(b *SessionStore) error { return b.SetPaused(42, true) },
			func(t *testing.T, b *SessionStore, got *Session) {
				if !got.Paused || !b.IsPaused(42) {
					t.Fatalf("paused lost: disk %+v", got)
				}
			}},
		{"busy", func(b *SessionStore) error { return b.SetBusyMode(42, BusyModeSteer) },
			func(t *testing.T, b *SessionStore, got *Session) {
				if got.BusyMode != BusyModeSteer.String() || b.BusyMode(42) != BusyModeSteer {
					t.Fatalf("busy mode lost: disk %+v", got)
				}
			}},
		{"voice", func(b *SessionStore) error { return b.SetVoiceReply(42, true) },
			func(t *testing.T, b *SessionStore, got *Session) {
				if !got.VoiceReply || !b.VoiceReply(42) {
					t.Fatalf("voice reply lost: disk %+v", got)
				}
			}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "sessions.json")
			a := NewSessionStore(path, true)
			b := NewSessionStore(path, true)
			if err := a.SetTitle(42, "from-a"); err != nil {
				t.Fatal(err)
			}
			if err := tc.apply(b); err != nil {
				t.Fatal(err)
			}
			got := diskSessions(t, path)[42]
			if got == nil || got.Title != "from-a" {
				t.Fatalf("concurrent title erased by %s: %+v", tc.name, got)
			}
			tc.check(t, b, got)
		})
	}
}

// Negative: a setter waits for an external flock holder, then
// reads fresh — the holder's title survives alongside the waiter's.
func TestSessionStoreRebaseWaitsForFlockAndReadsFresh(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sessions.json")
	s := NewSessionStore(path, true)
	if err := s.SetTitle(42, "seed"); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		t.Fatal(err)
	}
	release := func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}
	done := make(chan error, 1)
	go func() { done <- s.SetFooter(42, false) }()
	select {
	case err := <-done:
		release()
		t.Fatalf("SetFooter completed (err %v) while another process held the flock; want it to wait", err)
	case <-time.After(250 * time.Millisecond):
	}
	holder := []byte("{\"version\":1,\"paused\":false,\"sessions\":{\"42\":{\"chat_id\":42,\"title\":\"holder\",\"footer_enabled\":true}}}\n")
	if err := os.WriteFile(path, holder, 0o600); err != nil {
		release()
		t.Fatal(err)
	}
	release()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("SetFooter after flock release: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("SetFooter did not complete after flock release")
	}
	got := diskSessions(t, path)[42]
	if got == nil || got.Title != "holder" || got.FooterEnabled {
		t.Fatalf("holder state lost after flock wait: %+v", got)
	}
}

// Negative: corrupt file after open — next setter refuses, file
// byte-identical, in-memory kept; healing + explicit retry lands.
func TestSessionStoreRebaseCorruptReloadRefuses(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sessions.json")
	s := NewSessionStore(path, true)
	if err := s.SetTitle(42, "seed"); err != nil {
		t.Fatal(err)
	}
	seed, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	corrupt := []byte("{not json")
	if err := os.WriteFile(path, corrupt, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.SetFooter(42, false); err == nil {
		t.Fatal("SetFooter on corrupt reload: want error, got nil")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(corrupt) {
		t.Fatalf("corrupt file overwritten:\n got %q\nwant %q", got, corrupt)
	}
	if sess := s.Get(42); sess.Title != "seed" || !sess.FooterEnabled {
		t.Fatalf("in-memory state changed on corrupt refuse: %+v", sess)
	}
	if err := os.WriteFile(path, seed, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.SetFooter(42, false); err != nil {
		t.Fatalf("explicit retry after heal: %v", err)
	}
	disk := diskSessions(t, path)[42]
	if disk == nil || disk.Title != "seed" || disk.FooterEnabled {
		t.Fatalf("retry after heal did not land exactly: %+v", disk)
	}
}

// Negative (§5 S3 save-failure): a setter/AddUsage whose persist
// fails not-landed rolls back in memory; explicit retry after
// heal lands exactly once (no double-counted usage).
func TestSessionStoreRebaseSaveFailureRollsBack(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sessions.json")
	s := NewSessionStore(path, true)
	if err := s.SetTitle(42, "seed"); err != nil {
		t.Fatal(err)
	}
	if err := s.AddUsage(42, 100); err != nil {
		t.Fatal(err)
	}
	seed, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTitle(42, "unpersisted"); err == nil {
		t.Fatal("SetTitle with unwritable target: want error, got nil")
	}
	if err := s.AddUsage(42, 50); err == nil {
		t.Fatal("AddUsage with unwritable target: want error, got nil")
	}
	if sess := s.Get(42); sess.Title != "seed" || sess.TotalTokens != 100 || sess.Turns != 1 {
		t.Fatalf("unpersisted op took effect in memory: %+v", sess)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, seed, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTitle(42, "unpersisted"); err != nil {
		t.Fatalf("explicit retry after heal: %v", err)
	}
	if err := s.AddUsage(42, 50); err != nil {
		t.Fatalf("explicit AddUsage retry after heal: %v", err)
	}
	disk := diskSessions(t, path)[42]
	if disk == nil || disk.Title != "unpersisted" || disk.TotalTokens != 150 || disk.Turns != 2 {
		t.Fatalf("retry after heal did not land exactly once: %+v", disk)
	}
}

// Negative: memory-only state (LastUserInput/UndoStack, /retry
// and /undo) and memory-only chats survive a refresh from fresh
// disk state, and a memory-only chat is not written to disk by
// another chat's setter.
func TestSessionStoreRebaseMemoryOnlyOverlayPreserved(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sessions.json")
	a := NewSessionStore(path, true)
	b := NewSessionStore(path, true)
	b.SetLastInput(42, "retry-me")
	b.PushUndo(42, "undone")
	b.Get(99) // memory-only chat, defaults
	if err := a.SetTitle(42, "from-a"); err != nil {
		t.Fatal(err)
	}
	if err := b.SetFooter(42, false); err != nil {
		t.Fatal(err)
	}
	sess := b.Get(42)
	if sess.Title != "from-a" || sess.LastUserInput != "retry-me" ||
		len(sess.UndoStack) != 1 || sess.UndoStack[0] != "undone" {
		t.Fatalf("memory-only overlay lost on refresh: %+v", sess)
	}
	if _, ok := diskSessions(t, path)[99]; ok {
		t.Fatal("memory-only chat 99 written to disk by another chat's setter")
	}
	if got := b.Get(99); !got.FooterEnabled {
		t.Fatalf("memory-only chat lost from memory: %+v", got)
	}
}

// Negative: stale Save rebase-writes fresh state — it cannot
// erase a concurrent title (and still creates a missing file,
// the pinned SaveCreatesFile guarantee).
func TestSessionStoreRebaseStaleSaveKeepsConcurrent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sessions.json")
	a := NewSessionStore(path, true)
	b := NewSessionStore(path, true)
	if err := a.SetTitle(42, "from-a"); err != nil {
		t.Fatal(err)
	}
	if err := b.Save(); err != nil {
		t.Fatal(err)
	}
	if got := diskSessions(t, path)[42]; got == nil || got.Title != "from-a" {
		t.Fatalf("stale Save erased concurrent title: %+v", got)
	}
}

// Negative: lock file is created 0600 beside sessions.json and
// never deleted by ops.
func TestSessionStoreRebaseLockFileHygiene(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sessions.json")
	s := NewSessionStore(path, true)
	if err := s.SetTitle(42, "x"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path + ".lock")
	if err != nil {
		t.Fatalf("lock file missing after op: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("lock file mode %o, want 600", info.Mode().Perm())
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path + ".lock"); err != nil {
		t.Fatalf("lock file deleted by op: %v", err)
	}
}

// Innocent: missing file — first setter creates it 0600 and the
// session survives reopen; empty-path store stays in-memory.
func TestSessionStoreRebaseMissingFileAndInMemoryInnocent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sessions.json")
	s := NewSessionStore(path, true)
	if err := s.SetTitle(42, "hello"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("sessions file mode %o, want 600", info.Mode().Perm())
	}
	if got := NewSessionStore(path, true).Get(42); got.Title != "hello" {
		t.Fatalf("reopened title = %q, want hello", got.Title)
	}
	mem := NewSessionStore("", true)
	if err := mem.SetTitle(1, "mem"); err != nil {
		t.Fatal(err)
	}
	if err := mem.AddUsage(1, 10); err != nil {
		t.Fatal(err)
	}
	if err := mem.Save(); err != nil {
		t.Fatal(err)
	}
	if sess := mem.Get(1); sess.Title != "mem" || sess.TotalTokens != 10 || sess.Turns != 1 {
		t.Fatalf("in-memory-only store changed: %+v", sess)
	}
}
