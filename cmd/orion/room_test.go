package main

// `orion room` (M-E7): opt-in multi-agent rooms, CLI-only. The
// fake-agent proof drives create -> say (lead assigns, peer
// answers, lead synthesises) -> list -> transcript with no live
// provider.

import (
	"context"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/config"
	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/room"
)

type fakeRoomAgent struct {
	replies   map[string][]room.Reply
	maxTokens []int
}

func (f *fakeRoomAgent) Reply(_ context.Context, m room.Member, _ []room.Message, _ string, _ []string, maxTokens int) (room.Reply, error) {
	f.maxTokens = append(f.maxTokens, maxTokens)
	rs := f.replies[m.Name]
	r := rs[0]
	if len(rs) > 1 {
		f.replies[m.Name] = rs[1:]
	}
	r.Provider, r.Model = m.Provider, m.Model
	return r, nil
}

func TestRoomCLIFakeAgentProof(t *testing.T) {
	writeReviewConfig(t, `"rooms": {"enabled": true},`)
	old := roomAgentFactory
	fake := &fakeRoomAgent{replies: map[string][]room.Reply{
		"lead": {
			{Content: "ASSIGN @scout: check the numbers", Usage: model.Usage{TotalTokens: 50}},
			{Content: "ANSWER: numbers check out", Usage: model.Usage{TotalTokens: 40}},
		},
		"scout": {{Content: "numbers are fine", Usage: model.Usage{TotalTokens: 30}}},
	}}
	roomAgentFactory = func(*config.Config) room.Agent { return fake }
	defer func() { roomAgentFactory = old }()

	out, _, err := captureOutput(func() error {
		return cmdRoom(context.Background(), []string{"create", "plan", "--lead", "ollama", "--peer", "scout=ollama", "--budget", "1000"})
	})
	if err != nil {
		t.Fatalf("room create: %v (%s)", err, out)
	}
	if !strings.Contains(out, "plan") {
		t.Fatalf("create output = %q", out)
	}
	out, _, err = captureOutput(func() error {
		return cmdRoom(context.Background(), []string{"say", "plan", "verify the plan"})
	})
	if err != nil {
		t.Fatalf("room say: %v (%s)", err, out)
	}
	// Hard budget: every call carried a completion cap inside the
	// 1000-token budget (remaining minus prompt estimate).
	if len(fake.maxTokens) != 3 {
		t.Fatalf("maxTokens caps = %v, want 3 capped calls", fake.maxTokens)
	}
	for _, cap := range fake.maxTokens {
		if cap <= 0 || cap >= 1000 {
			t.Fatalf("maxTokens cap = %d, want in (0,1000)", cap)
		}
	}
	for _, want := range []string{"scout", "numbers are fine", "numbers check out", "120/1000"} {
		if !strings.Contains(out, want) {
			t.Fatalf("say output missing %q:\n%s", want, out)
		}
	}
	out, _, err = captureOutput(func() error { return cmdRoom(context.Background(), []string{"list"}) })
	if err != nil || !strings.Contains(out, "plan") || !strings.Contains(out, "open") {
		t.Fatalf("room list = %q, %v", out, err)
	}
	out, _, err = captureOutput(func() error { return cmdRoom(context.Background(), []string{"transcript", "plan"}) })
	if err != nil {
		t.Fatalf("room transcript: %v", err)
	}
	for _, want := range []string{"assign", "answer", "synthesis", "test-model"} {
		if !strings.Contains(out, want) {
			t.Fatalf("transcript missing %q:\n%s", want, out)
		}
	}
}

func TestRoomCLIDisabledByDefault(t *testing.T) {
	writeReviewConfig(t, ``)
	err := cmdRoom(context.Background(), []string{"create", "plan", "--lead", "ollama", "--peer", "scout=ollama"})
	if err == nil || !strings.Contains(err.Error(), "rooms") {
		t.Fatalf("create with rooms off = %v, want opt-in refusal naming rooms", err)
	}
	// Read-only surfaces still work (empty list, no error).
	out, _, err := captureOutput(func() error { return cmdRoom(context.Background(), []string{"list"}) })
	if err != nil {
		t.Fatalf("room list while disabled: %v (%s)", err, out)
	}
}
