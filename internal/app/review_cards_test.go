package app

// M-I3 slice 4: Telegram approve/deny cards for review proposals.
// The owner tap is the ONLY apply path here: approve ->
// Engine.Apply (audit-logged), deny -> Engine.Reject
// (audit-logged, nothing created), anyone else -> refused.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/review"
	"github.com/irfan/orion/internal/tools"
)

type fakeCardGateway struct {
	answers []string
	edits   []string
}

func (g *fakeCardGateway) SendText(_ context.Context, _ int64, _ string) (int64, error) {
	return 1, nil
}
func (g *fakeCardGateway) SendKeyboard(_ context.Context, _ int64, _ string, _ tools.InlineKeyboard) (int64, error) {
	return 1, nil
}
func (g *fakeCardGateway) EditTextRemoveKeyboard(_ context.Context, _, _ int64, htmlText string) error {
	g.edits = append(g.edits, htmlText)
	return nil
}
func (g *fakeCardGateway) AnswerCallback(_ context.Context, _, text string) error {
	g.answers = append(g.answers, text)
	return nil
}

type fakeCardQuery struct {
	data, id string
	sender   int64
}

func (q fakeCardQuery) CallbackData() string { return q.data }
func (q fakeCardQuery) CallbackID() string   { return q.id }
func (q fakeCardQuery) SenderID() int64      { return q.sender }
func (q fakeCardQuery) HasMessage() bool     { return true }
func (q fakeCardQuery) MessageChatID() int64 { return q.sender }
func (q fakeCardQuery) MessageID() int64     { return 42 }

const cardOwnerID = int64(777)

func seedProposal(t *testing.T, a *App) review.Proposal {
	t.Helper()
	p, _, err := a.mistakeRecorder.store.Add(review.Proposal{
		Kind: review.KindMemory, Title: "Prefers spaces", Description: "Indentation preference",
		Body: "The user prefers spaces over tabs for indentation.", MemoryType: "user",
		SessionID: "session-x", TurnRefs: []int{1}, Confidence: 0.9,
	})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestReviewCardApproveAppliesAndAuditLogs(t *testing.T) {
	a, _, dir := reviewTestApp(t, true)
	p := seedProposal(t, a)
	text, kb := ReviewProposalCard(p)
	if !strings.Contains(text, "Prefers spaces") || !strings.Contains(text, "nothing is applied until you tap") {
		t.Fatalf("card text missing title/gate note:\n%s", text)
	}
	if len(kb.Rows) != 1 || len(kb.Rows[0]) != 2 {
		t.Fatalf("keyboard = %+v, want one row of two buttons", kb)
	}
	approveData := kb.Rows[0][0].CallbackData
	if len(approveData) > 64 {
		t.Fatalf("callback_data %q over Telegram's 64-byte cap", approveData)
	}
	h := a.ReviewCardHandler(cardOwnerID)
	if h.CallbackPrefix() != "rev:" {
		t.Fatalf("prefix = %q, want rev:", h.CallbackPrefix())
	}
	gw := &fakeCardGateway{}
	q := fakeCardQuery{data: approveData, id: "q1", sender: cardOwnerID}
	if err := h.HandleCallback(context.Background(), gw, q); err != nil {
		t.Fatalf("HandleCallback: %v", err)
	}
	got, err := a.mistakeRecorder.store.Get(p.ID)
	if err != nil || got.Status != review.StatusApplied {
		t.Fatalf("proposal after approve = %+v err %v, want applied", got, err)
	}
	if _, found, err := a.typedStore.Load("Prefers spaces"); err != nil || !found {
		t.Fatalf("applied memory not in typed store (found=%v err=%v)", found, err)
	}
	logData, err := os.ReadFile(filepath.Join(dir, "review", "review-log.jsonl"))
	if err != nil || !strings.Contains(string(logData), `"event":"apply"`) || !strings.Contains(string(logData), p.ID) {
		t.Fatalf("audit log missing apply line for %s: %v\n%s", p.ID, err, logData)
	}
	if len(gw.edits) != 1 || len(gw.answers) != 1 {
		t.Fatalf("edits=%v answers=%v, want card edited once + toast once", gw.edits, gw.answers)
	}
	// Double-tap: already decided, no second apply, honest toast.
	if err := h.HandleCallback(context.Background(), gw, q); err != nil {
		t.Fatalf("double tap: %v", err)
	}
	if !strings.Contains(strings.ToLower(gw.answers[len(gw.answers)-1]), "already") {
		t.Fatalf("double-tap toast = %q, want already-decided", gw.answers)
	}
}

func TestReviewCardDenyRejectsAndCreatesNothing(t *testing.T) {
	a, _, dir := reviewTestApp(t, true)
	p := seedProposal(t, a)
	_, kb := ReviewProposalCard(p)
	denyData := kb.Rows[0][1].CallbackData
	h := a.ReviewCardHandler(cardOwnerID)
	gw := &fakeCardGateway{}
	if err := h.HandleCallback(context.Background(), gw, fakeCardQuery{data: denyData, id: "q2", sender: cardOwnerID}); err != nil {
		t.Fatalf("HandleCallback: %v", err)
	}
	got, err := a.mistakeRecorder.store.Get(p.ID)
	if err != nil || got.Status != review.StatusRejected {
		t.Fatalf("proposal after deny = %+v err %v, want rejected", got, err)
	}
	if _, found, _ := a.typedStore.Load("Prefers spaces"); found {
		t.Fatal("deny created the memory; want nothing applied")
	}
	logData, err := os.ReadFile(filepath.Join(dir, "review", "review-log.jsonl"))
	if err != nil || !strings.Contains(string(logData), `"event":"reject"`) {
		t.Fatalf("audit log missing reject line: %v\n%s", err, logData)
	}
}

func TestReviewCardNonOwnerTapRefused(t *testing.T) {
	a, _, _ := reviewTestApp(t, true)
	p := seedProposal(t, a)
	_, kb := ReviewProposalCard(p)
	h := a.ReviewCardHandler(cardOwnerID)
	gw := &fakeCardGateway{}
	q := fakeCardQuery{data: kb.Rows[0][0].CallbackData, id: "q3", sender: 999}
	if err := h.HandleCallback(context.Background(), gw, q); err != nil {
		t.Fatalf("HandleCallback: %v", err)
	}
	got, err := a.mistakeRecorder.store.Get(p.ID)
	if err != nil || got.Status != review.StatusPending {
		t.Fatalf("proposal after non-owner tap = %+v, want still pending", got)
	}
	if len(gw.edits) != 0 {
		t.Fatalf("non-owner tap edited the card: %v", gw.edits)
	}
	// Zero owner configured: nobody may tap (fail closed).
	h0 := a.ReviewCardHandler(0)
	if err := h0.HandleCallback(context.Background(), gw, fakeCardQuery{data: kb.Rows[0][0].CallbackData, id: "q4", sender: cardOwnerID}); err != nil {
		t.Fatalf("zero-owner HandleCallback: %v", err)
	}
	got, _ = a.mistakeRecorder.store.Get(p.ID)
	if got.Status != review.StatusPending {
		t.Fatalf("zero-owner tap decided the proposal: %+v", got)
	}
}
