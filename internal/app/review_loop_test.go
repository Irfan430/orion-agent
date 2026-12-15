package app

// M-I3 slice 3: daemon review trigger — session rotation + nightly
// sweep, watermark, proposal delivery. Everything is gated on
// background_review.enabled (default OFF): disabled = no model
// call, no proposal, no delivery.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/irfan/orion/internal/config"
	"github.com/irfan/orion/internal/memory"
	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/review"
	"github.com/irfan/orion/internal/session"
)

type reviewFakeProvider struct {
	mu    sync.Mutex
	calls int
}

func (p *reviewFakeProvider) Name() string { return "review-fake" }
func (p *reviewFakeProvider) Chat(_ context.Context, _ model.ChatRequest) (*model.ChatResponse, error) {
	p.mu.Lock()
	p.calls++
	p.mu.Unlock()
	return &model.ChatResponse{
		Message: model.Message{Role: "assistant", Content: `{"proposals":[{"kind":"memory","title":"Prefers spaces","description":"Indentation preference","body":"The user prefers spaces over tabs for indentation.","memory_type":"user","confidence":0.9,"turn_refs":[1]}]}`},
		Usage:   model.Usage{PromptTokens: 100, CompletionTokens: 50, TotalTokens: 150},
	}, nil
}
func (p *reviewFakeProvider) Stream(_ context.Context, _ model.ChatRequest, _ func(string) error) (*model.ChatResponse, error) {
	return p.Chat(context.Background(), model.ChatRequest{})
}
func (p *reviewFakeProvider) callCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

func reviewTestApp(t *testing.T, enabled bool) (*App, *reviewFakeProvider, string) {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Default()
	cfg.DataDir = dir
	cfg.BackgroundReview = &config.BackgroundReviewConfig{Enabled: enabled}
	prov := &reviewFakeProvider{}
	mem, err := memory.NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := &App{Config: cfg, Provider: prov, Memory: mem}
	if enabled {
		a.mistakeRecorder = wireMistakeLedger(nil, dir, true)
		if a.mistakeRecorder == nil {
			t.Fatal("wireMistakeLedger returned nil")
		}
		ts, err := memory.NewTypedStore(dir)
		if err != nil {
			t.Fatal(err)
		}
		a.typedStore = ts
	}
	return a, prov, dir
}

func writeTranscript(t *testing.T, root, id string, turns [][2]string) {
	t.Helper()
	if err := os.MkdirAll(session.SessionsDir(root), 0o700); err != nil {
		t.Fatal(err)
	}
	var data []byte
	for i, turn := range turns {
		line, err := json.Marshal(session.Record{
			SessionID: id, Seq: i + 1, Timestamp: time.Now().UTC(),
			Kind:    session.KindMessage,
			Message: &model.Message{Role: turn[0], Content: turn[1]},
		})
		if err != nil {
			t.Fatal(err)
		}
		data = append(data, line...)
		data = append(data, '\n')
	}
	if err := os.WriteFile(filepath.Join(session.SessionsDir(root), id+".jsonl"), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

var signalTurns = [][2]string{
	{"user", "remember: I prefer spaces over tabs for indentation"},
	{"assistant", "noted"},
	{"user", "and always run the tests before pushing"},
	{"assistant", "ok"},
	{"user", "thanks, that is all for today"},
}

func TestReviewRotationTriggerReviewsAndDeliversOnce(t *testing.T) {
	a, prov, dir := reviewTestApp(t, true)
	var delivered []review.Proposal
	a.SetReviewNotifier(func(_ context.Context, p review.Proposal) error {
		delivered = append(delivered, p)
		return nil
	})
	id := session.NewID()
	writeTranscript(t, dir, id, signalTurns)

	a.reviewRotatedSession(context.Background(), dir, id)
	if prov.callCount() != 1 {
		t.Fatalf("provider calls = %d, want 1", prov.callCount())
	}
	if len(delivered) != 1 || delivered[0].Title != "Prefers spaces" || delivered[0].Status != review.StatusPending {
		t.Fatalf("delivered = %+v, want one pending Prefers spaces proposal", delivered)
	}
	// Watermark: re-triggering the same unchanged session costs no
	// second model call and delivers nothing twice.
	a.reviewRotatedSession(context.Background(), dir, id)
	if prov.callCount() != 1 || len(delivered) != 1 {
		t.Fatalf("second trigger: calls=%d delivered=%d, want 1/1 (watermark)", prov.callCount(), len(delivered))
	}
}

func TestReviewTriggerDisabledIsNoop(t *testing.T) {
	a, prov, dir := reviewTestApp(t, false)
	id := session.NewID()
	writeTranscript(t, dir, id, signalTurns)
	a.reviewRotatedSession(context.Background(), dir, id)
	if prov.callCount() != 0 {
		t.Fatalf("disabled trigger made %d provider calls, want 0", prov.callCount())
	}
	if _, err := os.Stat(filepath.Join(dir, "review")); !os.IsNotExist(err) {
		t.Fatalf("disabled trigger created review dir (err %v)", err)
	}
	if a.StartReviewLoop(context.Background()) {
		t.Fatal("StartReviewLoop returned true while disabled")
	}
}

func TestReviewNightlyTick(t *testing.T) {
	a, prov, dir := reviewTestApp(t, true)
	var delivered []review.Proposal
	a.SetReviewNotifier(func(_ context.Context, p review.Proposal) error {
		delivered = append(delivered, p)
		return nil
	})
	// A chat session that was never rotated away (daemon kept
	// running): nightly sweep must find it under chats/<id>.
	chatRoot := filepath.Join(dir, "chats", "12345")
	id := session.NewID()
	writeTranscript(t, chatRoot, id, signalTurns)

	// Before the nightly hour: nothing.
	a.reviewNightlyTick(context.Background(), time.Date(2026, 12, 13, 2, 0, 0, 0, time.Local))
	if prov.callCount() != 0 {
		t.Fatalf("02:00 tick made %d calls, want 0", prov.callCount())
	}
	// At/after 03:00: reviews + delivers.
	a.reviewNightlyTick(context.Background(), time.Date(2026, 12, 13, 3, 30, 0, 0, time.Local))
	if prov.callCount() != 1 || len(delivered) != 1 {
		t.Fatalf("03:30 tick: calls=%d delivered=%d, want 1/1", prov.callCount(), len(delivered))
	}
	// Same day again: no re-run.
	a.reviewNightlyTick(context.Background(), time.Date(2026, 12, 13, 23, 0, 0, 0, time.Local))
	if prov.callCount() != 1 {
		t.Fatalf("same-day second tick made calls=%d, want still 1", prov.callCount())
	}
}

func TestReviewNightlyDeliversPendingUndelivered(t *testing.T) {
	a, _, dir := reviewTestApp(t, true)
	// A proposal created while the daemon was down (CLI/lifecycle):
	// the sweep delivers it once, and only once.
	store := a.mistakeRecorder.store
	p, _, err := store.Add(review.Proposal{
		Kind: review.KindMemory, Title: "Likes tea", Description: "Drink preference",
		Body: "The user likes tea.", MemoryType: "user",
		SessionID: "session-x", TurnRefs: []int{1}, Confidence: 0.8,
	})
	if err != nil {
		t.Fatal(err)
	}
	var delivered []review.Proposal
	a.SetReviewNotifier(func(_ context.Context, got review.Proposal) error {
		delivered = append(delivered, got)
		return nil
	})
	_ = dir
	a.deliverPendingProposals(context.Background())
	a.deliverPendingProposals(context.Background())
	if len(delivered) != 1 || delivered[0].ID != p.ID {
		t.Fatalf("delivered = %+v, want exactly the seeded proposal once", delivered)
	}
}

// The /new rotation itself fires the trigger (async): the old
// session is reviewed and its proposal delivered without the
// caller waiting on a model call.
func TestNewSessionFiresReviewTrigger(t *testing.T) {
	a, prov, dir := reviewTestApp(t, true)
	delivered := make(chan review.Proposal, 4)
	a.SetReviewNotifier(func(_ context.Context, p review.Proposal) error {
		delivered <- p
		return nil
	})
	oldID := session.NewID()
	writeTranscript(t, dir, oldID, signalTurns)
	a.globalSessionID = oldID
	if err := a.NewSession(); err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	var got review.Proposal
	select {
	case got = <-delivered:
		if got.Title != "Prefers spaces" {
			t.Fatalf("delivered proposal = %+v, want Prefers spaces", got)
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("no proposal delivered after /new rotation (provider calls=%d)", prov.callCount())
	}
	// Drain the async goroutine before returning: delivery is
	// signalled from inside the notifier, but deliverProposal
	// afterwards persists the delivered state (trigger-state.json
	// temp+rename) and appends the card-delivered audit line —
	// both inside the TempDir. Returning on delivery alone races
	// those writes against TempDir RemoveAll cleanup ("directory
	// not empty"). The audit append is the goroutine's terminal
	// write (state save precedes it; nothing writes after it), so
	// condition-waiting for this proposal's card-delivered line
	// proves the goroutine is done writing.
	logPath := filepath.Join(dir, "review", "review-log.jsonl")
	deadline := time.Now().Add(10 * time.Second)
	var logData []byte
	var err error
	for time.Now().Before(deadline) {
		logData, err = os.ReadFile(logPath)
		if err == nil && strings.Contains(string(logData), `"event":"card-delivered"`) &&
			strings.Contains(string(logData), `"proposal_id":"`+got.ID+`"`) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("audit log missing card-delivered line for %s: %v\n%s", got.ID, err, logData)
}
