package subagent

import (
	"context"
	"testing"
	"time"
)

// S3b: MarkFetched marks a task's result as consumed by the parent and
// the flag survives a Manager reload from the same store dir (a restart
// must not hand off a result the parent already saw).
func TestMarkFetchedPersistsAcrossReload(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManagerWithExecutorAndStore(4, func(ctx context.Context, brief string) (string, Usage, error) {
		return "child output", Usage{Tokens: 42}, nil
	}, dir)
	id, err := mgr.Spawn("work", time.Minute)
	if err != nil {
		t.Fatalf("Spawn: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, done := mgr.GetResult(id); done {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("child did not finish")
		}
		time.Sleep(2 * time.Millisecond)
	}
	if mgr.Fetched(id) {
		t.Fatal("Fetched = true before any fetch")
	}
	if !mgr.MarkFetched(id) {
		t.Fatal("MarkFetched = false, want true")
	}
	if mgr.MarkFetched(id) {
		t.Error("second MarkFetched = true, want false (idempotent)")
	}
	// Reload from the same store dir: the fetched flag is persisted.
	reloaded := NewManagerWithStore(4, dir)
	if !reloaded.Fetched(id) {
		t.Errorf("Fetched = false after reload: a restart would hand off a result already shown")
	}
}
