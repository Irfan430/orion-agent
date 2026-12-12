// Package tools — minimal WebSocket + CDP client for the browser
// tool (P2-8c).
//
// Why hand-rolled: Orion's core is stdlib-only (go.mod has no
// dependencies at all) and the Go standard library has no
// WebSocket client. CDP needs exactly one thing from WebSocket:
// text messages in both directions with fragmentation, ping/pong
// and close — a bounded, testable subset of RFC 6455. The
// alternatives were a new external dependency (breaks the
// stdlib-only rule for one tool) or CDP's HTTP endpoints alone
// (/json/* cannot navigate or evaluate, so insufficient). This
// client is deliberately NOT general-purpose: it dials a loopback
// DevTools endpoint the browser tool just launched, sends masked
// text frames, reassembles fragmented replies, answers pings,
// caps message size, and nothing else (no permessage-deflate, no
// subprotocols, no TLS — the endpoint is 127.0.0.1 by
// construction and the dialer refuses anything else).
package tools

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"
)

// maxCDPMessageBytes caps one reassembled WebSocket message. The
// extraction script caps page text well below this; the cap exists
// so a hostile or broken page/browser cannot make the daemon
// buffer unbounded data through a CDP reply or event.
const maxCDPMessageBytes = 8 << 20

// wsConn is one WebSocket connection to a loopback CDP endpoint.
type wsConn struct {
	conn net.Conn
	br   *bufio.Reader
	mu   sync.Mutex // serialises frame writes (calls + pongs)
}

// dialCDPWebSocket performs the RFC 6455 opening handshake against
// a ws:// loopback URL (the webSocketDebuggerUrl from /json/list).
// Non-loopback hosts are refused: this client exists only for the
// browser process the tool launched on 127.0.0.1, and a debugger
// URL pointing elsewhere would be a browser (or a spoofed
// /json/list) trying to move the control channel off-machine.
func dialCDPWebSocket(ctx context.Context, rawURL string) (*wsConn, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("parse DevTools websocket URL: %w", err)
	}
	if u.Scheme != "ws" {
		return nil, fmt.Errorf("DevTools websocket URL scheme %q, want ws", u.Scheme)
	}
	host := u.Hostname()
	ip := net.ParseIP(host)
	if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return nil, fmt.Errorf("refusing DevTools websocket to non-loopback host %q", host)
	}
	d := net.Dialer{Timeout: 5 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", u.Host)
	if err != nil {
		return nil, fmt.Errorf("dial DevTools websocket: %w", err)
	}
	fail := func(err error) (*wsConn, error) {
		conn.Close()
		return nil, err
	}
	var keyBytes [16]byte
	if _, err := rand.Read(keyBytes[:]); err != nil {
		return fail(err)
	}
	key := base64.StdEncoding.EncodeToString(keyBytes[:])
	path := u.RequestURI()
	if path == "" {
		path = "/"
	}
	if deadline, ok := ctx.Deadline(); ok {
		conn.SetDeadline(deadline)
	} else {
		conn.SetDeadline(time.Now().Add(10 * time.Second))
	}
	fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: %s\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: %s\r\nSec-WebSocket-Version: 13\r\n\r\n",
		path, u.Host, key)
	br := bufio.NewReader(conn)
	status, err := br.ReadString('\n')
	if err != nil {
		return fail(fmt.Errorf("read DevTools handshake: %w", err))
	}
	if !strings.Contains(status, " 101") {
		return fail(fmt.Errorf("DevTools handshake refused: %s", strings.TrimSpace(status)))
	}
	accept := ""
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return fail(fmt.Errorf("read DevTools handshake headers: %w", err))
		}
		if line == "\r\n" || line == "\n" {
			break
		}
		if k, v, ok := strings.Cut(line, ":"); ok && strings.EqualFold(strings.TrimSpace(k), "Sec-WebSocket-Accept") {
			accept = strings.TrimSpace(v)
		}
	}
	sum := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	if want := base64.StdEncoding.EncodeToString(sum[:]); accept != want {
		return fail(fmt.Errorf("DevTools handshake accept mismatch"))
	}
	conn.SetDeadline(time.Time{})
	return &wsConn{conn: conn, br: br}, nil
}

// writeFrame sends one masked client frame (RFC 6455 requires
// client masking). Payloads here are CDP commands — small — but
// all three length forms are implemented and tested via the fake
// server's replies in the other direction.
func (c *wsConn) writeFrame(opcode byte, payload []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	var mask [4]byte
	if _, err := rand.Read(mask[:]); err != nil {
		return err
	}
	hdr := []byte{0x80 | opcode}
	switch n := len(payload); {
	case n < 126:
		hdr = append(hdr, 0x80|byte(n))
	case n <= 0xffff:
		hdr = append(hdr, 0x80|126, byte(n>>8), byte(n))
	default:
		hdr = append(hdr, 0x80|127)
		var ext [8]byte
		binary.BigEndian.PutUint64(ext[:], uint64(n))
		hdr = append(hdr, ext[:]...)
	}
	hdr = append(hdr, mask[:]...)
	masked := make([]byte, len(payload))
	for i, b := range payload {
		masked[i] = b ^ mask[i%4]
	}
	if _, err := c.conn.Write(hdr); err != nil {
		return err
	}
	_, err := c.conn.Write(masked)
	return err
}

// readMessage reads one complete text message, reassembling
// fragments and answering pings inline (a ping may arrive between
// fragments). Binary frames and oversized messages are errors:
// CDP speaks JSON text only.
func (c *wsConn) readMessage() ([]byte, error) {
	var msg []byte
	for {
		fin, opcode, payload, err := c.readFrame()
		if err != nil {
			return nil, err
		}
		switch opcode {
		case 0x9: // ping -> pong with the same payload
			if err := c.writeFrame(0xA, payload); err != nil {
				return nil, err
			}
		case 0xA: // pong: nothing to do
		case 0x8: // close
			return nil, io.EOF
		case 0x1, 0x0: // text / continuation
			msg = append(msg, payload...)
			if len(msg) > maxCDPMessageBytes {
				return nil, fmt.Errorf("DevTools message over %d byte cap", maxCDPMessageBytes)
			}
			if fin {
				return msg, nil
			}
		default:
			return nil, fmt.Errorf("unexpected DevTools frame opcode %d", opcode)
		}
	}
}

func (c *wsConn) readFrame() (fin bool, opcode byte, payload []byte, err error) {
	var hdr [2]byte
	if _, err := io.ReadFull(c.br, hdr[:]); err != nil {
		return false, 0, nil, err
	}
	fin = hdr[0]&0x80 != 0
	opcode = hdr[0] & 0x0f
	masked := hdr[1]&0x80 != 0
	length := uint64(hdr[1] & 0x7f)
	switch length {
	case 126:
		var ext [2]byte
		if _, err := io.ReadFull(c.br, ext[:]); err != nil {
			return false, 0, nil, err
		}
		length = uint64(binary.BigEndian.Uint16(ext[:]))
	case 127:
		var ext [8]byte
		if _, err := io.ReadFull(c.br, ext[:]); err != nil {
			return false, 0, nil, err
		}
		length = binary.BigEndian.Uint64(ext[:])
	}
	if length > maxCDPMessageBytes {
		return false, 0, nil, fmt.Errorf("DevTools frame over %d byte cap", maxCDPMessageBytes)
	}
	var mask [4]byte
	if masked {
		if _, err := io.ReadFull(c.br, mask[:]); err != nil {
			return false, 0, nil, err
		}
	}
	payload = make([]byte, length)
	if _, err := io.ReadFull(c.br, payload); err != nil {
		return false, 0, nil, err
	}
	if masked {
		for i := range payload {
			payload[i] ^= mask[i%4]
		}
	}
	return fin, opcode, payload, nil
}

func (c *wsConn) close() {
	// Best-effort close frame, then drop the socket: the browser
	// process is killed right after regardless.
	c.conn.SetWriteDeadline(time.Now().Add(time.Second))
	_ = c.writeFrame(0x8, nil)
	c.conn.Close()
}

// cdpClient multiplexes CDP commands and events over one wsConn:
// a reader goroutine routes replies to waiting calls by id and
// events to the handler. The handler runs on its own goroutine
// per event (Fetch.requestPaused handling resolves DNS, which
// must never stall the reader).
type cdpClient struct {
	ws      *wsConn
	mu      sync.Mutex
	nextID  int
	pending map[int]chan cdpReply
	onEvent func(method string, params json.RawMessage)
	done    chan struct{}
}

type cdpReply struct {
	result json.RawMessage
	err    error
}

func newCDPClient(ws *wsConn, onEvent func(method string, params json.RawMessage)) *cdpClient {
	c := &cdpClient{
		ws:      ws,
		pending: map[int]chan cdpReply{},
		onEvent: onEvent,
		done:    make(chan struct{}),
	}
	go c.readLoop()
	return c
}

func (c *cdpClient) readLoop() {
	defer close(c.done)
	for {
		raw, err := c.ws.readMessage()
		if err != nil {
			c.mu.Lock()
			for id, ch := range c.pending {
				ch <- cdpReply{err: fmt.Errorf("DevTools connection lost: %w", err)}
				delete(c.pending, id)
			}
			c.mu.Unlock()
			return
		}
		var msg struct {
			ID     int             `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(raw, &msg); err != nil {
			continue
		}
		if msg.Method != "" {
			if c.onEvent != nil {
				go c.onEvent(msg.Method, msg.Params)
			}
			continue
		}
		c.mu.Lock()
		ch, ok := c.pending[msg.ID]
		if ok {
			delete(c.pending, msg.ID)
		}
		c.mu.Unlock()
		if !ok {
			continue
		}
		if msg.Error != nil {
			ch <- cdpReply{err: fmt.Errorf("CDP error %d: %s", msg.Error.Code, msg.Error.Message)}
		} else {
			ch <- cdpReply{result: msg.Result}
		}
	}
}

// call sends one CDP command and waits for its reply or ctx.
func (c *cdpClient) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	ch := make(chan cdpReply, 1)
	c.pending[id] = ch
	c.mu.Unlock()
	payload, err := json.Marshal(map[string]any{"id": id, "method": method, "params": params})
	if err != nil {
		return nil, err
	}
	if err := c.ws.writeFrame(0x1, payload); err != nil {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, fmt.Errorf("send %s: %w", method, err)
	}
	select {
	case reply := <-ch:
		return reply.result, reply.err
	case <-ctx.Done():
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
		return nil, ctx.Err()
	}
}

func (c *cdpClient) close() { c.ws.close() }
