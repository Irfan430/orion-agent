package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestStatsFailuresReport (M-G1): the command reads the daemon
// log's per-turn lines plus errors.log from the data dir and
// prints the aggregate table — counts, rates, thin-data warning —
// without chat ids or message text.
func TestStatsFailuresReport(t *testing.T) {
	dir := t.TempDir()
	log := "boot\n" +
		"orion: 2026/12/12 04:04:38 app: chat 42: turn usage tokens=10 prompt=8 completion=2 cached=0 steps=1 latency=1s model=m provider=p source=provider estimated=9 delta=+1 outcome=ok first_error=none tools=0 tool_errors=0 gate_denied=0\n" +
		"orion: 2026/12/12 04:05:38 app: chat 42: turn refused category=budget\n" +
		"orion: 2026/12/12 04:06:38 app: chat 42: turn usage tokens=10 prompt=8 completion=2 cached=0 steps=1 latency=1s model=m provider=p source=provider estimated=9 delta=+1\n"
	if err := os.WriteFile(filepath.Join(dir, "oriond.log"), []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}
	errs := `{"time":"2026-12-12T04:04:38Z","level":"error","component":"telegram","message":"voice transcription failed"}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "errors.log"), []byte(errs), 0o600); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := runStatsFailures(nil, dir, &out); err != nil {
		t.Fatalf("runStatsFailures: %v", err)
	}
	got := out.String()
	for _, want := range []string{"3 turn records", "judged: 2", "legacy unjudgeable: 1", "thin data", "budget", "transcription", "50.0%"} {
		if !strings.Contains(got, want) {
			t.Errorf("report missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "42") {
		t.Errorf("report leaks chat id:\n%s", got)
	}
}

// TestStatsFailuresMissingDefaultLog: a journald install has no
// oriond.log; the command notes it and still reports errors.log
// instead of failing. An explicit --log that is missing IS an
// error (the operator named that file).
func TestStatsFailuresMissingDefaultLog(t *testing.T) {
	// No journal either: deterministic on a host whose real
	// journal holds turn records.
	stubJournal(t, func() (io.ReadCloser, string, error) {
		return nil, "", errors.New("no journal in test")
	})
	dir := t.TempDir()
	var out strings.Builder
	if err := runStatsFailures(nil, dir, &out); err != nil {
		t.Fatalf("missing default log: %v", err)
	}
	if !strings.Contains(out.String(), "no daemon log") {
		t.Errorf("missing-log note absent:\n%s", out.String())
	}
	if err := runStatsFailures([]string{"--log", filepath.Join(dir, "nope.log")}, dir, &out); err == nil {
		t.Error("explicit missing --log: want error, got nil")
	}
	if err := runStatsFailures([]string{"--bogus"}, dir, &out); err == nil {
		t.Error("unknown argument: want error, got nil")
	}
}
