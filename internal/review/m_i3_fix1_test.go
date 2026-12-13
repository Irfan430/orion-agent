package review

// M-I3 fix round 1 probes: owner-gate exactly-once under
// concurrent decisions (fresh Engine + fresh Store per decider,
// as CLI vs daemon), and concurrent review runs must not
// double-spend.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/irfan/orion/internal/memory"
	"github.com/irfan/orion/internal/model"
)

func fix1Engine(t *testing.T, dir string) *Engine {
	t.Helper()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	typed, err := memory.NewTypedStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	return &Engine{Settings: enabledSettings(), Store: store, Typed: typed,
		SkillsDir: filepath.Join(dir, "skills")}
}

// P1: concurrent Apply+Reject on the same proposal: exactly one
// wins, the loser gets an honest already-decided error, and the
// audit log carries exactly one decision for the proposal. A
// Deny must never be overridden by Apply (and vice versa).
func TestConcurrentApplyRejectExactlyOneDecision(t *testing.T) {
	dir := t.TempDir()
	seed := fix1Engine(t, dir)
	for i := 0; i < 30; i++ {
		title := fmt.Sprintf("Prefers option %d", i)
		p, _, err := seed.Store.Add(Proposal{
			Kind: KindMemory, Title: title, Description: "preference",
			Body: "The user prefers this option.", MemoryType: "user",
			SessionID: "sess-1", TurnRefs: []int{1}, Confidence: 0.9,
		})
		if err != nil {
			t.Fatal(err)
		}
		applyEng := fix1Engine(t, dir)
		rejectEng := fix1Engine(t, dir)
		start := make(chan struct{})
		var wg sync.WaitGroup
		var applyErr, rejectErr error
		wg.Add(2)
		go func() { defer wg.Done(); <-start; _, applyErr = applyEng.Apply(p.ID) }()
		go func() { defer wg.Done(); <-start; _, rejectErr = rejectEng.Reject(p.ID) }()
		close(start)
		wg.Wait()
		if (applyErr == nil) == (rejectErr == nil) {
			t.Fatalf("iter %d: applyErr=%v rejectErr=%v, want exactly one success", i, applyErr, rejectErr)
		}
		loserErr := applyErr
		wantStatus := StatusRejected
		if applyErr == nil {
			loserErr = rejectErr
			wantStatus = StatusApplied
		}
		if !strings.Contains(loserErr.Error(), "not pending") {
			t.Fatalf("iter %d: loser error = %v, want honest already-decided", i, loserErr)
		}
		got, err := seed.Store.Get(p.ID)
		if err != nil || got.Status != wantStatus {
			t.Fatalf("iter %d: status = %q err %v, want %q", i, got.Status, err, wantStatus)
		}
		if wantStatus == StatusRejected {
			if _, found, _ := seed.Typed.Load(title); found {
				t.Fatalf("iter %d: Deny won but memory was applied anyway", i)
			}
		}
		// Exactly one audit decision line for this proposal.
		data, err := os.ReadFile(filepath.Join(dir, "review", "review-log.jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		decisions := 0
		for _, line := range strings.Split(string(data), "\n") {
			if strings.Contains(line, p.ID) &&
				(strings.Contains(line, `"event":"apply"`) || strings.Contains(line, `"event":"reject"`)) {
				decisions++
			}
		}
		if decisions != 1 {
			t.Fatalf("iter %d: audit decisions for %s = %d, want 1", i, p.ID, decisions)
		}
	}
}

type blockingProvider struct {
	mu      sync.Mutex
	calls   int
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (p *blockingProvider) Name() string { return "blocking" }
func (p *blockingProvider) Chat(_ context.Context, _ model.ChatRequest) (*model.ChatResponse, error) {
	p.mu.Lock()
	p.calls++
	p.mu.Unlock()
	p.once.Do(func() { close(p.entered) })
	<-p.release
	return &model.ChatResponse{
		Message: model.Message{Role: "assistant", Content: `{"proposals":[]}`},
		Usage:   model.Usage{TotalTokens: 10},
	}, nil
}
func (p *blockingProvider) Stream(ctx context.Context, req model.ChatRequest, _ func(string) error) (*model.ChatResponse, error) {
	return p.Chat(ctx, req)
}
func (p *blockingProvider) callCount() int { p.mu.Lock(); defer p.mu.Unlock(); return p.calls }

// P3: two concurrent review runs (rotation + nightly, fresh
// Engines) must not both spend a model call.
func TestConcurrentReviewRunsDoNotDoubleSpend(t *testing.T) {
	dir := t.TempDir()
	prov := &blockingProvider{entered: make(chan struct{}), release: make(chan struct{})}
	e1 := fix1Engine(t, dir)
	e1.Provider = prov
	e2 := fix1Engine(t, dir)
	e2.Provider = prov
	done := make(chan Result, 2)
	go func() { res, _ := e1.Run(context.Background(), signalSession()); done <- res }()
	<-prov.entered
	// Second run while the first holds the run: must skip busy,
	// not call the provider.
	type runOut struct {
		res Result
		err error
	}
	res2Ch := make(chan runOut, 1)
	go func() { r, e := e2.Run(context.Background(), signalSession()); res2Ch <- runOut{r, e} }()
	var res2 Result
	var err error
	select {
	case out := <-res2Ch:
		res2, err = out.res, out.err
	case <-time.After(3 * time.Second):
		close(prov.release)
		t.Fatal("second Run blocked/spent instead of skipping busy")
	}
	if err != nil {
		t.Fatalf("second Run error = %v, want skipped-busy result", err)
	}
	if string(res2.Outcome) != "skipped_busy" {
		t.Fatalf("second Run outcome = %q, want skipped_busy", res2.Outcome)
	}
	close(prov.release)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("first Run did not finish")
	}
	if prov.callCount() != 1 {
		t.Fatalf("provider calls = %d, want 1 (no double-spend)", prov.callCount())
	}
}
