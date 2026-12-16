package backup

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Locks slice 3 (contract r58 §2 backup requirement + §5 Backup
// pairs): Snapshot skips *.lock and .*.tmp, Restore skips every
// *.lock, and pending-cards.json + .key move as a pair — both or
// neither, live .key never replaced.

func locksWrite(t *testing.T, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func locksSnapshotPaths(t *testing.T, snap string) map[string]bool {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(snap, manifestFileName))
	if err != nil {
		t.Fatal(err)
	}
	var man manifest
	if err := json.Unmarshal(data, &man); err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, f := range man.Files {
		out[f.Path] = true
	}
	return out
}

// locksCraftSnapshot builds a snapshot dir by hand (manifest +
// files with correct hashes), the shape an old/other-version
// Snapshot could have produced.
func locksCraftSnapshot(t *testing.T, files map[string]string) string {
	t.Helper()
	snap := t.TempDir()
	man := manifest{Version: manifestVersion, CreatedAt: time.Now(), Quiesced: false, Consistency: liveSnapshotNote}
	for rel, content := range files {
		locksWrite(t, snap, rel, content)
		sum := sha256.Sum256([]byte(content))
		man.Files = append(man.Files, manifestFile{
			Path: rel, Size: int64(len(content)),
			SHA256: hex.EncodeToString(sum[:]), Mode: 0o600,
		})
	}
	data, err := json.MarshalIndent(man, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(snap, manifestFileName), data, 0o600); err != nil {
		t.Fatal(err)
	}
	return snap
}

func locksRead(t *testing.T, dir, rel string) (string, bool) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if os.IsNotExist(err) {
		return "", false
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(data), true
}

func TestSnapshotSkipsLockAndTmpFiles(t *testing.T) {
	data := t.TempDir()
	locksWrite(t, data, "memory.json", `{"facts":{}}`)
	locksWrite(t, data, "memory.json.lock", "")
	locksWrite(t, data, "oriond.lock", "")
	locksWrite(t, data, "chats/1/memory.json.lock", "")
	locksWrite(t, data, ".memory-123.tmp", "partial")
	locksWrite(t, data, "chats/1/.session-memory-9.tmp", "partial")
	locksWrite(t, data, "notes.tmp", "innocent: not a dotfile temp")

	snap, err := Snapshot(data, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	paths := locksSnapshotPaths(t, snap)
	for _, skipped := range []string{
		"memory.json.lock", "oriond.lock", "chats/1/memory.json.lock",
		".memory-123.tmp", "chats/1/.session-memory-9.tmp",
	} {
		if paths[skipped] {
			t.Errorf("snapshot contains %q, want skipped", skipped)
		}
		if _, err := os.Stat(filepath.Join(snap, filepath.FromSlash(skipped))); !os.IsNotExist(err) {
			t.Errorf("snapshot dir contains file %q, want absent", skipped)
		}
	}
	for _, kept := range []string{"memory.json", "notes.tmp"} {
		if !paths[kept] {
			t.Errorf("snapshot missing innocent %q", kept)
		}
	}
}

func TestSnapshotPendingCardsPairBothOrNeither(t *testing.T) {
	cases := []struct {
		name       string
		cards, key bool
		wantPair   bool
	}{
		{"both present", true, true, true},
		{"cards only", true, false, false},
		{"key only", false, true, false},
		{"neither", false, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := t.TempDir()
			locksWrite(t, data, "memory.json", `{}`)
			if tc.cards {
				locksWrite(t, data, "pending-cards.json", `{"cards":[]}`)
			}
			if tc.key {
				locksWrite(t, data, "pending-cards.json.key", "abcd\n")
			}
			snap, err := Snapshot(data, t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			paths := locksSnapshotPaths(t, snap)
			if paths["pending-cards.json"] != tc.wantPair || paths["pending-cards.json.key"] != tc.wantPair {
				t.Errorf("pair in snapshot = cards:%v key:%v, want both %v",
					paths["pending-cards.json"], paths["pending-cards.json.key"], tc.wantPair)
			}
			if !paths["memory.json"] {
				t.Error("snapshot missing innocent memory.json")
			}
		})
	}
}

func TestRestoreSkipsEveryLockFile(t *testing.T) {
	snap := locksCraftSnapshot(t, map[string]string{
		"memory.json":              `{"facts":{"a":"b"}}`,
		"memory.json.lock":         "snapshot lock",
		"oriond.lock":              "snapshot instance lock",
		"chats/1/memory.json.lock": "nested snapshot lock",
	})
	data := t.TempDir()
	locksWrite(t, data, "memory.json.lock", "live lock")
	locksWrite(t, data, "oriond.lock", "live instance lock")

	if err := Restore(snap, data); err != nil {
		t.Fatal(err)
	}
	if got, _ := locksRead(t, data, "memory.json"); got != `{"facts":{"a":"b"}}` {
		t.Errorf("memory.json = %q, want restored", got)
	}
	if got, _ := locksRead(t, data, "memory.json.lock"); got != "live lock" {
		t.Errorf("memory.json.lock = %q, want live lock untouched", got)
	}
	if got, _ := locksRead(t, data, "oriond.lock"); got != "live instance lock" {
		t.Errorf("oriond.lock = %q, want live lock untouched", got)
	}
	if _, ok := locksRead(t, data, "chats/1/memory.json.lock"); ok {
		t.Error("nested lock file restored, want skipped")
	}
}

func TestRestorePendingCardsPair(t *testing.T) {
	pair := map[string]string{
		"memory.json":            `{}`,
		"pending-cards.json":     `{"cards":["snap"]}`,
		"pending-cards.json.key": "snapkey\n",
	}
	t.Run("live key present: neither restored", func(t *testing.T) {
		data := t.TempDir()
		locksWrite(t, data, "pending-cards.json", `{"cards":["live"]}`)
		locksWrite(t, data, "pending-cards.json.key", "livekey\n")
		if err := Restore(locksCraftSnapshot(t, pair), data); err != nil {
			t.Fatal(err)
		}
		if got, _ := locksRead(t, data, "pending-cards.json.key"); got != "livekey\n" {
			t.Errorf("live .key replaced: %q", got)
		}
		if got, _ := locksRead(t, data, "pending-cards.json"); got != `{"cards":["live"]}` {
			t.Errorf("cards restored without key pair: %q", got)
		}
	})
	t.Run("no live key: both restored", func(t *testing.T) {
		data := t.TempDir()
		if err := Restore(locksCraftSnapshot(t, pair), data); err != nil {
			t.Fatal(err)
		}
		if got, _ := locksRead(t, data, "pending-cards.json.key"); got != "snapkey\n" {
			t.Errorf(".key = %q, want restored", got)
		}
		if got, _ := locksRead(t, data, "pending-cards.json"); got != `{"cards":["snap"]}` {
			t.Errorf("cards = %q, want restored", got)
		}
	})
	t.Run("lone cards in manifest: skipped", func(t *testing.T) {
		data := t.TempDir()
		snap := locksCraftSnapshot(t, map[string]string{
			"pending-cards.json": `{"cards":["snap"]}`,
		})
		if err := Restore(snap, data); err != nil {
			t.Fatal(err)
		}
		if _, ok := locksRead(t, data, "pending-cards.json"); ok {
			t.Error("lone pending-cards.json restored, want skipped")
		}
	})
	t.Run("lone key in manifest: skipped, live untouched", func(t *testing.T) {
		data := t.TempDir()
		locksWrite(t, data, "pending-cards.json.key", "livekey\n")
		snap := locksCraftSnapshot(t, map[string]string{
			"pending-cards.json.key": "snapkey\n",
		})
		if err := Restore(snap, data); err != nil {
			t.Fatal(err)
		}
		if got, _ := locksRead(t, data, "pending-cards.json.key"); got != "livekey\n" {
			t.Errorf("live .key replaced by lone snapshot key: %q", got)
		}
	})
}

// Manifest path aliases (review P2-1): policy decisions must use
// the same canonical path filepath.Join will write to. An alias
// entry must not bypass the .lock / pending-cards skip set.
func TestRestoreManifestPathAliasesCannotBypassSkip(t *testing.T) {
	t.Run("alias key does not replace live key", func(t *testing.T) {
		data := t.TempDir()
		locksWrite(t, data, "pending-cards.json", `{"cards":["live"]}`)
		locksWrite(t, data, "pending-cards.json.key", "livekey\n")
		snap := locksCraftSnapshot(t, map[string]string{
			"memory.json":              `{}`,
			"pending-cards.json":       `{"cards":["snap"]}`,
			"./pending-cards.json.key": "snapkey\n",
		})
		if err := Restore(snap, data); err != nil {
			t.Fatal(err)
		}
		if got, _ := locksRead(t, data, "pending-cards.json.key"); got != "livekey\n" {
			t.Errorf("live .key replaced via alias: %q", got)
		}
		if got, _ := locksRead(t, data, "pending-cards.json"); got != `{"cards":["live"]}` {
			t.Errorf("cards restored over live pair via alias key: %q", got)
		}
		if got, _ := locksRead(t, data, "memory.json"); got != `{}` {
			t.Errorf("innocent memory.json not restored: %q", got)
		}
	})
	t.Run("alias lock does not replace live lock", func(t *testing.T) {
		data := t.TempDir()
		locksWrite(t, data, "oriond.lock", "live instance lock")
		snap := locksCraftSnapshot(t, map[string]string{
			"memory.json":                `{}`,
			"oriond.lock/":               "snapshot instance lock",
			"chats/./1/memory.json.lock": "nested snapshot lock",
		})
		if err := Restore(snap, data); err != nil {
			t.Fatal(err)
		}
		if got, _ := locksRead(t, data, "oriond.lock"); got != "live instance lock" {
			t.Errorf("live oriond.lock replaced via alias: %q", got)
		}
		if _, ok := locksRead(t, data, "chats/1/memory.json.lock"); ok {
			t.Error("nested alias lock restored, want skipped")
		}
		if got, _ := locksRead(t, data, "memory.json"); got != `{}` {
			t.Errorf("innocent memory.json not restored: %q", got)
		}
	})
	t.Run("alias lone cards skipped", func(t *testing.T) {
		data := t.TempDir()
		snap := locksCraftSnapshot(t, map[string]string{
			"pending-cards.json/.": `{"cards":["snap"]}`,
		})
		if err := Restore(snap, data); err != nil {
			t.Fatal(err)
		}
		if _, ok := locksRead(t, data, "pending-cards.json"); ok {
			t.Error("lone alias pending-cards.json restored, want skipped")
		}
	})
	t.Run("alias pair with no live key restores both", func(t *testing.T) {
		data := t.TempDir()
		snap := locksCraftSnapshot(t, map[string]string{
			"./pending-cards.json":     `{"cards":["snap"]}`,
			"pending-cards.json.key/.": "snapkey\n",
		})
		if err := Restore(snap, data); err != nil {
			t.Fatal(err)
		}
		if got, _ := locksRead(t, data, "pending-cards.json"); got != `{"cards":["snap"]}` {
			t.Errorf("cards = %q, want restored", got)
		}
		if got, _ := locksRead(t, data, "pending-cards.json.key"); got != "snapkey\n" {
			t.Errorf(".key = %q, want restored", got)
		}
	})
	t.Run("innocent alias paths restore", func(t *testing.T) {
		data := t.TempDir()
		snap := locksCraftSnapshot(t, map[string]string{
			"./memory.json":       `{"facts":{}}`,
			"chats//1/notes.json": `{"n":1}`,
			"notes..txt":          "dotdot substring, not an element",
		})
		if err := Restore(snap, data); err != nil {
			t.Fatal(err)
		}
		for rel, want := range map[string]string{
			"memory.json": `{"facts":{}}`, "chats/1/notes.json": `{"n":1}`,
			"notes..txt": "dotdot substring, not an element",
		} {
			if got, _ := locksRead(t, data, rel); got != want {
				t.Errorf("%s = %q, want %q", rel, got, want)
			}
		}
	})
	t.Run("escape and dot entries still refused", func(t *testing.T) {
		for _, p := range []string{"a/../../evil.txt", "../evil.txt", ".", "./"} {
			snap := t.TempDir()
			man := manifest{Version: manifestVersion, CreatedAt: time.Now(),
				Files: []manifestFile{{Path: p, Size: 1, SHA256: "x", Mode: 0o600}}}
			raw, err := json.Marshal(man)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(snap, manifestFileName), raw, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := Restore(snap, t.TempDir()); err == nil {
				t.Errorf("manifest path %q restored, want refused", p)
			}
		}
	})
}

// Snapshot pair presence must match what the walk copies: a
// symlinked half is skipped by the walk, so it counts as absent
// (P3-3) — otherwise the regular half snapshots alone.
func TestSnapshotPendingCardsPairSymlinkHalf(t *testing.T) {
	for _, tc := range []struct{ name, link, regular string }{
		{"cards symlink, key regular", "pending-cards.json", "pending-cards.json.key"},
		{"key symlink, cards regular", "pending-cards.json.key", "pending-cards.json"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := t.TempDir()
			locksWrite(t, data, "memory.json", `{}`)
			locksWrite(t, data, "real-target", "target")
			locksWrite(t, data, tc.regular, "regular half")
			if err := os.Symlink(filepath.Join(data, "real-target"), filepath.Join(data, tc.link)); err != nil {
				t.Fatal(err)
			}
			snap, err := Snapshot(data, t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			paths := locksSnapshotPaths(t, snap)
			if paths["pending-cards.json"] || paths["pending-cards.json.key"] {
				t.Errorf("pair in snapshot = cards:%v key:%v, want neither",
					paths["pending-cards.json"], paths["pending-cards.json.key"])
			}
			if !paths["memory.json"] {
				t.Error("snapshot missing innocent memory.json")
			}
		})
	}
}
