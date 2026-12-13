package tools

// M-C9b (P2-8b): text_to_speech via a local synthesizer command,
// config-gated OFF by default. Every test here uses a fake binary
// script in a temp dir — no audio is ever played, nothing is
// installed, and no network is touched.

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/irfan/orion/internal/permissions"
)

// testWAV is a minimal valid WAV: 1s of silence, 8 kHz 16-bit mono
// (the shape ffmpeg's flite filter produces).
func testWAV() []byte { return testWAVRate(8000) }

// testWAVRate is testWAV at an arbitrary sample rate (24000 for
// the Indic Tiny TTS backend).
func testWAVRate(rate uint32) []byte {
	dataLen := int(rate) * 2
	buf := make([]byte, 44+dataLen)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(36+dataLen))
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1)      // PCM
	binary.LittleEndian.PutUint16(buf[22:24], 1)      // mono
	binary.LittleEndian.PutUint32(buf[24:28], rate)   // sample rate
	binary.LittleEndian.PutUint32(buf[28:32], rate*2) // byte rate
	binary.LittleEndian.PutUint16(buf[32:34], 2)      // block align
	binary.LittleEndian.PutUint16(buf[34:36], 16)     // bits
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], uint32(dataLen))
	return buf
}

// writeFakeSynth writes an executable shell script that records its
// argv (one per line), its stdin, and the {textfile} contents into
// dir, then copies the fixture WAV to its second argument (the
// {output} position the tests configure).
func writeFakeSynth(t *testing.T, dir string) string {
	t.Helper()
	fixture := filepath.Join(dir, "fixture.wav")
	if err := os.WriteFile(fixture, testWAV(), 0o600); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "fake-synth")
	body := "#!/bin/sh\n" +
		"printf '%s\\n' \"$@\" > \"" + dir + "/argv.txt\"\n" +
		"cat > \"" + dir + "/stdin.txt\"\n" +
		"cat \"$1\" > \"" + dir + "/textfile.txt\" 2>/dev/null || true\n" +
		"cp \"" + fixture + "\" \"$2\"\n"
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	return script
}

func ttsToolForTest(t *testing.T, command []string) (*textToSpeechTool, string) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "generated")
	return newTextToSpeechTool(TTSDeps{
		Enabled:   true,
		Backend:   "local",
		Voice:     "kal",
		Command:   command,
		OutputDir: out,
	}), out
}

func TestTextToSpeechGatedOffByDefault(t *testing.T) {
	tool := newTextToSpeechTool(TTSDeps{})
	_, err := tool.Execute(context.Background(), json.RawMessage(`{"text":"hello"}`))
	if err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("Execute gated off err = %v, want disabled", err)
	}
	// Registered + deferred + destructive in the default registry:
	// catalogued (discoverable) but never in the core set, and
	// approval-gated like the other exec/write tools.
	reg := fullTestRegistry(t)
	got, ok := reg.Get("text_to_speech")
	if !ok {
		t.Fatal("text_to_speech not in default registry")
	}
	if rc := got.(RiskClasser).RiskClass(); rc != permissions.ClassDestructive {
		t.Fatalf("RiskClass = %v, want ClassDestructive", rc)
	}
	for _, def := range reg.CoreDefinitions() {
		if def.Name == "text_to_speech" {
			t.Fatal("text_to_speech leaked into core definitions, want deferred")
		}
	}
	found := false
	for _, def := range reg.DeferredDefinitions() {
		if def.Name == "text_to_speech" {
			found = true
		}
	}
	if !found {
		t.Fatal("text_to_speech not in deferred definitions")
	}
}

func TestTextToSpeechSuccessFakeBinary(t *testing.T) {
	dir := t.TempDir()
	script := writeFakeSynth(t, dir)
	tool, out := ttsToolForTest(t, []string{script, "{textfile}", "{output}", "{voice}"})

	// Injection-shaped text must reach the synthesizer as inert
	// file/stdin content only — never argv, never a shell.
	marker := filepath.Join(dir, "pwned")
	text := `Hello "world"; $(touch ` + marker + `) && echo hi`
	res, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{"text": text, "voice": "slt"}))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("injection marker exists (stat err = %v): text was executed", err)
	}
	argv, _ := os.ReadFile(filepath.Join(dir, "argv.txt"))
	if strings.Contains(string(argv), "Hello") || strings.Contains(string(argv), "touch") {
		t.Fatalf("argv contains user text: %q", argv)
	}
	lines := strings.Split(strings.TrimSpace(string(argv)), "\n")
	if len(lines) != 3 || lines[2] != "slt" {
		t.Fatalf("argv = %q, want [textfile output slt]", argv)
	}
	if !strings.HasSuffix(lines[1], ".wav") || !strings.HasPrefix(lines[1], out) {
		t.Fatalf("output arg = %q, want a .wav under %s", lines[1], out)
	}
	stdin, _ := os.ReadFile(filepath.Join(dir, "stdin.txt"))
	if string(stdin) != text {
		t.Fatalf("stdin = %q, want the exact text", stdin)
	}
	textfile, _ := os.ReadFile(filepath.Join(dir, "textfile.txt"))
	if string(textfile) != text {
		t.Fatalf("textfile = %q, want the exact text", textfile)
	}
	// Result: saved path + MEDIA line; file is the fixture, 0600.
	if !strings.Contains(res, "MEDIA:") || !strings.Contains(res, out) {
		t.Fatalf("result = %q, want path + MEDIA line", res)
	}
	entries, err := os.ReadDir(out)
	if err != nil || len(entries) != 1 {
		t.Fatalf("output dir entries = %v (err %v), want exactly 1 file", entries, err)
	}
	info, err := entries[0].Info()
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("saved mode = %o, want 600", info.Mode().Perm())
	}
	if info.Size() != int64(len(testWAV())) {
		t.Fatalf("saved size = %d, want %d", info.Size(), len(testWAV()))
	}
	if !strings.HasPrefix(entries[0].Name(), "speech-") || !strings.HasSuffix(entries[0].Name(), ".wav") {
		t.Fatalf("saved name = %q, want speech-*.wav", entries[0].Name())
	}
}

func TestTextToSpeechDefaultCommandIsFFmpegFlite(t *testing.T) {
	// No command configured: the tool builds the ffmpeg flite argv.
	// A fake ffmpeg on PATH records it; the user text must not be
	// in argv (it travels via the relative textfile in the cwd).
	dir := t.TempDir()
	fixture := filepath.Join(dir, "fixture.wav")
	if err := os.WriteFile(fixture, testWAV(), 0o600); err != nil {
		t.Fatal(err)
	}
	// Fake ffmpeg: record argv + cwd textfile, write WAV to last arg.
	body := "#!/bin/sh\n" +
		"printf '%s\\n' \"$@\" > \"" + dir + "/argv.txt\"\n" +
		"cat text.txt > \"" + dir + "/textfile.txt\"\n" +
		"for last; do :; done\n" +
		"cp \"" + fixture + "\" \"$last\"\n"
	if err := os.WriteFile(filepath.Join(dir, "ffmpeg"), []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	tool, _ := ttsToolForTest(t, nil)
	res, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{"text": "speak this please"}))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(res, "MEDIA:") {
		t.Fatalf("result = %q, want MEDIA line", res)
	}
	argv, _ := os.ReadFile(filepath.Join(dir, "argv.txt"))
	if strings.Contains(string(argv), "speak this") {
		t.Fatalf("argv contains user text: %q", argv)
	}
	if !strings.Contains(string(argv), "flite=textfile=text.txt:voice=kal") {
		t.Fatalf("argv = %q, want flite=textfile=text.txt:voice=kal filter", argv)
	}
	textfile, _ := os.ReadFile(filepath.Join(dir, "textfile.txt"))
	if string(textfile) != "speak this please" {
		t.Fatalf("textfile = %q, want the exact text", textfile)
	}
}

func TestTextToSpeechArgValidation(t *testing.T) {
	dir := t.TempDir()
	script := writeFakeSynth(t, dir)
	tool, _ := ttsToolForTest(t, []string{script, "{textfile}", "{output}", "{voice}"})
	cases := []struct{ name, args, want string }{
		{"empty text", `{"text":"  "}`, "empty"},
		{"missing text", `{}`, "empty"},
		{"text too long", `{"text":"` + strings.Repeat("a", maxTTSTextRunes+1) + `"}`, "limit"},
		{"voice filter injection", `{"text":"hi","voice":"kal:voice=evil"}`, "voice"},
		{"voice with space", `{"text":"hi","voice":"a b"}`, "voice"},
		{"text not a string", `{"text":42}`, "string"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := tool.Execute(context.Background(), json.RawMessage(tc.args))
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), tc.want) {
				t.Fatalf("Execute err = %v, want containing %q", err, tc.want)
			}
		})
	}
	if _, err := os.Stat(filepath.Join(dir, "argv.txt")); !os.IsNotExist(err) {
		t.Fatal("synthesizer ran despite invalid args")
	}
}

func TestTextToSpeechBinaryMissingAndFailure(t *testing.T) {
	tool, out := ttsToolForTest(t, []string{"/nonexistent/orion-tts-binary", "{output}"})
	_, err := tool.Execute(context.Background(), json.RawMessage(`{"text":"hello"}`))
	if err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("missing binary err = %v, want not found", err)
	}

	dir := t.TempDir()
	script := filepath.Join(dir, "fail-synth")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho 'no voice data' >&2\nexit 3\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	tool, out = ttsToolForTest(t, []string{script, "{output}"})
	_, err = tool.Execute(context.Background(), json.RawMessage(`{"text":"hello"}`))
	// Stderr is withheld verbatim (P2-6: it can echo the
	// spoken text); the failure itself stays explicit.
	if err == nil || strings.Contains(err.Error(), "no voice data") || !strings.Contains(err.Error(), "withheld") {
		t.Fatalf("failing binary err = %v, want failure with stderr withheld", err)
	}
	if entries, _ := os.ReadDir(out); len(entries) != 0 {
		t.Fatalf("output dir has %d entries after failure, want 0 (no partial file)", len(entries))
	}
}

func TestTextToSpeechRejectsNonWAVOutput(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "junk-synth")
	// Writes junk to the {output} argument (first arg here).
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf 'not audio at all' > \"$1\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	tool, out := ttsToolForTest(t, []string{script, "{output}"})
	_, err := tool.Execute(context.Background(), json.RawMessage(`{"text":"hello"}`))
	if err == nil || !strings.Contains(err.Error(), "WAV") {
		t.Fatalf("junk output err = %v, want WAV rejection", err)
	}
	if entries, _ := os.ReadDir(out); len(entries) != 0 {
		t.Fatalf("output dir has %d entries after rejection, want 0", len(entries))
	}
}

func TestTextToSpeechDenylistedOutputDirRefusedPreExec(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := t.TempDir()
	script := writeFakeSynth(t, dir)
	tool := newTextToSpeechTool(TTSDeps{
		Enabled:   true,
		Voice:     "kal",
		Command:   []string{script, "{textfile}", "{output}", "{voice}"},
		OutputDir: filepath.Join(home, ".orion", "tts"),
	})
	_, err := tool.Execute(context.Background(), json.RawMessage(`{"text":"hello"}`))
	if err == nil || !strings.Contains(err.Error(), "MEDIA") {
		t.Fatalf("denylisted output err = %v, want MEDIA refusal", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "argv.txt")); !os.IsNotExist(err) {
		t.Fatal("synthesizer ran despite denylisted output dir")
	}
}

func TestTextToSpeechTimeoutBounded(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "slow-synth")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nsleep 5\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	old := ttsTimeout
	ttsTimeout = 100 * time.Millisecond
	defer func() { ttsTimeout = old }()
	tool, _ := ttsToolForTest(t, []string{script, "{output}"})
	start := time.Now()
	_, err := tool.Execute(context.Background(), json.RawMessage(`{"text":"hello"}`))
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "timed out") {
		t.Fatalf("slow binary err = %v, want timed out", err)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("timeout took %v, want bounded near 100ms", elapsed)
	}
}

// --- Indic Tiny TTS backend (owner order 2026-12-11) ---

// writeFakeIndicModel creates the model-dir shape the tool
// pre-checks: config.json, the indic_tiny_tts package dir and
// the three ONNX graphs (dummy bytes — the fake runtime never
// loads them).
func writeFakeIndicModel(t *testing.T, dir string) string {
	t.Helper()
	model := filepath.Join(dir, "indic-tiny-tts-bengali")
	for _, sub := range []string{"onnx", "indic_tiny_tts"} {
		if err := os.MkdirAll(filepath.Join(model, sub), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	files := []string{"config.json", "onnx/text_encoder.onnx", "onnx/flow_decoder.onnx", "onnx/vocoder.onnx"}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(model, f), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return model
}

// writeFakePython writes a fake venv interpreter: it records
// argv + stdin, saves the runner script it was handed, and
// copies a 24 kHz fixture WAV to the output argument
// (argv: runner model_dir output voice).
func writeFakePython(t *testing.T, dir string, wav []byte) string {
	t.Helper()
	fixture := filepath.Join(dir, "fixture24k.wav")
	if err := os.WriteFile(fixture, wav, 0o600); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "fake-python")
	body := "#!/bin/sh\n" +
		"printf '%s\\n' \"$@\" > \"" + dir + "/argv.txt\"\n" +
		"cat > \"" + dir + "/stdin.txt\"\n" +
		"cat \"$1\" > \"" + dir + "/runner.py\"\n" +
		"cp \"" + fixture + "\" \"$3\"\n"
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	return script
}

func indicToolForTest(t *testing.T, python, model string) (*textToSpeechTool, string) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "generated")
	return newTextToSpeechTool(TTSDeps{
		Enabled:   true,
		Backend:   "indic",
		Voice:     "female",
		ModelDir:  model,
		Python:    python,
		OutputDir: out,
	}), out
}

func TestTextToSpeechIndicFakeRuntime(t *testing.T) {
	dir := t.TempDir()
	model := writeFakeIndicModel(t, dir)
	python := writeFakePython(t, dir, testWAVRate(24000))
	tool, out := indicToolForTest(t, python, model)

	text := "হ্যালো, কেমন আছো?"
	res, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{"text": text}))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(res, "MEDIA:") || !strings.Contains(res, out) {
		t.Fatalf("result = %q, want path + MEDIA line", res)
	}
	argv, _ := os.ReadFile(filepath.Join(dir, "argv.txt"))
	if strings.Contains(string(argv), "হ্যালো") {
		t.Fatalf("argv contains user text: %q", argv)
	}
	lines := strings.Split(strings.TrimSpace(string(argv)), "\n")
	if len(lines) != 4 || lines[1] != model || lines[3] != "female" {
		t.Fatalf("argv = %q, want [runner model output female]", argv)
	}
	if !strings.HasSuffix(lines[2], ".wav") || !strings.HasPrefix(lines[2], out) {
		t.Fatalf("output arg = %q, want a .wav under %s", lines[2], out)
	}
	stdin, _ := os.ReadFile(filepath.Join(dir, "stdin.txt"))
	if string(stdin) != text {
		t.Fatalf("stdin = %q, want the exact text", stdin)
	}
	runner, _ := os.ReadFile(filepath.Join(dir, "runner.py"))
	if !strings.Contains(string(runner), "TinyTTSOnnx") {
		t.Fatalf("runner script does not drive TinyTTSOnnx:\n%s", runner)
	}
	entries, err := os.ReadDir(out)
	if err != nil || len(entries) != 1 {
		t.Fatalf("output dir entries = %v (err %v), want exactly 1 file", entries, err)
	}
	if info, _ := entries[0].Info(); info.Size() != int64(len(testWAVRate(24000))) {
		t.Fatalf("saved size = %d, want %d", info.Size(), len(testWAVRate(24000)))
	}
}

func TestTextToSpeechIndicModelMissing(t *testing.T) {
	dir := t.TempDir()
	python := writeFakePython(t, dir, testWAVRate(24000))
	missing := filepath.Join(dir, "no-such-model")
	tool, out := indicToolForTest(t, python, missing)
	_, err := tool.Execute(context.Background(), json.RawMessage(`{"text":"হ্যালো"}`))
	if err == nil || !strings.Contains(err.Error(), "model") || !strings.Contains(err.Error(), missing) {
		t.Fatalf("missing model err = %v, want clear model-missing error naming the path", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "argv.txt")); !os.IsNotExist(err) {
		t.Fatal("runtime ran despite missing model")
	}
	if entries, _ := os.ReadDir(out); len(entries) != 0 {
		t.Fatalf("output dir has %d entries, want 0", len(entries))
	}
}

func TestTextToSpeechIndicPythonMissing(t *testing.T) {
	dir := t.TempDir()
	model := writeFakeIndicModel(t, dir)
	tool, _ := indicToolForTest(t, filepath.Join(dir, "no-python"), model)
	_, err := tool.Execute(context.Background(), json.RawMessage(`{"text":"হ্যালো"}`))
	if err == nil || !strings.Contains(strings.ToLower(err.Error()), "python") {
		t.Fatalf("missing python err = %v, want clear runtime-missing error", err)
	}
}

func TestTextToSpeechIndicRejectsWrongSampleRate(t *testing.T) {
	dir := t.TempDir()
	model := writeFakeIndicModel(t, dir)
	python := writeFakePython(t, dir, testWAVRate(8000)) // flite-shaped, wrong for indic
	tool, out := indicToolForTest(t, python, model)
	_, err := tool.Execute(context.Background(), json.RawMessage(`{"text":"হ্যালো"}`))
	if err == nil || !strings.Contains(err.Error(), "24000") {
		t.Fatalf("wrong-rate err = %v, want 24000 Hz expectation named", err)
	}
	if entries, _ := os.ReadDir(out); len(entries) != 0 {
		t.Fatalf("output dir has %d entries after rejection, want 0", len(entries))
	}
}

func TestTextToSpeechIndicVoiceValidation(t *testing.T) {
	dir := t.TempDir()
	model := writeFakeIndicModel(t, dir)
	python := writeFakePython(t, dir, testWAVRate(24000))
	tool, _ := indicToolForTest(t, python, model)
	_, err := tool.Execute(context.Background(), json.RawMessage(`{"text":"হ্যালো","voice":"kal"}`))
	if err == nil || !strings.Contains(err.Error(), "female") {
		t.Fatalf("indic voice err = %v, want female/male named", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "argv.txt")); !os.IsNotExist(err) {
		t.Fatal("runtime ran despite invalid indic voice")
	}
}

func TestTextToSpeechExplicitlyDisabledExecsNothing(t *testing.T) {
	dir := t.TempDir()
	model := writeFakeIndicModel(t, dir)
	python := writeFakePython(t, dir, testWAVRate(24000))
	out := filepath.Join(t.TempDir(), "generated")
	tool := newTextToSpeechTool(TTSDeps{
		Enabled:   false,
		Backend:   "indic",
		Voice:     "female",
		ModelDir:  model,
		Python:    python,
		OutputDir: out,
	})
	_, err := tool.Execute(context.Background(), json.RawMessage(`{"text":"হ্যালো"}`))
	if err == nil || !strings.Contains(err.Error(), "disabled") || !strings.Contains(err.Error(), "enabled") {
		t.Fatalf("disabled err = %v, want disabled + how to enable", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "argv.txt")); !os.IsNotExist(err) {
		t.Fatal("runtime ran despite explicit disable")
	}
}

// --- Loudness normalisation (owner live-playback finding
// 2026-12-11: Indic output barely audible at 77% sink volume;
// loudnorm I=-14 fixed it) ---

// testWAVSine is a 1s mono PCM16 sine WAV at the given rate
// and peak amplitude (fraction of full scale).
func testWAVSine(rate uint32, amp float64) []byte {
	buf := testWAVRate(rate)
	n := int(rate)
	for i := 0; i < n; i++ {
		v := int16(amp * 32767 * math.Sin(2*math.Pi*440*float64(i)/float64(rate)))
		binary.LittleEndian.PutUint16(buf[44+2*i:46+2*i], uint16(v))
	}
	return buf
}

func wavRMSPeak(t *testing.T, path string) (rms, peak float64) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) <= 44 {
		t.Fatalf("wav too small: %d bytes", len(raw))
	}
	var sum float64
	count := 0
	for off := 44; off+2 <= len(raw); off += 2 {
		v := float64(int16(binary.LittleEndian.Uint16(raw[off:off+2]))) / 32768
		sum += v * v
		if a := math.Abs(v); a > peak {
			peak = a
		}
		count++
	}
	return math.Sqrt(sum / float64(count)), peak
}

func TestTextToSpeechNormalizesQuietOutput(t *testing.T) {
	dir := t.TempDir()
	model := writeFakeIndicModel(t, dir)
	// Quiet like the real Indic output: peak ~-30 dBFS.
	python := writeFakePython(t, dir, testWAVSine(24000, 0.03))
	tool, out := indicToolForTest(t, python, model)
	if _, err := tool.Execute(context.Background(), json.RawMessage(`{"text":"হ্যালো"}`)); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	entries, err := os.ReadDir(out)
	if err != nil || len(entries) != 1 {
		t.Fatalf("output entries = %v err %v, want 1", entries, err)
	}
	rms, peak := wavRMSPeak(t, filepath.Join(out, entries[0].Name()))
	// Target RMS -16 dBFS = 0.158; allow a generous band.
	if rms < 0.10 || rms > 0.22 {
		t.Fatalf("output RMS = %.3f, want ~0.158 (-16 dBFS) after normalisation", rms)
	}
	if peak > 0.90 {
		t.Fatalf("output peak = %.3f, want <= 0.90 (no clipping above -1 dBFS ceiling)", peak)
	}
}

func TestTextToSpeechLeavesLoudOutputAlone(t *testing.T) {
	dir := t.TempDir()
	model := writeFakeIndicModel(t, dir)
	loud := testWAVSine(24000, 0.9)
	python := writeFakePython(t, dir, loud)
	tool, out := indicToolForTest(t, python, model)
	if _, err := tool.Execute(context.Background(), json.RawMessage(`{"text":"হ্যালো"}`)); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	entries, _ := os.ReadDir(out)
	if len(entries) != 1 {
		t.Fatalf("output entries = %v, want 1", entries)
	}
	got, err := os.ReadFile(filepath.Join(out, entries[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(loud) {
		t.Fatal("already-loud output was modified, want byte-identical (gain only ever goes up)")
	}
}
