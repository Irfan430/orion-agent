package messaging

// S2 fix round 1 (Muse #1 review 2026-12-15-0055):
//   P1 — reply-to-run photo/voice was steered with an EMPTY text
//        (the busy path read upd.Message.Text, empty for photo and
//        voice) and the content was dropped.
//   P2 — the queue row used upd.Message.Text too: a queued voice turn
//        wrote no row, a queued photo row had no caption.
//   P3 — queue position counted the running row; Prune could drop
//        queued rows.
//
// These tests drive the gateway's busy-arrival policy directly
// (handleBusyArrival) with the turn's own text (caption / transcript),
// the shape handleTurn passes.

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/inbox"
)

type s2FixGateway struct {
	t    *testing.T
	fake *queueFake
	gw   *TelegramGateway
	dir  string
	mode BusyMode
	// steers records every steerFor call.
	steers []steerCall
	// accept toggles whether the steer hook accepts.
	accept bool
}

func newS2FixGateway(t *testing.T) *s2FixGateway {
	t.Helper()
	fake := newQueueFake()
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	gw, err := NewTelegramGateway(testToken, WithBaseURL(srv.URL), WithAllowedChats(77), WithInboxPersistence(dir))
	if err != nil {
		t.Fatal(err)
	}
	h := &s2FixGateway{t: t, fake: fake, gw: gw, dir: dir, mode: BusyModeQueue, accept: true}
	gw.SetBusyModeFor(func(chatID int64) BusyMode { return h.mode })
	gw.SetSteerFor(func(chatID int64, text string, updateID int64) bool {
		h.steers = append(h.steers, steerCall{chatID, text, updateID})
		return h.accept
	})
	return h
}

// busyStateFor registers a fake running turn for chat 77 whose own
// message id is turnMsgID.
func (h *s2FixGateway) busyStateFor(turnMsgID int64) *busyState {
	ctx, cancel := context.WithCancel(context.Background())
	h.t.Cleanup(cancel)
	st := h.gw.registerBusy(77, ctx, cancel, "test")
	st.noteMessageID(turnMsgID)
	return st
}

func photoReplyUpdate(id int64, replyTo int64, caption string) Update {
	return Update{UpdateID: id, Message: &TGMessage{
		MessageID: id,
		Chat:      TGChat{ID: 77},
		From:      &TGUser{ID: 77},
		Caption:   caption,
		Photo: []TGPhotoSize{
			{FileID: "small", Width: 90, Height: 67},
			{FileID: "big", Width: 1280, Height: 960},
		},
		ReplyToMessage: &TGReplyMessage{MessageID: replyTo},
	}}
}

func voiceReplyUpdate(id int64, replyTo int64) Update {
	return Update{UpdateID: id, Message: &TGMessage{
		MessageID:      id,
		Chat:           TGChat{ID: 77},
		From:           &TGUser{ID: 77},
		Voice:          &TGVoice{FileID: "voice-1", Duration: 4, MimeType: "audio/ogg"},
		ReplyToMessage: &TGReplyMessage{MessageID: replyTo},
	}}
}

// P1: a photo that replies to the running turn's own message must NOT
// be steered (a caption-only steer would drop the image) — it queues,
// and the row carries the caption + the largest photo reference.
func TestS2Fix1PhotoReplyToRunQueuesNotSteers(t *testing.T) {
	h := newS2FixGateway(t)
	st := h.busyStateFor(4242)
	caption := "এই ছবিতে কী আছে?"
	upd := photoReplyUpdate(501, 4242, caption)

	consumed := h.gw.handleBusyArrival(context.Background(), 77, st, upd, caption, true)
	if consumed {
		t.Fatal("photo reply was consumed (steered) — an image turn must queue instead")
	}
	if len(h.steers) != 0 {
		t.Errorf("steerFor calls = %v, want none for an image turn", h.steers)
	}
	rows, err := inbox.New(h.dir, 77).Load()
	if err != nil {
		t.Fatalf("inbox.Load: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("inbox rows = %+v, want exactly one queued row for the photo", rows)
	}
	row := rows[0]
	if row.Kind != inbox.KindMedia || row.Media == nil {
		t.Fatalf("row = %+v, want a media reference row", row)
	}
	if row.Media.FileID != "big" {
		t.Errorf("row media file_id = %q, want the largest size \"big\"", row.Media.FileID)
	}
	if row.Media.Caption != caption {
		t.Errorf("row media caption = %q, want %q (P2: caption must survive)", row.Media.Caption, caption)
	}
	if !h.sentContaining("Queued #1") {
		t.Errorf("no queue ack sent for the queued photo; sent = %v", h.sentTexts())
	}
}

// P1: a voice note that replies to the running turn's own message
// steers with the TRANSCRIPT (not with the empty Message.Text).
func TestS2Fix1VoiceReplyToRunSteersWithTranscript(t *testing.T) {
	h := newS2FixGateway(t)
	st := h.busyStateFor(4242)
	transcript := "আজকের আবহাওয়া কেমন?"
	upd := voiceReplyUpdate(502, 4242)

	consumed := h.gw.handleBusyArrival(context.Background(), 77, st, upd, transcript, false)
	if !consumed {
		t.Fatal("voice reply was not steered although the run accepts and there is a transcript")
	}
	if len(h.steers) != 1 || h.steers[0].text != transcript || h.steers[0].updateID != 502 {
		t.Errorf("steerFor calls = %+v, want one call with the transcript %q for update 502", h.steers, transcript)
	}
	if rows, _ := inbox.New(h.dir, 77).Load(); len(rows) != 0 {
		t.Errorf("steered voice wrote inbox rows %+v, want none (it was consumed by the run)", rows)
	}
}

// P1 defence: an empty / whitespace text is never steered, even when
// the arrival is related and the run would accept.
func TestS2Fix1EmptyTextNeverSteers(t *testing.T) {
	h := newS2FixGateway(t)
	st := h.busyStateFor(4242)
	upd := voiceReplyUpdate(503, 4242)

	if consumed := h.gw.handleBusyArrival(context.Background(), 77, st, upd, "   ", false); consumed {
		t.Fatal("empty-text arrival was steered")
	}
	if len(h.steers) != 0 {
		t.Errorf("steerFor calls = %+v, want none for empty text", h.steers)
	}
}

// P1: explicit steer mode with an image turn also queues (never
// caption-steers the photo away).
func TestS2Fix1ImageTurnNeverSteersEvenInSteerMode(t *testing.T) {
	h := newS2FixGateway(t)
	h.mode = BusyModeSteer
	st := h.busyStateFor(4242)
	upd := photoReplyUpdate(504, 4242, "dekhো")

	if consumed := h.gw.handleBusyArrival(context.Background(), 77, st, upd, "dekhো", true); consumed {
		t.Fatal("image turn was steered in steer mode")
	}
	if len(h.steers) != 0 {
		t.Errorf("steerFor calls = %+v, want none for an image turn in steer mode", h.steers)
	}
	rows, _ := inbox.New(h.dir, 77).Load()
	if len(rows) != 1 {
		t.Fatalf("inbox rows = %+v, want one queued photo row", rows)
	}
}

// P2: a queued voice turn persists a row carrying its transcript text.
func TestS2Fix1QueueVoicePersistsRow(t *testing.T) {
	h := newS2FixGateway(t)
	st := h.busyStateFor(4242) // voice NOT related to the run: queues
	h.steers = nil
	transcript := "নোট: কাল সকাল ৯টায় মিটিং"
	upd := voiceReplyUpdate(505, 0)

	if consumed := h.gw.handleBusyArrival(context.Background(), 77, st, upd, transcript, false); consumed {
		t.Fatal("unrelated voice was steered")
	}
	rows, err := inbox.New(h.dir, 77).Load()
	if err != nil {
		t.Fatalf("inbox.Load: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("inbox rows = %+v, want one row for the queued voice turn", rows)
	}
	if rows[0].Text != transcript {
		t.Errorf("row text = %q, want the transcript %q", rows[0].Text, transcript)
	}
}

// P3: the queue ack position counts QUEUED rows only — a running row
// (a formerly-queued message whose turn is running now) is not ahead
// of a new arrival.
func TestS2Fix1QueuePositionCountsQueuedOnly(t *testing.T) {
	h := newS2FixGateway(t)
	store := inbox.New(h.dir, 77)
	if _, err := store.Append(inbox.Item{UpdateID: 900, Kind: inbox.KindText, Text: "running one"}); err != nil {
		t.Fatalf("Append: %v", err)
	}
	if _, err := store.SetStatus(900, inbox.StatusRunning); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	st := h.busyStateFor(4242)
	if consumed := h.gw.handleBusyArrival(context.Background(), 77, st, busyMsg(901, "next"), "next", false); consumed {
		t.Fatal("arrival was steered")
	}
	// The first WAITING message is #1, not #2.
	if got := h.sentContaining("Queued #1"); !got {
		t.Errorf("ack did not say Queued #1 (running row must not count); sent = %v", h.sentTexts())
	}
}

func (h *s2FixGateway) sentTexts() []string {
	h.fake.mu.Lock()
	defer h.fake.mu.Unlock()
	out := make([]string, 0, len(h.fake.sent))
	for _, s := range h.fake.sent {
		out = append(out, s.Text)
	}
	return out
}

func (h *s2FixGateway) sentContaining(substr string) bool {
	for _, s := range h.sentTexts() {
		if strings.Contains(s, substr) {
			return true
		}
	}
	return false
}
