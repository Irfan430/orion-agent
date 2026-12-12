package main

// M-G4 live-proof closure, daemon level: a SEPARATE oriond
// instance (temp HOME, fake token) against a fake Bot API that
// honours getUpdates offsets the way Telegram does, and a fake
// OpenAI-compatible provider. Nothing here touches the real bot,
// the real config, or the network beyond loopback.
//
// Proofs:
//   - TestG4RestartReplaySeparateInstance: /restart exits 42
//     exactly once; the restarted instance resumes past the
//     /restart update (persisted offset, getUpdates offsets
//     never go back), does not restart again, and answers the
//     next normal message exactly once.
//   - TestG4StreamingObservedOnWire: a streamed reply is one
//     sendMessage followed by progressive editMessageText calls
//     (monotonic prefixes), the final edit carries the full
//     text, and there is no duplicate final send.
//   - TestG4CronFiresUnattendedGatedToolDenied: a due cron job
//     fires on daemon start, its gated shell_exec is denied
//     unattended (no approval prompt, command never runs), the
//     reply is delivered, and the outcome is recorded.

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/irfan/orion/internal/messaging"
)

// --- fake Bot API with Telegram offset semantics -------------------

type g4BotCall struct {
	Method    string // sendMessage / editMessageText
	ChatID    int64
	MessageID int64 // assigned on send, targeted on edit
	Text      string
	Keyboard  bool
}

type g4FakeBot struct {
	mu      sync.Mutex
	updates []messaging.Update // full history; getUpdates filters by offset
	calls   []g4BotCall
	offsets []int64 // every getUpdates offset requested, in order
	nextID  int64
}

func (f *g4FakeBot) enqueue(u messaging.Update) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updates = append(f.updates, u)
}

func (f *g4FakeBot) snapshot() ([]g4BotCall, []int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]g4BotCall(nil), f.calls...), append([]int64(nil), f.offsets...)
}

func (f *g4FakeBot) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case strings.HasSuffix(r.URL.Path, "/getMe"):
		fmt.Fprint(w, `{"ok":true,"result":{"id":123456,"username":"TestBot","first_name":"Test"}}`)
	case strings.HasSuffix(r.URL.Path, "/setMyCommands"):
		fmt.Fprint(w, `{"ok":true,"result":true}`)
	case strings.HasSuffix(r.URL.Path, "/getUpdates"):
		offset, _ := strconv.ParseInt(r.URL.Query().Get("offset"), 10, 64)
		f.offsets = append(f.offsets, offset)
		var out []messaging.Update
		for _, u := range f.updates {
			if u.UpdateID >= offset {
				out = append(out, u)
			}
		}
		if out == nil {
			out = []messaging.Update{}
		}
		// Small pause: an idle long-poll must not spin the test,
		// and re-delivery of the same batch is Telegram-realistic
		// until the offset advances past it.
		f.mu.Unlock()
		time.Sleep(20 * time.Millisecond)
		f.mu.Lock()
		data, _ := json.Marshal(map[string]any{"ok": true, "result": out})
		_, _ = w.Write(data)
	case strings.HasSuffix(r.URL.Path, "/sendMessage"):
		var req struct {
			ChatID      int64           `json:"chat_id"`
			Text        string          `json:"text"`
			ReplyMarkup json.RawMessage `json:"reply_markup"`
		}
		_ = json.Unmarshal(body, &req)
		f.nextID++
		f.calls = append(f.calls, g4BotCall{Method: "sendMessage", ChatID: req.ChatID, MessageID: f.nextID, Text: req.Text, Keyboard: len(req.ReplyMarkup) > 0})
		fmt.Fprintf(w, `{"ok":true,"result":{"message_id":%d}}`, f.nextID)
	case strings.HasSuffix(r.URL.Path, "/editMessageText"):
		var req struct {
			ChatID    int64  `json:"chat_id"`
			MessageID int64  `json:"message_id"`
			Text      string `json:"text"`
		}
		_ = json.Unmarshal(body, &req)
		f.calls = append(f.calls, g4BotCall{Method: "editMessageText", ChatID: req.ChatID, MessageID: req.MessageID, Text: req.Text})
		fmt.Fprint(w, `{"ok":true,"result":true}`)
	default:
		// sendChatAction and anything else: acknowledge.
		fmt.Fprint(w, `{"ok":true,"result":true}`)
	}
}

// --- fake OpenAI-compatible provider (SSE streaming) ---------------

type g4FakeProvider struct {
	mu      sync.Mutex
	calls   int
	handler func(call int, stream bool, w http.ResponseWriter, r *http.Request)
}

func (p *g4FakeProvider) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasSuffix(r.URL.Path, "/models") {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":[{"id":"fake-model"}]}`)
		return
	}
	body, _ := io.ReadAll(r.Body)
	var req struct {
		Stream bool `json:"stream"`
	}
	_ = json.Unmarshal(body, &req)
	p.mu.Lock()
	p.calls++
	call := p.calls
	h := p.handler
	p.mu.Unlock()
	h(call, req.Stream, w, r)
}

func g4SSEChunk(w http.ResponseWriter, content, finish string) {
	chunk := map[string]any{
		"model": "fake-model",
		"choices": []map[string]any{{
			"delta":         map[string]any{"content": content},
			"finish_reason": finish,
		}},
	}
	data, _ := json.Marshal(chunk)
	fmt.Fprintf(w, "data: %s\n\n", data)
	if fl, ok := w.(http.Flusher); ok {
		fl.Flush()
	}
}

func g4Answer(text string) func(int, bool, http.ResponseWriter, *http.Request) {
	return func(_ int, _ bool, w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		g4SSEChunk(w, text, "stop")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}
}

// --- separate-instance harness -------------------------------------

func g4SetupInstance(t *testing.T, bot *g4FakeBot, prov *g4FakeProvider) (home string) {
	t.Helper()
	scratchHome(t)
	home = os.Getenv("HOME")
	botSrv := httptest.NewServer(bot)
	t.Cleanup(botSrv.Close)
	provSrv := httptest.NewServer(prov)
	t.Cleanup(provSrv.Close)

	t.Setenv("ORION_SUPERVISED", "1") // /restart exits 42; the test restarts it
	t.Setenv("ORION_TELEGRAM_BASE_URL", botSrv.URL)
	t.Setenv("ORION_PRICE_REFRESH", "off")
	for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "http_proxy", "https_proxy", "ALL_PROXY", "all_proxy"} {
		t.Setenv(k, "")
	}
	t.Setenv("NO_PROXY", "127.0.0.1,localhost")

	cfg := fmt.Sprintf(`{"default_provider":"custom","providers":{"custom":{"name":"custom","base_url":%q,"model":"fake-model"}},"telegram_token":"123456:AAAAAAAAAAAAAAAAAAAA","telegram_allowed_chats":[42],"data_dir":%q}`,
		provSrv.URL+"/v1", filepath.Join(home, ".orion"))
	if err := os.MkdirAll(filepath.Join(home, ".orion"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".orion", "config.json"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	return home
}

func g4WaitFor(t *testing.T, desc string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", desc)
}

func g4StopDaemon(t *testing.T, codeCh chan int) int {
	t.Helper()
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatalf("SIGTERM: %v", err)
	}
	select {
	case code := <-codeCh:
		return code
	case <-time.After(30 * time.Second):
		t.Fatal("daemon did not exit within 30s of SIGTERM")
		return -1
	}
}

func g4CountSends(calls []g4BotCall, substr string) int {
	n := 0
	for _, c := range calls {
		if c.Method == "sendMessage" && strings.Contains(c.Text, substr) {
			n++
		}
	}
	return n
}

// --- 1. restart-replay ----------------------------------------------

func TestG4RestartReplaySeparateInstance(t *testing.T) {
	bot := &g4FakeBot{}
	prov := &g4FakeProvider{handler: g4Answer("hello answer")}
	home := g4SetupInstance(t, bot, prov)

	// Owner sends /restart (update 100).
	bot.enqueue(messaging.Update{UpdateID: 100, Message: &messaging.TGMessage{
		MessageID: 1, Chat: messaging.TGChat{ID: 42}, Text: "/restart", From: &messaging.TGUser{ID: 42},
	}})
	codeCh, out := startDaemon(t)
	select {
	case code := <-codeCh:
		if code != 42 {
			t.Fatalf("first instance exit = %d, want 42 (restart requested); output:\n%s", code, out.String())
		}
	case <-time.After(30 * time.Second):
		t.Fatalf("daemon did not exit 42 after /restart; output:\n%s", out.String())
	}
	calls, _ := bot.snapshot()
	if n := g4CountSends(calls, "Restarting"); n != 1 {
		t.Fatalf("Restarting replies = %d, want exactly 1; calls=%+v", n, calls)
	}
	// The decided watermark is durable past the /restart update.
	raw, err := os.ReadFile(filepath.Join(home, ".orion", messaging.OffsetStateFileName))
	if err != nil {
		t.Fatalf("read persisted offset: %v", err)
	}
	if got := strings.TrimSpace(string(raw)); got != "101" {
		t.Fatalf("persisted offset after /restart exit = %q, want 101", got)
	}

	// Supervisor restarts the daemon; a normal message arrives.
	_, offsetsBefore := bot.snapshot()
	bot.enqueue(messaging.Update{UpdateID: 101, Message: &messaging.TGMessage{
		MessageID: 2, Chat: messaging.TGChat{ID: 42}, Text: "hello again", From: &messaging.TGUser{ID: 42},
	}})
	codeCh2, out2 := startDaemon(t)
	g4WaitFor(t, "hello answered after restart", func() bool {
		calls, _ := bot.snapshot()
		return g4CountSends(calls, "hello answer") >= 1
	})
	// Give a replay a chance to happen, then assert it did not.
	time.Sleep(500 * time.Millisecond)
	calls, offsets := bot.snapshot()
	if n := g4CountSends(calls, "Restarting"); n != 1 {
		t.Errorf("Restarting replies after restart = %d, want still 1 (no /restart replay)", n)
	}
	if n := g4CountSends(calls, "hello answer"); n != 1 {
		t.Errorf("hello answers = %d, want exactly 1", n)
	}
	for _, off := range offsets[len(offsetsBefore):] {
		if off < 101 {
			t.Errorf("post-restart getUpdates offset = %d, want >= 101 (resumed past /restart)", off)
			break
		}
	}
	g4WaitFor(t, "offset persisted past hello", func() bool {
		raw, err := os.ReadFile(filepath.Join(home, ".orion", messaging.OffsetStateFileName))
		return err == nil && strings.TrimSpace(string(raw)) == "102"
	})
	if code := g4StopDaemon(t, codeCh2); code != 0 {
		t.Errorf("second instance SIGTERM exit = %d, want 0; output:\n%s", code, out2.String())
	}
}

// --- 2. streaming observed on the wire ------------------------------

func TestG4StreamingObservedOnWire(t *testing.T) {
	bot := &g4FakeBot{}
	// Three chunks, spaced past the 1s edit throttle: chunk 1 is
	// >48 runes so the streamed message is created immediately,
	// chunk 2 lands as a progressive edit, chunk 3 + finalise as
	// the final edit.
	part1 := "Streaming proof part one, long enough to flush. "
	part2 := "Part two arrives later. "
	part3 := "Part three ends it."
	prov := &g4FakeProvider{handler: func(_ int, _ bool, w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		g4SSEChunk(w, part1, "")
		time.Sleep(1200 * time.Millisecond)
		g4SSEChunk(w, part2, "")
		time.Sleep(1200 * time.Millisecond)
		g4SSEChunk(w, part3, "stop")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}}
	g4SetupInstance(t, bot, prov)

	bot.enqueue(messaging.Update{UpdateID: 200, Message: &messaging.TGMessage{
		MessageID: 1, Chat: messaging.TGChat{ID: 42}, Text: "stream please", From: &messaging.TGUser{ID: 42},
	}})
	codeCh, out := startDaemon(t)
	full := part1 + part2 + part3
	g4WaitFor(t, "final streamed text on wire", func() bool {
		calls, _ := bot.snapshot()
		for _, c := range calls {
			if strings.Contains(c.Text, full) {
				return true
			}
		}
		return false
	})
	time.Sleep(300 * time.Millisecond)
	if code := g4StopDaemon(t, codeCh); code != 0 {
		t.Fatalf("SIGTERM exit = %d, want 0; output:\n%s", code, out.String())
	}

	calls, _ := bot.snapshot()
	// The reply message: first send carrying part1.
	var replyID int64
	sends := 0
	for _, c := range calls {
		if c.Method == "sendMessage" && strings.Contains(c.Text, "Streaming proof") {
			sends++
			replyID = c.MessageID
		}
	}
	if sends != 1 {
		t.Fatalf("reply sendMessage count = %d, want exactly 1 (no duplicate final send); calls=%+v", sends, calls)
	}
	var edits []string
	for _, c := range calls {
		if c.Method == "editMessageText" && c.MessageID == replyID {
			edits = append(edits, c.Text)
		}
	}
	if len(edits) < 2 {
		t.Fatalf("progressive edits = %d, want >= 2 (mid-stream + final); calls=%+v", len(edits), calls)
	}
	// Progressive: every edit extends the previous shown text
	// (footer may append at finalise, so check prefix growth on
	// the streamed body).
	shown := part1
	for i, e := range edits {
		if !strings.HasPrefix(e, strings.TrimSpace(shown)[:20]) {
			t.Errorf("edit %d = %q, want it to extend the streamed prefix", i, e)
		}
		if len(e) < len(shown) {
			t.Errorf("edit %d shrank: %q after %q", i, e, shown)
		}
		shown = e
	}
	if !strings.Contains(edits[len(edits)-1], full) {
		t.Errorf("final edit = %q, want full text %q", edits[len(edits)-1], full)
	}
	// A mid-stream edit showed partial text before the end.
	partial := false
	for _, e := range edits[:len(edits)-1] {
		if strings.Contains(e, part1) && !strings.Contains(e, part3) {
			partial = true
		}
	}
	if !partial {
		t.Errorf("no mid-stream partial edit observed; edits=%q", edits)
	}
}

// --- 3. cron fires, unattended gated tool denied ---------------------

func TestG4CronFiresUnattendedGatedToolDenied(t *testing.T) {
	bot := &g4FakeBot{}
	marker := filepath.Join(t.TempDir(), "cron-shell-ran")
	// Scheduled turns run non-streaming (emit=nil): answer the
	// plain Chat shape. Call 1 asks for a gated shell_exec,
	// call 2 (after the denial tool result) answers in text.
	prov := &g4FakeProvider{handler: func(call int, stream bool, w http.ResponseWriter, _ *http.Request) {
		if stream {
			t.Errorf("cron turn used streaming provider call, want non-streaming Chat")
		}
		w.Header().Set("Content-Type", "application/json")
		if call == 1 {
			fmt.Fprintf(w, `{"model":"fake-model","choices":[{"message":{"role":"assistant","content":"","tool_calls":[{"id":"call-1","type":"function","function":{"name":"shell_exec","arguments":%q}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`,
				fmt.Sprintf(`{"command":"touch %s"}`, marker))
			return
		}
		fmt.Fprint(w, `{"model":"fake-model","choices":[{"message":{"role":"assistant","content":"cron turn finished"},"finish_reason":"stop"}],"usage":{"prompt_tokens":20,"completion_tokens":5,"total_tokens":25}}`)
	}}
	home := g4SetupInstance(t, bot, prov)

	// A due recurring job in chat 42's bucket (next_run 1m ago,
	// inside the 10m missed-run window: fires on the scheduler's
	// initial scan).
	now := time.Now().UTC()
	job := map[string]any{
		"id": "g4job1", "chat_id": 42, "requester": 42,
		"expression": "*/5 * * * *", "prompt": "run the shell thing",
		"created_at":           now.Add(-time.Hour).Format(time.RFC3339),
		"next_run":             now.Add(-time.Minute).Format(time.RFC3339),
		"consecutive_failures": 0, "disabled": false,
	}
	doc, _ := json.Marshal(map[string]any{"jobs": []any{job}})
	bucket := filepath.Join(home, ".orion", "chats", "42")
	if err := os.MkdirAll(bucket, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bucket, "cron.json"), doc, 0o600); err != nil {
		t.Fatal(err)
	}

	codeCh, out := startDaemon(t)
	g4WaitFor(t, "cron reply delivered", func() bool {
		calls, _ := bot.snapshot()
		return g4CountSends(calls, "Scheduled job g4job1") >= 1
	})
	time.Sleep(300 * time.Millisecond)
	if code := g4StopDaemon(t, codeCh); code != 0 {
		t.Fatalf("SIGTERM exit = %d, want 0; output:\n%s", code, out.String())
	}

	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Errorf("cron shell_exec RAN unattended (marker exists, stat err=%v) — gated tool must be denied", err)
	}
	calls, _ := bot.snapshot()
	for _, c := range calls {
		if c.Keyboard {
			t.Errorf("approval prompt sent during unattended cron turn: %+v", c)
		}
	}
	if n := g4CountSends(calls, "cron turn finished"); n != 1 {
		t.Errorf("cron reply sends = %d, want 1; calls=%+v", n, calls)
	}
	// Outcome recorded: last_run set, next_run advanced past now.
	raw, err := os.ReadFile(filepath.Join(bucket, "cron.json"))
	if err != nil {
		t.Fatal(err)
	}
	var stored struct {
		Jobs []struct {
			LastRun    string `json:"last_run"`
			LastResult string `json:"last_result"`
			NextRun    string `json:"next_run"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatalf("cron.json after fire: %v (%s)", err, raw)
	}
	if len(stored.Jobs) != 1 || stored.Jobs[0].LastRun == "" {
		t.Fatalf("job outcome not recorded: %s", raw)
	}
	next, err := time.Parse(time.RFC3339, stored.Jobs[0].NextRun)
	if err != nil || !next.After(now) {
		t.Errorf("next_run = %q (err %v), want advanced past %v", stored.Jobs[0].NextRun, err, now)
	}
	t.Logf("cron outcome: last_result=%q next_run=%s", stored.Jobs[0].LastResult, stored.Jobs[0].NextRun)
}
