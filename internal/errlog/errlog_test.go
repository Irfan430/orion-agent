package errlog

import (
	"bytes"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func readEntries(t *testing.T, dir string) []Entry {
	t.Helper()
	raw, err := os.ReadFile(Path(dir))
	if err != nil {
		t.Fatal(err)
	}
	var out []Entry
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if line == "" {
			continue
		}
		var e Entry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			t.Fatalf("bad json line %q: %v", line, err)
		}
		out = append(out, e)
	}
	return out
}

func TestTeeCapturesErrorsOnlyStructuredAndRedacted(t *testing.T) {
	dir := t.TempDir()
	l, err := Open(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	var primary bytes.Buffer
	logger := log.New(Tee(&primary, l), "orion: ", log.LstdFlags)
	logger.Printf("budget: restored today's usage for 2 chat(s)")
	logger.Printf("mcp: server %q failed to start: api_key=sk-secretvalue1234567890", "x")
	logger.Printf("context window: provider p model m window 1 tokens (static table fallback)")
	if !strings.Contains(primary.String(), "restored") || !strings.Contains(primary.String(), "failed") {
		t.Fatalf("primary (journald/stderr) must keep every line: %q", primary.String())
	}
	entries := readEntries(t, dir)
	if len(entries) != 2 {
		t.Fatalf("want error+warn only, got %+v", entries)
	}
	if entries[0].Level != "error" || entries[0].Component != "mcp" {
		t.Fatalf("entry0 = %+v", entries[0])
	}
	if strings.Contains(entries[0].Message, "sk-secretvalue") {
		t.Fatalf("secret not redacted: %q", entries[0].Message)
	}
	if entries[1].Level != "warn" || entries[1].Component != "context" {
		t.Fatalf("entry1 = %+v", entries[1])
	}
	fi, err := os.Stat(Path(dir))
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("perm = %o, want 600", fi.Mode().Perm())
	}
}

func TestRotationBoundedSizeAndCount(t *testing.T) {
	dir := t.TempDir()
	now := time.Unix(1700000000, 0)
	l, err := Open(dir, Options{MaxBytes: 600, MaxFiles: 3, DedupeWindow: -1, Now: func() time.Time { now = now.Add(time.Second); return now }})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 40; i++ {
		l.Log("error", "test", strings.Repeat("x", 40)+" failure number "+strings.Repeat("y", i%7))
	}
	l.Close()
	files, _ := filepath.Glob(filepath.Join(dir, "errors.log*"))
	if len(files) > 3 {
		t.Fatalf("rotation kept %d files: %v", len(files), files)
	}
	for _, f := range files {
		fi, _ := os.Stat(f)
		if fi.Size() > 900 {
			t.Fatalf("%s size %d exceeds bound slack", f, fi.Size())
		}
		if fi.Mode().Perm() != 0o600 {
			t.Fatalf("%s perm %o", f, fi.Mode().Perm())
		}
	}
	// Tail spans rotated files, oldest first, capped at n.
	tail, err := ReadTail(dir, 5, Filter{})
	if err != nil || len(tail) != 5 {
		t.Fatalf("tail = %v, %v", tail, err)
	}
}

func TestDedupeSuppressesStormAndReportsCount(t *testing.T) {
	dir := t.TempDir()
	now := time.Unix(1700000000, 0)
	l, err := Open(dir, Options{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	for i := 0; i < 50; i++ {
		l.Log("error", "poll", "getUpdates failed: boom")
	}
	if got := readEntries(t, dir); len(got) != 1 {
		t.Fatalf("storm wrote %d entries, want 1", len(got))
	}
	now = now.Add(2 * time.Minute)
	l.Log("error", "poll", "getUpdates failed: boom")
	got := readEntries(t, dir)
	if len(got) != 2 || got[1].Suppressed != 49 {
		t.Fatalf("after window: %+v", got)
	}
}

func TestWriteFailureNeverErrorsOrPanics(t *testing.T) {
	dir := t.TempDir()
	l, err := Open(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	// Yank the file and replace dir contents with a directory at the
	// log path so reopen/write fails.
	l.Close()
	if err := os.Remove(Path(dir)); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(Path(dir), 0o700); err != nil {
		t.Fatal(err)
	}
	l2, err := Open(dir, Options{})
	if err == nil {
		defer l2.Close()
		if n, werr := l2.Write([]byte("orion: 2026/01/01 00:00:00 mcp: failed hard\n")); werr != nil || n == 0 {
			t.Fatalf("Write = %d, %v; must swallow failure", n, werr)
		}
	}
	// Tee still delivers to primary even if errlog is broken/nil.
	var primary bytes.Buffer
	if _, err := Tee(&primary, l2).Write([]byte("orion: x failed\n")); err != nil {
		t.Fatal(err)
	}
	if primary.Len() == 0 {
		t.Fatal("primary lost line")
	}
	var nilLog *Log
	nilLog.Log("error", "x", "y") // must not panic
}

func TestReadTailFiltersAndMissingFile(t *testing.T) {
	dir := t.TempDir()
	if got, err := ReadTail(dir, 10, Filter{}); err != nil || len(got) != 0 {
		t.Fatalf("missing file: %v %v", got, err)
	}
	l, _ := Open(dir, Options{DedupeWindow: -1})
	l.Log("error", "mcp", "server failed")
	l.Log("warn", "budget", "fallback used")
	l.Log("error", "budget", "persist failed")
	l.Close()
	got, _ := ReadTail(dir, 10, Filter{Component: "budget", Level: "error"})
	if len(got) != 1 || got[0].Message != "persist failed" {
		t.Fatalf("filter component+level: %+v", got)
	}
	got, _ = ReadTail(dir, 10, Filter{Contains: "SERVER"})
	if len(got) != 1 {
		t.Fatalf("filter contains case-insensitive: %+v", got)
	}
}

// M-G1 fix round 1 (P1-1): per-turn records are stats lines, not
// errors. The turn-usage line carries first_error=/tool_errors=/
// gate_denied= and outcome=error, and "turn refused" matches
// "refused" — classify must skip both shapes or errors.log floods
// with every finished turn and stats double-counts them.
func TestClassifySkipsTurnRecords(t *testing.T) {
	skip := []string{
		"orion: 2026/12/12 05:00:00 app: chat 7: turn usage tokens=10 prompt=8 completion=2 cached=0 steps=1 latency=1s model=m provider=p source=provider estimated=9 delta=+1 outcome=ok first_error=none tools=0 tool_errors=0 gate_denied=0",
		"orion: 2026/12/12 05:01:00 app: chat 7: turn usage tokens=10 prompt=8 completion=2 cached=0 steps=1 latency=1s model=m provider=p source=provider estimated=9 delta=+1 outcome=error first_error=provider tools=3 tool_errors=1 gate_denied=1",
		"orion: 2026/12/12 05:02:00 app: chat 7: turn refused category=budget",
		"orion: 2026/12/12 05:03:00 app: chat -100: turn usage tokens=5 prompt=4 completion=1 cached=0 steps=1 latency=1s model=m provider=p source=provider estimated=5 delta=+0",
	}
	for _, line := range skip {
		if level, _, msg, ok := classify(line); ok {
			t.Errorf("classify(%q) = %q %q, want skipped (turn record, not an error)", line, level, msg)
		}
	}
	// Real error lines still land.
	for _, line := range []string{
		"orion: 2026/12/12 05:04:00 app: chat 7: provider call failed: status 402",
		"orion: 2026/12/12 05:05:00 telegram poll: getUpdates failed: connection refused",
		"orion: 2026/12/12 05:06:00 core: tool \"shell_exec\" denied by permission gate: denied: the user declined",
	} {
		if _, _, _, ok := classify(line); !ok {
			t.Errorf("classify(%q) skipped, want error entry", line)
		}
	}
}
