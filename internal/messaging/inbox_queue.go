// S2 (multitask harness): the owner-message queue.
//
// When a message arrives while this chat's turn is running and it is
// not related to it (not a reply to the run's own message, not an
// answer to a pending question, not /steer), it is queued instead of
// interrupting the run. This file holds the gateway-side wiring:
//
//   - the row is persisted to <data_dir>/chats/<chat>/inbox.json
//     (internal/inbox: flock + atomic 0600 write, deduped by the
//     Telegram update_id) at the top of the busy path — i.e. BEFORE
//     the update offset is confirmed past that update, so a crash
//     between the ack and the confirm cannot lose the message;
//   - the queue ack is ONE editable silent card per busy turn
//     (disable_notification), edited in place as further messages
//     queue and naming the position;
//   - the queued message still runs through the existing FIFO ticket
//     queue + per-chat lock, so it starts in arrival order right after
//     the running turn ends (no second dispatcher: one delivery path,
//     no double-run risk). The row is marked running when its turn
//     takes the lock and done when the turn finishes.
//
// Media items are stored as a REFERENCE only (kind/file_id/caption/
// message_id); the bytes stay Telegram's — that lane is Muse #2's.
package messaging

import (
	"strings"
	"time"

	"github.com/irfan/orion/internal/inbox"
)

// WithInboxPersistence points the gateway's owner-message inbox at
// dataDir (<dataDir>/chats/<chat>/inbox.json). An empty dataDir
// leaves queueing in-memory only: the message still runs after the
// running turn via the per-chat lock, but nothing survives a crash.
func WithInboxPersistence(dataDir string) GatewayOption {
	return func(g *TelegramGateway) {
		if strings.TrimSpace(dataDir) == "" {
			return
		}
		g.inboxDir = dataDir
	}
}

// inboxStoreFor returns this chat's inbox store, or nil when inbox
// persistence is not configured.
func (g *TelegramGateway) inboxStoreFor(chatID int64) *inbox.Store {
	if g == nil || g.inboxDir == "" {
		return nil
	}
	return inbox.New(g.inboxDir, chatID)
}

// inboxItemFor builds the inbox row for an update: a text message
// carries its text; a message with an attachment carries a reference
// (photo: the largest size's file_id + the caption/text). ok is false
// when there is neither text nor a referenceable attachment.
func inboxItemFor(upd Update, text string) (inbox.Item, bool) {
	item := inbox.Item{
		UpdateID:     upd.UpdateID,
		ReceivedAt:   time.Now(),
		Status:       inbox.StatusQueued,
		ReplyToMsgID: upd.Message.ReplyToID(),
	}
	if upd.Message.HasPhoto() {
		sizes := upd.Message.Photo
		largest := sizes[len(sizes)-1]
		item.Kind = inbox.KindMedia
		item.Media = &inbox.Media{
			Kind:      "photo",
			FileID:    largest.FileID,
			Caption:   text,
			MessageID: upd.Message.MessageID,
		}
		return item, true
	}
	if strings.TrimSpace(text) == "" {
		return inbox.Item{}, false
	}
	item.Kind = inbox.KindText
	item.Text = text
	return item, true
}

// queueOwnerMessage persists the owner's message in this chat's inbox
// (dedupe: a re-delivered update finds its own row and is not queued
// twice) and returns its 1-based position in the queue. ok is false
// when nothing was persisted (no inbox dir, empty message, or a store
// error — logged, never fatal: the message still runs via the lock).
func (g *TelegramGateway) queueOwnerMessage(chatID int64, upd Update, text string) (int, bool) {
	st := g.inboxStoreFor(chatID)
	if st == nil {
		return 0, false
	}
	item, ok := inboxItemFor(upd, text)
	if !ok {
		return 0, false
	}
	if _, err := st.Append(item); err != nil {
		g.logf("telegram poll: inbox queue to chat %d failed (message still runs after the current turn): %v", chatID, err)
		return 0, false
	}
	// Position = rows still WAITING (queued only): a running row is not
	// ahead of this arrival (S2 fix round 1, P3).
	n, err := st.Queued()
	if err != nil || n < 1 {
		n = 1
	}
	return n, true
}

// setInboxStatus transitions the row for updateID, touching the store
// only when an inbox file exists for the chat (an idle turn never
// creates one).
func (g *TelegramGateway) setInboxStatus(chatID, updateID int64, status inbox.Status) {
	st := g.inboxStoreFor(chatID)
	if st == nil || updateID == 0 || !st.Exists() {
		return
	}
	if _, err := st.SetStatus(updateID, status); err != nil {
		g.logf("telegram poll: inbox status %s for chat %d failed: %v", status, chatID, err)
	}
}

// beginInboxRow marks a queued message's row running as its own turn
// takes the per-chat lock. The caller defers finishInboxRow.
func (g *TelegramGateway) beginInboxRow(chatID, updateID int64) {
	g.setInboxStatus(chatID, updateID, inbox.StatusRunning)
}

// finishInboxRow marks the turn's row done and prunes finished rows:
// Prune(0) drops every done row and NEVER a live (queued/running) row
// — the file keeps only the live queue after a turn (S2 fix round 1,
// P3: the old Prune(max) cap could drop queued rows).
func (g *TelegramGateway) finishInboxRow(chatID, updateID int64) {
	st := g.inboxStoreFor(chatID)
	if st == nil || updateID == 0 || !st.Exists() {
		return
	}
	if _, err := st.SetStatus(updateID, inbox.StatusDone); err != nil {
		g.logf("telegram poll: inbox done for chat %d failed: %v", chatID, err)
		return
	}
	if _, err := st.Prune(0); err != nil {
		g.logf("telegram poll: inbox prune for chat %d failed: %v", chatID, err)
	}
}
