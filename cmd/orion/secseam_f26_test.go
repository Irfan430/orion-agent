package main

// F-26 (security seams r204): `orion tools exec` runs through the
// same CLI permission gate as run/chat. Before this slice it
// dispatched straight to the registry: a script (or a model-driven
// shell) invoking the binary got ungated file_write/shell_exec/
// MCP with no prompt, no --yes requirement and no audit record.

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestF26ToolsExecGateModes: gated tool denied on non-TTY without
// --yes (and NOT executed), executed with --yes, safe tool runs
// ungated either way, denylisted shell refused even with --yes.
func TestF26ToolsExecGateModes(t *testing.T) {
	home := scratchHome(t)
	stubCLIStdin(t, strings.NewReader(""), false)
	ctx := context.Background()
	target := filepath.Join(home, "f26-probe.txt")
	args := `{"path":"` + target + `","content":"f26"}`

	// Negative: gated, non-TTY, no --yes -> denied, no file.
	err := quiet(func() error { return cmdTools(ctx, []string{"exec", "file_write", args}) })
	if err == nil || !strings.Contains(err.Error(), "denied") || !strings.Contains(err.Error(), "--yes") {
		t.Errorf("tools exec file_write non-tty err = %v, want gate denial naming --yes", err)
	}
	if _, statErr := os.Stat(target); !os.IsNotExist(statErr) {
		t.Errorf("denied file_write executed anyway (stat err = %v)", statErr)
	}

	// Innocent: safe tool ungated on non-TTY.
	if err := quiet(func() error {
		return cmdTools(ctx, []string{"exec", "calculator", `{"expression":"2+2"}`})
	}); err != nil {
		t.Errorf("tools exec calculator non-tty: %v, want ungated success", err)
	}

	// --yes: gated tool executes.
	if err := quiet(func() error {
		return cmdTools(ctx, []string{"exec", "--yes", "file_write", args})
	}); err != nil {
		t.Fatalf("tools exec --yes file_write: %v", err)
	}
	if data, readErr := os.ReadFile(target); readErr != nil || string(data) != "f26" {
		t.Errorf("file after --yes exec = %q/%v, want f26", data, readErr)
	}

	// Denylist is absolute: --yes never rescues it. (Gate-level
	// refusal; the command is never executed.)
	err = quiet(func() error {
		return cmdTools(ctx, []string{"exec", "--yes", "shell_exec", `{"command":"rm -rf /"}`})
	})
	if err == nil || !strings.Contains(err.Error(), "denylist") {
		t.Errorf("tools exec --yes denylisted shell err = %v, want denylist refusal", err)
	}

	// Audit: every exec that reached the gate left a tools_exec
	// entry (tool + outcome, never arguments) in the audit log.
	auditData, readErr := os.ReadFile(filepath.Join(home, ".orion", "audit.jsonl"))
	if readErr != nil {
		t.Fatalf("audit log after tools exec: %v", readErr)
	}
	if !strings.Contains(string(auditData), "tools_exec") || !strings.Contains(string(auditData), "file_write") {
		t.Errorf("audit log has no tools_exec entry for file_write:\n%s", auditData)
	}
	if strings.Contains(string(auditData), "f26-probe") {
		t.Errorf("audit log leaked tool arguments:\n%s", auditData)
	}
}

// TestF26ToolsExecTerminalPrompt: on a terminal, a gated exec
// prompts; "y" runs it, "n" denies it without executing. The
// answer is written only after the prompt is visible: CLILines
// deliberately treats a pre-typed line as REPL input, never an
// approval answer (review P2-4), so a strings.Reader would deny
// via EOF — correct fail-closed behaviour, wrong test shape.
func TestF26ToolsExecTerminalPrompt(t *testing.T) {
	home := scratchHome(t)
	ctx := context.Background()
	target := filepath.Join(home, "f26-term.txt")
	args := `{"path":"` + target + `","content":"term"}`

	run := func(answer string) error {
		pr, pw := io.Pipe()
		defer func() { _ = pw.Close() }()
		stderr := &lockedBuffer{}
		pipeR, pipeW, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		go func() { _, _ = io.Copy(stderr, pipeR) }()
		oldErr, oldOut := os.Stderr, os.Stdout
		os.Stderr, os.Stdout = pipeW, pipeW
		defer func() {
			os.Stderr, os.Stdout = oldErr, oldOut
			_ = pipeW.Close()
			_ = pipeR.Close()
		}()
		stubCLIStdin(t, pr, true)
		done := make(chan error, 1)
		go func() { done <- cmdTools(ctx, []string{"exec", "file_write", args}) }()
		deadline := time.Now().Add(10 * time.Second)
		for !strings.Contains(stderr.String(), "[y/N]") {
			if time.Now().After(deadline) {
				t.Fatalf("prompt never printed; stderr = %q", stderr.String())
			}
			time.Sleep(5 * time.Millisecond)
		}
		if _, err := io.WriteString(pw, answer+"\n"); err != nil {
			t.Fatal(err)
		}
		select {
		case err := <-done:
			return err
		case <-time.After(10 * time.Second):
			t.Fatal("tools exec never returned after the answer")
			return nil
		}
	}

	if err := run("n"); err == nil || !strings.Contains(err.Error(), "denied") {
		t.Errorf("tools exec terminal n err = %v, want denial", err)
	}
	if _, statErr := os.Stat(target); !os.IsNotExist(statErr) {
		t.Errorf("terminal-denied file_write executed anyway (stat err = %v)", statErr)
	}
	if err := run("y"); err != nil {
		t.Fatalf("tools exec terminal y: %v", err)
	}
	if _, statErr := os.Stat(target); statErr != nil {
		t.Errorf("terminal-approved file_write did not execute: %v", statErr)
	}
}
