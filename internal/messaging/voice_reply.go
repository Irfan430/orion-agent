package messaging

// Voice replies (M-J2): the /voice toggle and the spoken-reply
// pipeline for voice-origin turns.
//
// Two independent switches, both default OFF, both must be on
// before anything is synthesized:
//   - config text_to_speech.enabled (the owner's enable
//     decision, parked): synthesis itself. /voice can never
//     turn this on.
//   - the per-chat /voice preference (persisted in the session
//     store): this chat wants voice-note turns answered with
//     voice as well as text.
//
// The text reply is always sent first and never depends on
// synthesis: a synthesizer or upload failure adds one honest
// Bengali note after the text, never silence and never a lost
// answer. Only voice-origin turns speak — a typed message gets
// a typed reply, so enabling /voice cannot surprise a chat with
// audio on every turn. The synthesizer is injected by the
// daemon (oriond wires tools' speech synthesizer); a gateway
// without the hooks (cmd/orion's turn-only entrypoint) stays
// text-only.

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/irfan/orion/internal/permissions"
	"github.com/irfan/orion/internal/security"
)

// VoiceReplyFailedMessage is the honest note after the text
// reply when the spoken reply could not be made or sent. The
// synthesizer's own error is log-only (redacted): it can carry
// paths or key-shaped strings and must never reach the chat.
const VoiceReplyFailedMessage = "🔊 ভয়েসে উত্তরটা পাঠাতে পারলাম না — লেখা উত্তরটা উপরে আছে।"

// VoiceReplyTruncatedMessage notes that a long reply was only
// partly spoken (the spoken cap below); the full text is
// already in the chat.
const VoiceReplyTruncatedMessage = "🔊 উত্তরটা লম্বা বলে ভয়েসে প্রথম অংশটাই বললাম — পুরোটা লেখায় উপরে আছে।"

// VoiceReplyMediaBlockedMessage is the honest note when the
// MEDIA delivery policy (media.enabled / media_allow_dirs /
// denylist / size) refuses the voice upload (P2-1): voice
// replies go through the same policy as MEDIA: tags, never
// around it. The refusal reason itself is log-only.
const VoiceReplyMediaBlockedMessage = "🔊 ভয়েসে উত্তরটা পাঠাতে পারলাম না — মিডিয়া পাঠানো বন্ধ আছে অথবা অডিও ফাইলটা অনুমোদিত ফোল্ডারের বাইরে (media delivery policy)। লেখা উত্তরটা উপরে আছে।"

// VoiceReplyPartialMessage notes that some chunks were spoken
// and some were not (a mid-reply failure no longer drops the
// remaining chunks).
const VoiceReplyPartialMessage = "🔊 কিছু অংশ ভয়েসে পাঠাতে পারলাম না — বাকি অংশ ভয়েসে গেছে, পুরোটা লেখায় উপরে আছে।"

// Spoken-reply bounds. The cap matches the text_to_speech
// tool's one-utterance limit; chunking is sentence-aware so a
// failure loses at most one chunk and the first audio is not
// held behind synthesizing the whole reply. Each chunk is one
// synthesizer call — for the Indic backend that reloads the
// model per chunk, which is why chunks are 500 runes (a few
// sentences), not one sentence each. The budget bounds the
// whole spoken reply (synthesis + uploads): the Indic tool
// timeout for one maximum utterance is the same 180s, and a
// voice reply must never hold the chat lock past it. These are
// bounds, not measured latencies — no Indic latency measurement
// exists in this repo, and none is claimed.
const (
	maxSpokenRunes   = 2000
	spokenChunkRunes = 500
)

// voiceReplyBudget bounds one spoken reply end to end. A var so
// tests can shrink it.
var voiceReplyBudget = 180 * time.Second

// VoiceSynthesizer turns one chunk of speech text into an audio
// file the gateway uploads with sendAudio. cleanup (may be nil)
// removes the file after the upload attempt. The daemon wires
// tools.NewSpeechSynthesizer; tests inject a fake.
type VoiceSynthesizer func(ctx context.Context, text string) (path string, cleanup func(), err error)

// SetVoiceReplyFor installs the hook reading a chat's /voice
// preference (nil = off for every chat). Set before PollStream
// starts; the daemon wires it to the session store.
func (g *TelegramGateway) SetVoiceReplyFor(fn func(chatID int64) bool) {
	if g == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.voiceReplyHook = fn
}

// SetVoiceSynthesizer installs the synthesizer voice replies
// are spoken through plus the probe reporting whether config
// text_to_speech currently enables synthesis (nil fn or nil
// probe = text-only, fail-closed: unknown means off, the
// parked default). Set before PollStream starts; the daemon
// wires both to the app's speech synthesizer. The probe is
// checked on every voice turn (P2-3): config turned off after
// /voice on means silent text-only turns, not a failure note
// every turn — /voice status and its on-refusal already
// explain the config state.
func (g *TelegramGateway) SetVoiceSynthesizer(fn VoiceSynthesizer, enabled func() bool) {
	if g == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.voiceSynthHook = fn
	g.voiceSynthEnabledHook = enabled
}

func (g *TelegramGateway) voiceReplyHooks() (toggle func(chatID int64) bool, synth VoiceSynthesizer, synthEnabled func() bool) {
	if g == nil {
		return nil, nil, nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.voiceReplyHook, g.voiceSynthHook, g.voiceSynthEnabledHook
}

// voiceHandler implements /voice (owner-only): no argument
// shows the per-chat toggle plus the config TTS state; on/off
// sets the toggle, persisted via SetVoiceReply. Turning on is
// refused while config text_to_speech is disabled — a toggle
// that cannot speak would be a dead switch, and enabling
// synthesis is the owner's config decision, not this command's.
func voiceHandler(ctx context.Context, env *CommandEnv, args string) (string, error) {
	if permissions.IsDiscordSessionID(env.ChatID) {
		// Discord shares the turn handler (and thus this
		// registry) but has no voice-note pipeline: toggling
		// here would set a dead switch on a synthetic session.
		return "🎙️ Voice replies are unavailable on Discord (Telegram-only — /voice works in the Telegram chat).", nil
	}
	if !env.isOwner(ctx) {
		return "⛔ /voice শুধু owner-এর জন্য (owner-only)। অন্য চ্যাট বাকি সব কমান্ড ব্যবহার করতে পারবে, কিন্তু ভয়েস উত্তর চালু/বন্ধ শুধু owner করতে পারবে।", nil
	}
	if env.VoiceReply == nil || env.SetVoiceReply == nil || env.VoiceTTSStatus == nil {
		return "🎙️ Voice replies are unavailable in this entrypoint (not wired — use oriond).", nil
	}
	ttsOn, backend, voice := env.VoiceTTSStatus()
	on := env.VoiceReply(env.ChatID)
	arg := ""
	if fields := strings.Fields(args); len(fields) > 0 {
		arg = strings.ToLower(fields[0])
	}
	switch arg {
	case "":
		state := "বন্ধ (off)"
		if on {
			state = "চালু (on)"
		}
		tts := fmt.Sprintf("config text_to_speech: বন্ধ (off) — backend %s, voice %s", backend, voice)
		if ttsOn {
			tts = fmt.Sprintf("config text_to_speech: চালু (on) — backend %s, voice %s", backend, voice)
		}
		return fmt.Sprintf("🎙️ ভয়েস উত্তর (এই চ্যাটে): %s\n%s\n\nচালু থাকলে ভয়েস নোটের উত্তরে লেখার পাশাপাশি ভয়েসেও উত্তর যাবে। লিখে পাঠানো মেসেজের উত্তর লেখাতেই থাকবে।\nবদলাতে: /voice on অথবা /voice off", state, tts), nil
	case "on":
		if !ttsOn {
			return "🎙️ ভয়েস উত্তর চালু করা যাচ্ছে না: config-এ text_to_speech বন্ধ (off) আছে, তাই বলার মতো synthesizer নেই। /voice দিয়ে config-এর text_to_speech চালু হয় না — ওটা owner-এর config সিদ্ধান্ত (~/.orion/config.json-এ text_to_speech.enabled)। টগলটা বন্ধই থাকল।", nil
		}
		if err := env.SetVoiceReply(env.ChatID, true); err != nil {
			return fmt.Sprintf("❌ ভয়েস উত্তর চালু করা যায়নি: %v", err), nil
		}
		return "🎙️ ভয়েস উত্তর চালু (on) — এখন থেকে এই চ্যাটে ভয়েস নোট পাঠালে লেখা উত্তরের পাশাপাশি ভয়েসেও উত্তর যাবে। বন্ধ করতে /voice off।", nil
	case "off":
		if err := env.SetVoiceReply(env.ChatID, false); err != nil {
			return fmt.Sprintf("❌ ভয়েস উত্তর বন্ধ করা যায়নি: %v", err), nil
		}
		return "🎙️ ভয়েস উত্তর বন্ধ (off) — ভয়েস নোটের উত্তর এখন শুধু লেখায় যাবে।", nil
	default:
		return "Usage: /voice [on|off] — /voice with no argument shows the current state.", nil
	}
}

// sendVoiceReply speaks reply to chatID after its text was
// already sent. Every gate is checked here so a caller can
// invoke it unconditionally for voice-origin turns:
//   - per-chat /voice toggle + synthesizer wired;
//   - synthesizer-enabled probe (config text_to_speech): off
//     is silent in chat, log-only (P2-3);
//   - audioDelivered: MEDIA actually uploaded audio with this
//     reply — speaking too would answer twice. Keyed on the
//     delivery result, never on tag presence (P2-2): a refused
//     audio tag suppresses nothing;
//   - MEDIA policy (P2-1): media.enabled checked before any
//     synthesis, and each synthesized file validated exactly
//     like a MEDIA: tag (allow_dirs, denylist, size, hard
//     link) with the RESOLVED path uploaded — a symlinked
//     output dir therefore uploads instead of dying on the
//     fd-path mismatch (P2-5). A policy refusal is one honest
//     Bengali note, no upload.
//
// A mid-reply chunk failure continues with the remaining
// chunks and ends with an honest partial/failed note; a
// parent-context cancellation (interrupt/shutdown) is silent —
// the user stopped the turn on purpose. Latency is logged as
// chunks/chars/ms only, never the text; errors are scrubbed
// of the chunk text itself before logging (P2-6).
func (g *TelegramGateway) sendVoiceReply(ctx context.Context, chatID int64, reply string, audioDelivered bool) {
	toggle, synth, synthEnabled := g.voiceReplyHooks()
	if toggle == nil || synth == nil || !toggle(chatID) {
		return
	}
	if synthEnabled == nil || !synthEnabled() {
		g.logf("telegram poll: voice reply for chat %d skipped, text_to_speech disabled in config", chatID)
		return
	}
	if audioDelivered {
		g.logf("telegram poll: voice reply for chat %d skipped, MEDIA already delivered audio", chatID)
		return
	}
	if !g.mediaCfg.Enabled {
		g.logf("telegram poll: voice reply for chat %d blocked, media delivery disabled", chatID)
		g.sendFinalReply(ctx, chatID, "voice reply media-blocked note", VoiceReplyMediaBlockedMessage)
		return
	}
	chunks, truncated := chunkSpeechText(speechText(reply), spokenChunkRunes, maxSpokenRunes)
	if len(chunks) == 0 {
		return
	}
	start := time.Now()
	runCtx, cancel := context.WithTimeout(ctx, voiceReplyBudget)
	defer cancel()
	chars, sent, failed := 0, 0, 0
	mediaBlocked := false
	for i, chunk := range chunks {
		chars += len([]rune(chunk))
		path, cleanup, err := synth(runCtx, chunk)
		if err == nil {
			// Same validation as a MEDIA: tag; upload the
			// resolved path so a symlinked output dir matches
			// the fd-verified path at upload.
			resolved, _, reason := validateMediaPathMode(path, g.mediaAllow, g.mediaCfg.MaxBytes, g.mediaMode)
			if reason != "" {
				mediaBlocked = true
				err = fmt.Errorf("media policy refused voice audio: %s", reason)
			} else {
				err = g.SendAudio(runCtx, chatID, resolved)
			}
		}
		if cleanup != nil {
			cleanup()
		}
		if err == nil {
			sent++
			continue
		}
		if ctx.Err() != nil {
			g.logf("telegram poll: voice reply for chat %d cancelled after %d/%d chunk(s)", chatID, sent, len(chunks))
			return
		}
		failed++
		g.logf("telegram poll: voice reply for chat %d chunk %d/%d failed after %dms: %s",
			chatID, i+1, len(chunks), time.Since(start).Milliseconds(),
			scrubChunkFromError(err, chunk))
		if mediaBlocked {
			// The policy will refuse every chunk the same
			// way; synthesizing the rest only wastes the
			// budget. One honest note below.
			break
		}
		if runCtx.Err() != nil {
			break // budget spent: remaining chunks cannot run
		}
	}
	g.logf("telegram poll: voice reply for chat %d done (%d/%d chunk(s) sent, %d chars, %dms)",
		chatID, sent, len(chunks), chars, time.Since(start).Milliseconds())
	switch {
	case mediaBlocked:
		g.sendFinalReply(ctx, chatID, "voice reply media-blocked note", VoiceReplyMediaBlockedMessage)
	case failed > 0 && sent == 0:
		g.sendFinalReply(ctx, chatID, "voice reply failure note", VoiceReplyFailedMessage)
	case failed > 0:
		g.sendFinalReply(ctx, chatID, "voice reply partial note", VoiceReplyPartialMessage)
	case truncated:
		g.sendFinalReply(ctx, chatID, "voice reply truncation note", VoiceReplyTruncatedMessage)
	}
}

// scrubChunkFromError renders err for the log with the spoken
// chunk text itself removed (P2-6): a synthesizer can echo its
// input on stderr, and RedactSecrets only knows key-shaped
// strings — the reply text must never reach the log. The
// exact chunk and each of its sentences are stripped, then
// secret redaction runs on what remains.
func scrubChunkFromError(err error, chunk string) string {
	msg := err.Error()
	if chunk != "" {
		msg = strings.ReplaceAll(msg, chunk, "[spoken text withheld]")
		for _, sentence := range splitSentences(chunk) {
			if len([]rune(sentence)) >= 8 {
				msg = strings.ReplaceAll(msg, sentence, "[spoken text withheld]")
			}
		}
	}
	return security.RedactSecrets(msg)
}

var (
	speechLinkRe = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
	speechURLRe  = regexp.MustCompile(`https?://\S+`)
	// speechSymbolReplacer maps symbols a Bengali reply
	// actually carries to spoken words. Anything not listed
	// here (and not punctuation kept below) is still dropped
	// by the rune filter — documented, deliberate.
	speechSymbolReplacer = strings.NewReplacer(
		"৳", " টাকা ", "$", " ডলার ", "€", " ইউরো ", "£", " পাউন্ড ",
		"+", " যোগ ", "=", " সমান ", "×", " গুণ ", "÷", " ভাগ ",
		"&", " এবং ",
	)
)

// speechText normalises a chat reply into speakable text:
// MEDIA tag lines, the runtime footer, code fences (replaced
// by a spoken placeholder), links/URLs, markdown markers and
// emoji/symbols are removed; the words — Bengali included —
// stay. It never invents content beyond the code placeholder.
func speechText(reply string) string {
	var out []string
	inFence := false
	for _, line := range strings.Split(reply, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			if !inFence {
				out = append(out, "কোড ব্লক।")
			}
			inFence = !inFence
			continue
		}
		if inFence || trimmed == "" {
			continue
		}
		if mediaTagRe.MatchString(line) {
			continue
		}
		if strings.HasPrefix(trimmed, "— ") && strings.Contains(trimmed, "·") {
			continue // runtime footer, if it ever reaches here
		}
		s := speechLinkRe.ReplaceAllString(trimmed, "$1")
		s = speechURLRe.ReplaceAllString(s, "")
		s = strings.TrimLeft(s, "#> ")
		s = strings.TrimPrefix(s, "- ")
		s = strings.TrimPrefix(s, "* ")
		s = strings.NewReplacer("**", "", "__", "", "`", "").Replace(s)
		// Currency/math symbols are spoken as Bengali words,
		// not dropped (dropping ৳/$/+ silently changes the
		// meaning). Spaced so the synthesizer hears words.
		s = speechSymbolReplacer.Replace(s)
		s = strings.Map(func(r rune) rune {
			switch {
			case unicode.IsLetter(r), unicode.IsDigit(r), unicode.IsSpace(r):
				return r
			case unicode.Is(unicode.Mn, r), unicode.Is(unicode.Mc, r), unicode.Is(unicode.Me, r):
				// Combining marks: Bengali vowel signs (া ি ু ূ ে ো),
				// virama and nukta are marks, not letters — dropping
				// them mangles every Bengali word.
				return r
			case r == '\u200c' || r == '\u200d':
				return r // ZWNJ/ZWJ shape Bengali conjuncts
			case strings.ContainsRune("।.!?,;:()'\"-–—/:%", r):
				return r
			default:
				return -1 // emoji, symbols, markdown residue
			}
		}, s)
		if s = strings.Join(strings.Fields(s), " "); s != "" {
			out = append(out, s)
		}
	}
	return strings.Join(out, " ")
}

// chunkSpeechText splits speakable text into sentence-aware
// chunks of at most maxChunk runes, speaking at most maxTotal
// runes in all (truncated reports the cap cut the text). A
// single over-long sentence splits on words, then hard on
// runes, so every chunk respects the bound.
func chunkSpeechText(text string, maxChunk, maxTotal int) (chunks []string, truncated bool) {
	text = strings.Join(strings.Fields(text), " ")
	if text == "" || maxChunk <= 0 || maxTotal <= 0 {
		return nil, false
	}
	if runes := []rune(text); len(runes) > maxTotal {
		text = strings.TrimSpace(string(runes[:maxTotal]))
		truncated = true
	}
	var cur strings.Builder
	flush := func() {
		if s := strings.TrimSpace(cur.String()); s != "" {
			chunks = append(chunks, s)
		}
		cur.Reset()
	}
	for _, sentence := range splitSentences(text) {
		for _, piece := range splitLong(sentence, maxChunk) {
			if cur.Len() > 0 && len([]rune(cur.String()))+1+len([]rune(piece)) > maxChunk {
				flush()
			}
			if cur.Len() > 0 {
				cur.WriteString(" ")
			}
			cur.WriteString(piece)
		}
	}
	flush()
	return chunks, truncated
}

// splitSentences splits on Bengali danda and Latin terminators,
// keeping the terminator with its sentence. A '.' between two
// digits is a decimal point (3.5), never a sentence break.
func splitSentences(text string) []string {
	var out []string
	start := 0
	runes := []rune(text)
	ri := -1
	for i, r := range text {
		ri++
		if r == '.' && ri > 0 && ri+1 < len(runes) &&
			unicode.IsDigit(runes[ri-1]) && unicode.IsDigit(runes[ri+1]) {
			continue
		}
		if r == '।' || r == '.' || r == '!' || r == '?' {
			end := i + len(string(r))
			if s := strings.TrimSpace(text[start:end]); s != "" {
				out = append(out, s)
			}
			start = end
		}
	}
	if s := strings.TrimSpace(text[start:]); s != "" {
		out = append(out, s)
	}
	return out
}

// splitLong splits one sentence into pieces of at most
// maxChunk runes, on word boundaries where possible.
func splitLong(sentence string, maxChunk int) []string {
	if len([]rune(sentence)) <= maxChunk {
		return []string{sentence}
	}
	var out []string
	var cur strings.Builder
	flush := func() {
		if s := strings.TrimSpace(cur.String()); s != "" {
			out = append(out, s)
		}
		cur.Reset()
	}
	for _, word := range strings.Fields(sentence) {
		for len([]rune(word)) > maxChunk {
			flush()
			r := []rune(word)
			out = append(out, string(r[:maxChunk]))
			word = string(r[maxChunk:])
		}
		if cur.Len() > 0 && len([]rune(cur.String()))+1+len([]rune(word)) > maxChunk {
			flush()
		}
		if cur.Len() > 0 {
			cur.WriteString(" ")
		}
		cur.WriteString(word)
	}
	flush()
	return out
}
