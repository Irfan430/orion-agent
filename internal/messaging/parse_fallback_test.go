package messaging

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// parseFallbackFake is a fake Bot API that rejects any request
// carrying a parse_mode with Telegram's 400 "can't parse entities"
// error (the failure an unescaped/truncated entity in rendered HTML
// produces), and records every call so tests can prove the plain
// retry happened exactly once with parse_mode stripped. When
// failAll is set every call fails with failDesc/failCode instead,
// to prove non-parse errors are NOT retried.
type parseFallbackFake struct {
	mu       sync.Mutex
	calls    []parseFallbackCall
	failAll  bool
	failCode int
	failDesc string
	// failPlain makes the plain (no parse_mode) retry fail too.
	failPlain bool
}

type parseFallbackCall struct {
	Method    string
	Text      string
	ParseMode string
	HasMarkup bool
}

func (f *parseFallbackFake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Text        string          `json:"text"`
		ParseMode   string          `json:"parse_mode"`
		ReplyMarkup json.RawMessage `json:"reply_markup"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	method := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]

	f.mu.Lock()
	f.calls = append(f.calls, parseFallbackCall{
		Method: method, Text: body.Text, ParseMode: body.ParseMode,
		HasMarkup: len(body.ReplyMarkup) > 0,
	})
	failAll, failCode, failDesc, failPlain := f.failAll, f.failCode, f.failDesc, f.failPlain
	f.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	writeErr := func(code int, desc string) {
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok": false, "error_code": code, "description": desc,
		})
	}
	switch {
	case failAll:
		writeErr(failCode, failDesc)
	case body.ParseMode != "":
		writeErr(400, "Bad Request: can't parse entities: Unsupported start tag \"x\" at byte offset 3")
	case failPlain:
		writeErr(400, "Bad Request: message to edit not found")
	default:
		_ = json.NewEncoder(w).Encode(map[string]any{
			"ok": true, "result": map[string]any{"message_id": 99},
		})
	}
}

func (f *parseFallbackFake) snapshot() []parseFallbackCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]parseFallbackCall(nil), f.calls...)
}

func newParseFallbackGateway(t *testing.T, fake *parseFallbackFake) *TelegramGateway {
	t.Helper()
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	return newTestGateway(t, srv)
}

// TestSendMessageHTMLParseFallback: a parse-entity 400 on the HTML
// card send must not lose the message — it is resent once as plain
// text (same text, no parse_mode) and the plain send's id returned.
func TestSendMessageHTMLParseFallback(t *testing.T) {
	fake := &parseFallbackFake{}
	g := newParseFallbackGateway(t, fake)

	id, err := g.SendMessageHTML(context.Background(), 42, "💻 <b>terminal</b> <x>")
	if err != nil {
		t.Fatalf("SendMessageHTML: %v", err)
	}
	if id != 99 {
		t.Fatalf("message_id = %d, want 99 from the plain retry", id)
	}
	calls := fake.snapshot()
	if len(calls) != 2 {
		t.Fatalf("calls = %+v, want HTML attempt + one plain retry", calls)
	}
	if calls[0].Method != "sendMessage" || calls[0].ParseMode != "HTML" {
		t.Fatalf("first call = %+v, want sendMessage with parse_mode HTML", calls[0])
	}
	if calls[1].Method != "sendMessage" || calls[1].ParseMode != "" || calls[1].Text != calls[0].Text {
		t.Fatalf("retry = %+v, want same text with no parse_mode", calls[1])
	}
}

// TestEditMessageTextParseFallback: the streaming card edit path
// gets the same one-shot plain retry.
func TestEditMessageTextParseFallback(t *testing.T) {
	fake := &parseFallbackFake{}
	g := newParseFallbackGateway(t, fake)

	if err := g.EditMessageText(context.Background(), 42, 7, "💻 <b>terminal</b> <x>"); err != nil {
		t.Fatalf("EditMessageText: %v", err)
	}
	calls := fake.snapshot()
	if len(calls) != 2 {
		t.Fatalf("calls = %+v, want HTML attempt + one plain retry", calls)
	}
	if calls[0].Method != "editMessageText" || calls[0].ParseMode != "HTML" {
		t.Fatalf("first call = %+v, want editMessageText with parse_mode HTML", calls[0])
	}
	if calls[1].Method != "editMessageText" || calls[1].ParseMode != "" || calls[1].Text != calls[0].Text {
		t.Fatalf("retry = %+v, want same text with no parse_mode", calls[1])
	}
}

// TestEditMessageTextMarkupParseFallback: the markup edit (approval
// / question outcome, keyboard removal) retries plain but must keep
// the reply_markup — dropping it would leave dead buttons behind.
func TestEditMessageTextMarkupParseFallback(t *testing.T) {
	fake := &parseFallbackFake{}
	g := newParseFallbackGateway(t, fake)

	markup := InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{}}
	if err := g.EditMessageTextMarkup(context.Background(), 42, 7, "⚠️ <x> outcome", markup); err != nil {
		t.Fatalf("EditMessageTextMarkup: %v", err)
	}
	calls := fake.snapshot()
	if len(calls) != 2 {
		t.Fatalf("calls = %+v, want HTML attempt + one plain retry", calls)
	}
	if calls[1].ParseMode != "" || !calls[1].HasMarkup || calls[1].Text != calls[0].Text {
		t.Fatalf("retry = %+v, want same text, no parse_mode, markup preserved", calls[1])
	}
}

// TestParseFallbackNotRetriedOnOtherErrors: only a parse-entity 400
// triggers the plain retry. Any other failure (here a 403 and a
// non-parse 400) must surface immediately with exactly one call —
// retrying could duplicate a message Telegram actually accepted.
func TestParseFallbackNotRetriedOnOtherErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		code int
		desc string
	}{
		{"forbidden", 403, "Forbidden: bot was blocked by the user"},
		{"other 400", 400, "Bad Request: chat not found"},
		{"parse text but 500", 500, "Internal Server Error: can't parse entities"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &parseFallbackFake{failAll: true, failCode: tc.code, failDesc: tc.desc}
			g := newParseFallbackGateway(t, fake)

			if _, err := g.SendMessageHTML(context.Background(), 42, "<b>x</b>"); err == nil {
				t.Fatal("SendMessageHTML succeeded, want the API error")
			}
			if err := g.EditMessageText(context.Background(), 42, 7, "<b>x</b>"); err == nil {
				t.Fatal("EditMessageText succeeded, want the API error")
			}
			if calls := fake.snapshot(); len(calls) != 2 {
				t.Fatalf("calls = %+v, want exactly one attempt per operation (no retry)", calls)
			}
		})
	}
}

// TestParseFallbackFailureSurfacesOnce: if the plain retry also
// fails, that error surfaces and there is no third attempt.
func TestParseFallbackFailureSurfacesOnce(t *testing.T) {
	fake := &parseFallbackFake{failPlain: true}
	g := newParseFallbackGateway(t, fake)

	err := g.EditMessageText(context.Background(), 42, 7, "<b>x</b> <y>")
	if err == nil || !strings.Contains(err.Error(), "message to edit not found") {
		t.Fatalf("EditMessageText error = %v, want the plain retry's error", err)
	}
	if calls := fake.snapshot(); len(calls) != 2 {
		t.Fatalf("calls = %+v, want HTML attempt + exactly one plain retry", calls)
	}
}
