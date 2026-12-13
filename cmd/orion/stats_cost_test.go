package main

// M-H1 CLI tests: `orion stats cost` prints the aggregate cost
// baseline (human table by default, JSON with --json) over the
// daemon log, aggregate-only, and tolerates a missing default log
// exactly like `stats failures`.

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeCostLog(t *testing.T, dir string) {
	t.Helper()
	log := "orion: 2026/12/12 04:04:38 app: chat 42: turn usage tokens=2000 prompt=1900 completion=100 cached=0 steps=2 latency=3s model=m provider=p source=provider estimated=1900 delta=+100 outcome=ok first_error=none tools=1 tool_errors=0 gate_denied=0 side=200 subagent=0 cache_reported=1\n" +
		"orion: 2026/12/12 04:05:38 app: chat 42: turn usage tokens=1000 prompt=900 completion=100 cached=450 steps=1 latency=1s model=m provider=p source=provider estimated=900 delta=+100 outcome=ok first_error=none tools=0 tool_errors=0 gate_denied=0 side=0 subagent=0 cache_reported=1\n"
	if err := os.WriteFile(filepath.Join(dir, "oriond.log"), []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestStatsCostReport(t *testing.T) {
	dir := t.TempDir()
	writeCostLog(t, dir)
	var out strings.Builder
	if err := runStatsCost(nil, dir, &out); err != nil {
		t.Fatalf("runStatsCost: %v", err)
	}
	got := out.String()
	for _, want := range []string{"cost baseline", "2 turn records", "median", "p90", "cache-hit", "side-call", "top"} {
		if !strings.Contains(got, want) {
			t.Errorf("report missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "42") {
		t.Errorf("report leaks chat id:\n%s", got)
	}
}

func TestStatsCostJSON(t *testing.T) {
	dir := t.TempDir()
	writeCostLog(t, dir)
	var out strings.Builder
	if err := runStatsCost([]string{"--json"}, dir, &out); err != nil {
		t.Fatalf("runStatsCost --json: %v", err)
	}
	var rep struct {
		Turns       int `json:"turns"`
		TotalTokens int `json:"total_tokens"`
		Tokens      struct {
			Median float64 `json:"median"`
			P90    float64 `json:"p90"`
		} `json:"tokens"`
		Providers []struct {
			Provider     string   `json:"provider"`
			CacheHitRate *float64 `json:"cache_hit_rate"`
		} `json:"providers"`
		Side struct {
			Share *float64 `json:"share"`
		} `json:"side"`
	}
	if err := json.Unmarshal([]byte(out.String()), &rep); err != nil {
		t.Fatalf("--json output is not pure JSON: %v\n%s", err, out.String())
	}
	if rep.Turns != 2 || rep.TotalTokens != 3000 || rep.Tokens.Median != 1500 || rep.Tokens.P90 != 2000 {
		t.Errorf("JSON rep = %+v, want turns2 total3000 median1500 p90 2000", rep)
	}
	if len(rep.Providers) != 1 || rep.Providers[0].CacheHitRate == nil {
		t.Fatalf("JSON providers = %+v", rep.Providers)
	}
	// 450 cached of (1900+900) reported prompt.
	if got := *rep.Providers[0].CacheHitRate; got < 0.160 || got > 0.162 {
		t.Errorf("cache_hit_rate = %v, want ~0.1607", got)
	}
	if rep.Side.Share == nil || *rep.Side.Share < 0.066 || *rep.Side.Share > 0.067 {
		t.Errorf("side share = %v, want ~0.0667 (200/3000)", rep.Side.Share)
	}
}

func TestStatsCostMissingDefaultLogAndBadArgs(t *testing.T) {
	// No journal either: on the live laptop the journal fallback
	// would find real turn records and turns would not be 0.
	stubJournal(t, func() (io.ReadCloser, string, error) {
		return nil, "", errors.New("no journal in test")
	})
	dir := t.TempDir()
	var out strings.Builder
	if err := runStatsCost(nil, dir, &out); err != nil {
		t.Fatalf("missing default log: %v", err)
	}
	if !strings.Contains(out.String(), "no daemon log") {
		t.Errorf("missing-log note absent:\n%s", out.String())
	}
	// JSON mode: the note rides inside the JSON, stdout stays parseable.
	out.Reset()
	if err := runStatsCost([]string{"--json"}, dir, &out); err != nil {
		t.Fatalf("missing default log --json: %v", err)
	}
	var rep struct {
		Turns int      `json:"turns"`
		Notes []string `json:"notes"`
	}
	if err := json.Unmarshal([]byte(out.String()), &rep); err != nil {
		t.Fatalf("--json with missing log not parseable: %v\n%s", err, out.String())
	}
	if rep.Turns != 0 || len(rep.Notes) == 0 {
		t.Errorf("JSON rep = %+v, want turns0 with a note", rep)
	}
	if err := runStatsCost([]string{"--log", filepath.Join(dir, "nope.log")}, dir, &out); err == nil {
		t.Error("explicit missing --log: want error, got nil")
	}
	if err := runStatsCost([]string{"--bogus"}, dir, &out); err == nil {
		t.Error("unknown argument: want error, got nil")
	}
}

// TestStatsSubcommandHelpPrintsUsageOnly (M-H1 fix round 1, P2-1):
// --help after the subcommand prints usage through the caller's
// writer and nothing else — no report after it, and in --json mode
// no JSON either (help is not a report).
func TestStatsSubcommandHelpPrintsUsageOnly(t *testing.T) {
	dir := t.TempDir()
	writeCostLog(t, dir)
	for _, args := range [][]string{{"--help"}, {"--json", "--help"}, {"-h"}} {
		var out strings.Builder
		if err := runStatsCost(args, dir, &out); err != nil {
			t.Fatalf("runStatsCost %v: %v", args, err)
		}
		got := out.String()
		if !strings.Contains(got, "Usage: orion stats") {
			t.Errorf("runStatsCost %v: usage missing:\n%s", args, got)
		}
		for _, banned := range []string{"cost baseline", "turn records", "{", "total_tokens"} {
			if strings.Contains(got, banned) {
				t.Errorf("runStatsCost %v: help output contains report marker %q:\n%s", args, banned, got)
			}
		}
	}
	var out strings.Builder
	if err := runStatsFailures([]string{"--help"}, dir, &out); err != nil {
		t.Fatalf("runStatsFailures --help: %v", err)
	}
	got := out.String()
	if !strings.Contains(got, "Usage: orion stats") || strings.Contains(got, "failure baseline") {
		t.Errorf("runStatsFailures --help: want usage only, got:\n%s", got)
	}
}
