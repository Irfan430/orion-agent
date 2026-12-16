package messaging

import (
	"context"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/accessmode"
	"github.com/irfan/orion/internal/tools"
)

type fakeAccessGW struct {
	texts    []string
	keyboard *tools.InlineKeyboard
	answers  []string
	edits    []string
}

func (f *fakeAccessGW) SendText(_ context.Context, _ int64, text string) (int64, error) {
	f.texts = append(f.texts, text)
	return 1, nil
}
func (f *fakeAccessGW) SendKeyboard(_ context.Context, _ int64, text string, kb tools.InlineKeyboard) (int64, error) {
	f.texts = append(f.texts, text)
	f.keyboard = &kb
	return 2, nil
}
func (f *fakeAccessGW) EditTextRemoveKeyboard(_ context.Context, _, _ int64, html string) error {
	f.edits = append(f.edits, html)
	return nil
}
func (f *fakeAccessGW) AnswerCallback(_ context.Context, _, text string) error {
	f.answers = append(f.answers, text)
	return nil
}

type fakeAccessQ struct {
	data, id     string
	sender, chat int64
}

func (q fakeAccessQ) CallbackData() string  { return q.data }
func (q fakeAccessQ) CallbackID() string    { return q.id }
func (q fakeAccessQ) SenderID() int64       { return q.sender }
func (q fakeAccessQ) HasMessage() bool      { return true }
func (q fakeAccessQ) MessageChatID() int64  { return q.chat }
func (q fakeAccessQ) MessageID() int64      { return 9 }

func TestAccessCardShowOwnerAndRefuseNonOwner(t *testing.T) {
	card := NewAccessCard(AccessCardDeps{Current: func() accessmode.Mode { return accessmode.Full }}, 42)
	gw := &fakeAccessGW{}
	if err := card.Show(context.Background(), gw, 42, 42); err != nil {
		t.Fatal(err)
	}
	if gw.keyboard == nil || len(gw.keyboard.Rows[0]) != 2 {
		t.Fatalf("keyboard missing: %+v", gw.keyboard)
	}
	if !strings.Contains(gw.texts[0], "full") {
		t.Fatalf("current mode not shown: %q", gw.texts[0])
	}
	gw2 := &fakeAccessGW{}
	if err := card.Show(context.Background(), gw2, 99, 99); err != nil {
		t.Fatal(err)
	}
	if gw2.keyboard != nil || !strings.Contains(gw2.texts[0], "owner-only") {
		t.Fatalf("non-owner got card: %+v %q", gw2.keyboard, gw2.texts)
	}
}

func TestAccessCardCallbackSwitchAndNonOwnerRefused(t *testing.T) {
	current := accessmode.Default
	var saved accessmode.Mode
	restarted := false
	card := NewAccessCard(AccessCardDeps{
		Current: func() accessmode.Mode { return current },
		Set:     func(m accessmode.Mode) error { saved = m; current = m; return nil },
		Restart: func() { restarted = true },
	}, 42)
	gw := &fakeAccessGW{}
	if err := card.HandleCallback(context.Background(), gw, fakeAccessQ{data: "acc:full", id: "1", sender: 99, chat: 99}); err != nil {
		t.Fatal(err)
	}
	if saved != "" || restarted {
		t.Fatalf("non-owner tap acted: saved=%q restarted=%v", saved, restarted)
	}
	if err := card.HandleCallback(context.Background(), gw, fakeAccessQ{data: "acc:full", id: "2", sender: 42, chat: 42}); err != nil {
		t.Fatal(err)
	}
	if saved != accessmode.Full || !restarted || len(gw.edits) != 1 {
		t.Fatalf("owner tap: saved=%q restarted=%v edits=%v", saved, restarted, gw.edits)
	}
}
