package messaging

// Speech-to-text voice input (owner order 2026-12-11): Groq
// Whisper (whisper-large-v3) transcription of Telegram voice
// notes (and audio files) behind the explicit speech_to_text
// enabled toggle. Fake transcription endpoint throughout — no
// real key, no network beyond httptest.

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/irfan/orion/internal/config"
	"github.com/irfan/orion/internal/core"
	"github.com/irfan/orion/internal/model"
)

// fakeSTT is a fake OpenAI-compatible transcription endpoint. It
// records every request's auth header and multipart fields, and
// answers from a scripted list of (status, body) responses; the
// last response repeats.
type fakeSTT struct {
	mu        sync.Mutex
	requests  []sttRequest
	responses []sttResponse
}

type sttRequest struct {
	auth     string
	model    string
	language string
	hasLang  bool
	filename string
	fileLen  int
}

type sttResponse struct {
	status int
	body   string
}

func (f *fakeSTT) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !strings.HasSuffix(r.URL.Path, "/audio/transcriptions") {
		http.NotFound(w, r)
		return
	}
	req := sttRequest{auth: r.Header.Get("Authorization")}
	if err := r.ParseMultipartForm(32 << 20); err == nil {
		req.model = r.FormValue("model")
		_, req.hasLang = r.MultipartForm.Value["language"]
		req.language = r.FormValue("language")
		if file, hdr, err := r.FormFile("file"); err == nil {
			data, _ := io.ReadAll(file)
			req.fileLen = len(data)
			req.filename = hdr.Filename
			file.Close()
		}
	}
	f.mu.Lock()
	f.requests = append(f.requests, req)
	n := len(f.requests)
	resp := f.responses[len(f.responses)-1]
	if n-1 < len(f.responses) {
		resp = f.responses[n-1]
	}
	f.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(resp.status)
	fmt.Fprint(w, resp.body)
}

func (f *fakeSTT) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

func (f *fakeSTT) snapshot() []sttRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]sttRequest(nil), f.requests...)
}

func sttSettings(baseURL string) config.STTSettings {
	return config.STTSettings{
		Configured: true,
		Enabled:    true,
		APIKey:     "test-groq-key",
		Model:      "whisper-large-v3",
		BaseURL:    baseURL,
		Language:   "bn",
	}
}

// voiceGateway builds a gateway against a fake Telegram server
// carrying one voice update, with STT wired to the fake endpoint.
func voiceGateway(t *testing.T, upd Update, fileBytes map[string][]byte, stt config.STTSettings) (*TelegramGateway, *streamFake) {
	t.Helper()
	fake := &streamFake{updates: []Update{upd}, fileBytes: fileBytes}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	g, err := NewTelegramGateway(testToken, WithBaseURL(srv.URL), WithSpeechToText(stt), WithAllowAll(time.Hour))
	if err != nil {
		t.Fatalf("NewTelegramGateway: %v", err)
	}
	return g, fake
}

type turnRecorder struct {
	mu    sync.Mutex
	texts []string
}

func (r *turnRecorder) handler() TurnFunc {
	return func(ctx context.Context, chatID int64, text string, images []model.ImageContent, emit func(core.ProgressEvent)) (string, *core.TurnStats, error) {
		r.mu.Lock()
		r.texts = append(r.texts, text)
		r.mu.Unlock()
		return "turn reply", nil, nil
	}
}

func (r *turnRecorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.texts)
}

func (r *turnRecorder) first() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.texts) == 0 {
		return ""
	}
	return r.texts[0]
}

func TestVoiceNoteTranscribedIntoTurn(t *testing.T) {
	stt := &fakeSTT{responses: []sttResponse{{200, `{"text":"আজকে আবহাওয়া কেমন?"}`}}}
	sttSrv := httptest.NewServer(stt)
	defer sttSrv.Close()
	upd := mediaUpdate(1, 77, 77, "voice")
	g, _ := voiceGateway(t, upd, map[string][]byte{"voice-1": []byte("fake-ogg-bytes")}, sttSettings(sttSrv.URL+"/v1"))
	rec := &turnRecorder{}
	cancel, errCh := runPollStream(t, g, rec.handler())
	defer stopPollStream(t, cancel, errCh)

	waitFor(t, "voice turn", func() bool { return rec.count() == 1 })
	if got := rec.first(); !strings.Contains(got, "আজকে আবহাওয়া কেমন?") || !strings.Contains(got, "Voice message transcript") {
		t.Errorf("turn text = %q, want the transcript marked as a voice transcript", got)
	}
	reqs := stt.snapshot()
	if len(reqs) != 1 {
		t.Fatalf("STT requests = %d, want 1", len(reqs))
	}
	r := reqs[0]
	if r.auth != "Bearer test-groq-key" || r.model != "whisper-large-v3" || r.language != "bn" || r.fileLen != len("fake-ogg-bytes") {
		t.Errorf("STT request = %+v, want bearer key, whisper-large-v3, bn, the voice bytes", r)
	}
	if !strings.HasSuffix(r.filename, ".ogg") {
		t.Errorf("uploaded filename = %q, want .ogg for a Telegram voice note", r.filename)
	}
}

func TestVoiceNoteToggleOffZeroRequests(t *testing.T) {
	stt := &fakeSTT{responses: []sttResponse{{200, `{"text":"x"}`}}}
	sttSrv := httptest.NewServer(stt)
	defer sttSrv.Close()
	settings := sttSettings(sttSrv.URL + "/v1")
	settings.Enabled = false
	upd := mediaUpdate(1, 77, 77, "voice")
	g, fake := voiceGateway(t, upd, map[string][]byte{"voice-1": []byte("fake-ogg")}, settings)
	rec := &turnRecorder{}
	cancel, errCh := runPollStream(t, g, rec.handler())
	defer stopPollStream(t, cancel, errCh)

	want := cannotProcessMediaMessage("voice")
	waitFor(t, "cannot-process reply while STT off", func() bool {
		sent, _, _ := fake.snapshot()
		for _, m := range sent {
			if m.Text == want {
				return true
			}
		}
		return false
	})
	if stt.count() != 0 {
		t.Errorf("STT requests = %d, want 0 while the toggle is off", stt.count())
	}
	if rec.count() != 0 {
		t.Errorf("turns = %d, want 0 while the toggle is off", rec.count())
	}
}

func TestVoiceNoteAuthErrorNoRetryHonestReply(t *testing.T) {
	stt := &fakeSTT{responses: []sttResponse{{401, `{"error":{"message":"Invalid API Key","code":"invalid_api_key"}}`}}}
	sttSrv := httptest.NewServer(stt)
	defer sttSrv.Close()
	upd := mediaUpdate(1, 77, 77, "voice")
	g, fake := voiceGateway(t, upd, map[string][]byte{"voice-1": []byte("fake-ogg")}, sttSettings(sttSrv.URL+"/v1"))
	rec := &turnRecorder{}
	cancel, errCh := runPollStream(t, g, rec.handler())
	defer stopPollStream(t, cancel, errCh)

	waitFor(t, "transcription-failed reply", func() bool {
		sent, _, _ := fake.snapshot()
		for _, m := range sent {
			if m.Text == VoiceTranscriptionFailedMessage {
				return true
			}
		}
		return false
	})
	if stt.count() != 1 {
		t.Errorf("STT requests = %d, want exactly 1 (auth errors never retry)", stt.count())
	}
	if rec.count() != 0 {
		t.Errorf("turns = %d, want 0 on transcription failure", rec.count())
	}
}

func TestVoiceNoteTransientRetryOnceThenSuccess(t *testing.T) {
	old := sttRetryDelay
	sttRetryDelay = time.Millisecond
	defer func() { sttRetryDelay = old }()
	stt := &fakeSTT{responses: []sttResponse{
		{500, `{"error":{"message":"boom"}}`},
		{200, `{"text":"দ্বিতীয়বার সফল"}`},
	}}
	sttSrv := httptest.NewServer(stt)
	defer sttSrv.Close()
	upd := mediaUpdate(1, 77, 77, "voice")
	g, _ := voiceGateway(t, upd, map[string][]byte{"voice-1": []byte("fake-ogg")}, sttSettings(sttSrv.URL+"/v1"))
	rec := &turnRecorder{}
	cancel, errCh := runPollStream(t, g, rec.handler())
	defer stopPollStream(t, cancel, errCh)

	waitFor(t, "voice turn after one retry", func() bool { return rec.count() == 1 })
	if !strings.Contains(rec.first(), "দ্বিতীয়বার সফল") {
		t.Errorf("turn text = %q", rec.first())
	}
	if stt.count() != 2 {
		t.Errorf("STT requests = %d, want 2 (one transient retry)", stt.count())
	}
}

func TestVoiceNoteMalformedResponseHonestReply(t *testing.T) {
	stt := &fakeSTT{responses: []sttResponse{{200, `not json at all`}}}
	sttSrv := httptest.NewServer(stt)
	defer sttSrv.Close()
	upd := mediaUpdate(1, 77, 77, "voice")
	g, fake := voiceGateway(t, upd, map[string][]byte{"voice-1": []byte("fake-ogg")}, sttSettings(sttSrv.URL+"/v1"))
	rec := &turnRecorder{}
	cancel, errCh := runPollStream(t, g, rec.handler())
	defer stopPollStream(t, cancel, errCh)

	waitFor(t, "transcription-failed reply on malformed body", func() bool {
		sent, _, _ := fake.snapshot()
		for _, m := range sent {
			if m.Text == VoiceTranscriptionFailedMessage {
				return true
			}
		}
		return false
	})
	if stt.count() != 1 || rec.count() != 0 {
		t.Errorf("requests=%d turns=%d, want 1/0", stt.count(), rec.count())
	}
}

func TestVoiceNoteEmptyTranscriptHonestReply(t *testing.T) {
	stt := &fakeSTT{responses: []sttResponse{{200, `{"text":"   "}`}}}
	sttSrv := httptest.NewServer(stt)
	defer sttSrv.Close()
	upd := mediaUpdate(1, 77, 77, "voice")
	g, fake := voiceGateway(t, upd, map[string][]byte{"voice-1": []byte("fake-ogg")}, sttSettings(sttSrv.URL+"/v1"))
	rec := &turnRecorder{}
	cancel, errCh := runPollStream(t, g, rec.handler())
	defer stopPollStream(t, cancel, errCh)

	waitFor(t, "empty-transcript reply", func() bool {
		sent, _, _ := fake.snapshot()
		for _, m := range sent {
			if m.Text == VoiceEmptyTranscriptMessage {
				return true
			}
		}
		return false
	})
	if rec.count() != 0 {
		t.Errorf("turns = %d, want 0 for an empty transcript", rec.count())
	}
}

func TestVoiceNoteOversizedRefusedBeforeDownload(t *testing.T) {
	stt := &fakeSTT{responses: []sttResponse{{200, `{"text":"x"}`}}}
	sttSrv := httptest.NewServer(stt)
	defer sttSrv.Close()
	upd := mediaUpdate(1, 77, 77, "voice")
	upd.Message.Voice.Duration = MaxVoiceDurationSeconds + 1
	g, fake := voiceGateway(t, upd, map[string][]byte{"voice-1": []byte("fake-ogg")}, sttSettings(sttSrv.URL+"/v1"))
	rec := &turnRecorder{}
	cancel, errCh := runPollStream(t, g, rec.handler())
	defer stopPollStream(t, cancel, errCh)

	waitFor(t, "too-large reply", func() bool {
		sent, _, _ := fake.snapshot()
		for _, m := range sent {
			if m.Text == VoiceTooLargeMessage {
				return true
			}
		}
		return false
	})
	if stt.count() != 0 || rec.count() != 0 {
		t.Errorf("requests=%d turns=%d, want 0/0 for an oversized voice note", stt.count(), rec.count())
	}
	fake.mu.Lock()
	getFileCalls := len(fake.getFileIDs)
	fake.mu.Unlock()
	if getFileCalls != 0 {
		t.Errorf("getFile calls = %d, want 0 (refused on duration before download)", getFileCalls)
	}
}

func TestAudioFileTranscribedWithAutoLanguage(t *testing.T) {
	stt := &fakeSTT{responses: []sttResponse{{200, `{"text":"hello from audio"}`}}}
	sttSrv := httptest.NewServer(stt)
	defer sttSrv.Close()
	settings := sttSettings(sttSrv.URL + "/v1")
	settings.Language = "auto"
	upd := mediaUpdate(1, 77, 77, "audio")
	g, _ := voiceGateway(t, upd, map[string][]byte{"audio-1": []byte("fake-mp3")}, settings)
	rec := &turnRecorder{}
	cancel, errCh := runPollStream(t, g, rec.handler())
	defer stopPollStream(t, cancel, errCh)

	waitFor(t, "audio turn", func() bool { return rec.count() == 1 })
	if !strings.Contains(rec.first(), "hello from audio") {
		t.Errorf("turn text = %q", rec.first())
	}
	reqs := stt.snapshot()
	if len(reqs) != 1 || reqs[0].hasLang {
		t.Errorf("STT requests = %+v, want 1 with no language field for auto", reqs)
	}
}
