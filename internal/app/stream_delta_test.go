package app

// M-C4 (P2-3) tests: a per-chat turn with an emit handler streams —
// provider chunks reach emit as core.EventTextDelta events in order
// (the Telegram progressive-edit feed) — while a turn without emit
// (scheduled / HandleForChat) keeps the plain Chat path. Either way
// exactly one "turn usage" line is logged (M-A1) and the stats are
// the turn's own.

import (
	"bytes"
	"context"
	"log"
	"strings"
	"sync"
	"testing"

	"github.com/irfan/orion/internal/budget"
	"github.com/irfan/orion/internal/core"
	"github.com/irfan/orion/internal/model"
)

// chunkProvider streams scripted chunks (with usage on the final
// response) and counts Chat vs Stream calls.
type chunkProvider struct {
	mu          sync.Mutex
	chunks      []string
	chatCalls   int
	streamCalls int
}

func (p *chunkProvider) Name() string { return "chunky" }

func (p *chunkProvider) Chat(_ context.Context, _ model.ChatRequest) (*model.ChatResponse, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.chatCalls++
	return finalUsageResponse(strings.Join(p.chunks, ""), model.Usage{
		PromptTokens: 100, CompletionTokens: 20, TotalTokens: 120,
	}), nil
}

func (p *chunkProvider) Stream(_ context.Context, _ model.ChatRequest, fn func(chunk string) error) (*model.ChatResponse, error) {
	p.mu.Lock()
	p.streamCalls++
	chunks := append([]string(nil), p.chunks...)
	p.mu.Unlock()
	for _, c := range chunks {
		if err := fn(c); err != nil {
			return nil, err
		}
	}
	return finalUsageResponse(strings.Join(chunks, ""), model.Usage{
		PromptTokens: 100, CompletionTokens: 20, TotalTokens: 120,
	}), nil
}

func TestChatTurnWithEmitStreamsDeltas(t *testing.T) {
	a := testApp(t)
	defer a.Close()
	a.Budget = budget.New(100000)
	var logBuf bytes.Buffer
	a.Logger = log.New(&logBuf, "", 0)
	prov := &chunkProvider{chunks: []string{"Hello ", "streamed ", "world"}}
	a.Provider = prov

	var deltas []string
	emit := func(ev core.ProgressEvent) {
		if ev.Kind == core.EventTextDelta {
			deltas = append(deltas, ev.Text)
		}
	}
	reply, stats, err := a.HandleStreamForChat(context.Background(), 222, "hi", emit)
	if err != nil {
		t.Fatalf("HandleStreamForChat: %v", err)
	}
	if reply != "Hello streamed world" {
		t.Fatalf("reply = %q", reply)
	}
	if strings.Join(deltas, "|") != "Hello |streamed |world" {
		t.Fatalf("deltas = %q, want the provider chunks in order", deltas)
	}
	if prov.streamCalls != 1 || prov.chatCalls != 0 {
		t.Fatalf("streamCalls=%d chatCalls=%d, want 1/0", prov.streamCalls, prov.chatCalls)
	}
	if stats == nil || stats.Tokens != 120 {
		t.Fatalf("stats = %+v, want Tokens=120", stats)
	}
	if got := strings.Count(logBuf.String(), "turn usage"); got != 1 {
		t.Fatalf("log has %d 'turn usage' lines, want exactly 1; log:\n%s", got, logBuf.String())
	}
}

func TestChatTurnWithoutEmitUsesChat(t *testing.T) {
	a := testApp(t)
	defer a.Close()
	prov := &chunkProvider{chunks: []string{"whole"}}
	a.Provider = prov

	reply, _, err := a.HandleStreamForChat(context.Background(), 223, "hi", nil)
	if err != nil {
		t.Fatalf("HandleStreamForChat: %v", err)
	}
	if reply != "whole" {
		t.Fatalf("reply = %q", reply)
	}
	if prov.chatCalls != 1 || prov.streamCalls != 0 {
		t.Fatalf("chatCalls=%d streamCalls=%d, want 1/0 (no emit, no streaming)", prov.chatCalls, prov.streamCalls)
	}
}
