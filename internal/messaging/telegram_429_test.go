package messaging

// Telegram 429 / retry_after tests (P0 #4). The Bot API answers flood
// control with HTTP 429, error_code 429, and parameters.retry_after
// (seconds the client must wait before repeating the request). A 429
// means the request was NOT processed, so repeating it after the wait
// cannot duplicate a message or an edit.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/irfan/orion/internal/accessmode"
	"github.com/irfan/orion/internal/config"
)

// tg429Fake answers the first failN calls to each method with a 429
// carrying retry_after, then succeeds. It records per-method call
// counts and arrival times.
type tg429Fake struct {
	mu         sync.Mutex
	failN      map[string]int // method -> remaining 429s to serve
	retryAfter int            // seconds; <0 omits parameters entirely
	calls      map[string]int
	arrivals   map[string][]time.Time
	updates    []Update // served by getUpdates once its 429s are spent
	fileFailN  int      // remaining 429s for the /file/ download GET
}

func (f *tg429Fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_, _ = io.Copy(io.Discard, r.Body) // drain multipart uploads
	if strings.Contains(r.URL.Path, "/file/") {
		f.mu.Lock()
		if f.calls == nil {
			f.calls = map[string]int{}
			f.arrivals = map[string][]time.Time{}
		}
		f.calls["fileDownload"]++
		fail := f.fileFailN > 0
		if fail {
			f.fileFailN--
		}
		retryAfter := f.retryAfter
		f.mu.Unlock()
		if fail {
			w.Header().Set("Retry-After", fmt.Sprint(retryAfter))
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte("file-bytes"))
		return
	}
	method := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
	f.mu.Lock()
	if f.calls == nil {
		f.calls = map[string]int{}
		f.arrivals = map[string][]time.Time{}
	}
	f.calls[method]++
	f.arrivals[method] = append(f.arrivals[method], time.Now())
	fail := f.failN[method] > 0
	if fail {
		f.failN[method]--
	}
	retryAfter := f.retryAfter
	updates := f.updates
	if method == "getUpdates" && !fail {
		f.updates = nil // serve the batch once, then empty polls
	}
	f.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	if fail {
		w.WriteHeader(http.StatusTooManyRequests)
		if retryAfter >= 0 {
			fmt.Fprintf(w, `{"ok":false,"error_code":429,"description":"Too Many Requests: retry after %d","parameters":{"retry_after":%d}}`, retryAfter, retryAfter)
		} else {
			fmt.Fprint(w, `{"ok":false,"error_code":429,"description":"Too Many Requests"}`)
		}
		return
	}
	switch method {
	case "getUpdates":
		if updates == nil {
			updates = []Update{}
		}
		fmt.Fprintf(w, `{"ok":true,"result":%s}`, mustJSON(updates))
	case "sendMessage":
		fmt.Fprint(w, `{"ok":true,"result":{"message_id":42}}`)
	case "getFile":
		fmt.Fprint(w, `{"ok":true,"result":{"file_path":"photos/x.jpg"}}`)
	default:
		fmt.Fprint(w, `{"ok":true,"result":true}`)
	}
}

func (f *tg429Fake) callCount(method string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[method]
}

func (f *tg429Fake) arrivalGap(method string) time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	a := f.arrivals[method]
	if len(a) < 2 {
		return 0
	}
	return a[1].Sub(a[0])
}

func mustJSON(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(data)
}

func newTG429Gateway(t *testing.T, fake *tg429Fake) *TelegramGateway {
	t.Helper()
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	g, err := NewTelegramGateway(testToken, WithBaseURL(srv.URL), WithAllowedChats(77))
	if err != nil {
		t.Fatalf("NewTelegramGateway: %v", err)
	}
	return g
}

// A sendMessage that hits flood control must wait retry_after and
// then deliver — not drop the message on the first 429.
func TestTelegramSendMessage429RetryAfterThenSucceeds(t *testing.T) {
	fake := &tg429Fake{failN: map[string]int{"sendMessage": 1}, retryAfter: 1}
	g := newTG429Gateway(t, fake)

	start := time.Now()
	if err := g.SendMessage(context.Background(), 77, "hello"); err != nil {
		t.Fatalf("SendMessage after one 429: %v (message lost)", err)
	}
	if got := fake.callCount("sendMessage"); got != 2 {
		t.Fatalf("sendMessage calls = %d, want 2 (429 + retry)", got)
	}
	if gap := fake.arrivalGap("sendMessage"); gap < time.Second {
		t.Fatalf("retry arrived %v after the 429, want >= retry_after 1s", gap)
	}
	if elapsed := time.Since(start); elapsed < time.Second {
		t.Fatalf("SendMessage returned in %v, want it to wait out retry_after", elapsed)
	}
}

// The wait between 429 retries is context-cancellable: cancelling
// must return promptly instead of sleeping out a long retry_after.
func TestTelegram429WaitContextCancellable(t *testing.T) {
	fake := &tg429Fake{failN: map[string]int{"sendMessage": 10}, retryAfter: 30}
	g := newTG429Gateway(t, fake)

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(100 * time.Millisecond)
		cancel()
	}()
	start := time.Now()
	err := g.SendMessage(ctx, 77, "hello")
	if err == nil {
		t.Fatal("SendMessage succeeded despite cancellation during the 429 wait")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("SendMessage error = %v, want context.Canceled", err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("SendMessage took %v after cancel, want prompt return", elapsed)
	}
	if got := fake.callCount("sendMessage"); got != 1 {
		t.Fatalf("sendMessage calls = %d, want 1 (no retry after cancel)", got)
	}
}

// A getUpdates 429 must make the poll loop wait retry_after (not its
// generic 1s transient backoff, which hammers Telegram during the
// flood wait) and the pending update must still be delivered.
func TestTelegramPoll429WaitsRetryAfterAndDeliversUpdate(t *testing.T) {
	fake := &tg429Fake{
		failN:      map[string]int{"getUpdates": 1},
		retryAfter: 2,
		updates: []Update{
			{UpdateID: 100, Message: &TGMessage{MessageID: 1, Chat: TGChat{ID: 77}, Text: "hi", From: &TGUser{ID: 77}}},
		},
	}
	g := newTG429Gateway(t, fake)
	turn := &okTurn{}
	cancel, errCh := runPollStream(t, g, turn.fn)
	waitForLong(t, "update delivered after poll 429", func() bool {
		return len(turn.texts()) >= 1
	})
	stopPollStream(t, cancel, errCh)

	if texts := turn.texts(); len(texts) != 1 || texts[0] != "hi" {
		t.Fatalf("handler saw %v, want exactly [\"hi\"] (update not lost, not duplicated)", texts)
	}
	if gap := fake.arrivalGap("getUpdates"); gap < 2*time.Second {
		t.Fatalf("poll retried %v after the 429, want >= retry_after 2s", gap)
	}
}

// sleepRecorder is the rateLimitSleep seam: it records each wait
// instead of sleeping, so exact retry_after values (and caps) can
// be asserted without real delays. onSleep, when set, runs inside
// the wait (e.g. to snapshot PollHealth mid-backoff).
type sleepRecorder struct {
	mu      sync.Mutex
	waits   []time.Duration
	onSleep func(d time.Duration)
}

func (s *sleepRecorder) sleep(ctx context.Context, d time.Duration) error {
	s.mu.Lock()
	s.waits = append(s.waits, d)
	onSleep := s.onSleep
	s.mu.Unlock()
	if onSleep != nil {
		onSleep(d)
	}
	return ctx.Err()
}

func (s *sleepRecorder) recorded() []time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]time.Duration(nil), s.waits...)
}

// An edit that hits flood control waits exactly retry_after, then
// lands — stream/final-card edits are not dropped on a 429.
func TestTelegramEditMessage429WaitsRetryAfter(t *testing.T) {
	fake := &tg429Fake{failN: map[string]int{"editMessageText": 1}, retryAfter: 7}
	g := newTG429Gateway(t, fake)
	rec := &sleepRecorder{}
	g.rateLimitSleep = rec.sleep

	if err := g.EditMessageText(context.Background(), 77, 42, "edited"); err != nil {
		t.Fatalf("EditMessageText after one 429: %v (edit lost)", err)
	}
	if got := fake.callCount("editMessageText"); got != 2 {
		t.Fatalf("editMessageText calls = %d, want 2", got)
	}
	if waits := rec.recorded(); len(waits) != 1 || waits[0] != 7*time.Second {
		t.Fatalf("waits = %v, want exactly [7s] (retry_after)", waits)
	}
}

// Persistent flood control is bounded: attempts stop, each wait is
// capped, and the returned error still carries Telegram's
// retry_after so the caller can see the real flood wait.
func TestTelegram429PersistentBoundedAndCapped(t *testing.T) {
	fake := &tg429Fake{failN: map[string]int{"sendMessage": 100}, retryAfter: 3600}
	g := newTG429Gateway(t, fake)
	rec := &sleepRecorder{}
	g.rateLimitSleep = rec.sleep

	err := g.SendMessage(context.Background(), 77, "hello")
	if err == nil {
		t.Fatal("SendMessage succeeded against persistent 429s")
	}
	var apiErr *apiError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error %v does not carry an apiError", err)
	}
	if apiErr.RetryAfter != time.Hour {
		t.Fatalf("apiError.RetryAfter = %v, want 1h (Telegram's retry_after)", apiErr.RetryAfter)
	}
	if got := fake.callCount("sendMessage"); got != telegramMaxRateLimitAttempts {
		t.Fatalf("sendMessage calls = %d, want bounded %d", got, telegramMaxRateLimitAttempts)
	}
	waits := rec.recorded()
	if len(waits) != telegramMaxRateLimitAttempts-1 {
		t.Fatalf("waits = %v, want %d waits", waits, telegramMaxRateLimitAttempts-1)
	}
	for _, w := range waits {
		if w != telegramRateLimitMaxWait {
			t.Fatalf("wait = %v, want capped %v", w, telegramRateLimitMaxWait)
		}
	}
}

// A 429 with no retry_after still waits a default instead of
// retrying instantly into the flood control.
func TestTelegram429WithoutRetryAfterUsesDefaultWait(t *testing.T) {
	fake := &tg429Fake{failN: map[string]int{"sendMessage": 1}, retryAfter: -1}
	g := newTG429Gateway(t, fake)
	rec := &sleepRecorder{}
	g.rateLimitSleep = rec.sleep

	if err := g.SendMessage(context.Background(), 77, "hello"); err != nil {
		t.Fatalf("SendMessage after bare 429: %v", err)
	}
	if waits := rec.recorded(); len(waits) != 1 || waits[0] != telegramRateLimitDefaultWait {
		t.Fatalf("waits = %v, want exactly [%v]", waits, telegramRateLimitDefaultWait)
	}
}

// sendChatAction is exempt from 429 retry: it is a best-effort
// typing indicator re-sent by ticker, so it fails fast instead of
// parking on a flood wait.
func TestTelegramSendChatAction429NotRetried(t *testing.T) {
	fake := &tg429Fake{failN: map[string]int{"sendChatAction": 1}, retryAfter: 7}
	g := newTG429Gateway(t, fake)
	rec := &sleepRecorder{}
	g.rateLimitSleep = rec.sleep

	if err := g.SendChatAction(context.Background(), 77, "typing"); err == nil {
		t.Fatal("SendChatAction succeeded against a 429")
	}
	if got := fake.callCount("sendChatAction"); got != 1 {
		t.Fatalf("sendChatAction calls = %d, want 1 (no retry)", got)
	}
	if waits := rec.recorded(); len(waits) != 0 {
		t.Fatalf("waits = %v, want none", waits)
	}
}

// The poll loop waits the full retry_after (not the 1s generic
// backoff), reports InBackoff to PollHealth during the wait, and
// still delivers the pending update afterwards.
func TestTelegramPoll429ExactWaitAndHealth(t *testing.T) {
	fake := &tg429Fake{
		failN:      map[string]int{"getUpdates": 1},
		retryAfter: 45,
		updates: []Update{
			{UpdateID: 100, Message: &TGMessage{MessageID: 1, Chat: TGChat{ID: 77}, Text: "hi", From: &TGUser{ID: 77}}},
		},
	}
	g := newTG429Gateway(t, fake)
	rec := &sleepRecorder{}
	var healthInWait PollHealth
	rec.onSleep = func(d time.Duration) { healthInWait = g.PollHealth() }
	g.rateLimitSleep = rec.sleep

	turn := &okTurn{}
	cancel, errCh := runPollStream(t, g, turn.fn)
	waitForLong(t, "update delivered after poll 429 wait", func() bool {
		return len(turn.texts()) >= 1
	})
	stopPollStream(t, cancel, errCh)

	if waits := rec.recorded(); len(waits) != 1 || waits[0] != 45*time.Second {
		t.Fatalf("poll waits = %v, want exactly [45s] (retry_after)", waits)
	}
	if !healthInWait.InBackoff {
		t.Fatalf("PollHealth during 429 wait = %v, want InBackoff", healthInWait)
	}
	if texts := turn.texts(); len(texts) != 1 || texts[0] != "hi" {
		t.Fatalf("handler saw %v, want exactly [\"hi\"]", texts)
	}
}

// A huge poll retry_after is capped per wait; the loop then polls
// again (and would re-wait if still flood-controlled).
func TestTelegramPoll429WaitCapped(t *testing.T) {
	fake := &tg429Fake{failN: map[string]int{"getUpdates": 1}, retryAfter: 3600}
	g := newTG429Gateway(t, fake)
	rec := &sleepRecorder{}
	g.rateLimitSleep = rec.sleep

	turn := &okTurn{}
	cancel, errCh := runPollStream(t, g, turn.fn)
	waitForLong(t, "poll retried after capped 429 wait", func() bool {
		return fake.callCount("getUpdates") >= 2
	})
	stopPollStream(t, cancel, errCh)

	if waits := rec.recorded(); len(waits) != 1 || waits[0] != telegramPollRateLimitMaxWait {
		t.Fatalf("poll waits = %v, want exactly [%v] (cap)", waits, telegramPollRateLimitMaxWait)
	}
}

// A media upload that hits flood control waits retry_after and
// re-sends the file instead of dropping the media.
func TestTelegramMediaUpload429RetryAfterThenSucceeds(t *testing.T) {
	fake := &tg429Fake{failN: map[string]int{"sendPhoto": 1}, retryAfter: 3}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	path := filepath.Join(dir, "pic.jpg")
	if err := os.WriteFile(path, []byte("jpeg-bytes"), 0o644); err != nil {
		t.Fatalf("write media file: %v", err)
	}
	mc := config.MediaDeliveryConfig{Enabled: true, AllowDirs: []string{dir}, MaxFiles: 5, MaxBytes: 50 << 20}
	g, err := NewTelegramGateway(testToken, WithBaseURL(srv.URL), WithMediaDelivery(mc, accessmode.Default), WithAllowedChats(77))
	if err != nil {
		t.Fatalf("NewTelegramGateway: %v", err)
	}
	rec := &sleepRecorder{}
	g.rateLimitSleep = rec.sleep

	if err := g.SendPhoto(context.Background(), 77, path); err != nil {
		t.Fatalf("SendPhoto after one 429: %v (media lost)", err)
	}
	if got := fake.callCount("sendPhoto"); got != 2 {
		t.Fatalf("sendPhoto calls = %d, want 2", got)
	}
	if waits := rec.recorded(); len(waits) != 1 || waits[0] != 3*time.Second {
		t.Fatalf("waits = %v, want exactly [3s]", waits)
	}
}

// A file download (photo/voice) that hits flood control waits the
// Retry-After header and retries instead of failing the download.
func TestTelegramDownload429RetryAfterThenSucceeds(t *testing.T) {
	fake := &tg429Fake{retryAfter: 5, fileFailN: 1}
	g := newTG429Gateway(t, fake)
	rec := &sleepRecorder{}
	g.rateLimitSleep = rec.sleep

	data, err := g.downloadPhoto(context.Background(), "file-1")
	if err != nil {
		t.Fatalf("downloadPhoto after one 429: %v", err)
	}
	if string(data) != "file-bytes" {
		t.Fatalf("downloaded %q, want %q", data, "file-bytes")
	}
	if got := fake.callCount("fileDownload"); got != 2 {
		t.Fatalf("file download calls = %d, want 2", got)
	}
	if waits := rec.recorded(); len(waits) != 1 || waits[0] != 5*time.Second {
		t.Fatalf("waits = %v, want exactly [5s]", waits)
	}
}

// A media upload rejected early — the server answers 429 without
// draining the request body — must still retry after retry_after.
// With a file far larger than the socket buffers, the pipe writer
// is still streaming when the 429 arrives and dies with a
// closed-pipe error; that writer error must not mask the 429
// apiError, or the media is lost with no retry.
func TestTelegramMediaUploadEarly429WithoutDrainingRetries(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		call := calls
		mu.Unlock()
		if call == 1 {
			// Reject without reading the upload body at all.
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprint(w, `{"ok":false,"error_code":429,"description":"Too Many Requests: retry after 3","parameters":{"retry_after":3}}`)
			return
		}
		_, _ = io.Copy(io.Discard, r.Body)
		fmt.Fprint(w, `{"ok":true,"result":true}`)
	}))
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	path := filepath.Join(dir, "big.jpg")
	// 16 MiB: far beyond loopback socket buffers, so the writer
	// cannot have finished streaming when the early 429 lands.
	if err := os.WriteFile(path, make([]byte, 16<<20), 0o644); err != nil {
		t.Fatalf("write media file: %v", err)
	}
	mc := config.MediaDeliveryConfig{Enabled: true, AllowDirs: []string{dir}, MaxFiles: 5, MaxBytes: 50 << 20}
	g, err := NewTelegramGateway(testToken, WithBaseURL(srv.URL), WithMediaDelivery(mc, accessmode.Default), WithAllowedChats(77))
	if err != nil {
		t.Fatalf("NewTelegramGateway: %v", err)
	}
	rec := &sleepRecorder{}
	g.rateLimitSleep = rec.sleep

	if err := g.SendPhoto(context.Background(), 77, path); err != nil {
		t.Fatalf("SendPhoto after early 429: %v (media lost, no retry)", err)
	}
	mu.Lock()
	got := calls
	mu.Unlock()
	if got != 2 {
		t.Fatalf("sendPhoto calls = %d, want 2 (early 429 + retry)", got)
	}
	if waits := rec.recorded(); len(waits) != 1 || waits[0] != 3*time.Second {
		t.Fatalf("waits = %v, want exactly [3s]", waits)
	}
}

// A non-JSON 429 (an HTML error page from a proxy in front of the
// Bot API) carrying a Retry-After header must still be retried
// after that header's wait — the JSON decode failure must not
// discard the flood-control signal.
func TestTelegramNonJSON429WithRetryAfterHeaderRetried(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		mu.Lock()
		calls++
		call := calls
		mu.Unlock()
		if call == 1 {
			w.Header().Set("Content-Type", "text/html")
			w.Header().Set("Retry-After", "3")
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprint(w, "<html><head><title>429 Too Many Requests</title></head><body>Too Many Requests</body></html>")
			return
		}
		fmt.Fprint(w, `{"ok":true,"result":{"message_id":42}}`)
	}))
	t.Cleanup(srv.Close)
	g, err := NewTelegramGateway(testToken, WithBaseURL(srv.URL), WithAllowedChats(77))
	if err != nil {
		t.Fatalf("NewTelegramGateway: %v", err)
	}
	rec := &sleepRecorder{}
	g.rateLimitSleep = rec.sleep

	if err := g.SendMessage(context.Background(), 77, "hello"); err != nil {
		t.Fatalf("SendMessage after HTML 429: %v (message lost, no retry)", err)
	}
	mu.Lock()
	got := calls
	mu.Unlock()
	if got != 2 {
		t.Fatalf("sendMessage calls = %d, want 2 (HTML 429 + retry)", got)
	}
	if waits := rec.recorded(); len(waits) != 1 || waits[0] != 3*time.Second {
		t.Fatalf("waits = %v, want exactly [3s] (Retry-After header)", waits)
	}
}

// An absurd retry_after must be clamped before conversion to
// time.Duration: unclamped, seconds*time.Second overflows int64
// nanoseconds and wraps (possibly negative), which would defeat
// the wait cap and report a bogus flood wait.
func TestTelegram429HugeRetryAfterClampedNotWrapped(t *testing.T) {
	fake := &tg429Fake{failN: map[string]int{"sendMessage": 100}, retryAfter: 1 << 62}
	g := newTG429Gateway(t, fake)
	rec := &sleepRecorder{}
	g.rateLimitSleep = rec.sleep

	err := g.SendMessage(context.Background(), 77, "hello")
	if err == nil {
		t.Fatal("SendMessage succeeded against persistent 429s")
	}
	var apiErr *apiError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error %v does not carry an apiError", err)
	}
	if apiErr.RetryAfter != 24*time.Hour {
		t.Fatalf("apiError.RetryAfter = %v, want clamped 24h (not wrapped)", apiErr.RetryAfter)
	}
	for _, w := range rec.recorded() {
		if w != telegramRateLimitMaxWait {
			t.Fatalf("wait = %v, want capped %v", w, telegramRateLimitMaxWait)
		}
	}
}
