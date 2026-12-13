package messaging

// M-J2: /voice toggle + voice-reply pipeline. Fake Telegram/STT
// servers and a fake synthesizer throughout — no real key, no
// audio played, no network beyond httptest.

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/irfan/orion/internal/config"
	"github.com/irfan/orion/internal/core"
	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/permissions"
)

func TestVoiceReplySessionPersistedDefaultOff(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sessions.json")
	store := NewSessionStore(path, true)
	if store.VoiceReply(77) {
		t.Fatal("voice reply default = on, want off")
	}
	if err := store.SetVoiceReply(77, true); err != nil {
		t.Fatal(err)
	}
	if !store.VoiceReply(77) || store.VoiceReply(78) {
		t.Fatal("voice reply must be per-chat")
	}
	reloaded := NewSessionStore(path, true)
	if !reloaded.VoiceReply(77) {
		t.Fatal("voice reply did not survive reload")
	}
	if err := reloaded.SetVoiceReply(77, false); err != nil {
		t.Fatal(err)
	}
	if NewSessionStore(path, true).VoiceReply(77) {
		t.Fatal("voice reply off did not persist")
	}
}

type voiceCmdStub struct {
	env    *CommandEnv
	on     bool
	sets   []bool
	ttsOn  bool
	setErr error
}

func newVoiceCmdStub() *voiceCmdStub {
	s := &voiceCmdStub{ttsOn: true}
	s.env = &CommandEnv{
		ChatID:  77,
		OwnerID: 77,
		VoiceReply: func(chatID int64) bool {
			return s.on
		},
		SetVoiceReply: func(chatID int64, on bool) error {
			if s.setErr != nil {
				return s.setErr
			}
			s.on = on
			s.sets = append(s.sets, on)
			return nil
		},
		VoiceTTSStatus: func() (bool, string, string) {
			return s.ttsOn, "indic", "female"
		},
	}
	return s
}

func dispatchVoice(t *testing.T, env *CommandEnv, text string) string {
	t.Helper()
	reply, handled, err := DefaultRegistry(env).Dispatch(context.Background(), env, text)
	if err != nil || !handled {
		t.Fatalf("Dispatch %q = handled %v err %v", text, handled, err)
	}
	return reply
}

func TestVoiceCommandOwnerToggleAndStatus(t *testing.T) {
	s := newVoiceCmdStub()
	reply := dispatchVoice(t, s.env, "/voice")
	for _, want := range []string{"বন্ধ", "indic", "female", "/voice on"} {
		if !strings.Contains(reply, want) {
			t.Errorf("/voice status missing %q:\n%s", want, reply)
		}
	}
	reply = dispatchVoice(t, s.env, "/voice on")
	if !s.on || !strings.Contains(reply, "চালু") {
		t.Errorf("/voice on reply=%q on=%v, want on + চালু", reply, s.on)
	}
	reply = dispatchVoice(t, s.env, "/voice off")
	if s.on || !strings.Contains(reply, "বন্ধ") {
		t.Errorf("/voice off reply=%q on=%v, want off + বন্ধ", reply, s.on)
	}
	reply = dispatchVoice(t, s.env, "/voice loud")
	if !strings.Contains(reply, "Usage: /voice") || len(s.sets) != 2 {
		t.Errorf("bad arg reply=%q sets=%v, want usage and no set", reply, s.sets)
	}
}

func TestVoiceCommandRefusesOnWhileTTSConfigDisabled(t *testing.T) {
	s := newVoiceCmdStub()
	s.ttsOn = false
	reply := dispatchVoice(t, s.env, "/voice on")
	if s.on || len(s.sets) != 0 {
		t.Fatalf("toggle set while TTS config disabled: on=%v sets=%v", s.on, s.sets)
	}
	for _, want := range []string{"text_to_speech", "বন্ধ"} {
		if !strings.Contains(reply, want) {
			t.Errorf("refusal missing %q:\n%s", want, reply)
		}
	}
	// Turning off always works, even with TTS config disabled.
	s.on = true
	reply = dispatchVoice(t, s.env, "/voice off")
	if s.on || !strings.Contains(reply, "বন্ধ") {
		t.Errorf("/voice off with TTS disabled reply=%q on=%v", reply, s.on)
	}
}

func TestVoiceCommandOwnerOnlyAndUnwired(t *testing.T) {
	s := newVoiceCmdStub()
	s.env.ChatID = 99
	reply := dispatchVoice(t, s.env, "/voice on")
	if s.on || !strings.Contains(reply, "owner-only") {
		t.Errorf("non-owner reply=%q on=%v, want owner-only refusal", reply, s.on)
	}
	// No owner configured: fail closed for everyone.
	s.env.ChatID, s.env.OwnerID = 77, 0
	reply = dispatchVoice(t, s.env, "/voice on")
	if s.on || !strings.Contains(reply, "owner-only") {
		t.Errorf("no-owner reply=%q on=%v, want fail-closed", reply, s.on)
	}
	// Unwired env (cmd/orion turn-only entrypoint): honest unavailable.
	env := &CommandEnv{ChatID: 77, OwnerID: 77}
	reply = dispatchVoice(t, env, "/voice")
	if !strings.Contains(reply, "unavailable") {
		t.Errorf("unwired reply=%q, want unavailable", reply)
	}
}

// --- normalisation / chunking ---

func TestSpeechTextNormalizesMarkdownMediaAndCode(t *testing.T) {
	in := "## শিরোনাম\n**গুরুত্বপূর্ণ** কথা। [লিংক](https://example.com/x) দেখুন https://example.com/y\n" +
		"MEDIA:/home/x/Music/a.wav\n```go\nfmt.Println(1)\n```\n- প্রথম পয়েন্ট\n`কোড` শব্দ 🎙️\n— model · 10 tokens"
	got := speechText(in)
	for _, banned := range []string{"MEDIA:", "https://", "fmt.Println", "**", "##", "🎙️", "model ·"} {
		if strings.Contains(got, banned) {
			t.Errorf("speechText contains %q:\n%s", banned, got)
		}
	}
	for _, want := range []string{"শিরোনাম", "গুরুত্বপূর্ণ কথা।", "লিংক", "প্রথম পয়েন্ট", "কোড শব্দ"} {
		if !strings.Contains(got, want) {
			t.Errorf("speechText missing %q:\n%s", want, got)
		}
	}
}

func TestChunkSpeechTextSentenceAwareAndCapped(t *testing.T) {
	sentence := strings.Repeat("ক", 100) + "। "
	chunks, truncated := chunkSpeechText(strings.Repeat(sentence, 30), 500, 2000)
	if !truncated {
		t.Fatal("over-cap text must report truncated")
	}
	total := 0
	for _, c := range chunks {
		if n := len([]rune(c)); n > 500 {
			t.Errorf("chunk %d runes over 500", n)
		}
		total += len([]rune(c))
	}
	if total > 2000 {
		t.Errorf("spoken total %d runes over cap 2000", total)
	}
	// One long sentence with no terminator still chunks (word/hard split).
	chunks, truncated = chunkSpeechText(strings.Repeat("শব্দ ", 300), 500, 2000)
	if truncated || len(chunks) < 2 {
		t.Fatalf("long sentence chunks=%d truncated=%v, want >=2, false", len(chunks), truncated)
	}
	for _, c := range chunks {
		if len([]rune(c)) > 500 {
			t.Errorf("hard chunk over limit: %d runes", len([]rune(c)))
		}
	}
	if chunks, _ := chunkSpeechText("  ", 500, 2000); len(chunks) != 0 {
		t.Errorf("blank text chunks=%v, want none", chunks)
	}
}

// --- gateway pipeline (fake STT + fake Telegram + fake synthesizer) ---

type fakeSynth struct {
	mu     sync.Mutex
	texts  []string
	err    error
	failOn int // 1-based synthesize call to fail; 0 = never
	dir    string
	delay  time.Duration
	cleans int
}

func (f *fakeSynth) synthesize(ctx context.Context, text string) (string, func(), error) {
	f.mu.Lock()
	f.texts = append(f.texts, text)
	call := len(f.texts)
	f.mu.Unlock()
	if f.failOn > 0 && call == f.failOn {
		return "", nil, errors.New("chunk synth exploded")
	}
	if f.delay > 0 {
		select {
		case <-ctx.Done():
			return "", nil, ctx.Err()
		case <-time.After(f.delay):
		}
	}
	if f.err != nil {
		return "", nil, f.err
	}
	path := filepath.Join(f.dir, "chunk.wav")
	if err := os.WriteFile(path, []byte("RIFFfake"), 0o600); err != nil {
		return "", nil, err
	}
	return path, func() {
		f.mu.Lock()
		f.cleans++
		f.mu.Unlock()
		_ = os.Remove(path)
	}, nil
}

func (f *fakeSynth) snapshot() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.texts...)
}

func voiceReplyGateway(t *testing.T, reply string, synth *fakeSynth, toggle bool, mutate ...func(*TelegramGateway)) (*streamFake, context.CancelFunc, chan error) {
	t.Helper()
	stt := &fakeSTT{responses: []sttResponse{{200, `{"text":"আজকে আবহাওয়া কেমন?"}`}}}
	sttSrv := httptest.NewServer(stt)
	t.Cleanup(sttSrv.Close)
	upd := mediaUpdate(1, 77, 77, "voice")
	g, fake := voiceGateway(t, upd, map[string][]byte{"voice-1": []byte("fake-ogg")}, sttSettings(sttSrv.URL+"/v1"))
	// Production oriond wires media delivery from config
	// (enabled by default); voice replies must respect it.
	g.mediaCfg = config.DefaultMediaDeliveryConfig()
	g.SetVoiceReplyFor(func(chatID int64) bool { return toggle })
	if synth != nil {
		g.SetVoiceSynthesizer(synth.synthesize, func() bool { return true })
	}
	// Mutations last so a test can override any default above
	// (media policy, synthesizer-enabled probe).
	for _, m := range mutate {
		m(g)
	}
	handler := func(ctx context.Context, chatID int64, text string, images []model.ImageContent, emit func(core.ProgressEvent)) (string, *core.TurnStats, error) {
		return reply, nil, nil
	}
	cancel, errCh := runPollStream(t, g, handler)
	return fake, cancel, errCh
}

func TestVoiceTurnGetsTextAndVoiceReplyWhenToggleOn(t *testing.T) {
	synth := &fakeSynth{dir: t.TempDir()}
	fake, cancel, errCh := voiceReplyGateway(t, "আজকে রোদ উঠেছে। ভালো দিন।", synth, true)
	defer stopPollStream(t, cancel, errCh)
	waitFor(t, "sendAudio voice reply", func() bool { return len(fake.audioSnapshot()) == 1 })
	sent, _, _ := fake.snapshot()
	foundText := false
	for _, m := range sent {
		if strings.Contains(m.Text, "আজকে রোদ উঠেছে") {
			foundText = true
		}
	}
	if !foundText {
		t.Errorf("text reply missing, sent=%+v", sent)
	}
	if got := synth.snapshot(); len(got) != 1 || !strings.Contains(got[0], "রোদ") {
		t.Errorf("synthesized %v, want the Bengali reply once", got)
	}
	waitFor(t, "synth cleanup", func() bool {
		synth.mu.Lock()
		defer synth.mu.Unlock()
		return synth.cleans == 1
	})
}

func TestVoiceTurnToggleOffNoSynthesis(t *testing.T) {
	synth := &fakeSynth{dir: t.TempDir()}
	fake, cancel, errCh := voiceReplyGateway(t, "আজকে রোদ উঠেছে।", synth, false)
	defer stopPollStream(t, cancel, errCh)
	waitFor(t, "text reply", func() bool {
		sent, _, _ := fake.snapshot()
		return len(sent) >= 1
	})
	// Give a wrong synthesis a chance to happen, then assert none did.
	time.Sleep(150 * time.Millisecond)
	if got := synth.snapshot(); len(got) != 0 {
		t.Errorf("synthesized %v with toggle off, want none", got)
	}
	if n := len(fake.audioSnapshot()); n != 0 {
		t.Errorf("sendAudio calls = %d with toggle off, want 0", n)
	}
}

func TestVoiceReplyFailureHonestBengaliNoteTextKept(t *testing.T) {
	synth := &fakeSynth{dir: t.TempDir(), err: errors.New("synth exploded gsk_secretsecret")}
	fake, cancel, errCh := voiceReplyGateway(t, "আজকে রোদ উঠেছে।", synth, true)
	defer stopPollStream(t, cancel, errCh)
	waitFor(t, "Bengali voice-failure note", func() bool {
		sent, _, _ := fake.snapshot()
		for _, m := range sent {
			if strings.Contains(m.Text, "ভয়েসে উত্তরটা পাঠাতে পারলাম না") {
				if strings.Contains(m.Text, "gsk_") {
					t.Errorf("failure note leaks synthesizer error: %q", m.Text)
				}
				return true
			}
		}
		return false
	})
	sent, _, _ := fake.snapshot()
	foundText := false
	for _, m := range sent {
		if strings.Contains(m.Text, "আজকে রোদ উঠেছে") {
			foundText = true
		}
	}
	if !foundText {
		t.Error("text reply lost when voice reply failed")
	}
}

// --- M-J2 fix round 1 (review P2-1..P2-6 + cheap P3) ---

func sentContains(fake *streamFake, substr string) bool {
	sent, edits, _ := fake.snapshot()
	for _, m := range sent {
		if strings.Contains(m.Text, substr) {
			return true
		}
	}
	for _, e := range edits {
		if strings.Contains(e.Text, substr) {
			return true
		}
	}
	return false
}

// P2-4: a failed save must roll the in-memory toggle back —
// memory and disk (and the handler's message) must not diverge.
func TestSetVoiceReplySaveFailureRollsBack(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	// New chat, save impossible (parent is a file).
	store := NewSessionStore(filepath.Join(blocker, "sessions.json"), true)
	if err := store.SetVoiceReply(77, true); err == nil {
		t.Fatal("SetVoiceReply with unwritable path must fail")
	}
	if store.VoiceReply(77) {
		t.Error("toggle stayed on in memory after save failure")
	}
	// Existing chat: true -> failed off stays true.
	good := NewSessionStore(filepath.Join(dir, "sessions.json"), true)
	if err := good.SetVoiceReply(77, true); err != nil {
		t.Fatal(err)
	}
	good.path = filepath.Join(blocker, "sessions.json")
	if err := good.SetVoiceReply(77, false); err == nil {
		t.Fatal("SetVoiceReply with unwritable path must fail")
	}
	if !good.VoiceReply(77) {
		t.Error("toggle flipped off in memory after save failure")
	}
}

// P2-1: media delivery disabled blocks the voice upload (and
// the synthesis) with an honest Bengali note; text stays.
func TestVoiceReplyMediaDisabledBlockedWithNote(t *testing.T) {
	synth := &fakeSynth{dir: t.TempDir()}
	fake, cancel, errCh := voiceReplyGateway(t, "আজকে রোদ উঠেছে।", synth, true,
		func(g *TelegramGateway) { g.mediaCfg.Enabled = false })
	defer stopPollStream(t, cancel, errCh)
	waitFor(t, "Bengali media-blocked note", func() bool {
		return sentContains(fake, "মিডিয়া পাঠানো বন্ধ")
	})
	if got := synth.snapshot(); len(got) != 0 {
		t.Errorf("synthesized %v while media delivery disabled, want none", got)
	}
	if n := len(fake.audioSnapshot()); n != 0 {
		t.Errorf("sendAudio calls = %d while media disabled, want 0", n)
	}
	if !sentContains(fake, "আজকে রোদ উঠেছে") {
		t.Error("text reply lost when voice reply media-blocked")
	}
}

// P2-1: an explicit media_allow_dirs that excludes the
// synthesizer output dir blocks the upload, honestly.
func TestVoiceReplyOutsideMediaAllowDirsBlocked(t *testing.T) {
	synth := &fakeSynth{dir: t.TempDir()}
	elsewhere := t.TempDir()
	fake, cancel, errCh := voiceReplyGateway(t, "আজকে রোদ উঠেছে।", synth, true,
		func(g *TelegramGateway) { g.mediaAllow = []string{elsewhere} })
	defer stopPollStream(t, cancel, errCh)
	waitFor(t, "Bengali media-blocked note", func() bool {
		return sentContains(fake, "মিডিয়া পাঠানো বন্ধ")
	})
	if n := len(fake.audioSnapshot()); n != 0 {
		t.Errorf("sendAudio calls = %d outside allow_dirs, want 0", n)
	}
}

// P2-5: synthesizer output under a symlinked dir must upload
// (resolved like the MEDIA path), not die on fd mismatch.
func TestVoiceReplySymlinkedOutputDirUploads(t *testing.T) {
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "linkdir")
	if err := os.Symlink(real, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	synth := &fakeSynth{dir: link}
	fake, cancel, errCh := voiceReplyGateway(t, "আজকে রোদ উঠেছে।", synth, true)
	defer stopPollStream(t, cancel, errCh)
	waitFor(t, "sendAudio via symlinked output dir", func() bool {
		return len(fake.audioSnapshot()) == 1
	})
	if sentContains(fake, "ভয়েসে উত্তরটা পাঠাতে পারলাম না") {
		t.Error("symlinked output dir produced a failure note")
	}
}

// P2-2: a REFUSED audio MEDIA tag delivered nothing, so the
// spoken reply must still happen (guard keys on delivery).
func TestVoiceReplySpokenWhenAudioMediaRefused(t *testing.T) {
	synth := &fakeSynth{dir: t.TempDir()}
	reply := "শুনুন এইটা।\nMEDIA:/nonexistent-dir-xyz/missing.wav"
	fake, cancel, errCh := voiceReplyGateway(t, reply, synth, true)
	defer stopPollStream(t, cancel, errCh)
	waitFor(t, "spoken reply after refused MEDIA", func() bool {
		return len(fake.audioSnapshot()) == 1 && len(synth.snapshot()) == 1
	})
	if !sentContains(fake, "Could not send") {
		t.Error("MEDIA refusal note missing")
	}
}

// P2-2: a DELIVERED audio MEDIA tag means no double answer.
func TestVoiceReplySkippedWhenAudioMediaDelivered(t *testing.T) {
	dir := t.TempDir()
	wav := filepath.Join(dir, "answer.wav")
	if err := os.WriteFile(wav, []byte("RIFFfake"), 0o600); err != nil {
		t.Fatal(err)
	}
	synth := &fakeSynth{dir: t.TempDir()}
	fake, cancel, errCh := voiceReplyGateway(t, "শুনুন এইটা।\nMEDIA:"+wav, synth, true)
	defer stopPollStream(t, cancel, errCh)
	waitFor(t, "MEDIA audio delivered", func() bool {
		return len(fake.audioSnapshot()) == 1
	})
	time.Sleep(150 * time.Millisecond)
	if got := synth.snapshot(); len(got) != 0 {
		t.Errorf("synthesized %v after delivered audio MEDIA, want none (double answer)", got)
	}
	if n := len(fake.audioSnapshot()); n != 1 {
		t.Errorf("sendAudio calls = %d, want exactly the MEDIA one", n)
	}
}

// P3: a mid-reply chunk failure continues with the remaining
// chunks and says so honestly (partial note).
func TestVoiceReplyMidChunkFailureContinues(t *testing.T) {
	sentence := strings.Repeat("ক", 400) + "। "
	reply := strings.Repeat(sentence, 3) // 3 chunks at 500 runes
	synth := &fakeSynth{dir: t.TempDir(), failOn: 2}
	fake, cancel, errCh := voiceReplyGateway(t, reply, synth, true)
	defer stopPollStream(t, cancel, errCh)
	waitFor(t, "partial voice note", func() bool {
		return sentContains(fake, "কিছু অংশ ভয়েসে পাঠাতে পারলাম না")
	})
	if n := len(fake.audioSnapshot()); n != 2 {
		t.Errorf("sendAudio calls = %d, want 2 (chunks 1 and 3)", n)
	}
	if got := synth.snapshot(); len(got) != 3 {
		t.Errorf("synthesizer calls = %d, want 3 (continued past failure)", len(got))
	}
}

// P3: decimals are not sentence breaks; currency/math symbols
// are spoken as Bengali words, not dropped silently.
func TestSpeechTextDecimalAndSymbols(t *testing.T) {
	got := splitSentences("দাম 3.5 টাকা। পরের কথা।")
	if len(got) != 2 || !strings.Contains(got[0], "3.5") {
		t.Errorf("splitSentences decimal = %q, want [দাম 3.5 টাকা। পরের কথা।]", got)
	}
	spoken := speechText("দাম ৳500, মানে $5 + €2 = ঠিক × 2")
	for _, want := range []string{"টাকা", "ডলার", "ইউরো", "যোগ", "সমান", "গুণ"} {
		if !strings.Contains(spoken, want) {
			t.Errorf("speechText symbols missing %q:\n%s", want, spoken)
		}
	}
}

// P3: /voice on Discord (synthetic session, no voice pipeline)
// is honestly unavailable, never a dead toggle.
func TestVoiceCommandDiscordUnavailable(t *testing.T) {
	s := newVoiceCmdStub()
	s.env.ChatID = permissions.DiscordSessionID("111", "222")
	s.env.OwnerID = s.env.ChatID // even a coincidental owner match
	reply := dispatchVoice(t, s.env, "/voice on")
	if s.on || len(s.sets) != 0 {
		t.Fatalf("Discord /voice set the toggle: on=%v sets=%v", s.on, s.sets)
	}
	if !strings.Contains(reply, "Telegram") || !strings.Contains(reply, "unavailable") {
		t.Errorf("Discord /voice reply=%q, want Telegram-only unavailable", reply)
	}
}

// P2-3: config TTS turned off after /voice on: no synthesis,
// no failure note every turn — silent in chat (the /voice
// status/refusal already explains), text reply only.
func TestVoiceReplySilentWhenSynthesizerDisabled(t *testing.T) {
	synth := &fakeSynth{dir: t.TempDir()}
	fake, cancel, errCh := voiceReplyGateway(t, "আজকে রোদ উঠেছে।", synth, true,
		func(g *TelegramGateway) {
			g.SetVoiceSynthesizer(synth.synthesize, func() bool { return false })
		})
	defer stopPollStream(t, cancel, errCh)
	waitFor(t, "text reply", func() bool { return sentContains(fake, "আজকে রোদ উঠেছে") })
	time.Sleep(200 * time.Millisecond)
	if got := synth.snapshot(); len(got) != 0 {
		t.Errorf("synthesized %v while synthesizer disabled, want none", got)
	}
	if n := len(fake.audioSnapshot()); n != 0 {
		t.Errorf("sendAudio calls = %d while synthesizer disabled, want 0", n)
	}
	if sentContains(fake, "ভয়েসে উত্তরটা পাঠাতে পারলাম না") || sentContains(fake, "মিডিয়া পাঠানো বন্ধ") {
		t.Error("failure note sent while synthesizer disabled; want silent (status explains)")
	}
}

// P2-6 (gateway leg): a synthesizer error echoing the chunk
// text must not reach the log verbatim.
func TestVoiceReplyLogScrubsChunkText(t *testing.T) {
	var mu sync.Mutex
	var logs []string
	synth := &fakeSynth{dir: t.TempDir(), err: errors.New("synth said: আজকে রোদ উঠেছে। গোপন কথা।")}
	fake, cancel, errCh := voiceReplyGateway(t, "আজকে রোদ উঠেছে। গোপন কথা।", synth, true,
		func(g *TelegramGateway) {
			g.logger = func(format string, args ...any) {
				mu.Lock()
				logs = append(logs, fmt.Sprintf(format, args...))
				mu.Unlock()
			}
		})
	defer stopPollStream(t, cancel, errCh)
	waitFor(t, "failure note", func() bool {
		return sentContains(fake, "ভয়েসে উত্তরটা পাঠাতে পারলাম না")
	})
	mu.Lock()
	defer mu.Unlock()
	for _, line := range logs {
		if strings.Contains(line, "গোপন") || strings.Contains(line, "রোদ উঠেছে") {
			t.Errorf("log leaks spoken text: %q", line)
		}
	}
}
