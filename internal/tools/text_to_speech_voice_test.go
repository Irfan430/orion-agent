package tools

// M-J2: TTS MEDIA sendability honesty (the J1 screenshot
// pattern), stderr scrubbing, synthesis latency, and the
// exported synthesizer seam the Telegram voice-reply pipeline
// uses. Fake synthesizer scripts only.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTextToSpeechMediaDisabledOmitsMediaTag(t *testing.T) {
	dir := t.TempDir()
	script := writeFakeSynth(t, dir)
	tool, out := ttsToolForTest(t, []string{script, "{textfile}", "{output}", "{voice}"})
	tool.media = MediaDeps{Configured: true, Enabled: false}
	res, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{"text": "হ্যালো"}))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if strings.Contains(res, "\nMEDIA:") {
		t.Errorf("result promises MEDIA while media delivery disabled:\n%s", res)
	}
	if !strings.Contains(res, "MEDIA delivery is disabled") || !strings.Contains(res, out) {
		t.Errorf("result = %q, want saved path + honest media note", res)
	}
	// The file is still saved for local use.
	if entries, _ := os.ReadDir(out); len(entries) != 1 {
		t.Errorf("output entries = %d, want the saved WAV kept", len(entries))
	}
}

func TestTextToSpeechMediaAllowDirsExcludesOutputOmitsMediaTag(t *testing.T) {
	dir := t.TempDir()
	script := writeFakeSynth(t, dir)
	tool, _ := ttsToolForTest(t, []string{script, "{textfile}", "{output}", "{voice}"})
	tool.media = MediaDeps{Configured: true, Enabled: true, AllowDirs: []string{filepath.Join(dir, "elsewhere")}}
	res, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{"text": "হ্যালো"}))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if strings.Contains(res, "\nMEDIA:") || !strings.Contains(res, "media_allow_dirs") {
		t.Errorf("result = %q, want no MEDIA tag + allow-dirs note", res)
	}
}

func TestTextToSpeechMediaSizeCapOmitsMediaTag(t *testing.T) {
	dir := t.TempDir()
	script := writeFakeSynth(t, dir)
	tool, _ := ttsToolForTest(t, []string{script, "{textfile}", "{output}", "{voice}"})
	tool.media = MediaDeps{Configured: true, Enabled: true, MaxBytes: 100}
	res, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{"text": "হ্যালো"}))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if strings.Contains(res, "\nMEDIA:") || !strings.Contains(res, "MEDIA size cap") {
		t.Errorf("result = %q, want no MEDIA tag + size-cap note", res)
	}
}

func TestTextToSpeechResultReportsSynthesisLatency(t *testing.T) {
	dir := t.TempDir()
	script := writeFakeSynth(t, dir)
	tool, _ := ttsToolForTest(t, []string{script, "{textfile}", "{output}", "{voice}"})
	res, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{"text": "হ্যালো"}))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(res, "synthesized in ") || !strings.Contains(res, "\nMEDIA:") {
		t.Errorf("result = %q, want latency + MEDIA line (media unwired = previous behaviour)", res)
	}
}

func TestTextToSpeechStderrScrubbed(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "leaky-synth")
	body := "#!/bin/sh\necho 'boom gsk_abcdefghijklmnop Bearer abcdefghijklmnop' >&2\nexit 3\n"
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	tool, _ := ttsToolForTest(t, []string{script, "{output}"})
	_, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{"text": "hello"}))
	if err == nil {
		t.Fatal("want failure")
	}
	if strings.Contains(err.Error(), "gsk_abcdefghijklmnop") || strings.Contains(err.Error(), "abc123def456ghi789") {
		t.Errorf("stderr leaked unredacted: %v", err)
	}
	if strings.Contains(err.Error(), "boom") || !strings.Contains(err.Error(), "withheld") {
		t.Errorf("err = %v, want stderr withheld verbatim (P2-6)", err)
	}
}

func TestSpeechSynthesizerSeamGatedAndCleanup(t *testing.T) {
	off := NewSpeechSynthesizer(TTSDeps{}, MediaDeps{})
	if off.Enabled() {
		t.Fatal("zero deps synthesizer must be disabled")
	}
	if _, _, err := off.Synthesize(context.Background(), "হ্যালো"); err == nil ||
		!strings.Contains(err.Error(), "disabled") {
		t.Fatalf("disabled Synthesize err = %v, want disabled", err)
	}
	dir := t.TempDir()
	script := writeFakeSynth(t, dir)
	out := filepath.Join(t.TempDir(), "generated")
	synth := NewSpeechSynthesizer(TTSDeps{
		Enabled: true, Backend: "local", Voice: "kal",
		Command: []string{script, "{textfile}", "{output}", "{voice}"}, OutputDir: out,
	}, MediaDeps{})
	if !synth.Enabled() {
		t.Fatal("enabled deps synthesizer must report enabled")
	}
	path, cleanup, err := synth.Synthesize(context.Background(), "হ্যালো বন্ধু")
	if err != nil {
		t.Fatalf("Synthesize: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("synthesized file missing: %v", err)
	}
	cleanup()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("cleanup left %s behind", path)
	}
	if _, _, err := synth.Synthesize(context.Background(), "  "); err == nil {
		t.Error("empty text must fail")
	}
}

// P2-6: a synthesizer echoing the PLAIN reply text on stderr
// must not leak it into the error (model/chat/log). Stderr is
// withheld verbatim, not merely key-redacted.
func TestTextToSpeechStderrPlainTextEchoWithheld(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "echo-synth")
	// $1 is {textfile}: echo the exact input text, then fail.
	body := "#!/bin/sh\ncat \"$1\" >&2\necho ' plain failure tail' >&2\nexit 3\n"
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	tool, _ := ttsToolForTest(t, []string{script, "{textfile}", "{output}"})
	secret := "আমার গোপন বাক্য এটা কারো জানার কথা নয়"
	_, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{"text": secret}))
	if err == nil {
		t.Fatal("want failure")
	}
	if strings.Contains(err.Error(), "গোপন") || strings.Contains(err.Error(), "plain failure tail") {
		t.Errorf("stderr echoed verbatim into error: %v", err)
	}
	if !strings.Contains(err.Error(), "withheld") {
		t.Errorf("err = %v, want honest stderr-withheld note", err)
	}
}

// P3: mediaSendable fails CLOSED on resolve errors — an
// unresolvable output dir must not promise a MEDIA: line the
// gateway may refuse.
func TestTextToSpeechMediaSendableResolveErrorFailsClosed(t *testing.T) {
	dir := t.TempDir()
	dangling := filepath.Join(dir, "dangling")
	if err := os.Symlink(filepath.Join(dir, "nowhere"), dangling); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	tool := newTextToSpeechTool(TTSDeps{Enabled: true})
	tool.media = MediaDeps{Configured: true, Enabled: true, AllowDirs: []string{dir}}
	if note := tool.mediaSendable(dangling, 100); note == "" {
		t.Error("mediaSendable(dangling symlink) = sendable, want fail-closed note")
	}
}
