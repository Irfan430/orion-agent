package main

// Cost-stats journal fallback: under systemd oriond logs to
// stderr -> journal and no <data_dir>/oriond.log exists, so
// `orion stats cost` reported 0 turn records on the live laptop
// install. When the default log file is missing, stats must read
// the per-turn lines from the systemd journal instead. An
// explicit --log is never overridden, and a present default log
// is never second-guessed.

import (
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
)

const journalTurnLines = "orion: 2026/12/14 00:04:38 app: chat 42: turn usage tokens=2000 prompt=1900 completion=100 cached=900 steps=2 latency=3s model=m provider=p source=provider estimated=1900 delta=+100 outcome=ok first_error=none tools=1 tool_errors=0 gate_denied=0 side=0 subagent=0 cache_reported=1\n" +
	"orion: 2026/12/14 00:05:38 app: chat 42: turn usage tokens=1000 prompt=900 completion=100 cached=450 steps=1 latency=1s model=m provider=p source=provider estimated=900 delta=+100 outcome=ok first_error=none tools=0 tool_errors=0 gate_denied=0 side=0 subagent=0 cache_reported=1\n"

func stubJournal(t *testing.T, fn func() (io.ReadCloser, string, error)) {
	t.Helper()
	old := openJournalTurnLog
	openJournalTurnLog = fn
	t.Cleanup(func() { openJournalTurnLog = old })
}

func TestStatsCostFallsBackToJournal(t *testing.T) {
	stubJournal(t, func() (io.ReadCloser, string, error) {
		return io.NopCloser(strings.NewReader(journalTurnLines)), "journalctl --user -u orion", nil
	})
	var out strings.Builder
	if err := runStatsCost(nil, t.TempDir(), &out); err != nil {
		t.Fatalf("runStatsCost: %v", err)
	}
	got := out.String()
	for _, want := range []string{"2 turn records", "journal"} {
		if !strings.Contains(got, want) {
			t.Errorf("report missing %q:\n%s", want, got)
		}
	}
}

func TestStatsCostJournalUnavailableKeepsEmptyNote(t *testing.T) {
	stubJournal(t, func() (io.ReadCloser, string, error) {
		return nil, "", errors.New("journalctl: no entries")
	})
	var out strings.Builder
	if err := runStatsCost(nil, t.TempDir(), &out); err != nil {
		t.Fatalf("runStatsCost: %v", err)
	}
	got := out.String()
	if !strings.Contains(got, "no daemon log") || !strings.Contains(got, "0 turn records") {
		t.Errorf("want empty-report note, got:\n%s", got)
	}
}

func TestStatsCostExplicitLogNeverFallsBack(t *testing.T) {
	stubJournal(t, func() (io.ReadCloser, string, error) {
		t.Error("journal consulted despite explicit --log")
		return nil, "", errors.New("unreachable")
	})
	var out strings.Builder
	err := runStatsCost([]string{"--log", filepath.Join(t.TempDir(), "nope.log")}, t.TempDir(), &out)
	if err == nil {
		t.Error("explicit missing --log: want error, got nil")
	}
}

func TestStatsCostPresentLogNeverFallsBack(t *testing.T) {
	stubJournal(t, func() (io.ReadCloser, string, error) {
		t.Error("journal consulted despite present default log")
		return nil, "", errors.New("unreachable")
	})
	dir := t.TempDir()
	writeCostLog(t, dir)
	var out strings.Builder
	if err := runStatsCost(nil, dir, &out); err != nil {
		t.Fatalf("runStatsCost: %v", err)
	}
	if !strings.Contains(out.String(), "2 turn records") {
		t.Errorf("want file records, got:\n%s", out.String())
	}
}
