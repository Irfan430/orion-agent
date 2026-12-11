// Package tools — text_to_speech (P2-8b): text-to-speech via a
// LOCAL synthesizer command.
//
// The tool is config-gated OFF by default: with no
// text_to_speech section in config the deps are zero, the tool
// stays registered and catalogued (deferred — only its catalog
// line costs tokens per call), and every call returns a clear
// "not configured" error without exec'ing anything. Enabling it
// is explicit operator config, exactly like image_generate
// (P2-8a), even though the local backend spends no money: it
// execs a binary and writes a file, so it is opt-in, never a
// surprise on deploy.
//
// Backend: local only. The default command is ffmpeg's flite
// filter (libflite), which the deploy laptop already ships
// (ffmpeg 8.0.1, voices awb/kal/kal16/rms/slt, verified
// 2026-12-11 by a silent file-output smoke test — no audio was
// played). No provider /audio/speech backend: with a working
// free local path, a second spend-bearing surface would be
// gold-plating; the config shape (backend field) leaves room
// for one later without breaking existing config. An operator
// with a better synthesizer (espeak-ng, piper, ...) points
// text_to_speech.command at it instead.
//
// Injection safety: the command is an argv array exec'd directly
// — never a shell string. The user text is NEVER in argv: it is
// written to a 0600 text file in a private scratch dir and also
// fed on stdin, so a synthesizer can take it either way
// ({textfile} placeholder, or stdin like piper). The only
// substitutions into argv are our own generated paths
// ({textfile}, {output}) and the voice name, which is
// pattern-validated ([A-Za-z0-9_-]) before it can reach the
// ffmpeg filter string. For the default ffmpeg command the
// textfile is referenced by the relative name text.txt with the
// scratch dir as cwd, so no user-influenced path ever enters
// the filter graph string.
//
// Delivery: the WAV is saved to a MEDIA-sendable directory
// (default ~/Music/orion-generated — the audio analogue of
// image_generate's ~/Pictures/orion-generated; .wav routes to
// Telegram sendAudio in internal/messaging/media.go) and the
// result carries the path plus a MEDIA: line. A configured
// output dir under a MEDIA-denylisted directory is refused
// before the synthesizer runs (the F-A24-4 stranded-file
// pattern). The output must really be a WAV (RIFF/WAVE magic)
// and within the size cap, or it is deleted and the call fails
// — a synthesizer that wrote junk never produces a MEDIA line.
package tools

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/permissions"
)

func init() {
	RegisterFactory("text_to_speech", func(deps ToolDeps) (Tool, error) {
		return newTextToSpeechTool(deps.TTS), nil
	})
}

// TTSDeps is the resolved local synthesizer the app hands the
// tool through ToolDeps (converted from config; this package
// does not import config). Enabled false — the zero value —
// means text-to-speech is OFF. Voice empty means the default
// flite voice. Command empty means the default ffmpeg flite
// argv; a configured command is an argv template with
// {textfile}/{output}/{voice} placeholders (config validation
// has already required {output} and rejected unknown
// placeholders). OutputDir empty means the default
// ~/Music/orion-generated.
type TTSDeps struct {
	Enabled   bool
	Voice     string
	Command   []string
	OutputDir string
}

const (
	// maxTTSTextRunes bounds one utterance. At flite's pace
	// (~13 chars/sec in the laptop smoke test) 2000 runes is
	// roughly 2.5 minutes of audio and ~2.5 MiB of 8 kHz WAV —
	// a long voice message, well under the 50 MiB MEDIA cap.
	// Longer text is split by the model across calls.
	maxTTSTextRunes = 2000
	// maxTTSOutputBytes caps the produced WAV at the MEDIA cap:
	// a file larger than that could never be delivered anyway.
	maxTTSOutputBytes = 50 << 20
	// defaultTTSVoice is ffmpeg flite's own default voice.
	defaultTTSVoice = "kal"
)

// ttsTimeout bounds one synthesis. Local synthesis of a bounded
// text is seconds; the cap exists so a wedged synthesizer
// cannot hang the turn (the step context remains the outer
// bound). A var so tests can shrink it.
var ttsTimeout = 60 * time.Second

// ttsVoicePattern is the only voice shape passed through: it
// keeps the voice safe inside the ffmpeg filter string and as
// a plain argv element for custom commands. Anything else is
// invalid_args, never a synthesizer error to decode.
var ttsVoicePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

// ValidTTSVoice reports whether voice is a safe voice name.
// Config validation applies the same rule at load time with a
// mirrored pattern (config cannot import tools): keep
// internal/config's ttsVoicePattern in sync with this one.
func ValidTTSVoice(voice string) bool { return ttsVoicePattern.MatchString(voice) }

type textToSpeechTool struct {
	deps TTSDeps
}

func newTextToSpeechTool(deps TTSDeps) *textToSpeechTool {
	return &textToSpeechTool{deps: deps}
}

func (t *textToSpeechTool) Name() string { return "text_to_speech" }

// RiskClass declares the tool destructive: it execs a local
// binary and writes a file — the shell_exec/file_write class,
// not network (the local backend sends nothing off-machine;
// if an operator configures a network synthesizer as the
// command, that is their explicit config, and the approval
// prompt still applies). Telegram turns prompt for approval,
// plan mode refuses it, and the child registry excludes it
// entirely. CLI runs are ungated, as with every tool.
func (t *textToSpeechTool) RiskClass() permissions.Class { return permissions.ClassDestructive }

func (t *textToSpeechTool) Description() string {
	return "Convert text to spoken audio with the configured local speech synthesizer and save it as a WAV file; returns the saved file path. Send the audio to the user with a MEDIA:<path> line in your reply. Requires text_to_speech config; without it the tool reports not configured. One utterance per call, up to 2000 characters."
}

func (t *textToSpeechTool) Definition() model.ToolDefinition {
	return model.ToolDefinition{
		Name:        t.Name(),
		Description: t.Description(),
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"text": map[string]any{
					"type":        "string",
					"description": "The text to speak, up to 2000 characters.",
				},
				"voice": map[string]any{
					"type":        "string",
					"description": "Optional voice name for the synthesizer (default from config; ffmpeg flite voices include kal, kal16, slt, awb, rms).",
				},
			},
			"required": []string{"text"},
		},
	}
}

// Execute validates everything before exec (config, args,
// output dir), runs the synthesizer once with the text in a
// file + on stdin, validates the produced WAV, and returns
// the saved path with a MEDIA: line for the model to relay.
func (t *textToSpeechTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	if !t.deps.Enabled {
		return "", &ToolError{Tool: t.Name(), Kind: "execution", Err: fmt.Errorf(
			"text-to-speech is not configured: add a text_to_speech section to ~/.orion/config.json (\"text_to_speech\": {} enables the local ffmpeg flite synthesizer) to enable it")}
	}
	var parsed struct {
		Text  string `json:"text"`
		Voice string `json:"voice"`
	}
	if err := json.Unmarshal(args, &parsed); err != nil {
		return "", &ToolError{Tool: t.Name(), Kind: "invalid_args", Err: fmt.Errorf("text must be a string: %v", err)}
	}
	text := strings.TrimSpace(parsed.Text)
	if text == "" {
		return "", &ToolError{Tool: t.Name(), Kind: "invalid_args", Err: fmt.Errorf("text must not be empty: give the words to speak")}
	}
	if n := utf8.RuneCountInString(text); n > maxTTSTextRunes {
		return "", &ToolError{Tool: t.Name(), Kind: "invalid_args", Err: fmt.Errorf("text is %d characters, over the %d limit: shorten it or split it across calls", n, maxTTSTextRunes)}
	}
	voice := strings.TrimSpace(parsed.Voice)
	if voice == "" {
		voice = strings.TrimSpace(t.deps.Voice)
	}
	if voice == "" {
		voice = defaultTTSVoice
	}
	if !ValidTTSVoice(voice) {
		return "", &ToolError{Tool: t.Name(), Kind: "invalid_args", Err: fmt.Errorf("voice %q is not a valid voice name (letters, digits, - and _ only)", voice)}
	}
	outDir, err := resolveMediaOutputDir(t.deps.OutputDir, []string{"Music", "orion-generated"}, "audio", "text_to_speech.output_dir")
	if err != nil {
		return "", &ToolError{Tool: t.Name(), Kind: "execution", Err: err}
	}

	path, size, duration, err := t.synthesize(ctx, text, voice, outDir)
	if err != nil {
		return "", &ToolError{Tool: t.Name(), Kind: "execution", Err: err}
	}
	dur := ""
	if duration > 0 {
		dur = fmt.Sprintf(", %.1fs", duration.Seconds())
	}
	return fmt.Sprintf("Speech audio saved to %s (WAV, %d bytes%s, voice %s). Send it to the user by putting this line in your reply:\nMEDIA:%s",
		path, size, dur, voice, path), nil
}

// synthesize runs the synthesizer once and returns the final
// saved path. The synthesizer writes to a temp name inside the
// output dir; only a validated WAV is renamed to its final
// speech-*.wav name (0600), so a failed or junk synthesis
// leaves nothing behind.
func (t *textToSpeechTool) synthesize(ctx context.Context, text, voice, outDir string) (string, int64, time.Duration, error) {
	scratch, err := os.MkdirTemp("", "orion-tts-")
	if err != nil {
		return "", 0, 0, fmt.Errorf("create TTS scratch dir: %w", err)
	}
	defer os.RemoveAll(scratch)
	textPath := filepath.Join(scratch, "text.txt")
	if err := os.WriteFile(textPath, []byte(text), 0o600); err != nil {
		return "", 0, 0, fmt.Errorf("write TTS text file: %w", err)
	}

	var suffix [4]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return "", 0, 0, fmt.Errorf("name speech audio: %w", err)
	}
	stamp := time.Now().Format("20060102-150405")
	tmpPath := filepath.Join(outDir, ".speech-"+stamp+"-"+hex.EncodeToString(suffix[:])+".wav")
	finalPath := filepath.Join(outDir, "speech-"+stamp+"-"+hex.EncodeToString(suffix[:])+".wav")
	defer os.Remove(tmpPath) // no-op after a successful rename

	argv, stdinText := t.argv(voice, textPath, tmpPath)
	bin, err := exec.LookPath(argv[0])
	if err != nil {
		return "", 0, 0, fmt.Errorf("speech synthesizer %q not found in PATH: install it (the default backend needs ffmpeg built with libflite) or set text_to_speech.command to an installed synthesizer", argv[0])
	}
	runCtx, cancel := context.WithTimeout(ctx, ttsTimeout)
	defer cancel()
	cmd := exec.CommandContext(runCtx, bin, argv[1:]...)
	cmd.Dir = scratch
	if stdinText {
		cmd.Stdin = strings.NewReader(text)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	// Stdout is discarded: the audio contract is the output
	// file. A synthesizer chatting on stdout must not pollute
	// the tool result.
	cmd.Stdout = nil
	// Own process group + group kill on timeout (the hooks
	// pattern): a synthesizer that spawns children would
	// otherwise outlive the kill of the direct child and hold
	// the stderr pipe open, leaving cmd.Run blocked until the
	// grandchild exits. WaitDelay bounds the wait regardless.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Run(); err != nil {
		if runCtx.Err() == context.DeadlineExceeded && ctx.Err() == nil {
			return "", 0, 0, fmt.Errorf("speech synthesizer %q timed out after %s; nothing saved", argv[0], ttsTimeout)
		}
		msg := strings.TrimSpace(stderr.String())
		if len(msg) > 300 {
			msg = msg[:300] + "..."
		}
		if msg != "" {
			return "", 0, 0, fmt.Errorf("speech synthesizer %q failed: %v: %s", argv[0], err, msg)
		}
		return "", 0, 0, fmt.Errorf("speech synthesizer %q failed: %v", argv[0], err)
	}

	info, err := os.Stat(tmpPath)
	if err != nil {
		return "", 0, 0, fmt.Errorf("speech synthesizer %q produced no output file", argv[0])
	}
	if info.Size() == 0 || info.Size() > maxTTSOutputBytes {
		return "", 0, 0, fmt.Errorf("speech synthesizer %q produced %d bytes (cap %d); nothing saved", argv[0], info.Size(), maxTTSOutputBytes)
	}
	head := make([]byte, 4096)
	f, err := os.Open(tmpPath)
	if err != nil {
		return "", 0, 0, fmt.Errorf("read synthesized audio: %w", err)
	}
	n, _ := f.Read(head)
	f.Close()
	duration, ok := wavDuration(head[:n], info.Size())
	if !ok {
		return "", 0, 0, fmt.Errorf("speech synthesizer %q did not produce a WAV file; nothing saved (the command must write WAV audio to {output})", argv[0])
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		return "", 0, 0, fmt.Errorf("save speech audio: %w", err)
	}
	if err := os.Rename(tmpPath, finalPath); err != nil {
		return "", 0, 0, fmt.Errorf("save speech audio to %s: %w", finalPath, err)
	}
	return finalPath, info.Size(), duration, nil
}

// argv builds the synthesizer argv. With no configured command
// it is the default ffmpeg flite invocation: the textfile is
// the relative text.txt (cwd is the scratch dir) so no path
// enters the filter string, and stdin is not fed (-nostdin).
// A configured command gets {textfile} (absolute), {output}
// and {voice} substituted into its elements, and the text on
// stdin for synthesizers that read it there (piper). The user
// text itself is never an argv element either way.
func (t *textToSpeechTool) argv(voice, textPath, outputPath string) (argv []string, stdinText bool) {
	if len(t.deps.Command) == 0 {
		return []string{
			"ffmpeg", "-hide_banner", "-loglevel", "error", "-nostdin",
			"-f", "lavfi",
			"-i", "flite=textfile=text.txt:voice=" + voice,
			"-y", outputPath,
		}, false
	}
	replacer := strings.NewReplacer(
		"{textfile}", textPath,
		"{output}", outputPath,
		"{voice}", voice,
	)
	argv = make([]string, len(t.deps.Command))
	for i, elem := range t.deps.Command {
		argv[i] = replacer.Replace(elem)
	}
	return argv, true
}

// wavDuration validates the RIFF/WAVE magic and, when the fmt
// and data chunk headers are in the head bytes, computes the
// duration from the data chunk size and byte rate. ok is
// false when the bytes are not a WAV at all; duration is 0
// when it is a WAV whose headers sit beyond the head window.
func wavDuration(head []byte, fileSize int64) (time.Duration, bool) {
	if len(head) < 44 || string(head[0:4]) != "RIFF" || string(head[8:12]) != "WAVE" {
		return 0, false
	}
	var byteRate uint32
	off := 12
	for off+8 <= len(head) {
		chunkID := string(head[off : off+4])
		chunkSize := binary.LittleEndian.Uint32(head[off+4 : off+8])
		switch chunkID {
		case "fmt ":
			if off+8+16 <= len(head) {
				byteRate = binary.LittleEndian.Uint32(head[off+8+8 : off+8+12])
			}
		case "data":
			if byteRate > 0 {
				// The data chunk may claim more than the
				// file holds (streaming writers); trust
				// the smaller of claim and reality.
				dataBytes := int64(chunkSize)
				if avail := fileSize - int64(off+8); avail >= 0 && avail < dataBytes {
					dataBytes = avail
				}
				return time.Duration(float64(dataBytes) / float64(byteRate) * float64(time.Second)), true
			}
			return 0, true
		}
		// Chunks are word-aligned.
		off += 8 + int(chunkSize) + int(chunkSize%2)
	}
	return 0, true
}
