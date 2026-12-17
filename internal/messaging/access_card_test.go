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

func (q fakeAccessQ) CallbackData() string { return q.data }
func (q fakeAccessQ) CallbackID() string   { return q.id }
func (q fakeAccessQ) SenderID() int64      { return q.sender }
func (q fakeAccessQ) HasMessage() bool     { return true }
func (q fakeAccessQ) MessageChatID() int64 { return q.chat }
func (q fakeAccessQ) MessageID() int64     { return 9 }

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

// P0-9 (r216): card text must name the exceptions that remain in
// full mode instead of overclaiming "main user of the whole laptop".
func TestAccessCardTextNamesFullExceptions(t *testing.T) {
	text := accessCardText(accessmode.Default, "")
	for _, want := range []string{
		"fresh approval", "catastrophic", "sensitive window",
		"password/OTP/payment", "embedded-credential", "env scrub",
		"desktop budget", "cron",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("card text missing exception %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "main user of the whole laptop; critical actions still ask.") {
		t.Errorf("card still overclaims:\n%s", text)
	}
}

// P0-9: after a tap, status shows EFFECTIVE mode plus pending saved
// mode until restart applies it; re-tapping pending does not re-Set.
func TestAccessCardPendingVsEffective(t *testing.T) {
	current := accessmode.Default
	sets, restarts := 0, 0
	card := NewAccessCard(AccessCardDeps{
		Current: func() accessmode.Mode { return current },
		Set:     func(m accessmode.Mode) error { sets++; return nil },
		Restart: func() { restarts++ },
	}, 42)
	gw := &fakeAccessGW{}
	if err := card.HandleCallback(context.Background(), gw, fakeAccessQ{data: "acc:full", id: "1", sender: 42, chat: 42}); err != nil {
		t.Fatal(err)
	}
	if sets != 1 || restarts != 1 {
		t.Fatalf("tap: sets=%d restarts=%d", sets, restarts)
	}
	// Effective still default (restart has not applied full).
	gw2 := &fakeAccessGW{}
	if err := card.Show(context.Background(), gw2, 42, 42); err != nil {
		t.Fatal(err)
	}
	shown := gw2.texts[0]
	if !strings.Contains(shown, "Access mode: default") || !strings.Contains(shown, "saved: full") || !strings.Contains(shown, "restart pending") {
		t.Fatalf("status must show effective default + pending full:\n%s", shown)
	}
	// Re-tap pending: no second Set/restart.
	if err := card.HandleCallback(context.Background(), gw, fakeAccessQ{data: "acc:full", id: "2", sender: 42, chat: 42}); err != nil {
		t.Fatal(err)
	}
	if sets != 1 || restarts != 1 {
		t.Fatalf("re-tap pending re-acted: sets=%d restarts=%d", sets, restarts)
	}
	// Change mind back to effective before restart: Sets again.
	if err := card.HandleCallback(context.Background(), gw, fakeAccessQ{data: "acc:default", id: "3", sender: 42, chat: 42}); err != nil {
		t.Fatal(err)
	}
	if sets != 2 || restarts != 2 {
		t.Fatalf("change-mind tap: sets=%d restarts=%d", sets, restarts)
	}
}

// P0-9 race proof: concurrent Show + taps must be data-race free
// (run with -race).
func TestAccessCardConcurrentShowAndTap(t *testing.T) {
	card := NewAccessCard(AccessCardDeps{
		Current: func() accessmode.Mode { return accessmode.Default },
		Set:     func(m accessmode.Mode) error { return nil },
		Restart: func() {},
	}, 42)
	done := make(chan struct{})
	for i := 0; i < 8; i++ {
		go func(n int) {
			defer func() { done <- struct{}{} }()
			for j := 0; j < 50; j++ {
				gw := &fakeAccessGW{}
				_ = card.Show(context.Background(), gw, 42, 42)
				mode := "acc:full"
				if (n+j)%2 == 0 {
					mode = "acc:default"
				}
				_ = card.HandleCallback(context.Background(), gw, fakeAccessQ{data: mode, id: "x", sender: 42, chat: 42})
			}
		}(i)
	}
	for i := 0; i < 8; i++ {
		<-done
	}
}
