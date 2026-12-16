package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/irfan/orion/internal/app"
	"github.com/irfan/orion/internal/config"
	"github.com/irfan/orion/internal/messaging"
	"github.com/irfan/orion/internal/permissions"
)

// TestParseRunArgsYesFlag: --yes is a leading flag in any order
// with --config; everything after the flags (or after --) is the
// prompt, including a literal --yes.
func TestParseRunArgsYesFlag(t *testing.T) {
	cases := []struct {
		args       []string
		wantConfig string
		wantYes    bool
		wantPrompt string
		wantErr    string
	}{
		{[]string{"hello"}, "", false, "hello", ""},
		{[]string{"--yes", "hello", "world"}, "", true, "hello world", ""},
		{[]string{"--config", "/tmp/c.json", "--yes", "hi"}, "/tmp/c.json", true, "hi", ""},
		{[]string{"--yes", "--config=/tmp/c.json", "hi"}, "/tmp/c.json", true, "hi", ""},
		{[]string{"--", "--yes", "is", "the", "prompt"}, "", false, "--yes is the prompt", ""},
		{[]string{"--yes"}, "", true, "", "provide a prompt"},
		{[]string{"--config"}, "", false, "", "--config needs a path"},
	}
	for _, tc := range cases {
		cfg, yes, _, prompt, err := parseRunArgs(tc.args)
		if tc.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("parseRunArgs(%q) err = %v, want %q", tc.args, err, tc.wantErr)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseRunArgs(%q): %v", tc.args, err)
			continue
		}
		if cfg != tc.wantConfig || yes != tc.wantYes || strings.Join(prompt, " ") != tc.wantPrompt {
			t.Errorf("parseRunArgs(%q) = (%q, %v, %q), want (%q, %v, %q)",
				tc.args, cfg, yes, strings.Join(prompt, " "), tc.wantConfig, tc.wantYes, tc.wantPrompt)
		}
	}
}

// TestParseChatArgsYesFlag: chat takes only the optional --yes.
func TestParseChatArgsYesFlag(t *testing.T) {
	if yes, _, err := parseChatArgs(nil); err != nil || yes {
		t.Errorf("parseChatArgs(nil) = (%v, %v), want (false, nil)", yes, err)
	}
	if yes, _, err := parseChatArgs([]string{"--yes"}); err != nil || !yes {
		t.Errorf("parseChatArgs(--yes) = (%v, %v), want (true, nil)", yes, err)
	}
	if _, _, err := parseChatArgs([]string{"extra"}); err == nil || !strings.Contains(err.Error(), "takes no arguments") {
		t.Errorf("parseChatArgs(extra) err = %v, want takes-no-arguments", err)
	}
	if _, _, err := parseChatArgs([]string{"--yes", "extra"}); err == nil {
		t.Error("parseChatArgs(--yes extra) succeeded, want error")
	}
}

// TestWireCLIGateModes: --yes approves gated calls, non-TTY
// without --yes denies them, safe calls pass in both modes, and
// the gate is installed on the app either way.
func TestWireCLIGateModes(t *testing.T) {
	for _, tc := range []struct {
		name     string
		yes      bool
		terminal bool
		wantOK   bool
	}{
		{"yes non-tty", true, false, true},
		{"yes tty", true, true, true},
		{"no-yes non-tty", false, false, false},
	} {
		a := &app.App{Config: &config.Config{DataDir: t.TempDir()}}
		gate, err := wireCLIGate(a, cliGateOptions{
			yes: tc.yes, terminal: tc.terminal,
			stdin: strings.NewReader(""), stderr: io.Discard,
		}, nil)
		if err != nil {
			t.Fatalf("%s: wireCLIGate: %v", tc.name, err)
		}
		if a.PermissionGate() != gate {
			t.Errorf("%s: gate not installed on app", tc.name)
		}
		ok, reason, _ := gate.Check(context.Background(), "shell_exec", `{"command":"echo proof-hi"}`)
		if ok != tc.wantOK {
			t.Errorf("%s: shell_exec approved=%v (%q), want %v", tc.name, ok, reason, tc.wantOK)
		}
		if ok, reason, _ := gate.Check(context.Background(), "calculator", `{"expression":"1+1"}`); !ok {
			t.Errorf("%s: safe tool denied: %q", tc.name, reason)
		}
	}
}

// lockedBuffer is a goroutine-safe stderr sink: the terminal
// approver writes the prompt from its spawned goroutine while the
// test waits to see it.
type lockedBuffer struct {
	mu  sync.Mutex
	buf strings.Builder
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// TestWireCLIGateTerminalSharesLines: in terminal mode the
// approver reads its answer from the caller's CLILines (the REPL
// scanner in chat), not a second stdin reader. The answer is
// written only after the prompt is visible (review P2-1: writing
// "y" before the claim registered queued it as REPL input and
// the gate hung out the 90s approval window ~1 run in 3), and
// the wait is timeout-guarded so a regression fails fast instead
// of hanging the suite.
func TestWireCLIGateTerminalSharesLines(t *testing.T) {
	pr, pw := io.Pipe()
	defer func() { _ = pw.Close() }()
	stderr := &lockedBuffer{}
	a := &app.App{Config: &config.Config{DataDir: t.TempDir()}}
	gate, err := wireCLIGate(a, cliGateOptions{
		terminal: true, stdin: pr, stderr: stderr,
	}, messaging.NewCLILines(pr))
	if err != nil {
		t.Fatalf("wireCLIGate: %v", err)
	}
	done := make(chan bool, 1)
	go func() {
		ok, _, _ := gate.Check(context.Background(), "file_write", `{"path":"/tmp/x","content":"hi"}`)
		done <- ok
	}()
	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(stderr.String(), "[y/N]") {
		if time.Now().After(deadline) {
			t.Fatalf("prompt never printed; stderr = %q", stderr.String())
		}
		time.Sleep(5 * time.Millisecond)
	}
	if _, err := io.WriteString(pw, "y\n"); err != nil {
		t.Fatal(err)
	}
	select {
	case ok := <-done:
		if !ok {
			t.Error("terminal-approved file_write denied")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("gate Check never returned after the y answer")
	}
}

// TestWireCLIGateAuditSourcePrefixes (review P3): CLI decisions
// are distinguishable in the audit log from Telegram card
// decisions, and a --yes auto-approval is distinguishable from a
// terminal answer — the recorded source carries the mode prefix.
func TestWireCLIGateAuditSourcePrefixes(t *testing.T) {
	for _, tc := range []struct {
		name       string
		yes        bool
		terminal   bool
		wantSource string
	}{
		{"yes", true, false, "cli-yes-prompt"},
		{"non-tty fail-closed", false, false, "cli-prompt-failed"},
	} {
		a := &app.App{Config: &config.Config{DataDir: t.TempDir()}}
		gate, err := wireCLIGate(a, cliGateOptions{
			yes: tc.yes, terminal: tc.terminal,
			stdin: strings.NewReader(""), stderr: io.Discard,
		}, nil)
		if err != nil {
			t.Fatalf("%s: wireCLIGate: %v", tc.name, err)
		}
		var mu sync.Mutex
		var sources []string
		gate.SetDecisionRecorder(func(rec permissions.DecisionRecord) {
			mu.Lock()
			sources = append(sources, rec.Source)
			mu.Unlock()
		})
		gate.Check(context.Background(), "shell_exec", `{"command":"echo proof-hi"}`)
		mu.Lock()
		got := append([]string(nil), sources...)
		mu.Unlock()
		if len(got) != 1 || got[0] != tc.wantSource {
			t.Errorf("%s: audit sources = %q, want [%q]", tc.name, got, tc.wantSource)
		}
	}
}

// TestStdinIsTerminal: pipes and regular files are not terminals.
func TestStdinIsTerminal(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close(); _ = w.Close() }()
	if stdinIsTerminal(r) {
		t.Error("pipe reported as terminal")
	}
	f, err := os.Create(filepath.Join(t.TempDir(), "in.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if stdinIsTerminal(f) {
		t.Error("regular file reported as terminal")
	}
	if stdinIsTerminal(nil) {
		t.Error("nil reported as terminal")
	}
}

// recordingProvider is a fake OpenAI-compatible provider: first
// call of a turn returns a shell_exec tool call, later calls
// record the tool result they were shown and answer "done".
type recordingProvider struct {
	mu         sync.Mutex
	toolResult string
}

func (p *recordingProvider) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	data, _ := io.ReadAll(r.Body)
	var req struct {
		Messages []struct {
			Role    string `json:"role"`
			Content string `json:"content"`
		} `json:"messages"`
	}
	_ = json.Unmarshal(data, &req)
	hasTool := false
	for _, m := range req.Messages {
		if m.Role == "tool" {
			hasTool = true
			p.mu.Lock()
			p.toolResult = m.Content
			p.mu.Unlock()
		}
	}
	w.Header().Set("Content-Type", "application/json")
	if hasTool {
		_, _ = fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"done"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`)
		return
	}
	_, _ = fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"","tool_calls":[{"id":"call-1","type":"function","function":{"name":"shell_exec","arguments":"{\"command\":\"echo proof-hi\"}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`)
}

func (p *recordingProvider) result() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.toolResult
}

// scratchGateConfig writes a scratch config pointing at the fake
// provider and returns its path plus the provider.
func scratchGateConfig(t *testing.T, home string) (string, *recordingProvider) {
	t.Helper()
	provider := &recordingProvider{}
	srv := httptest.NewServer(provider)
	t.Cleanup(srv.Close)
	dataDir := filepath.Join(home, ".orion")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(home, "scratch-config.json")
	cfgJSON := `{
  "default_provider": "openai",
  "providers": {"openai": {"name": "openai", "api_key": "test-placeholder-key", "base_url": "` + srv.URL + `", "model": "test-model"}},
  "telegram_token": "",
  "data_dir": "` + dataDir + `",
  "max_steps": 20,
  "timeout_seconds": 120,
  "sandbox": {"enabled": false}
}`
	if err := os.WriteFile(cfgPath, []byte(cfgJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	// cmdChat loads the default config path.
	if err := os.WriteFile(filepath.Join(dataDir, "config.json"), []byte(cfgJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	return cfgPath, provider
}

// stubCLIStdin replaces the CLI gate's stdin seams for one test.
func stubCLIStdin(t *testing.T, in io.Reader, terminal bool) {
	t.Helper()
	oldIn, oldTerm := cliGateStdin, cliGateIsTerminal
	cliGateStdin = in
	cliGateIsTerminal = func() bool { return terminal }
	t.Cleanup(func() { cliGateStdin, cliGateIsTerminal = oldIn, oldTerm })
}

// TestCmdRunGateNonTTYDeniesAndYesApproves is the F-03 end-to-end
// proof for `orion run`: with a non-TTY stdin and no --yes the
// model's shell_exec is denied by the gate (the provider sees the
// denial as the tool result); with --yes it runs. Each phase gets
// a fresh home: a shared session history would show the provider
// the previous phase's tool result and it would not re-issue the
// call.
func TestCmdRunGateNonTTYDeniesAndYesApproves(t *testing.T) {
	ctx := context.Background()
	// Non-TTY, no --yes: denied.
	home := scratchHome(t)
	cfgPath, provider := scratchGateConfig(t, home)
	stubCLIStdin(t, strings.NewReader(""), false)
	out, err := capture(func() error {
		return cmdRun(ctx, []string{"--config", cfgPath, "please run echo proof-hi"})
	})
	if err != nil {
		t.Fatalf("cmdRun non-tty: %v", err)
	}
	if !strings.Contains(out, "done") {
		t.Errorf("cmdRun output = %q, want done", out)
	}
	if got := provider.result(); !strings.Contains(got, "denied") || !strings.Contains(got, "--yes") {
		t.Errorf("tool result = %q, want a gate denial naming --yes", got)
	}
	// --yes: runs.
	home = scratchHome(t)
	cfgPath, provider = scratchGateConfig(t, home)
	out, err = capture(func() error {
		return cmdRun(ctx, []string{"--config", cfgPath, "--yes", "please run echo proof-hi"})
	})
	if err != nil {
		t.Fatalf("cmdRun --yes: %v", err)
	}
	if !strings.Contains(out, "done") {
		t.Errorf("cmdRun --yes output = %q, want done", out)
	}
	if got := provider.result(); !strings.Contains(got, "proof-hi") || strings.Contains(got, "denied") {
		t.Errorf("tool result = %q, want the echo output under --yes", got)
	}
}

// TestCmdChatGateYesApproves: `orion chat --yes` over a pipe runs
// the gated tool and logs the auto-approval; without --yes on a
// non-TTY stdin the same turn is denied. Fresh home per phase
// (shared history would suppress the second tool call).
func TestCmdChatGateYesApproves(t *testing.T) {
	ctx := context.Background()
	home := scratchHome(t)
	_, provider := scratchGateConfig(t, home)
	stubCLIStdin(t, strings.NewReader("please run echo proof-hi\n/quit\n"), false)
	out, err := capture(func() error { return cmdChat(ctx, []string{"--yes"}) })
	if err != nil {
		t.Fatalf("cmdChat --yes: %v", err)
	}
	if !strings.Contains(out, "done") || !strings.Contains(out, "--yes: auto-approved") {
		t.Errorf("cmdChat --yes output = %q, want done + auto-approved log", out)
	}
	if got := provider.result(); !strings.Contains(got, "proof-hi") || strings.Contains(got, "denied") {
		t.Errorf("tool result = %q, want echo output under --yes", got)
	}

	home = scratchHome(t)
	_, provider = scratchGateConfig(t, home)
	stubCLIStdin(t, strings.NewReader("please run echo proof-hi\n/quit\n"), false)
	out, err = capture(func() error { return cmdChat(ctx, nil) })
	if err != nil {
		t.Fatalf("cmdChat non-tty: %v", err)
	}
	if !strings.Contains(out, "done") {
		t.Errorf("cmdChat non-tty output = %q, want done", out)
	}
	if got := provider.result(); !strings.Contains(got, "denied") {
		t.Errorf("tool result = %q, want gate denial without --yes on non-TTY", got)
	}
}
