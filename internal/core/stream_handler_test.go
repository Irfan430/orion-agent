package core

// M-C4 (P2-3): RunStreamWithEventHandlerWithImages delivers streamed
// chunks to fn AND progress events to the per-run handler in one
// run — the combination the Telegram progressive-edit path needs
// (chunks for the reply message, events for the terminal card and
// TurnStats capture).

import (
	"context"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/tools"
)

func TestRunStreamWithEventHandlerDeliversChunksAndEvents(t *testing.T) {
	prov := &fakeProvider{streamChunks: []string{"Hello ", "world"}}
	a := newTestAgent(t, testConfig(5), prov, tools.NewRegistry(), newFakeStore())

	var chunks []string
	var kinds []EventKind
	out, err := a.RunStreamWithEventHandlerWithImages(
		context.Background(), "hi", nil,
		func(chunk string) error {
			chunks = append(chunks, chunk)
			return nil
		},
		func(ev ProgressEvent) { kinds = append(kinds, ev.Kind) },
	)
	if err != nil {
		t.Fatalf("RunStreamWithEventHandlerWithImages: %v", err)
	}
	if out != "Hello world" || strings.Join(chunks, "|") != "Hello |world" {
		t.Fatalf("out=%q chunks=%q", out, chunks)
	}
	if prov.streamCallCount() != 1 || prov.calls() != 0 {
		t.Fatalf("streamCalls=%d chatCalls=%d, want 1/0", prov.streamCallCount(), prov.calls())
	}
	var sawStep, sawFinish bool
	for _, k := range kinds {
		sawStep = sawStep || k == EventStepStarted
		sawFinish = sawFinish || k == EventTurnFinished
	}
	if !sawStep || !sawFinish {
		t.Fatalf("event kinds = %v, want step_started and turn_finished", kinds)
	}
	if _, err := a.RunStreamWithEventHandlerWithImages(context.Background(), "hi", nil, nil, nil); err == nil {
		t.Fatal("nil chunk callback: expected error, got nil")
	}
}
