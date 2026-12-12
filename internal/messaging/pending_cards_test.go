package messaging

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/irfan/orion/internal/permissions"
	"github.com/irfan/orion/internal/tools"
)

// M-F9 (P3-10): a pending question card survives a restart and is
// answerable exactly once, by the asker or the owner only.
func TestQuestionRestoredAfterRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pending-cards.json")
	s := permissions.NewPendingCardStore(path)
	if err := s.Put(permissions.PendingCard{Kind: "question", ID: "q123", ChatID: 42, SenderID: 100,
		Question: "Deploy?", Options: []string{"Yes", "No"}, MsgID: 55,
		CreatedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	var audits []string
	s2 := permissions.NewPendingCardStore(path)
	s2.SetAudit(func(action, detail string) { audits = append(audits, action) })
	reg := NewQuestionRegistry(77) // owner 77, asker 100
	reg.SetPendingCardStore(s2)
	p, ok := reg.lookup("q123")
	if !ok {
		t.Fatal("question not restored")
	}
	if !p.restored {
		t.Error("restored flag not set")
	}
	if reg.canAnswer(p, 999) {
		t.Error("stranger can answer restored question")
	}
	if !reg.canAnswer(p, 100) || !reg.canAnswer(p, 77) {
		t.Error("asker/owner cannot answer restored question")
	}
	if !reg.Resolve("q123", questionResult{answer: "Yes", source: "button", optionIndex: 0}) {
		t.Fatal("restored question not answerable")
	}
	if reg.Resolve("q123", questionResult{answer: "No", source: "button", optionIndex: 1}) {
		t.Error("double-tap resolved restored question twice")
	}
	reg2 := NewQuestionRegistry(77)
	reg2.SetPendingCardStore(permissions.NewPendingCardStore(path))
	if _, ok := reg2.lookup("q123"); ok {
		t.Error("answered question reappeared after second restart")
	}
	if !strings.Contains(strings.Join(audits, ","), "restore") {
		t.Errorf("no restore audit entry: %v", audits)
	}
	_ = os.Stderr
}

func TestQuestionExpiredCardNotRestored(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pending-cards.json")
	s := permissions.NewPendingCardStore(path)
	_ = s.Put(permissions.PendingCard{Kind: "question", ID: "qold", ChatID: 1, SenderID: 2,
		Question: "Old?", Options: []string{"Yes"},
		CreatedAt: time.Now().Add(-time.Hour), ExpiresAt: time.Now().Add(-time.Second)})
	reg := NewQuestionRegistry(77)
	reg.SetPendingCardStore(permissions.NewPendingCardStore(path))
	if _, ok := reg.lookup("qold"); ok {
		t.Error("expired question restored")
	}
}

// Review fix round 1 (M-F9 P3): answering a restored question
// discloses recorded-not-delivered in the card edit and toast,
// mirroring the restored approval outcome text. A live question
// keeps the plain answer edit.
type editRecordingGateway struct {
	edits   []string
	answers map[string]string
}

func (g *editRecordingGateway) SendText(ctx context.Context, chatID int64, text string) (int64, error) {
	return 0, nil
}
func (g *editRecordingGateway) SendKeyboard(ctx context.Context, chatID int64, text string, keyboard tools.InlineKeyboard) (int64, error) {
	return 0, nil
}
func (g *editRecordingGateway) EditTextRemoveKeyboard(ctx context.Context, chatID, messageID int64, htmlText string) error {
	g.edits = append(g.edits, htmlText)
	return nil
}
func (g *editRecordingGateway) AnswerCallback(ctx context.Context, callbackID, text string) error {
	if g.answers == nil {
		g.answers = map[string]string{}
	}
	g.answers[callbackID] = text
	return nil
}

func TestRestoredQuestionAnswerDisclosesRecorded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pending-cards.json")
	s := permissions.NewPendingCardStore(path)
	if err := s.Put(permissions.PendingCard{Kind: "question", ID: "qrestored", ChatID: 42, SenderID: 100,
		Question: "Deploy?", Options: []string{"Yes", "No"}, MsgID: 55,
		CreatedAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	reg := NewQuestionRegistry(77)
	reg.SetPendingCardStore(permissions.NewPendingCardStore(path))
	gw := &editRecordingGateway{}
	q := TGCallbackQuery{ID: "cb-q", From: &TGUser{ID: 100},
		Message: &TGMessage{MessageID: 55, Chat: TGChat{ID: 42}},
		Data:    "ask:qrestored:0"}
	if err := HandleQuestionCallback(context.Background(), gw, reg, q, "test"); err != nil {
		t.Fatal(err)
	}
	if len(gw.edits) != 1 || !strings.Contains(gw.edits[0], "recorded") || !strings.Contains(gw.edits[0], "not delivered") {
		t.Errorf("restored question edit = %v, want recorded-not-delivered disclosure", gw.edits)
	}
	if !strings.Contains(gw.answers["cb-q"], "recorded") {
		t.Errorf("restored question toast = %q, want recorded disclosure", gw.answers["cb-q"])
	}

	// Live question: plain answer edit, no restart disclosure.
	reg2 := NewQuestionRegistry(77)
	reg2.register(&pendingQuestion{id: "qlive", chatID: 42, senderID: 100,
		options: []string{"Yes", "No"}, ch: make(chan questionResult, 1)})
	gw2 := &editRecordingGateway{}
	q2 := TGCallbackQuery{ID: "cb-live", From: &TGUser{ID: 100},
		Message: &TGMessage{MessageID: 56, Chat: TGChat{ID: 42}},
		Data:    "ask:qlive:1"}
	if err := HandleQuestionCallback(context.Background(), gw2, reg2, q2, "test"); err != nil {
		t.Fatal(err)
	}
	if len(gw2.edits) != 1 || strings.Contains(gw2.edits[0], "recorded") {
		t.Errorf("live question edit = %v, want plain answer", gw2.edits)
	}
}
