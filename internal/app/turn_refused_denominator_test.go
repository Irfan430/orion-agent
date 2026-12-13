package app

// Denominator hardening (slice 7, §3): turns that return early
// in core — empty input, agent shut down, cancelled before
// start — emit no TurnFinished, so stats stayed nil and
// logTurnUsage no-oped: the turn vanished from the failure
// baseline entirely, neither ok nor error nor refused. The
// global CLI/streaming paths (Handle / HandleStream) likewise
// had no refused writer for their nil-agent refusal. Every
// refused turn now writes the same parseable "turn refused"
// record the per-chat pre-flight refusals already write, so
// `orion stats failures` counts it in the denominator.

import (
	"bytes"
	"context"
	"errors"
	"log"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/failstats"
)

// refusedRecord extracts the single turn record from a captured
// log (production logger shape: "orion: " prefix + std flags)
// and parses it through the public failstats seam, so the test
// proves the emitted line is one the judge can actually read.
func refusedRecord(t *testing.T, logText string) failstats.TurnRecord {
	t.Helper()
	var recs []failstats.TurnRecord
	for _, line := range strings.Split(strings.TrimSpace(logText), "\n") {
		if rec, ok := failstats.ParseTurnLine(strings.TrimSpace(line)); ok {
			recs = append(recs, rec)
		}
	}
	if len(recs) != 1 {
		t.Fatalf("parsed %d turn records, want exactly 1; log:\n%s", len(recs), logText)
	}
	return recs[0]
}

func denominatorLogger(buf *bytes.Buffer) *log.Logger {
	return log.New(buf, "orion: ", log.LstdFlags)
}

// The writer seam: nil stats with a turn error is a turn that
// never ran — it writes "turn refused", not nothing. Nil stats
// with no error writes nothing (no turn, no record invented).
func TestLogTurnUsageNilStatsWritesRefused(t *testing.T) {
	var buf bytes.Buffer
	a := &App{Logger: denominatorLogger(&buf)}
	a.logTurnUsage(7, nil, errors.New("core: input must not be empty"))
	rec := refusedRecord(t, buf.String())
	if rec.Outcome != failstats.OutcomeRefused || rec.ChatID != 7 {
		t.Errorf("record = outcome %q chat %d, want refused chat 7", rec.Outcome, rec.ChatID)
	}
	if rep := failstats.Aggregate([]failstats.TurnRecord{rec}, nil); rep.Failed != 1 || rep.Passed != 0 {
		t.Errorf("aggregate failed=%d passed=%d, want 1/0 (refused turn is in the denominator)", rep.Failed, rep.Passed)
	}

	buf.Reset()
	a.logTurnUsage(7, nil, nil)
	if buf.Len() != 0 {
		t.Errorf("nil stats + nil error wrote a record, want none:\n%s", buf.String())
	}
}

// Cancelled-before-start is refused with the cancelled
// category: in the denominator, but not a failure — the user
// stopping a turn before it ran is not the agent failing it.
func TestLogTurnUsageCancelledBeforeStartRefusedCancelled(t *testing.T) {
	var buf bytes.Buffer
	a := &App{Logger: denominatorLogger(&buf)}
	a.logTurnUsage(7, nil, errors.New("core: run cancelled before start: context canceled"))
	rec := refusedRecord(t, buf.String())
	if rec.Outcome != failstats.OutcomeRefused || rec.Category != failstats.CategoryCancelled {
		t.Errorf("record = outcome %q category %q, want refused/cancelled", rec.Outcome, rec.Category)
	}
	rep := failstats.Aggregate([]failstats.TurnRecord{rec}, nil)
	if rep.Cancelled != 1 || rep.Failed != 0 || rep.Passed != 0 {
		t.Errorf("aggregate cancelled=%d failed=%d passed=%d, want 1/0/0", rep.Cancelled, rep.Failed, rep.Passed)
	}
}

// Early-return turns on the real paths: empty input and a
// pre-cancelled context on the global CLI path, the global
// streaming path, and the per-chat path each emit exactly one
// parseable refused record instead of vanishing.
func TestEarlyReturnTurnsLogRefused(t *testing.T) {
	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	cases := []struct {
		name string
		run  func(a *App) error
		chat int64
	}{
		{"global empty", func(a *App) error {
			_, err := a.Handle(context.Background(), "  ")
			return err
		}, 0},
		{"global cancelled before start", func(a *App) error {
			_, err := a.Handle(cancelledCtx, "hello")
			return err
		}, 0},
		{"streaming empty", func(a *App) error {
			_, _, err := a.HandleStream(context.Background(), "", nil)
			return err
		}, 0},
		{"streaming cancelled before start", func(a *App) error {
			_, _, err := a.HandleStream(cancelledCtx, "hello", nil)
			return err
		}, 0},
		{"per-chat empty", func(a *App) error {
			_, _, err := a.HandleStreamForChat(context.Background(), 209, "", nil)
			return err
		}, 209},
		{"per-chat cancelled before start", func(a *App) error {
			_, _, err := a.HandleStreamForChat(cancelledCtx, 210, "hello", nil)
			return err
		}, 210},
		{"global agent shut down", func(a *App) error {
			if err := a.Agent.Shutdown(); err != nil {
				return err
			}
			_, err := a.Handle(context.Background(), "hello")
			return err
		}, 0},
	}
	for _, c := range cases {
		a := testApp(t)
		var buf bytes.Buffer
		a.Logger = denominatorLogger(&buf)
		if err := c.run(a); err == nil {
			t.Errorf("%s: err = nil, want early-return error", c.name)
		}
		rec := refusedRecord(t, buf.String())
		if rec.Outcome != failstats.OutcomeRefused || rec.ChatID != c.chat {
			t.Errorf("%s: record = outcome %q chat %d, want refused chat %d; log:\n%s",
				c.name, rec.Outcome, rec.ChatID, c.chat, buf.String())
		}
		if strings.Contains(buf.String(), "turn usage") {
			t.Errorf("%s: refused turn also wrote a usage line (double count); log:\n%s", c.name, buf.String())
		}
		a.Close()
	}
}

// Global-path refusals before any agent exists (uninitialised
// App) emit the refused record on chat 0 instead of vanishing.
func TestGlobalNilAgentRefusalLogsRefused(t *testing.T) {
	var buf bytes.Buffer
	a := &App{Logger: denominatorLogger(&buf)}
	if _, err := a.Handle(context.Background(), "hello"); err == nil {
		t.Fatal("Handle on nil-agent App: err = nil, want refusal")
	}
	rec := refusedRecord(t, buf.String())
	if rec.Outcome != failstats.OutcomeRefused || rec.ChatID != 0 {
		t.Errorf("Handle record = outcome %q chat %d, want refused chat 0", rec.Outcome, rec.ChatID)
	}

	buf.Reset()
	if _, _, err := a.HandleStream(context.Background(), "hello", nil); err == nil {
		t.Fatal("HandleStream on nil-agent App: err = nil, want refusal")
	}
	rec = refusedRecord(t, buf.String())
	if rec.Outcome != failstats.OutcomeRefused || rec.ChatID != 0 {
		t.Errorf("HandleStream record = outcome %q chat %d, want refused chat 0", rec.Outcome, rec.ChatID)
	}
}
