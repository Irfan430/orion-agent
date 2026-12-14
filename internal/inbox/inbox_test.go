package inbox

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestAppendDedupeOrderAndReload(t *testing.T) {
	dir := t.TempDir()
	s := New(dir, 7429947930)
	ok, err := s.Append(Item{UpdateID: 10, Text: "first"})
	if err != nil || !ok {
		t.Fatalf("Append 10: ok=%v err=%v", ok, err)
	}
	if ok, err := s.Append(Item{UpdateID: 10, Text: "first again"}); err != nil || ok {
		t.Fatalf("duplicate Append must be a no-op: ok=%v err=%v", ok, err)
	}
	if ok, err := s.Append(Item{UpdateID: 11, Text: "second"}); err != nil || !ok {
		t.Fatalf("Append 11: ok=%v err=%v", ok, err)
	}
	// A fresh Store (crash-restart) reads the same durable file.
	items, err := New(dir, 7429947930).Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].UpdateID != 10 || items[1].UpdateID != 11 {
		t.Fatalf("Load = %+v", items)
	}
	if items[0].Status != StatusQueued || items[0].Kind != KindText || items[0].ReceivedAt.IsZero() {
		t.Fatalf("defaults not applied: %+v", items[0])
	}
	it, ok, err := s.Next()
	if err != nil || !ok || it.UpdateID != 10 {
		t.Fatalf("Next = %+v ok=%v err=%v", it, ok, err)
	}
	if n, err := s.Pending(); err != nil || n != 2 {
		t.Fatalf("Pending = %d err=%v", n, err)
	}
}

func TestStatusTransitionsAndNext(t *testing.T) {
	dir := t.TempDir()
	s := New(dir, 1)
	for _, id := range []int64{1, 2} {
		if ok, err := s.Append(Item{UpdateID: id, Text: "x"}); err != nil || !ok {
			t.Fatalf("Append %d: ok=%v err=%v", id, ok, err)
		}
	}
	if ok, err := s.SetStatus(1, StatusRunning); err != nil || !ok {
		t.Fatalf("SetStatus running: ok=%v err=%v", ok, err)
	}
	it, ok, err := s.Next()
	if err != nil || !ok || it.UpdateID != 2 {
		t.Fatalf("Next should skip the running row: %+v ok=%v err=%v", it, ok, err)
	}
	if ok, err := s.SetStatus(1, StatusDone); err != nil || !ok {
		t.Fatalf("SetStatus done: ok=%v err=%v", ok, err)
	}
	if ok, err := s.SetStatus(999, StatusDone); err != nil || ok {
		t.Fatalf("unknown id must be a no-op: ok=%v err=%v", ok, err)
	}
	if n, err := s.Pending(); err != nil || n != 1 {
		t.Fatalf("Pending = %d err=%v, want 1 (queued only)", n, err)
	}
	// Done row remains as history until Prune.
	items, _ := s.Load()
	if len(items) != 2 {
		t.Fatalf("done row dropped early: %+v", items)
	}
	removed, err := s.Prune(0)
	if err != nil || removed != 1 {
		t.Fatalf("Prune removed=%d err=%v", removed, err)
	}
	items, _ = s.Load()
	if len(items) != 1 || items[0].UpdateID != 2 {
		t.Fatalf("after Prune = %+v", items)
	}
}

func TestMediaReferenceRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := New(dir, 7)
	m := &Media{Kind: "photo", FileID: "AgACAg", FileUniqueID: "u1", Caption: "এটা দেখো", MessageID: 55}
	if ok, err := s.Append(Item{UpdateID: 100, Kind: KindMedia, Media: m}); err != nil || !ok {
		t.Fatalf("Append media: ok=%v err=%v", ok, err)
	}
	items, err := s.Load()
	if err != nil || len(items) != 1 {
		t.Fatalf("Load = %+v err=%v", items, err)
	}
	got := items[0]
	if got.Kind != KindMedia || got.Media == nil || got.Media.FileID != "AgACAg" ||
		got.Media.Caption != "এটা দেখো" || got.Media.MessageID != 55 {
		t.Fatalf("media reference lost: %+v", got)
	}
}

func TestCorruptInboxFailsClosed(t *testing.T) {
	dir := t.TempDir()
	s := New(dir, 3)
	if ok, err := s.Append(Item{UpdateID: 1, Text: "keep me"}); err != nil || !ok {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.path(), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load(); err == nil {
		t.Fatal("Load on a corrupt inbox must error")
	}
	if ok, err := s.Append(Item{UpdateID: 2, Text: "new"}); err == nil || ok {
		t.Fatalf("Append on a corrupt inbox must fail, not overwrite: ok=%v err=%v", ok, err)
	}
	if b, _ := os.ReadFile(s.path()); string(b) != "{not json" {
		t.Fatalf("corrupt bytes were overwritten: %q", b)
	}
}

func TestFileIsPrivateAndNoTempLeftovers(t *testing.T) {
	dir := t.TempDir()
	s := New(dir, 9)
	if _, err := s.Append(Item{UpdateID: 5, Text: "secret note"}); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(s.path())
	if err != nil {
		t.Fatal(err)
	}
	if perm := st.Mode().Perm(); perm != 0o600 {
		t.Errorf("inbox.json mode = %o, want 600", perm)
	}
	entries, err := os.ReadDir(filepath.Dir(s.path()))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if filepath.Ext(e.Name()) == ".tmp" {
			t.Errorf("leftover temp file %s", e.Name())
		}
	}
}

func TestConcurrentAppendsAreSerialised(t *testing.T) {
	dir := t.TempDir()
	s := New(dir, 12)
	done := make(chan error, 20)
	base := time.Now()
	for i := 0; i < 20; i++ {
		go func(i int) {
			_, err := s.Append(Item{UpdateID: int64(1000 + i), Text: "m"})
			done <- err
		}(i)
	}
	for i := 0; i < 20; i++ {
		if err := <-done; err != nil {
			t.Fatalf("Append error: %v", err)
		}
	}
	items, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 20 {
		t.Fatalf("lost appends under concurrency: %d/20 (took %s)", len(items), time.Since(base))
	}
}

// S2 fix round 1 (P3, Muse #1 review): Prune must never drop a live
// (queued / running) row — a queued message still waiting for its turn
// is exactly the crash-recovery data the inbox exists for. max bounds
// the finished (done) history only.
func TestPruneKeepsLiveRows(t *testing.T) {
	s := New(t.TempDir(), 12)
	for i := 0; i < 6; i++ {
		if _, err := s.Append(Item{UpdateID: int64(100 + i), Text: "live"}); err != nil {
			t.Fatalf("Append: %v", err)
		}
	}
	// One running row, three done rows.
	if _, err := s.SetStatus(100, StatusRunning); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 3; i++ {
		if _, err := s.SetStatus(int64(100+i), StatusDone); err != nil {
			t.Fatal(err)
		}
	}
	// max=1 keeps at most one DONE row; the two live rows stay.
	removed, err := s.Prune(1)
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if removed != 2 {
		t.Errorf("Prune(1) removed %d, want 2 done rows", removed)
	}
	items, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	live := 0
	for _, it := range items {
		if it.Status == StatusQueued || it.Status == StatusRunning {
			live++
		}
	}
	if live != 3 {
		t.Errorf("live rows after Prune = %d (%+v), want 3 (queued/running never dropped)", live, items)
	}
	// And with max <= 0 every done row goes, live rows still stay.
	if _, err := s.Prune(0); err != nil {
		t.Fatal(err)
	}
	items, _ = s.Load()
	for _, it := range items {
		if it.Status == StatusDone {
			t.Errorf("done row survived Prune(0): %+v", it)
		}
	}
	if len(items) != 3 {
		t.Errorf("rows after Prune(0) = %d (%+v), want the 3 live rows", len(items), items)
	}
}
