package messaging

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/irfan/orion/internal/core"
	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/subagent"
)

// Card-UX fix (owner FAILED row 2026-12-14 21:01 SGT): a tool-heavy
// turn flooded Telegram with raw Shell blocks and buried the final
// answer. These tests pin the fix at the public seams: TerminalCard
// rendering and PollStream against a fake Telegram API.

// TestCardUXRenderCappedCollapsedNoShellBlocks: 59 tool calls render
// as a short collapsed card — header counts, an "earlier" line, only
// the last few tools, and no blockquote Shell blocks at all.
func TestCardUXRenderCappedCollapsedNoShellBlocks(t *testing.T) {
	var c TerminalCard
	for i := 0; i < 59; i++ {
		args := mustJSONArgs(t, "command", fmt.Sprintf("echo step-%02d", i))
		c.Add(started("shell_exec", args))
		var err error
		if i == 58 {
			err = errors.New("exit status 1")
		}
		c.Add(finished("shell_exec", args, err))
	}
	got := c.Render()
	if strings.Contains(got, "<blockquote>") {
		t.Fatalf("card contains raw Shell blockquote blocks:\n%s", got)
	}
	if !strings.Contains(got, "59 tools") {
		t.Fatalf("card = %q, want header tool count %q", got, "59 tools")
	}
	if !strings.Contains(got, "1 failed") {
		t.Fatalf("card = %q, want failed count in header", got)
	}
	if !strings.Contains(got, "earlier") {
		t.Fatalf("card = %q, want collapsed earlier-calls line", got)
	}
	if strings.Contains(got, "step-00") || strings.Contains(got, "step-40") {
		t.Fatalf("card shows old entries, want only the last few:\n%s", got)
	}
	if !strings.Contains(got, "step-58") || !strings.Contains(got, " — failed") {
		t.Fatalf("card = %q, want newest entry with failed marker", got)
	}
	if lines := strings.Count(got, "\n") + 1; lines > 12 {
		t.Fatalf("card = %d lines, want <= 12:\n%s", lines, got)
	}
}

// TestCardUXChildEntriesFoldIntoParentCard: subagent (child) tool
// events render inside the same card, marked as child activity and
// counted separately — never a per-child card.
func TestCardUXChildEntriesFoldIntoParentCard(t *testing.T) {
	var c TerminalCard
	parent := mustJSONArgs(t, "brief", "audit the thing")
	c.Add(started("subagent_spawn", parent))
	child := started("grep", mustJSONArgs(t, "pattern", "TODO"))
	child.Child = true
	c.Add(child)
	childDone := finished("grep", child.Arguments, nil)
	childDone.Child = true
	c.Add(childDone)
	got := c.Render()
	if !strings.Contains(got, "↳") || !strings.Contains(got, "grep") {
		t.Fatalf("card = %q, want child entry marked with ↳", got)
	}
	if !strings.Contains(got, "1 subagent") {
		t.Fatalf("card = %q, want subagent count in header", got)
	}
}

// TestCardUXFinalReplyLastFreshAfterCard: streamed preamble creates
// the reply message early, then tool cards land below it. The final
// answer must arrive LAST as a fresh message (never an in-place edit
// of the buried early message), after the card's final edit.
func TestCardUXFinalReplyLastFreshAfterCard(t *testing.T) {
	fake := &streamFake{updates: []Update{
		{UpdateID: 1, Message: &TGMessage{MessageID: 1, Chat: TGChat{ID: 77}, Text: "audit", From: &TGUser{ID: 77}}},
	}}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	g := newTestGateway(t, srv)

	handler := func(ctx context.Context, chatID int64, text string, images []model.ImageContent, emit func(core.ProgressEvent)) (string, *core.TurnStats, error) {
		// Long preamble streams first, creating the reply message
		// before any card exists (the burial setup).
		emit(core.ProgressEvent{Kind: core.EventTextDelta, Text: strings.Repeat("working on the audit, ", 6)})
		for i := 0; i < 12; i++ {
			args := mustJSONArgsForTest("command", fmt.Sprintf("echo %d", i))
			emit(started("shell_exec", args))
			emit(finished("shell_exec", args, nil))
		}
		emit(core.ProgressEvent{Kind: core.EventStepStarted, Step: 2})
		emit(core.ProgressEvent{Kind: core.EventTextDelta, Text: "FINAL ANSWER: all clear"})
		return "FINAL ANSWER: all clear", &core.TurnStats{Tokens: 100}, nil
	}
	cancel, errCh := runPollStream(t, g, handler)
	defer stopPollStream(t, cancel, errCh)

	waitFor(t, "final answer as fresh last message", func() bool {
		sent, _, _ := fake.snapshot()
		if len(sent) == 0 {
			return false
		}
		last := sent[len(sent)-1]
		return last.ParseMode == "" && strings.HasPrefix(last.Text, "FINAL ANSWER: all clear")
	})
	sent, edits, _ := fake.snapshot()
	// Exactly one card message, and it is not the last message.
	cards := 0
	for _, m := range sent {
		if m.ParseMode == "HTML" {
			cards++
		}
		if strings.Contains(m.Text, "<blockquote>") {
			t.Fatalf("sent message contains Shell blockquote: %q", m.Text)
		}
	}
	if cards != 1 {
		t.Fatalf("card sends = %d, want exactly 1 (one edit-in-place card per turn)", cards)
	}
	for _, e := range edits {
		if strings.Contains(e.Text, "<blockquote>") {
			t.Fatalf("card edit contains Shell blockquote: %q", e.Text)
		}
		if strings.HasPrefix(e.Text, "FINAL ANSWER") {
			t.Fatalf("final answer delivered as in-place edit of buried message: %q", e.Text)
		}
	}
}

// TestCardUXEditFailureFallbackCapped: when every card edit fails,
// at most one fresh fallback card is sent — never a flood of full
// cards — and the final reply still lands last.
func TestCardUXEditFailureFallbackCapped(t *testing.T) {
	fake := &streamFake{
		failAllEdits: true,
		updates: []Update{
			{UpdateID: 1, Message: &TGMessage{MessageID: 1, Chat: TGChat{ID: 78}, Text: "go", From: &TGUser{ID: 78}}},
		},
	}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	g := newTestGateway(t, srv)

	handler := func(ctx context.Context, chatID int64, text string, images []model.ImageContent, emit func(core.ProgressEvent)) (string, *core.TurnStats, error) {
		for i := 0; i < 20; i++ {
			args := mustJSONArgsForTest("command", fmt.Sprintf("echo %d", i))
			emit(started("shell_exec", args))
			emit(finished("shell_exec", args, nil))
		}
		return "done despite edit failures", nil, nil
	}
	cancel, errCh := runPollStream(t, g, handler)
	defer stopPollStream(t, cancel, errCh)

	waitFor(t, "final reply", func() bool {
		sent, _, _ := fake.snapshot()
		return len(sent) > 0 && sent[len(sent)-1].Text == "done despite edit failures"
	})
	sent, _, _ := fake.snapshot()
	cards := 0
	for _, m := range sent {
		if m.ParseMode == "HTML" {
			cards++
		}
	}
	if cards > 2 {
		t.Fatalf("card sends = %d, want <= 2 (creation + one capped fallback)", cards)
	}
}

// TestCardUXMaxStepsDeliversPartialFindings: a max-steps turn sends
// its partial findings as the last fresh message instead of a bare
// "max steps exceeded" apology.
func TestCardUXMaxStepsDeliversPartialFindings(t *testing.T) {
	fake := &streamFake{updates: []Update{
		{UpdateID: 1, Message: &TGMessage{MessageID: 1, Chat: TGChat{ID: 79}, Text: "audit", From: &TGUser{ID: 79}}},
	}}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	g := newTestGateway(t, srv)

	handler := func(ctx context.Context, chatID int64, text string, images []model.ImageContent, emit func(core.ProgressEvent)) (string, *core.TurnStats, error) {
		args := mustJSONArgsForTest("command", "grep -r TODO .")
		emit(started("shell_exec", args))
		emit(finished("shell_exec", args, nil))
		merr := &core.MaxStepsError{Messages: []model.Message{
			{Role: "system", Content: "sys"},
			{Role: "user", Content: "audit"},
			{Role: "assistant", Content: "Found 3 TODOs in the parser.", ToolCalls: []model.ToolCall{{ID: "1", Name: "shell_exec", Arguments: args}}},
			{Role: "tool", Content: "parser.go: TODO fix lexer", ToolCallID: "1"},
			{Role: "assistant", Content: "Lexer TODO is the risky one.", ToolCalls: []model.ToolCall{{ID: "2", Name: "shell_exec", Arguments: args}}},
			{Role: "tool", Content: "ok", ToolCallID: "2"},
		}}
		return "", &core.TurnStats{Tokens: 500}, merr
	}
	cancel, errCh := runPollStream(t, g, handler)
	defer stopPollStream(t, cancel, errCh)

	waitFor(t, "partial findings last", func() bool {
		sent, _, _ := fake.snapshot()
		if len(sent) == 0 {
			return false
		}
		last := sent[len(sent)-1].Text
		return strings.Contains(last, "Lexer TODO is the risky one.")
	})
	sent, _, _ := fake.snapshot()
	last := sent[len(sent)-1].Text
	if !strings.Contains(last, "Found 3 TODOs") {
		t.Fatalf("partial findings = %q, want earlier finding kept", last)
	}
	if strings.Contains(last, "Sorry, I hit an error") {
		t.Fatalf("partial findings = %q, must not be the bare apology", last)
	}
}

// TestCardUXChildActivityFoldsIntoParentCardAndStopsAtFinal: the
// handler ctx carries the parent progress sink a subagent spawn
// picks up; child tool events land in the ONE parent card (↳), the
// final reply is last, and a late child event after the final reply
// sends/edits nothing — it can never bury or follow the answer.
func TestCardUXChildActivityFoldsIntoParentCardAndStopsAtFinal(t *testing.T) {
	fake := &streamFake{updates: []Update{
		{UpdateID: 1, Message: &TGMessage{MessageID: 1, Chat: TGChat{ID: 80}, Text: "delegate", From: &TGUser{ID: 80}}},
	}}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	g := newTestGateway(t, srv)

	var mu sync.Mutex
	var sink subagent.ProgressFunc
	handler := func(ctx context.Context, chatID int64, text string, images []model.ImageContent, emit func(core.ProgressEvent)) (string, *core.TurnStats, error) {
		mu.Lock()
		sink = subagent.ProgressFromContext(ctx)
		mu.Unlock()
		if sink == nil {
			t.Error("handler ctx carries no subagent progress sink")
			return "no sink", nil, nil
		}
		args := mustJSONArgsForTest("brief", "audit")
		emit(started("subagent_spawn", args))
		// Child activity from another goroutine, like a real child.
		done := make(chan struct{})
		go func() {
			defer close(done)
			sink(subagent.ProgressEvent{ToolName: "grep", Arguments: `{"pattern":"TODO"}`})
			sink(subagent.ProgressEvent{ToolName: "grep", Arguments: `{"pattern":"TODO"}`, Finished: true})
		}()
		<-done
		emit(finished("subagent_spawn", args, nil))
		return "parent final answer", nil, nil
	}
	cancel, errCh := runPollStream(t, g, handler)
	defer stopPollStream(t, cancel, errCh)

	waitFor(t, "parent final answer last", func() bool {
		sent, _, _ := fake.snapshot()
		return len(sent) > 0 && sent[len(sent)-1].Text == "parent final answer"
	})
	sent, edits, _ := fake.snapshot()
	cards := 0
	finalCard := ""
	for _, m := range sent {
		if m.ParseMode == "HTML" {
			cards++
			finalCard = m.Text
		}
	}
	if len(edits) > 0 {
		finalCard = edits[len(edits)-1].Text
	}
	if cards != 1 {
		t.Fatalf("card sends = %d, want exactly 1 parent card", cards)
	}
	if !strings.Contains(finalCard, "↳") || !strings.Contains(finalCard, "grep") {
		t.Fatalf("final card = %q, want folded child grep entry", finalCard)
	}
	if !strings.Contains(finalCard, "1 subagent") {
		t.Fatalf("final card = %q, want subagent count", finalCard)
	}

	// Late child activity after the final reply: nothing sent/edited.
	mu.Lock()
	late := sink
	mu.Unlock()
	sentBefore, editsBefore, _ := fake.snapshot()
	late(subagent.ProgressEvent{ToolName: "shell_exec", Arguments: `{"command":"echo late"}`})
	time.Sleep(150 * time.Millisecond)
	sentAfter, editsAfter, _ := fake.snapshot()
	if len(sentAfter) != len(sentBefore) || len(editsAfter) != len(editsBefore) {
		t.Fatalf("late child event produced traffic: sent %d->%d edits %d->%d",
			len(sentBefore), len(sentAfter), len(editsBefore), len(editsAfter))
	}
}
