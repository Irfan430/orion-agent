package core

import (
	"context"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/memory"
	"github.com/irfan/orion/internal/tools"
)

// S3b: the handoff digest is injected as its own system message AFTER
// the history and BEFORE the user message, once per turn; the user's
// message text is never touched.
func TestHandoffDigestInjectedBeforeUserMessage(t *testing.T) {
	cfg := testConfig(5)
	reg, err := tools.DefaultRegistry()
	if err != nil {
		t.Fatalf("DefaultRegistry: %v", err)
	}
	p := &fakeProvider{}
	a := newTestAgent(t, cfg, p, reg, memory.NewEphemeralStore())

	block := "<subagent-handoff>\nSubagent handoff(s) — child work\n[1] task=abc status=done tokens=10 verified=false\nfound the answer\n</subagent-handoff>"
	calls := 0
	a.SetHandoffDigest(func() string { calls++; return block })

	if _, err := a.Run(context.Background(), "owner question"); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if calls != 1 {
		t.Errorf("handoff provider called %d times, want once per turn", calls)
	}
	req := p.lastReq
	if len(req.Messages) == 0 {
		t.Fatal("no messages sent")
	}
	last := req.Messages[len(req.Messages)-1]
	if last.Role != "user" || last.Content != "owner question" {
		t.Fatalf("last message = %+v, want the user's text exactly 'owner question' (user text must not be mutated)", last)
	}
	idx := -1
	for i, m := range req.Messages {
		if m.Role == "system" && strings.Contains(m.Content, block) {
			idx = i
		}
		if m.Role == "user" && strings.Contains(m.Content, "subagent-handoff") {
			t.Errorf("handoff block leaked into a user message: %+v", m)
		}
	}
	if idx == -1 {
		t.Fatalf("handoff block not injected as a system message; messages = %+v", req.Messages)
	}
	if idx != len(req.Messages)-2 {
		t.Errorf("handoff block at index %d, want directly before the user message (index %d)", idx, len(req.Messages)-2)
	}
}

// S3b: an empty provider result injects nothing (no empty system message).
func TestHandoffDigestEmptyInjectsNothing(t *testing.T) {
	cfg := testConfig(5)
	reg, err := tools.DefaultRegistry()
	if err != nil {
		t.Fatalf("DefaultRegistry: %v", err)
	}
	p := &fakeProvider{}
	a := newTestAgent(t, cfg, p, reg, memory.NewEphemeralStore())
	a.SetHandoffDigest(func() string { return "" })
	if _, err := a.Run(context.Background(), "hello"); err != nil {
		t.Fatalf("Run: %v", err)
	}
	for _, m := range p.lastReq.Messages {
		if m.Role == "system" && m.Content == "" {
			t.Errorf("an empty system message was injected: %+v", m)
		}
	}
	if last := p.lastReq.Messages[len(p.lastReq.Messages)-1]; last.Role != "user" || last.Content != "hello" {
		t.Errorf("last message = %+v, want the user message", last)
	}
}
