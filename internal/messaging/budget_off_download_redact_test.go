// Owner order 2026-12-11 22:52 SGT: /budget show, /budget <number>
// set, /budget off unlimited. The show/set/infinity forms already
// existed (rc23 W4); the ordered "off" spelling did not. Rider
// (STT review minor 1): downloadFile transport errors must not
// carry the Telegram token into logs.
package messaging

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestBudgetOffSetsUnlimited(t *testing.T) {
	for _, text := range []string{"/budget off", "/budget OFF", "/budget Off", "/বাজেট off"} {
		s := newStubBudgetEnv()
		reply := dispatchBudget(t, s, nil, text)
		if !s.setCalled || s.setLimit != 0 {
			t.Errorf("%q: SetBudget called=%v limit=%d, want called with 0 (unlimited); reply:\n%s",
				text, s.setCalled, s.setLimit, reply)
		}
		if !strings.Contains(reply, "unlimited") {
			t.Errorf("%q: reply must confirm unlimited:\n%s", text, reply)
		}
	}
}

func TestBudgetOffNonOwnerRefused(t *testing.T) {
	s := newStubBudgetEnv()
	s.env.ChatID = 8 // not the owner
	reply := dispatchBudget(t, s, nil, "/budget off")
	if !strings.Contains(reply, "owner-only") {
		t.Errorf("non-owner /budget off reply must say owner-only:\n%s", reply)
	}
	if s.setCalled {
		t.Error("non-owner /budget off must never reach SetBudget")
	}
}

func TestBudgetUsageHintMentionsOff(t *testing.T) {
	s := newStubBudgetEnv()
	reply := dispatchBudget(t, s, nil, "/budget abc")
	if !strings.Contains(reply, "/budget off") {
		t.Errorf("usage hint must name the ordered /budget off form:\n%s", reply)
	}
}

// failingDownloadTransport answers getFile normally, then fails the
// file download at transport level. http.Client wraps a RoundTripper
// error in *url.Error embedding the full request URL — which for
// /file/bot<token>/... carries the bot token. That is exactly the
// error downloadFile used to return (and PollStream logs) verbatim.
type failingDownloadTransport struct{}

func (failingDownloadTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if strings.Contains(req.URL.Path, "/getFile") {
		body := `{"ok":true,"result":{"file_path":"voice/file_1.ogg"}}`
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    req,
		}, nil
	}
	return nil, errors.New("dial tcp: connection refused")
}

// controlCharFilePathTransport answers getFile with a file_path
// carrying a control character. downloadFile splices that path into
// the token-bearing download URL, so http.NewRequestWithContext
// fails at request-build time with a *url.Error quoting the whole
// URL — the build-path twin of the transport failure above.
type controlCharFilePathTransport struct{}

func (controlCharFilePathTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	body := "{\"ok\":true,\"result\":{\"file_path\":\"voice/\\u0001file.ogg\"}}"
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    req,
	}, nil
}

func TestDownloadFileErrorRedactsToken(t *testing.T) {
	const token = "123456:SECRET-BOT-TOKEN-xyz"
	g, err := NewTelegramGateway(token,
		WithBaseURL("https://telegram.invalid"),
		WithHTTPClient(&http.Client{Transport: failingDownloadTransport{}}),
	)
	if err != nil {
		t.Fatalf("NewTelegramGateway: %v", err)
	}
	for _, tc := range []struct {
		name string
		call func() error
	}{
		{"voice", func() error { _, _, err := g.downloadVoice(context.Background(), "file-id"); return err }},
		{"photo", func() error { _, err := g.downloadPhoto(context.Background(), "file-id"); return err }},
	} {
		err := tc.call()
		if err == nil {
			t.Fatalf("%s: expected download error, got nil", tc.name)
		}
		if strings.Contains(err.Error(), token) {
			t.Errorf("%s: download error leaks the bot token: %v", tc.name, err)
		}
		if strings.Contains(err.Error(), "SECRET-BOT-TOKEN") {
			t.Errorf("%s: download error leaks token material: %v", tc.name, err)
		}
		// The error stays useful: it names the kind and the cause.
		if !strings.Contains(err.Error(), "connection refused") {
			t.Errorf("%s: download error lost the underlying cause: %v", tc.name, err)
		}
		// Unwrapping one level (as a log chain might) stays clean too.
		if u := errors.Unwrap(err); u != nil && strings.Contains(u.Error(), token) {
			t.Errorf("%s: unwrapped download error leaks the bot token: %v", tc.name, u)
		}
	}

	// Request-build path: a control character in the
	// server-supplied file_path makes NewRequestWithContext fail
	// before any transport runs, quoting the token-bearing URL.
	// The returned error (and its unwrap) must be token-free.
	g2, err := NewTelegramGateway(token,
		WithBaseURL("https://telegram.invalid"),
		WithHTTPClient(&http.Client{Transport: controlCharFilePathTransport{}}),
	)
	if err != nil {
		t.Fatalf("NewTelegramGateway (build path): %v", err)
	}
	_, _, err = g2.downloadVoice(context.Background(), "file-id")
	if err == nil {
		t.Fatal("build path: expected download error, got nil")
	}
	if strings.Contains(err.Error(), token) || strings.Contains(err.Error(), "SECRET-BOT-TOKEN") {
		t.Errorf("build path: download error leaks the bot token: %v", err)
	}
	if !strings.Contains(err.Error(), "[redacted]") {
		t.Errorf("build path: download error does not show the redaction marker: %v", err)
	}
	if u := errors.Unwrap(err); u != nil && strings.Contains(u.Error(), token) {
		t.Errorf("build path: unwrapped download error leaks the bot token: %v", u)
	}
}
