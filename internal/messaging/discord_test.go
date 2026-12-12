// Fake-Discord proof for the M-E1 adapter (P2-13): a local
// HTTP/WebSocket server speaking just enough of Discord's REST +
// gateway protocol (Hello, Identify/Resume, Heartbeat/ACK, Ready,
// MESSAGE_CREATE, POST /channels/{id}/messages) to prove the
// adapter end to end with no real token and no network.
package messaging

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/irfan/orion/internal/core"
	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/permissions"
)

const (
	discordTestToken   = "fake-discord-token-for-tests-only-0123456789"
	discordBotID       = "111111111111111111"
	discordOwnerID     = "222222222222222222"
	discordOtherID     = "333333333333333333"
	discordDMChannel   = "444444444444444444"
	discordGuildChan   = "555555555555555555"
	discordGuildID     = "666666666666666666"
	discordStrangerID  = "777777777777777777"
	discordOtherChanID = "888888888888888888"
)

type discordSent struct {
	ChannelID string
	Content   string
	Auth      string
	RawBody   string
}

type fakeDiscordConn struct {
	conn net.Conn
	br   *bufio.Reader
	mu   sync.Mutex
}

func (c *fakeDiscordConn) send(payload string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	writeServerFrame(c.conn, 0x1, []byte(payload))
}

func (c *fakeDiscordConn) closeWith(code int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var p [2]byte
	binary.BigEndian.PutUint16(p[:], uint16(code))
	writeServerFrame(c.conn, 0x8, p[:])
	c.conn.Close()
}

// writeServerFrame writes one unmasked server frame.
func writeServerFrame(w io.Writer, opcode byte, payload []byte) {
	hdr := []byte{0x80 | opcode}
	switch n := len(payload); {
	case n < 126:
		hdr = append(hdr, byte(n))
	case n <= 0xffff:
		hdr = append(hdr, 126, byte(n>>8), byte(n))
	default:
		hdr = append(hdr, 127)
		var ext [8]byte
		binary.BigEndian.PutUint64(ext[:], uint64(n))
		hdr = append(hdr, ext[:]...)
	}
	_, _ = w.Write(hdr)
	_, _ = w.Write(payload)
}

// readClientFrame reads one masked client frame.
func readClientFrame(br *bufio.Reader) (byte, []byte, error) {
	var hdr [2]byte
	if _, err := io.ReadFull(br, hdr[:]); err != nil {
		return 0, nil, err
	}
	opcode := hdr[0] & 0x0f
	masked := hdr[1]&0x80 != 0
	length := uint64(hdr[1] & 0x7f)
	switch length {
	case 126:
		var ext [2]byte
		if _, err := io.ReadFull(br, ext[:]); err != nil {
			return 0, nil, err
		}
		length = uint64(binary.BigEndian.Uint16(ext[:]))
	case 127:
		var ext [8]byte
		if _, err := io.ReadFull(br, ext[:]); err != nil {
			return 0, nil, err
		}
		length = binary.BigEndian.Uint64(ext[:])
	}
	var mask [4]byte
	if masked {
		if _, err := io.ReadFull(br, mask[:]); err != nil {
			return 0, nil, err
		}
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(br, payload); err != nil {
		return 0, nil, err
	}
	if masked {
		for i := range payload {
			payload[i] ^= mask[i%4]
		}
	}
	return opcode, payload, nil
}

type fakeDiscord struct {
	srv *httptest.Server

	mu              sync.Mutex
	sent            []discordSent
	restAuths       []string
	identifies      []map[string]any
	resumes         []map[string]any
	heartbeats      int
	conns           []*fakeDiscordConn
	heartbeatMillis int
	rateLimitNext   int // next N message POSTs answer 429
	retryAfterSecs  float64
	seq             int
}

func newFakeDiscord(t *testing.T) *fakeDiscord {
	t.Helper()
	f := &fakeDiscord{heartbeatMillis: 60000, retryAfterSecs: 0.05}
	mux := http.NewServeMux()
	mux.HandleFunc("/gateway/bot", func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.restAuths = append(f.restAuths, r.Header.Get("Authorization"))
		f.mu.Unlock()
		wsURL := "ws://" + strings.TrimPrefix(f.srv.URL, "http://")
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"url":%q,"shards":1}`, wsURL)
	})
	mux.HandleFunc("/channels/", func(w http.ResponseWriter, r *http.Request) {
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		if len(parts) != 3 {
			http.NotFound(w, r)
			return
		}
		channelID, action := parts[1], parts[2]
		if action == "typing" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if action != "messages" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		var body struct {
			Content string `json:"content"`
		}
		_ = json.Unmarshal(raw, &body)
		f.mu.Lock()
		if f.rateLimitNext > 0 {
			f.rateLimitNext--
			retry := f.retryAfterSecs
			f.mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			fmt.Fprintf(w, `{"message":"rate limited","retry_after":%v,"global":false}`, retry)
			return
		}
		f.sent = append(f.sent, discordSent{
			ChannelID: channelID, Content: body.Content,
			Auth: r.Header.Get("Authorization"), RawBody: string(raw),
		})
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"id":"999999999999999999","channel_id":%q,"content":%q}`, channelID, body.Content)
	})
	mux.HandleFunc("/", f.handleGateway)
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeDiscord) handleGateway(w http.ResponseWriter, r *http.Request) {
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		http.NotFound(w, r)
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "no hijack", http.StatusInternalServerError)
		return
	}
	conn, brw, err := hj.Hijack()
	if err != nil {
		return
	}
	key := r.Header.Get("Sec-WebSocket-Key")
	sum := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	accept := base64.StdEncoding.EncodeToString(sum[:])
	fmt.Fprintf(brw, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n", accept)
	brw.Flush()
	fc := &fakeDiscordConn{conn: conn, br: brw.Reader}
	f.mu.Lock()
	f.conns = append(f.conns, fc)
	hb := f.heartbeatMillis
	f.mu.Unlock()
	fc.send(fmt.Sprintf(`{"op":10,"d":{"heartbeat_interval":%d}}`, hb))
	go f.readLoop(fc)
}

func (f *fakeDiscord) nextSeq() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seq++
	return f.seq
}

func (f *fakeDiscord) readLoop(fc *fakeDiscordConn) {
	for {
		opcode, payload, err := readClientFrame(fc.br)
		if err != nil {
			return
		}
		if opcode == 0x8 {
			return
		}
		if opcode == 0x9 {
			fc.mu.Lock()
			writeServerFrame(fc.conn, 0xA, payload)
			fc.mu.Unlock()
			continue
		}
		var msg struct {
			Op int             `json:"op"`
			D  json.RawMessage `json:"d"`
		}
		if err := json.Unmarshal(payload, &msg); err != nil {
			continue
		}
		var dMap map[string]any
		_ = json.Unmarshal(msg.D, &dMap) // object payloads only (identify/resume)
		switch msg.Op {
		case 1: // heartbeat -> ACK
			f.mu.Lock()
			f.heartbeats++
			f.mu.Unlock()
			fc.send(`{"op":11}`)
		case 2: // identify -> Ready
			f.mu.Lock()
			f.identifies = append(f.identifies, dMap)
			f.mu.Unlock()
			wsURL := "ws://" + strings.TrimPrefix(f.srv.URL, "http://")
			fc.send(fmt.Sprintf(`{"op":0,"s":%d,"t":"READY","d":{"session_id":"fake-session-1","resume_gateway_url":%q,"user":{"id":%q,"username":"orion-test","bot":true}}}`,
				f.nextSeq(), wsURL, discordBotID))
		case 6: // resume -> Resumed
			f.mu.Lock()
			f.resumes = append(f.resumes, dMap)
			f.mu.Unlock()
			fc.send(fmt.Sprintf(`{"op":0,"s":%d,"t":"RESUMED","d":{}}`, f.nextSeq()))
		}
	}
}

// pushMessage delivers one MESSAGE_CREATE on the latest connection.
func (f *fakeDiscord) pushMessage(t *testing.T, d string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		f.mu.Lock()
		n := len(f.conns)
		var fc *fakeDiscordConn
		if n > 0 {
			fc = f.conns[n-1]
		}
		ready := len(f.identifies)+len(f.resumes) > 0
		f.mu.Unlock()
		if fc != nil && ready {
			fc.send(fmt.Sprintf(`{"op":0,"s":%d,"t":"MESSAGE_CREATE","d":%s}`, f.nextSeq(), d))
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("fake discord: no identified connection to push on")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (f *fakeDiscord) sentSnapshot() []discordSent {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]discordSent(nil), f.sent...)
}

func (f *fakeDiscord) waitSent(t *testing.T, n int) []discordSent {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		sent := f.sentSnapshot()
		if len(sent) >= n {
			return sent
		}
		if time.Now().After(deadline) {
			t.Fatalf("fake discord: waited for %d sent messages, got %d: %+v", n, len(sent), sent)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func discordMessageJSON(id, channelID, guildID, authorID string, authorBot bool, content string, mentionsBot bool) string {
	guild := ""
	if guildID != "" {
		guild = fmt.Sprintf(`"guild_id":%q,`, guildID)
	}
	mentions := "[]"
	if mentionsBot {
		mentions = fmt.Sprintf(`[{"id":%q,"username":"orion-test","bot":true}]`, discordBotID)
	}
	return fmt.Sprintf(`{"id":%q,"channel_id":%q,%s"author":{"id":%q,"username":"someone","bot":%v},"content":%q,"mentions":%s,"type":0}`,
		id, channelID, guild, authorID, authorBot, content, mentions)
}

// runDiscord starts gw.Run in a goroutine and returns a stop func
// that cancels and asserts Run returned nil.
func runDiscord(t *testing.T, gw *DiscordGateway, handler TurnFunc) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() { errCh <- gw.Run(ctx, handler) }()
	return func() {
		cancel()
		select {
		case err := <-errCh:
			if err != nil {
				t.Errorf("Discord Run after cancel: %v, want nil", err)
			}
		case <-time.After(10 * time.Second):
			t.Error("Discord Run did not return after cancel")
		}
	}
}

func newTestDiscordGateway(t *testing.T, fake *fakeDiscord, users, channels []string) *DiscordGateway {
	t.Helper()
	gw, err := NewDiscordGateway(DiscordConfig{
		Token:             discordTestToken,
		AllowedUserIDs:    users,
		AllowedChannelIDs: channels,
	}, WithDiscordRESTBaseURL(fake.srv.URL))
	if err != nil {
		t.Fatal(err)
	}
	return gw
}

func echoTurn(seen *[]string, mu *sync.Mutex) TurnFunc {
	return func(ctx context.Context, chatID int64, text string, images []model.ImageContent, emit func(core.ProgressEvent)) (string, *core.TurnStats, error) {
		sender, _ := SenderIDFromContext(ctx)
		mu.Lock()
		*seen = append(*seen, fmt.Sprintf("chat=%d sender=%d text=%q", chatID, sender, text))
		mu.Unlock()
		return "reply: " + text, nil, nil
	}
}

// TestDiscordFakeServerEndToEnd is the M-E1 exit proof: a DM from
// an allowlisted user reaches the turn handler on its isolated
// session id and the reply goes back over REST with the Bot auth
// header and mentions disabled; Identify carries the token and
// exactly the documented intents.
func TestDiscordFakeServerEndToEnd(t *testing.T) {
	fake := newFakeDiscord(t)
	gw := newTestDiscordGateway(t, fake, []string{discordOwnerID}, nil)
	var mu sync.Mutex
	var seen []string
	stop := runDiscord(t, gw, echoTurn(&seen, &mu))
	defer stop()

	fake.pushMessage(t, discordMessageJSON("1001", discordDMChannel, "", discordOwnerID, false, "hello orion", false))
	sent := fake.waitSent(t, 1)
	if sent[0].ChannelID != discordDMChannel || sent[0].Content != "reply: hello orion" {
		t.Errorf("sent = %+v, want reply in DM channel", sent[0])
	}
	if sent[0].Auth != "Bot "+discordTestToken {
		t.Errorf("REST auth header = %q, want Bot <token>", sent[0].Auth)
	}
	if !strings.Contains(sent[0].RawBody, `"allowed_mentions":{"parse":[]}`) {
		t.Errorf("send body %s does not disable mention parsing", sent[0].RawBody)
	}
	fake.mu.Lock()
	auths := append([]string(nil), fake.restAuths...)
	identifies := append([]map[string]any(nil), fake.identifies...)
	fake.mu.Unlock()
	if len(auths) == 0 || auths[0] != "Bot "+discordTestToken {
		t.Errorf("gateway/bot auth = %v, want Bot <token>", auths)
	}
	if len(identifies) != 1 {
		t.Fatalf("identifies = %d, want 1", len(identifies))
	}
	if identifies[0]["token"] != discordTestToken {
		t.Errorf("identify token mismatch")
	}
	if got := identifies[0]["intents"]; got != float64(DiscordIntents) {
		t.Errorf("identify intents = %v, want %d", got, DiscordIntents)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 1 {
		t.Fatalf("handler calls = %v, want 1", seen)
	}
	wantChat := permissions.DiscordSessionID(discordDMChannel, discordOwnerID)
	wantSender := permissions.DiscordSenderID(discordOwnerID)
	want := fmt.Sprintf("chat=%d sender=%d text=%q", wantChat, wantSender, "hello orion")
	if seen[0] != want {
		t.Errorf("handler saw %q, want %q", seen[0], want)
	}
}

// TestDiscordAllowlistAndIgnoreRules pins the fail-closed surface:
// unlisted user, unlisted channel, bot author, the bot itself and
// a guild message without a mention are all dropped before the
// handler; a guild mention is answered with the mention stripped;
// an empty user allowlist means nobody.
func TestDiscordAllowlistAndIgnoreRules(t *testing.T) {
	fake := newFakeDiscord(t)
	gw := newTestDiscordGateway(t, fake, []string{discordOwnerID}, []string{discordDMChannel, discordGuildChan})
	var mu sync.Mutex
	var seen []string
	stop := runDiscord(t, gw, echoTurn(&seen, &mu))

	fake.pushMessage(t, discordMessageJSON("2001", discordDMChannel, "", discordStrangerID, false, "stranger", false))
	fake.pushMessage(t, discordMessageJSON("2002", discordOtherChanID, "", discordOwnerID, false, "wrong channel", false))
	fake.pushMessage(t, discordMessageJSON("2003", discordDMChannel, "", discordOtherID, true, "bot author", false))
	fake.pushMessage(t, discordMessageJSON("2004", discordDMChannel, "", discordBotID, true, "self", false))
	fake.pushMessage(t, discordMessageJSON("2005", discordGuildChan, discordGuildID, discordOwnerID, false, "guild no mention", false))
	fake.pushMessage(t, discordMessageJSON("2006", discordGuildChan, discordGuildID, discordOwnerID, false, "<@"+discordBotID+"> guild mention", true))

	sent := fake.waitSent(t, 1)
	// Give any wrongly-accepted message a chance to land, then
	// assert exactly one reply exists.
	time.Sleep(150 * time.Millisecond)
	sent = fake.sentSnapshot()
	if len(sent) != 1 || sent[0].Content != "reply: guild mention" {
		t.Errorf("sent = %+v, want only the guild-mention reply with mention stripped", sent)
	}
	mu.Lock()
	if len(seen) != 1 || !strings.Contains(seen[0], `text="guild mention"`) {
		t.Errorf("handler calls = %v, want only guild mention", seen)
	}
	mu.Unlock()
	stop()

	// Empty allowlist = nobody, even in a DM.
	fake2 := newFakeDiscord(t)
	gw2 := newTestDiscordGateway(t, fake2, nil, nil)
	var seen2 []string
	stop2 := runDiscord(t, gw2, echoTurn(&seen2, &mu))
	fake2.pushMessage(t, discordMessageJSON("2007", discordDMChannel, "", discordOwnerID, false, "anyone?", false))
	time.Sleep(200 * time.Millisecond)
	if got := fake2.sentSnapshot(); len(got) != 0 {
		t.Errorf("empty allowlist sent %+v, want nobody answered", got)
	}
	mu.Lock()
	if len(seen2) != 0 {
		t.Errorf("empty allowlist handler calls = %v, want none", seen2)
	}
	mu.Unlock()
	stop2()
}

// TestDiscordSplitLongReply: replies split at Discord's 2000-rune
// limit, in order, losing nothing.
func TestDiscordSplitLongReply(t *testing.T) {
	fake := newFakeDiscord(t)
	gw := newTestDiscordGateway(t, fake, []string{discordOwnerID}, nil)
	long := strings.Repeat("a", 4500)
	handler := func(ctx context.Context, chatID int64, text string, images []model.ImageContent, emit func(core.ProgressEvent)) (string, *core.TurnStats, error) {
		return long, nil, nil
	}
	stop := runDiscord(t, gw, handler)
	defer stop()
	fake.pushMessage(t, discordMessageJSON("3001", discordDMChannel, "", discordOwnerID, false, "long please", false))
	sent := fake.waitSent(t, 3)
	var joined strings.Builder
	for i, s := range sent {
		if n := len([]rune(s.Content)); n > DiscordMaxMessageLength {
			t.Errorf("chunk %d is %d runes, over %d", i, n, DiscordMaxMessageLength)
		}
		joined.WriteString(s.Content)
	}
	if joined.String() != long {
		t.Errorf("joined chunks differ from reply (len %d vs %d)", joined.Len(), len(long))
	}
	// Newline preference: a break near the limit wins over a hard cut.
	text := strings.Repeat("b", 1900) + "\n" + strings.Repeat("c", 500)
	chunks := splitDiscordMessage(text)
	if len(chunks) != 2 || chunks[0] != strings.Repeat("b", 1900) {
		t.Errorf("newline split = %d chunks, first %d runes; want break at newline", len(chunks), len([]rune(chunks[0])))
	}
}

// TestDiscordRateLimitBackoff: a 429 is retried after the
// server-provided retry_after, not hammered and not dropped.
func TestDiscordRateLimitBackoff(t *testing.T) {
	fake := newFakeDiscord(t)
	fake.mu.Lock()
	fake.rateLimitNext = 2
	fake.retryAfterSecs = 0.25
	fake.mu.Unlock()
	gw := newTestDiscordGateway(t, fake, []string{discordOwnerID}, nil)
	var mu sync.Mutex
	var sleeps []time.Duration
	gw.sleep = func(ctx context.Context, d time.Duration) error {
		mu.Lock()
		sleeps = append(sleeps, d)
		mu.Unlock()
		return nil
	}
	var seen []string
	stop := runDiscord(t, gw, echoTurn(&seen, &mu))
	defer stop()
	fake.pushMessage(t, discordMessageJSON("4001", discordDMChannel, "", discordOwnerID, false, "hi", false))
	sent := fake.waitSent(t, 1)
	if sent[0].Content != "reply: hi" {
		t.Errorf("sent = %+v, want reply after 429 retries", sent)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(sleeps) != 2 {
		t.Fatalf("backoff sleeps = %v, want 2 (one per 429)", sleeps)
	}
	for _, d := range sleeps {
		if d != 250*time.Millisecond {
			t.Errorf("backoff sleep = %v, want retry_after 250ms", d)
		}
	}
}

// TestDiscordHeartbeatAndResume: heartbeats flow at the Hello
// interval; after a resumable close the adapter reconnects and
// Resumes with the session id + last sequence instead of
// re-identifying, and messages flow again.
func TestDiscordHeartbeatAndResume(t *testing.T) {
	fake := newFakeDiscord(t)
	fake.mu.Lock()
	fake.heartbeatMillis = 40
	fake.mu.Unlock()
	gw := newTestDiscordGateway(t, fake, []string{discordOwnerID}, nil)
	gw.backoffBase = 10 * time.Millisecond
	var mu sync.Mutex
	var seen []string
	stop := runDiscord(t, gw, echoTurn(&seen, &mu))
	defer stop()

	fake.pushMessage(t, discordMessageJSON("5001", discordDMChannel, "", discordOwnerID, false, "before drop", false))
	fake.waitSent(t, 1)

	deadline := time.Now().Add(5 * time.Second)
	for {
		fake.mu.Lock()
		hb := fake.heartbeats
		fake.mu.Unlock()
		if hb >= 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("heartbeats = %d, want >= 2", hb)
		}
		time.Sleep(5 * time.Millisecond)
	}

	fake.mu.Lock()
	fc := fake.conns[len(fake.conns)-1]
	fake.mu.Unlock()
	fc.closeWith(4000) // unknown error: resumable

	deadline = time.Now().Add(5 * time.Second)
	for {
		fake.mu.Lock()
		resumes := append([]map[string]any(nil), fake.resumes...)
		identifies := len(fake.identifies)
		fake.mu.Unlock()
		if len(resumes) == 1 {
			if resumes[0]["session_id"] != "fake-session-1" {
				t.Errorf("resume session_id = %v, want fake-session-1", resumes[0]["session_id"])
			}
			if resumes[0]["token"] != discordTestToken {
				t.Errorf("resume token mismatch")
			}
			if seq, ok := resumes[0]["seq"].(float64); !ok || seq < 2 {
				t.Errorf("resume seq = %v, want last sequence >= 2", resumes[0]["seq"])
			}
			if identifies != 1 {
				t.Errorf("identifies = %d, want 1 (resume, not re-identify)", identifies)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no resume after resumable close")
		}
		time.Sleep(5 * time.Millisecond)
	}

	fake.pushMessage(t, discordMessageJSON("5002", discordDMChannel, "", discordOwnerID, false, "after resume", false))
	sent := fake.waitSent(t, 2)
	if sent[1].Content != "reply: after resume" {
		t.Errorf("sent[1] = %+v, want reply after resume", sent[1])
	}
}

// TestDiscordFatalCloseStops: close 4004 (authentication failed)
// stops Run with an error instead of reconnect-looping on a bad
// token.
func TestDiscordFatalCloseStops(t *testing.T) {
	fake := newFakeDiscord(t)
	gw := newTestDiscordGateway(t, fake, []string{discordOwnerID}, nil)
	gw.backoffBase = 10 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	var mu sync.Mutex
	var seen []string
	go func() { errCh <- gw.Run(ctx, echoTurn(&seen, &mu)) }()

	// Wait for identify, then close fatal.
	deadline := time.Now().Add(5 * time.Second)
	for {
		fake.mu.Lock()
		n := len(fake.identifies)
		var fc *fakeDiscordConn
		if len(fake.conns) > 0 {
			fc = fake.conns[len(fake.conns)-1]
		}
		fake.mu.Unlock()
		if n == 1 && fc != nil {
			fc.closeWith(4004)
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("never identified")
		}
		time.Sleep(5 * time.Millisecond)
	}
	select {
	case err := <-errCh:
		if err == nil {
			t.Fatal("Run returned nil after fatal close 4004")
		}
		if strings.Contains(err.Error(), discordTestToken) {
			t.Errorf("fatal error leaks token: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop after fatal close 4004")
	}
	time.Sleep(100 * time.Millisecond)
	fake.mu.Lock()
	conns := len(fake.conns)
	fake.mu.Unlock()
	if conns != 1 {
		t.Errorf("connections = %d, want 1 (no reconnect on fatal close)", conns)
	}
}

// TestDiscordRedactsReplyAndStripsMedia: the reply path applies
// the same display redaction as Telegram cards, the bot token
// itself never echoes, and MEDIA: tags (Telegram file delivery)
// are stripped with an honest note instead of leaking a path.
func TestDiscordRedactsReplyAndStripsMedia(t *testing.T) {
	fake := newFakeDiscord(t)
	gw := newTestDiscordGateway(t, fake, []string{discordOwnerID}, nil)
	handler := func(ctx context.Context, chatID int64, text string, images []model.ImageContent, emit func(core.ProgressEvent)) (string, *core.TurnStats, error) {
		return "key sk-" + strings.Repeat("Ab3d", 8) + " token " + discordTestToken + "\nMEDIA:/home/someone/secret-file.txt\ndone", nil, nil
	}
	stop := runDiscord(t, gw, handler)
	defer stop()
	fake.pushMessage(t, discordMessageJSON("6001", discordDMChannel, "", discordOwnerID, false, "leak?", false))
	sent := fake.waitSent(t, 1)
	body := sent[0].Content
	if strings.Contains(body, "sk-") || strings.Contains(body, discordTestToken) {
		t.Errorf("reply leaks a secret: %q", body)
	}
	if strings.Contains(body, "MEDIA:") || strings.Contains(body, "secret-file") {
		t.Errorf("reply leaks MEDIA tag/path: %q", body)
	}
	if !strings.Contains(body, "done") {
		t.Errorf("reply lost its text: %q", body)
	}
}

// TestDiscordSessionIsolation: per-user/channel sessions — two
// users in one channel and one user in two channels get distinct
// chat ids; the same pair is stable; ids live in the reserved
// Discord range, never colliding with Telegram chat ids.
func TestDiscordSessionIsolation(t *testing.T) {
	a := permissions.DiscordSessionID(discordGuildChan, discordOwnerID)
	b := permissions.DiscordSessionID(discordGuildChan, discordOtherID)
	c := permissions.DiscordSessionID(discordDMChannel, discordOwnerID)
	if a == b || a == c || b == c {
		t.Errorf("session ids not isolated: %d %d %d", a, b, c)
	}
	if again := permissions.DiscordSessionID(discordGuildChan, discordOwnerID); again != a {
		t.Errorf("session id unstable: %d vs %d", a, again)
	}
	for _, id := range []int64{a, b, c, permissions.DiscordSenderID(discordOwnerID)} {
		if !permissions.IsDiscordSessionID(id) {
			t.Errorf("id %d not in Discord reserved range", id)
		}
	}
	for _, tg := range []int64{7429947930, -1001234567890, 0, -1} {
		if permissions.IsDiscordSessionID(tg) {
			t.Errorf("telegram chat id %d misread as Discord", tg)
		}
	}
}

// TestApprovalPrompterRoutesDiscordToOwner: a gated tool in a
// Discord turn prompts the OWNER on Telegram (the identical gate
// path), never the synthetic Discord chat id; expiry edits that
// owner card. With no owner configured the prompter fails, so the
// gate denies (fail-closed).
func TestApprovalPrompterRoutesDiscordToOwner(t *testing.T) {
	fake := newQueueFake()
	srv := httptest.NewServer(fake)
	defer srv.Close()
	gw, err := NewTelegramGateway(testToken, WithBaseURL(srv.URL), WithAllowedChats(77))
	if err != nil {
		t.Fatal(err)
	}
	cards := NewApprovalCards()
	prompter := ApprovalPrompterRouted(gw, cards, 77, "test")
	req := permissions.ApprovalRequest{
		ID:       "req-discord-1",
		ChatID:   permissions.DiscordSessionID(discordDMChannel, discordOwnerID),
		SenderID: permissions.DiscordSenderID(discordOwnerID),
		Tool:     "shell_exec",
	}
	if err := prompter(context.Background(), req); err != nil {
		t.Fatalf("routed prompter: %v", err)
	}
	id, msgID := approvalCardID(fake, 77)
	if id != req.ID || msgID == 0 {
		t.Fatalf("approval card on owner chat: id=%q msg=%d, want %q tracked", id, msgID, req.ID)
	}
	fake.mu.Lock()
	var cardText string
	for _, s := range fake.sent {
		if s.ChatID == req.ChatID {
			t.Errorf("approval card sent to synthetic Discord chat %d", req.ChatID)
		}
		if s.ChatID == 77 {
			cardText = s.Text
		}
	}
	fake.mu.Unlock()
	if !strings.Contains(cardText, "Discord") {
		t.Errorf("owner card does not name Discord origin: %q", cardText)
	}
	// No owner: fail closed.
	noOwner := ApprovalPrompterRouted(gw, NewApprovalCards(), 0, "test")
	if err := noOwner(context.Background(), req); err == nil {
		t.Error("routed prompter with no owner succeeded, want error (gate denies)")
	}
}
