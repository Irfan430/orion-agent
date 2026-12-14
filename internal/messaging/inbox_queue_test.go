package messaging

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/irfan/orion/internal/core"
	"github.com/irfan/orion/internal/inbox"
	"github.com/irfan/orion/internal/model"
)

// S2: a message that arrives while the chat's turn runs is persisted
// in the chat's inbox BEFORE the update offset is confirmed past it,
// named on a silent editable ack card, and its row moves
// queued -> running -> done as its own turn runs after the first.
func TestBusyQueuePersistsInboxRowAndDrains(t *testing.T) {
	dir := t.TempDir()
	h := newBusyHarnessOpts(t, WithInboxPersistence(dir))
	h.setMode(BusyModeQueue)
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	cancelled := make(chan struct{}, 1)
	store := inbox.New(dir, 77)

	// The queued message's own turn must see its row as "running".
	var midMu sync.Mutex
	midStatus := inbox.Status("")
	base := firstTurnBlocker(h, started, release, cancelled)
	h.setHandler(func(ctx context.Context, chatID int64, text string, images []model.ImageContent, emit func(core.ProgressEvent)) (string, *core.TurnStats, error) {
		if text == "second" {
			if rows, err := store.Load(); err == nil && len(rows) == 1 {
				midMu.Lock()
				midStatus = rows[0].Status
				midMu.Unlock()
			}
		}
		return base(ctx, chatID, text, images, emit)
	})

	h.fake.enqueue(busyMsg(1, "first"))
	select {
	case <-started:
	case <-time.After(scaledTimeout(5 * time.Second)):
		t.Fatal("first turn did not start")
	}
	h.fake.enqueue(busyMsg(2, "second"))
	h.waitSent("Queued #1 — I'll get to this after the current task finishes")

	// The row must be durable now, while the first turn still runs.
	rows, err := store.Load()
	if err != nil {
		t.Fatalf("inbox.Load: %v", err)
	}
	if len(rows) != 1 || rows[0].UpdateID != 2 || rows[0].Kind != inbox.KindText || rows[0].Text != "second" {
		t.Fatalf("inbox rows = %+v, want one queued text row for update 2", rows)
	}
	if rows[0].Status != inbox.StatusQueued {
		t.Errorf("row status = %q, want queued while the first turn still runs", rows[0].Status)
	}
	// The ack card is silent (disable_notification) and is the only
	// "Queued" send.
	h.fake.mu.Lock()
	var ackSent queueSent
	silentFound := false
	for _, s := range h.fake.sent {
		if strings.Contains(s.Text, "Queued #1") {
			ackSent = s
			silentFound = s.Silent
		}
	}
	h.fake.mu.Unlock()
	if !silentFound {
		t.Errorf("queue ack card was not silent (disable_notification): %+v", ackSent)
	}

	close(release)
	h.waitTurns(2)
	h.waitOffset(3)
	midMu.Lock()
	got := midStatus
	midMu.Unlock()
	if got != inbox.StatusRunning {
		t.Errorf("row status during the queued turn = %q, want running", got)
	}
	// The finished row is pruned so the file holds only live queue rows.
	rows, err = store.Load()
	if err != nil {
		t.Fatalf("inbox.Load after drain: %v", err)
	}
	if len(rows) != 0 {
		t.Errorf("inbox rows after the queued turn = %+v, want none (done row pruned)", rows)
	}
	if got := h.turnsSnapshot(); len(got) != 2 || got[1].text != "second" {
		t.Errorf("turns = %v, want [first second] in arrival order", got)
	}
}

// S2: an idle turn never creates an inbox file (the running/done
// status hooks are create-free when no row exists).
func TestIdleTurnCreatesNoInboxFile(t *testing.T) {
	dir := t.TempDir()
	h := newBusyHarnessOpts(t, WithInboxPersistence(dir))
	h.fake.enqueue(busyMsg(1, "hello"))
	h.waitTurns(1)
	h.waitOffset(2)
	if store := inbox.New(dir, 77); store.Exists() {
		t.Errorf("an idle turn created %s/chats/77/inbox.json", dir)
	}
}

// S2: a photo queued during a busy turn is stored as a REFERENCE
// (kind/file_id/caption/message_id), never the bytes.
func TestInboxItemForPhotoIsAReference(t *testing.T) {
	upd := Update{UpdateID: 9, Message: &TGMessage{
		MessageID: 44,
		Chat:      TGChat{ID: 77},
		Caption:   "what is this?",
		Photo:     []TGPhotoSize{{FileID: "small"}, {FileID: "big", FileSize: 2048}},
	}}
	item, ok := inboxItemFor(upd, "what is this?")
	if !ok {
		t.Fatal("inboxItemFor(photo) = not ok, want a media reference row")
	}
	if item.Kind != inbox.KindMedia || item.Media == nil {
		t.Fatalf("item = %+v, want a media reference", item)
	}
	if item.Media.Kind != "photo" || item.Media.FileID != "big" || item.Media.Caption != "what is this?" || item.Media.MessageID != 44 {
		t.Errorf("media ref = %+v, want photo/big/caption/44", item.Media)
	}
	if item.Text != "" {
		t.Errorf("item.Text = %q, want empty (caption lives in the media ref)", item.Text)
	}
}

// S2: composeQueueAck names the position and keeps the live detail.
func TestComposeQueueAck(t *testing.T) {
	if got := composeQueueAck(2, " (10s in, running shell_exec)"); got != "⏳ Queued #2 — I'll get to this after the current task finishes. (10s in, running shell_exec)" {
		t.Errorf("composeQueueAck(2) = %q", got)
	}
	if got := composeQueueAck(0, ""); !strings.HasPrefix(got, "⏳ Queued — ") {
		t.Errorf("composeQueueAck(0) = %q, want the position-less form", got)
	}
}

// S2: inbox.Store.Exists is a create-free probe.
func TestInboxExistsProbe(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "chats", "77")
	store := inbox.NewAt(dir)
	if store.Exists() {
		t.Error("Exists = true before any Append")
	}
	if _, err := store.Append(inbox.Item{UpdateID: 1, Kind: inbox.KindText, Text: "x"}); err != nil {
		t.Fatalf("Append: %v", err)
	}
	if !store.Exists() {
		t.Error("Exists = false after Append")
	}
}
