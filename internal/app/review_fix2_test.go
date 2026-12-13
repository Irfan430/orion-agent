package app

// M-I3 fix round 2 probes (cards + delivery): stale-snapshot
// delivery, nonstandard-ID joint-redaction exclusion,
// already-decided edit redaction.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/irfan/orion/internal/review"
)

// P2: a stale pending snapshot of an already-decided proposal
// must send no card — deliverProposal re-reads status from the
// store before claiming.
func TestDeliverProposalStaleSnapshotSendsNoCard(t *testing.T) {
	a, _, _ := reviewTestApp(t, true)
	p := seedProposal(t, a) // pending snapshot
	eng := a.reviewEngine()
	if _, err := eng.Reject(p.ID); err != nil {
		t.Fatal(err)
	}
	var sends atomic.Int32
	a.SetReviewNotifier(func(_ context.Context, _ review.Proposal) error {
		sends.Add(1)
		return nil
	})
	if a.deliverProposal(context.Background(), p) {
		t.Fatal("deliverProposal reported delivery for a decided proposal")
	}
	if sends.Load() != 0 {
		t.Fatalf("stale snapshot sent %d cards, want 0", sends.Load())
	}
}

// P2: a hand-edited nonstandard ID is excluded from the joint
// redaction set, so ID "pass" + Body "word …" would splice a
// secret lexeme across the card. A nonstandard ID must refuse
// card content entirely: neither fragment reaches Telegram in
// text or keyboard, and there is no Approve.
func TestReviewCardNonstandardIDRefusesContent(t *testing.T) {
	p := review.Proposal{
		ID: "pass", Kind: review.KindMemory,
		Title: "note", Description: "note",
		Body:       "word rotation happens monthly for the team.",
		MemoryType: "user", SessionID: "s1", Confidence: 0.9,
		Status: review.StatusPending,
	}
	text, kb := ReviewProposalCard(p)
	if strings.Contains(text, "word rotation") {
		t.Fatalf("split-lexeme body leaked to card:\n%s", text)
	}
	for _, row := range kb.Rows {
		for _, b := range row {
			if strings.Contains(b.CallbackData, "approve") {
				t.Fatalf("nonstandard-ID card still offers Approve: %+v\n%s", kb, text)
			}
			if strings.Contains(b.CallbackData, "pass") {
				t.Fatalf("nonstandard ID fragment in keyboard: %q", b.CallbackData)
			}
		}
	}
}

// P3: the already-decided card edit/toast must not echo a
// hand-edited ID/Status verbatim to Telegram.
func TestAlreadyDecidedEditRedactsStatus(t *testing.T) {
	a, _, dir := reviewTestApp(t, true)
	p := seedProposal(t, a)
	// Hand-edit the stored status to an arbitrary string.
	path := filepath.Join(dir, "review", "proposals", p.ID+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data = []byte(strings.Replace(string(data), `"pending"`, `"hunter2secret"`, 1))
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	h := a.ReviewCardHandler(cardOwnerID)
	gw := &fakeCardGateway{}
	q := fakeCardQuery{data: "rev:deny:" + p.ID, id: "q9", sender: cardOwnerID}
	if err := h.HandleCallback(context.Background(), gw, q); err != nil {
		t.Fatal(err)
	}
	for _, s := range append(gw.edits, gw.answers...) {
		if strings.Contains(s, "hunter2secret") {
			t.Fatalf("hand-edited status echoed to Telegram: %q", s)
		}
	}
	if len(gw.answers) != 1 || !strings.Contains(strings.ToLower(gw.answers[0]), "already") {
		t.Fatalf("answers = %v, want honest already-decided toast", gw.answers)
	}
}
