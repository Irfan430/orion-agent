package messaging

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// redactedError wraps an error whose message may contain the bot token
// (notably *url.Error, which embeds the full request URL including the
// token in the path).
//
// Safety rule: ONLY the wrapped error (the *redactedError itself) is
// safe to log or to format with %v / %+v. Its Error() returns the
// message with the token replaced by "[redacted]". Never log
// errors.Unwrap(err): the raw wrapped error still contains the token,
// and the only safe handle on it is this wrapper.
//
// errors.Is / errors.As keep working without exposing the raw error:
// Is and As forward to the wrapped error's own chain, and Unwrap
// returns a redacted view of the wrapped error's cause (recursively
// redacted), never the raw error itself. A timeout is therefore still
// detectable via errors.As(err, &net.Error) while every level of the
// chain stays token-free.
type redactedError struct {
	err   error
	token string
}

func (e *redactedError) Error() string {
	if e.err == nil {
		return ""
	}
	return strings.ReplaceAll(e.err.Error(), e.token, "[redacted]")
}

// Is forwards errors.Is to the wrapped error, so sentinel matching
// (e.g. context.DeadlineExceeded) works without unwrapping to the raw,
// token-bearing error.
func (e *redactedError) Is(target error) bool {
	if e.err == nil {
		return false
	}
	return errors.Is(e.err, target)
}

// As forwards errors.As to the wrapped error, so type matching (e.g.
// net.Error for a timed-out request) works without unwrapping to the
// raw, token-bearing error.
func (e *redactedError) As(target any) bool {
	if e.err == nil {
		return false
	}
	return errors.As(e.err, target)
}

// Unwrap returns a redacted view of the wrapped error's cause — never
// the wrapped error itself. Code that unwraps one level (fmt %w
// chains, errors.As traversal) therefore still only ever sees
// token-free messages, while the cause chain remains walkable.
func (e *redactedError) Unwrap() error {
	if e.err == nil {
		return nil
	}
	u, ok := e.err.(interface{ Unwrap() error })
	if !ok {
		return nil
	}
	inner := u.Unwrap()
	if inner == nil {
		return nil
	}
	return &redactedError{err: inner, token: e.token}
}

// redact wraps err so the token never appears in its Error() string.
// A nil err stays nil; an empty token is a no-op.
//
// Callers must log, return, and format ONLY the error redact returns.
// The raw err (and errors.Unwrap of the result) still contains the
// token and must never be logged.
func (g *TelegramGateway) redact(err error) error {
	if err == nil || g.token == "" {
		return err
	}
	return &redactedError{err: err, token: g.token}
}

// apiResponse is the envelope every Bot API call returns.
type apiResponse struct {
	OK          bool            `json:"ok"`
	Description string          `json:"description"`
	ErrorCode   int             `json:"error_code"`
	Result      json.RawMessage `json:"result"`
	// Parameters carries flood-control detail on a 429:
	// retry_after is the number of seconds Telegram requires the
	// client to wait before repeating the request (P0 #4). It was
	// previously dropped, so sends were lost on the first 429 and
	// the poll loop retried on its generic 1-5s backoff, hammering
	// Telegram inside the flood wait.
	Parameters *struct {
		RetryAfter int `json:"retry_after"`
	} `json:"parameters"`
}

// Rate-limit (429) retry bounds (P0 #4), mirroring the Discord
// gateway's restWithRetry: a bounded number of attempts, each wait
// honouring Telegram's retry_after up to a sane cap. The poll loop
// caps a single wait higher (it loops anyway, so a longer flood wait
// is honoured across iterations while PollHealth stays truthful and
// shutdown stays prompt); a send-path caller is blocked for the
// whole wait, so its per-wait cap is lower and its context bounds
// the total.
const (
	telegramMaxRateLimitAttempts = 4
	telegramRateLimitMaxWait     = 60 * time.Second
	telegramPollRateLimitMaxWait = 5 * time.Minute
	// telegramRateLimitDefaultWait applies when a 429 carries no
	// retry_after (a proxy or a trimmed error body): wait at least
	// this long instead of retrying instantly.
	telegramRateLimitDefaultWait = time.Second
	// telegramMaxRetryAfter clamps a server-supplied retry_after
	// before it is converted to time.Duration: an absurd value
	// (buggy or hostile server/proxy) would overflow int64
	// nanoseconds in seconds*time.Second and wrap, possibly
	// negative, defeating the per-wait caps above. Real flood
	// waits are far below a day, and every wait is capped well
	// under this anyway — the clamp only keeps the reported
	// RetryAfter sane.
	telegramMaxRetryAfter = 24 * time.Hour
)

// sleepRateLimit waits d, returning early with the context's error
// when ctx is cancelled. Tests substitute g.rateLimitSleep.
func (g *TelegramGateway) sleepRateLimit(ctx context.Context, d time.Duration) error {
	if g.rateLimitSleep != nil {
		return g.rateLimitSleep(ctx, d)
	}
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// call performs one Bot API call and returns the decoded result
// payload, retrying flood control (HTTP 429) after Telegram's
// retry_after (P0 #4). A 429 means the request was NOT processed,
// so repeating it cannot duplicate a message or an edit — dropping
// it instead lost replies outright. Two methods are exempt:
// getUpdates, whose retry cadence belongs to PollStream (poll
// health, watchdog, fatal-error handling all observe each failed
// attempt), and sendChatAction, a best-effort typing indicator the
// typing ticker re-sends every few seconds — blocking it on a flood
// wait helps nothing. Every other method (sendMessage, edits,
// answerCallbackQuery, getMe, setMyCommands, getFile, ...) retries
// up to telegramMaxRateLimitAttempts total attempts; the final 429
// is returned carrying its retry_after for the caller.
func (g *TelegramGateway) call(ctx context.Context, method string, query url.Values, body any) (json.RawMessage, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	var lastErr error
	for attempt := 0; attempt < telegramMaxRateLimitAttempts; attempt++ {
		result, err := g.callOnce(ctx, method, query, body)
		if err == nil {
			return result, nil
		}
		lastErr = err
		var apiErr *apiError
		if method == "getUpdates" || method == "sendChatAction" ||
			!errors.As(err, &apiErr) || !apiErr.isRateLimited() ||
			attempt == telegramMaxRateLimitAttempts-1 {
			return nil, err
		}
		wait := apiErr.rateLimitWait(telegramRateLimitMaxWait)
		g.logf("telegram %s: rate limited (429), retrying in %s (attempt %d/%d)", method, wait, attempt+2, telegramMaxRateLimitAttempts)
		if err := g.sleepRateLimit(ctx, wait); err != nil {
			return nil, fmt.Errorf("messaging: telegram %s: waiting out rate limit: %w", method, err)
		}
	}
	return nil, lastErr
}

// callOnce performs a single Bot API attempt. method is the Bot API
// method name (e.g. "getMe"). query holds URL query parameters for
// GET calls; body, when non-nil, is JSON-encoded and sent as a POST.
// All errors are wrapped with the method name.
//
// Token safety: every error that can carry the token (notably the
// *url.Error from client.Do, which embeds the request URL) leaves this
// function wrapped by g.redact. Only that wrapped error is safe to log;
// the raw error underneath it still contains the token (see
// redactedError).
func (g *TelegramGateway) callOnce(ctx context.Context, method string, query url.Values, body any) (json.RawMessage, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	// The token is URL-escaped before it is interpolated into the path
	// (see P2-30): a malformed token containing "/" or "?" must not
	// alter the request path or query.
	endpoint := fmt.Sprintf("%s/bot%s/%s", g.baseURL, url.PathEscape(g.token), method)
	u, err := url.Parse(endpoint)
	if err != nil {
		// Safe to log: g.redact returns the token-free wrapper; the
		// raw err must never be logged.
		return nil, g.redact(fmt.Errorf("messaging: telegram %s: invalid endpoint: %w", method, err))
	}
	if len(query) > 0 {
		u.RawQuery = query.Encode()
	}

	var reqBody io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("messaging: telegram %s: marshal request: %w", method, err)
		}
		reqBody = bytes.NewReader(data)
	}

	httpMethod := http.MethodGet
	if body != nil {
		httpMethod = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, httpMethod, u.String(), reqBody)
	if err != nil {
		// Safe to log: g.redact returns the token-free wrapper; the
		// raw err must never be logged.
		return nil, g.redact(fmt.Errorf("messaging: telegram %s: create request: %w", method, err))
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")

	// getUpdates rides the dedicated poll client (own HTTP/1.1-only
	// transport, 45s deadline); every other method rides the shared
	// send/message client. A nil poll client (a Gateway built without
	// the constructor) falls back to the shared client rather than
	// crashing — production gateways always have one.
	client := g.client
	if method == "getUpdates" && g.pollClient != nil {
		client = g.pollClient
	}
	resp, err := client.Do(req)
	if err != nil {
		// Safe to log: g.redact returns the token-free wrapper. The
		// raw *url.Error embeds the request URL (and the token) and
		// must never be logged or unwrapped for logging.
		return nil, g.redact(fmt.Errorf("messaging: telegram %s: request: %w", method, err))
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return nil, fmt.Errorf("messaging: telegram %s: read response: %w", method, err)
	}

	result, err := parseAPIResponse(method, resp, data)
	if err != nil {
		return nil, g.redact(err)
	}
	return result, nil
}

// parseAPIResponse decodes one Bot API response, shared by
// callOnce and the multipart media upload so both classify
// failures identically. A nil error means an otherwise-successful
// response (HTTP 200 and "ok": true); the media caller checks its
// upload writer error only then, because a server that rejects
// early (e.g. 429 without draining a large upload) kills the
// writer with a closed-pipe error that must not mask the real
// response error. A non-OK response returns an apiError carrying
// retry_after; an undecodable 429 (an HTML error page from a
// proxy in front of the Bot API) synthesizes that apiError from
// the status and Retry-After header instead of returning the
// decode error, so flood control is still retried. Other
// undecodable bodies keep the decode error. Callers wrap the
// returned error in g.redact.
func parseAPIResponse(method string, resp *http.Response, data []byte) (json.RawMessage, error) {
	var env apiResponse
	if err := json.Unmarshal(data, &env); err != nil {
		if resp.StatusCode == http.StatusTooManyRequests {
			return nil, fmt.Errorf("messaging: telegram %s: %w", method, apiErrorFromResponse(method, resp, &apiResponse{}, data))
		}
		return nil, fmt.Errorf("messaging: telegram %s: decode response (HTTP %d): %w", method, resp.StatusCode, err)
	}
	if resp.StatusCode != http.StatusOK || !env.OK {
		return nil, fmt.Errorf("messaging: telegram %s: %w", method, apiErrorFromResponse(method, resp, &env, data))
	}
	return env.Result, nil
}

// apiErrorFromResponse builds the apiError for a failed Bot API
// response, shared by callOnce and the multipart media upload so
// both parse retry_after identically. The description is capped:
// the raw-body fallback can be up to the 10 MiB read cap, and an
// uncapped body would land in the returned error (and from there in
// stderr, logs, or a reply sent back to the chat).
func apiErrorFromResponse(method string, resp *http.Response, env *apiResponse, data []byte) *apiError {
	desc := env.Description
	if desc == "" {
		desc = strings.TrimSpace(string(data))
		if desc == "" {
			desc = http.StatusText(resp.StatusCode)
		}
	}
	apiErr := &apiError{
		Method:      method,
		StatusCode:  resp.StatusCode,
		Code:        env.ErrorCode,
		Description: truncateErrorDescription(desc),
	}
	if env.Parameters != nil && env.Parameters.RetryAfter > 0 {
		apiErr.RetryAfter = clampRetryAfterSeconds(int64(env.Parameters.RetryAfter))
	} else {
		// Fallback for a 429 whose body carried no parameters
		// (e.g. a proxy in front of the Bot API).
		apiErr.RetryAfter = retryAfterFromHeader(resp.Header.Get("Retry-After"))
	}
	return apiErr
}

// clampRetryAfterSeconds converts a retry_after in seconds to a
// Duration, clamped to telegramMaxRetryAfter BEFORE the
// multiplication so a huge value cannot overflow and wrap.
func clampRetryAfterSeconds(secs int64) time.Duration {
	if secs <= 0 {
		return 0
	}
	if secs > int64(telegramMaxRetryAfter/time.Second) {
		return telegramMaxRetryAfter
	}
	return time.Duration(secs) * time.Second
}

// retryAfterFromHeader parses a Retry-After header (seconds,
// possibly fractional) with the same clamp; an absent, unparsable,
// or non-positive header yields 0. The !(secs > 0) check also
// rejects NaN, and +Inf lands on the clamp.
func retryAfterFromHeader(hdr string) time.Duration {
	if hdr == "" {
		return 0
	}
	secs, err := strconv.ParseFloat(hdr, 64)
	if err != nil || !(secs > 0) {
		return 0
	}
	if secs > float64(telegramMaxRetryAfter/time.Second) {
		return telegramMaxRetryAfter
	}
	return time.Duration(secs * float64(time.Second))
}

// apiError is a Bot API error: either a non-2xx HTTP status, a
// response with "ok": false, or both. Code is Telegram's error_code
// (0 when the response carried none); Description is Telegram's
// description, capped so a large error body can never produce a
// multi-megabyte error string (see maxErrorDescriptionRunes).
//
// Poll treats 401/403/409 as fatal (revoked token, blocked bot,
// another poller holding the connection): retrying those forever at
// the backoff cadence looks alive while being dead.
type apiError struct {
	Method      string
	StatusCode  int
	Code        int
	Description string
	// RetryAfter is Telegram's parameters.retry_after on a 429
	// (0 when the response carried none).
	RetryAfter time.Duration
}

func (e *apiError) Error() string {
	msg := fmt.Sprintf("HTTP %d: %s", e.StatusCode, e.Description)
	if e.Code != 0 {
		msg = fmt.Sprintf("HTTP %d, error %d: %s", e.StatusCode, e.Code, e.Description)
	}
	if e.RetryAfter > 0 {
		msg += fmt.Sprintf(" (retry after %s)", e.RetryAfter)
	}
	return msg
}

// isRateLimited reports whether this error is flood control: a 429
// by Telegram error_code or by HTTP status (a proxy 429 may carry
// no error_code).
func (e *apiError) isRateLimited() bool {
	return e.Code == http.StatusTooManyRequests || e.StatusCode == http.StatusTooManyRequests
}

// rateLimitWait is how long to wait before repeating a rate-limited
// request: Telegram's retry_after, a default when none was given,
// capped at maxWait so a huge flood wait cannot park a caller (or
// the poll loop's health reporting) indefinitely.
func (e *apiError) rateLimitWait(maxWait time.Duration) time.Duration {
	wait := e.RetryAfter
	if wait <= 0 {
		wait = telegramRateLimitDefaultWait
	}
	if wait > maxWait {
		wait = maxWait
	}
	return wait
}

// isFatalForPoll reports whether this error can never heal by
// retrying: an unauthorised/forbidden token or a conflicting
// getUpdates (another instance polling with the same token). The
// Telegram error_code is checked first; when the response carried
// none (e.g. a proxy error page) the HTTP status decides.
func (e *apiError) isFatalForPoll() bool {
	for _, c := range []int{e.Code, e.StatusCode} {
		if c == http.StatusUnauthorized || c == http.StatusForbidden || c == http.StatusConflict {
			return true
		}
	}
	return false
}

// isParseEntitiesError reports whether err is Telegram's 400
// "can't parse entities" rejection of a parse_mode message (an
// unescaped or truncated entity, an unsupported tag). It is the one
// send/edit failure that is safe to retry as plain text: Telegram
// rejected the message outright, so nothing was delivered and the
// retry cannot duplicate it. Every other error — including a
// non-400 carrying similar text — must surface without a retry,
// because the original may have been accepted.
func isParseEntitiesError(err error) bool {
	var apiErr *apiError
	if !errors.As(err, &apiErr) {
		return false
	}
	code := apiErr.Code
	if code == 0 {
		code = apiErr.StatusCode
	}
	if code != http.StatusBadRequest {
		return false
	}
	return strings.Contains(strings.ToLower(apiErr.Description), "parse entities")
}

// logParseFallback records a plain-text retry. Only the (redacted)
// error is logged, never the message text.
func logParseFallback(method string, err error) {
	fmt.Fprintf(os.Stderr, "messaging: telegram %s: parse entities failed, retrying as plain text: %v\n", method, err)
}

// maxErrorDescriptionRunes caps an error description taken from a Bot
// API failure. The raw body fallback in call can be up to the 10 MiB
// read cap; without a cap that whole body lands in the returned
// error, which callers print to stderr (orion telegram test, oriond)
// or send back to the chat (Poll's handler-error reply).
const maxErrorDescriptionRunes = 512

// truncateErrorDescription shortens s to at most
// maxErrorDescriptionRunes runes, appending "..." when it truncates.
// Rune-based so the result stays valid UTF-8.
func truncateErrorDescription(s string) string {
	runes := []rune(s)
	if len(runes) <= maxErrorDescriptionRunes {
		return s
	}
	return string(runes[:maxErrorDescriptionRunes]) + "..."
}

type getMeResult struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	FirstName string `json:"first_name"`
}

// GetMe returns the bot's username, verifying the token against the Bot
// API. A non-ok response (e.g. a bad token) is returned as an error
// carrying Telegram's description.
func (g *TelegramGateway) GetMe(ctx context.Context) (string, error) {
	result, err := g.call(ctx, "getMe", nil, nil)
	if err != nil {
		return "", err
	}
	var me getMeResult
	if err := json.Unmarshal(result, &me); err != nil {
		return "", fmt.Errorf("messaging: telegram getMe: decode result: %w", err)
	}
	return me.Username, nil
}

// sendMessageRequest is the JSON body for sendMessage.
// DisableNotification makes the send silent (no sound/vibration on the
// owner's clients) — S2's queue progress card and the later activity
// card use it so mid-run progress never pings.
type sendMessageRequest struct {
	ChatID              int64  `json:"chat_id"`
	Text                string `json:"text"`
	ParseMode           string `json:"parse_mode,omitempty"`
	DisableNotification bool   `json:"disable_notification,omitempty"`
}

// sendMessageResult is the message object sendMessage returns.
type sendMessageResult struct {
	MessageID int64 `json:"message_id"`
}

// sendMessageRaw posts one sendMessage call and returns the new
// message's id. parseMode is "" for plain text or "HTML" for the
// terminal card.
func (g *TelegramGateway) sendMessageRaw(ctx context.Context, chatID int64, text, parseMode string) (int64, error) {
	return g.sendMessageRawOpts(ctx, chatID, text, parseMode, false)
}

// sendMessageRawOpts is sendMessageRaw with the silent flag (S2: the
// queue ack card is one editable silent card — disable_notification).
func (g *TelegramGateway) sendMessageRawOpts(ctx context.Context, chatID int64, text, parseMode string, silent bool) (int64, error) {
	result, err := g.call(ctx, "sendMessage", nil, sendMessageRequest{ChatID: chatID, Text: text, ParseMode: parseMode, DisableNotification: silent})
	if err != nil {
		return 0, err
	}
	var msg sendMessageResult
	if err := json.Unmarshal(result, &msg); err != nil {
		return 0, fmt.Errorf("messaging: telegram sendMessage: decode result: %w", err)
	}
	return msg.MessageID, nil
}

// SendMessageSilentReturningID sends one plain-text message with
// disable_notification (no sound/vibration) and returns its id so the
// caller can edit it in place. Used by the S2 queue ack card: one
// silent message per busy turn, edited as further messages queue.
func (g *TelegramGateway) SendMessageSilentReturningID(ctx context.Context, chatID int64, text string) (int64, error) {
	return g.sendMessageRawOpts(ctx, chatID, text, "", true)
}

// sendMessageOnce sends a single message of at most MaxMessageLength runes.
func (g *TelegramGateway) sendMessageOnce(ctx context.Context, chatID int64, text string) error {
	_, err := g.sendMessageRaw(ctx, chatID, text, "")
	return err
}

// SendMessageHTML sends one HTML message to chatID and returns the new
// message's id, so the caller can edit it in place later. Unlike
// SendMessage it does not split: card HTML is already capped at 4000
// runes by TerminalCard.Render.
//
// If Telegram rejects the markup (400 "can't parse entities"), the
// message is resent exactly once as plain text — same text, no
// parse_mode — so a rendering bug degrades formatting instead of
// losing the message. No other error is retried.
func (g *TelegramGateway) SendMessageHTML(ctx context.Context, chatID int64, htmlText string) (int64, error) {
	id, err := g.sendMessageRaw(ctx, chatID, htmlText, "HTML")
	if err != nil && isParseEntitiesError(err) {
		logParseFallback("sendMessage", err)
		return g.sendMessageRaw(ctx, chatID, htmlText, "")
	}
	return id, err
}

// SendMessageReturningID sends one plain-text message to chatID and
// returns the new message's id, so the caller can edit it in place
// later. It is SendMessage for callers that need the id (the
// ask_user_question transport, for its expiry edit) without an
// inline keyboard: unlike SendMessage it does not split, so
// callers must keep the text under 4096 runes.
func (g *TelegramGateway) SendMessageReturningID(ctx context.Context, chatID int64, text string) (int64, error) {
	return g.sendMessageRaw(ctx, chatID, text, "")
}

// SendMessageWithKeyboard sends one plain-text message with an inline
// keyboard to chatID and returns the new message's id. It is the
// approval prompt's transport: the keyboard's buttons carry
// callback_data the callback handler resolves. The text is sent as
// plain text (no parse mode), so approval summaries never need HTML
// escaping. Long texts are sent as-is (approval prompts are short
// by construction); callers must keep them under 4096 runes.
func (g *TelegramGateway) SendMessageWithKeyboard(ctx context.Context, chatID int64, text string, keyboard InlineKeyboardMarkup) (int64, error) {
	result, err := g.call(ctx, "sendMessage", nil, struct {
		ChatID      int64                `json:"chat_id"`
		Text        string               `json:"text"`
		ReplyMarkup InlineKeyboardMarkup `json:"reply_markup"`
	}{ChatID: chatID, Text: text, ReplyMarkup: keyboard})
	if err != nil {
		return 0, err
	}
	var msg sendMessageResult
	if err := json.Unmarshal(result, &msg); err != nil {
		return 0, fmt.Errorf("messaging: telegram sendMessage: decode result: %w", err)
	}
	return msg.MessageID, nil
}

// AnswerCallbackQuery answers a callback query (removes the loading
// spinner on the tapped button, and optionally shows a short toast).
// text is shown as a toast when non-empty (Telegram caps it at 200
// runes). It is best-effort from the caller's view: a failed answer
// must never fail the approval it acknowledges.
func (g *TelegramGateway) AnswerCallbackQuery(ctx context.Context, callbackID, text string) error {
	_, err := g.call(ctx, "answerCallbackQuery", nil, struct {
		CallbackQueryID string `json:"callback_query_id"`
		Text            string `json:"text,omitempty"`
	}{CallbackQueryID: callbackID, Text: text})
	return err
}
