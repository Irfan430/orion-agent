package messaging

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/irfan/orion/internal/core"
	"github.com/irfan/orion/internal/model"
)

// Card-UX fix round 3 pinning tests (binding verdict FAIL 1 P2
// @ 97110b9): credentialHeaderRe's value class terminated at an
// interior quote, Cookie/Set-Cookie were missing, and the
// X_Api_Key underscore spelling leaked; error/panic apologies
// used RedactSecrets only; a spurious "(stopped)" went out for
// an empty reply with no partial when leftovers forced fresh.

// P2: every header spelling the verdict named, pinned. The value
// must be consumed to end of line — an interior quote must not
// terminate it and leak the quoted credential after it.
func TestCardFix3HeaderRedactionSpellings(t *testing.T) {
	const secret = "abcdefgh1234secret"
	for _, in := range []string{
		`Authorization: Bearer "` + secret + `"`,
		"Authorization: Bearer '" + secret + "'",
		`Authorization: Token "prefix" ` + secret,
		"Cookie: session=" + secret,
		"cookie: session=" + secret + "; theme=dark",
		"Set-Cookie: session=" + secret + "; HttpOnly",
		"set-cookie: session=" + secret,
		`curl -H "Cookie: session=` + secret + `" https://example.com`,
		"X_Api_Key: " + secret,
		"x_api_key: " + secret,
		"X-Api_Key: " + secret,
		"X_Api-Key: " + secret,
		"X_Api_Key=" + secret,
		`{"X_Api_Key": "` + secret + `"}`,
	} {
		got := RedactDisplayText(in)
		if strings.Contains(got, secret) {
			t.Errorf("RedactDisplayText(%q) = %q, header value leaked", in, got)
		}
		if !strings.Contains(got, "[redacted]") {
			t.Errorf("RedactDisplayText(%q) = %q, want [redacted]", in, got)
		}
	}
	// The next line survives: consumption stops at end of line.
	got := RedactDisplayText("Authorization: Bearer \"" + secret + "\"\nnext line stays")
	if strings.Contains(got, secret) || !strings.Contains(got, "next line stays") {
		t.Errorf("RedactDisplayText multiline = %q, want secret gone, next line kept", got)
	}
	// Prose naming these headers without a value assignment is
	// not a credential and passes through.
	for _, in := range []string{
		"Cookie settings are in the browser menu",
		"Set-Cookie handling is automatic",
	} {
		if got := RedactDisplayText(in); got != in {
			t.Errorf("RedactDisplayText(%q) = %q, want unchanged", in, got)
		}
	}
}

// Observation: the error apology must use full display redaction,
// not RedactSecrets alone — a header value or credential path in
// the error text must not reach the chat.
func TestCardFix3ErrorApologyDisplayRedaction(t *testing.T) {
	err := errors.New(`provider failed: Authorization: Bearer "abcdefgh1234secret" reading ~/.ssh/id_rsa`)
	got := userErrorMessage(err)
	for _, leak := range []string{"abcdefgh1234secret", "id_rsa", ".ssh"} {
		if strings.Contains(got, leak) {
			t.Errorf("userErrorMessage = %q, leaks %q", got, leak)
		}
	}
	if !strings.Contains(got, "Sorry, I hit an error") {
		t.Errorf("userErrorMessage = %q, want apology form kept", got)
	}
}

// Observation, panic path: same full display redaction for the
// panic apology.
func TestCardFix3PanicApologyDisplayRedaction(t *testing.T) {
	fake := &streamFake{updates: []Update{
		{UpdateID: 1, Message: &TGMessage{MessageID: 1, Chat: TGChat{ID: 93}, Text: "go", From: &TGUser{ID: 93}}},
	}}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	g := newTestGateway(t, srv)
	handler := func(ctx context.Context, chatID int64, text string, images []model.ImageContent, emit func(core.ProgressEvent)) (string, *core.TurnStats, error) {
		panic(`boom Cookie: session=abcdefgh1234secret`)
	}
	cancel, errCh := runPollStream(t, g, handler)
	defer stopPollStream(t, cancel, errCh)

	waitFor(t, "panic apology sent", func() bool {
		sent, _, _ := fake.snapshot()
		return len(sent) > 0 && strings.Contains(sent[len(sent)-1].Text, "Sorry, I hit an error")
	})
	sent, _, _ := fake.snapshot()
	for _, m := range sent {
		if strings.Contains(m.Text, "abcdefgh1234secret") {
			t.Fatalf("panic apology leaked cookie value: %q", m.Text)
		}
	}
}

// P3: empty reply + no partial + leftovers present sent a
// spurious "⏹ (stopped)" — forceFresh (set because leftovers
// exist) bypassed finishStopped's nothing-shown-nothing-sent
// rule. Only the leftover final must go out.
func TestCardFix3NoSpuriousStoppedWithLeftovers(t *testing.T) {
	fake := &streamFake{updates: []Update{
		{UpdateID: 1, Message: &TGMessage{MessageID: 1, Chat: TGChat{ID: 94}, Text: "main", From: &TGUser{ID: 94}}},
	}}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	g := newTestGateway(t, srv)
	var leftoverOnce sync.Once
	g.SetSteerLeftoversFor(func(chatID int64) []core.SteeredMessage {
		var out []core.SteeredMessage
		leftoverOnce.Do(func() {
			out = []core.SteeredMessage{{Text: "leftover", UpdateID: 99}}
		})
		return out
	})
	handler := func(ctx context.Context, chatID int64, text string, images []model.ImageContent, emit func(core.ProgressEvent)) (string, *core.TurnStats, error) {
		if text == "leftover" {
			return "LEFTOVER FINAL", nil, nil
		}
		return "", nil, nil // suppressed, nothing streamed
	}
	cancel, errCh := runPollStream(t, g, handler)
	defer stopPollStream(t, cancel, errCh)

	waitFor(t, "leftover final sent", func() bool {
		sent, _, _ := fake.snapshot()
		return len(sent) > 0 && sent[len(sent)-1].Text == "LEFTOVER FINAL"
	})
	// Give any spurious stopped note a chance to land after it.
	time.Sleep(300 * time.Millisecond)
	sent, edits, _ := fake.snapshot()
	for _, m := range sent {
		if strings.Contains(m.Text, "(stopped)") {
			t.Fatalf("spurious stopped note sent: %+v", sent)
		}
	}
	for _, e := range edits {
		if strings.Contains(e.Text, "(stopped)") {
			t.Fatalf("spurious stopped edit: %+v", edits)
		}
	}
	if len(sent) != 1 || sent[0].Text != "LEFTOVER FINAL" {
		t.Fatalf("sent = %+v, want only the leftover final", sent)
	}
}
