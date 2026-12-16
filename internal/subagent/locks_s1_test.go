package subagent

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Locks P0 slice 1 (contract §2.2, §5 S7 corrupt pair): a corrupt
// or version≠1 subagent-state.json at construction still starts
// an empty in-memory registry (spawns work), but persistSnapshot
// refuses for the Manager's lifetime and the file stays
// byte-identical instead of being overwritten by the empty
// snapshot.

func TestLocksS1SubagentCorruptRefusesPersist(t *testing.T) {
	for _, seed := range []string{"{not json", `{"version":99,"tasks":[]}`} {
		dir := t.TempDir()
		path := filepath.Join(dir, subagentStateFileName)
		if err := os.WriteFile(path, []byte(seed), 0o600); err != nil {
			t.Fatalf("seed: %v", err)
		}
		m := NewManagerWithExecutorAndStore(4, func(ctx context.Context, brief string) (string, Usage, error) {
			return "ok", Usage{Tokens: 1}, nil
		}, dir)
		if got := len(m.List()); got != 0 {
			t.Fatalf("seed %q: List() = %d, want 0 (empty registry)", seed, got)
		}
		id, err := m.Spawn("after corrupt", time.Minute)
		if err != nil {
			t.Fatalf("seed %q: Spawn: %v", seed, err)
		}
		if _, err := m.Wait(context.Background(), id); err != nil {
			t.Fatalf("seed %q: Wait: %v", seed, err)
		}
		m.Shutdown()
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read back: %v", err)
		}
		if string(got) != seed {
			t.Fatalf("corrupt subagent-state.json overwritten:\n got %q\nwant %q", got, seed)
		}
	}
}

// Innocent: on a healthy/missing file a spawn still persists and
// a reopened Manager recovers the finished task.
func TestLocksS1SubagentInnocentPersistRecovers(t *testing.T) {
	dir := t.TempDir()
	exec := func(ctx context.Context, brief string) (string, Usage, error) {
		return "ok", Usage{Tokens: 3}, nil
	}
	m := NewManagerWithExecutorAndStore(4, exec, dir)
	id, err := m.Spawn("brief", time.Minute)
	if err != nil {
		t.Fatalf("Spawn: %v", err)
	}
	if _, err := m.Wait(context.Background(), id); err != nil {
		t.Fatalf("Wait: %v", err)
	}
	m.Shutdown()
	m2 := NewManagerWithExecutorAndStore(4, exec, dir)
	defer m2.Shutdown()
	if got := len(m2.List()); got != 1 {
		t.Fatalf("recovered List() = %d, want 1", got)
	}
}
