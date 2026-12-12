package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/security"
)

// M-G5: `orion audit verify|approvals` over a real hash-chained
// log. Output is aggregate only — the SECRET-MARKER entry detail
// must never appear.

func buildCLIAuditLog(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data", "audit.jsonl")
	al, err := security.NewAuditLog(path)
	if err != nil {
		t.Fatalf("NewAuditLog: %v", err)
	}
	if _, err := al.Append("user", "agent_run", "SECRET-MARKER chat text"); err != nil {
		t.Fatal(err)
	}
	for _, d := range []struct{ tool, decision, source string }{
		{"shell_exec", "denied", "prompt"},
		{"web_fetch", "approved", "rule"},
		{"shell_exec", "approved", "prompt-always"},
	} {
		detail := security.FormatApprovalDecisionDetail(d.tool, d.decision, d.source, 4242)
		if _, err := al.Append("system", security.ApprovalDecisionAction, detail); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func TestAuditVerifyCLIIntactAndTampered(t *testing.T) {
	path := buildCLIAuditLog(t)
	var out bytes.Buffer
	if err := runAuditVerify([]string{"--log", path}, &out); err != nil {
		t.Fatalf("runAuditVerify intact: %v\n%s", err, out.String())
	}
	if !strings.Contains(out.String(), "audit verify: OK") ||
		!strings.Contains(out.String(), "entries checked: 4") {
		t.Fatalf("unexpected verify output:\n%s", out.String())
	}
	if strings.Contains(out.String(), "SECRET-MARKER") {
		t.Fatal("verify output echoes entry contents")
	}

	// Flip a byte in the first entry: verify must fail loudly
	// with the location, and return an error (non-zero exit).
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data = bytes.Replace(data, []byte("SECRET-MARKER"), []byte("SECRET-MARKEX"), 1)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := runAuditVerify([]string{"--log", path}, &out); err == nil {
		t.Fatalf("runAuditVerify tampered: nil error\n%s", out.String())
	}
	if !strings.Contains(out.String(), "audit verify: FAILED") ||
		!strings.Contains(out.String(), "first bad line: 1") {
		t.Fatalf("tamper output lacks FAILED/location:\n%s", out.String())
	}
	if strings.Contains(out.String(), "SECRET-MARK") {
		t.Fatal("verify output echoes entry contents")
	}
}

func TestAuditApprovalsCLI(t *testing.T) {
	path := buildCLIAuditLog(t)
	var out bytes.Buffer
	if err := runAuditApprovals([]string{"--log", path, "--limit", "2"}, &out); err != nil {
		t.Fatalf("runAuditApprovals: %v\n%s", err, out.String())
	}
	s := out.String()
	if strings.Contains(s, "SECRET-MARKER") {
		t.Fatal("approvals output echoes entry contents")
	}
	// Limit 2: the two newest, chronological; the first decision
	// (shell_exec denied prompt) is cut.
	if !strings.Contains(s, "tool=web_fetch") || !strings.Contains(s, "source=prompt-always") {
		t.Fatalf("approvals output missing newest decisions:\n%s", s)
	}
	if strings.Contains(s, "decision=denied") {
		t.Fatalf("approvals --limit 2 should cut the oldest decision:\n%s", s)
	}
	if !strings.Contains(s, "chat=4242") {
		t.Fatalf("approvals output missing chat:\n%s", s)
	}

	// P3: ANSI/control bytes crafted into a decision record's
	// tool/source fields never reach the terminal.
	al, err := security.NewAuditLog(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := al.Append("system", security.ApprovalDecisionAction,
		"tool=\x1b[31mEVIL\x07 decision=approved source=\x1b]8;;http://x\x07prompt chat=4242"); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := runAuditApprovals([]string{"--log", path}, &out); err != nil {
		t.Fatalf("runAuditApprovals crafted record: %v", err)
	}
	if strings.Contains(out.String(), "\x1b") || strings.Contains(out.String(), "\x07") {
		t.Fatalf("approvals output carries control bytes: %q", out.String())
	}

	// A tampered log lists nothing and errors.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data = bytes.Replace(data, []byte("web_fetch"), []byte("web_fetcX"), 1)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := runAuditApprovals([]string{"--log", path}, &out); err == nil {
		t.Fatalf("runAuditApprovals tampered: nil error\n%s", out.String())
	}
	if strings.Contains(out.String(), "decision=approved") {
		t.Fatalf("approvals listed decisions from an unverified log:\n%s", out.String())
	}
}

func TestAuditCLIArgValidation(t *testing.T) {
	var out bytes.Buffer
	if err := runAuditVerify([]string{"--bogus"}, &out); err == nil {
		t.Fatal("verify --bogus must error")
	}
	if err := runAuditApprovals([]string{"--limit", "0"}, &out); err == nil {
		t.Fatal("approvals --limit 0 must error")
	}
	if err := runAuditApprovals([]string{"--limit", "201"}, &out); err == nil {
		t.Fatal("approvals --limit 201 must error")
	}
	if err := cmdAudit([]string{"bogus"}); err == nil {
		t.Fatal("audit bogus must error")
	}

	// M-G5 fix round 1 (P2-3): --help anywhere after the
	// subcommand prints usage and executes nothing — in
	// particular `verify --log X --help` must not verify X (or
	// the default log).
	path := buildCLIAuditLog(t)
	for _, args := range [][]string{
		{"--help"}, {"-h"}, {"--log", path, "--help"}, {"--help", "--log", path},
	} {
		out.Reset()
		if err := runAuditVerify(args, &out); err != nil {
			t.Fatalf("runAuditVerify %v: %v", args, err)
		}
		if !strings.Contains(out.String(), "Usage: orion audit") {
			t.Fatalf("runAuditVerify %v output lacks usage:\n%s", args, out.String())
		}
		if strings.Contains(out.String(), "audit verify:") {
			t.Fatalf("runAuditVerify %v executed verification:\n%s", args, out.String())
		}
	}
	out.Reset()
	if err := runAuditApprovals([]string{"--log", path, "--help"}, &out); err != nil {
		t.Fatalf("runAuditApprovals --help: %v", err)
	}
	if strings.Contains(out.String(), "approval decisions in") {
		t.Fatalf("approvals --help listed decisions:\n%s", out.String())
	}

	// P3: a partial-last-line failure carries the rerun hint (the
	// lock-free verifier can race an in-flight daemon append).
	out.Reset()
	printVerifyReport(&out, path, security.VerifyReport{
		OK: false, HeadPresent: true, HeadSeq: 4, Truncated: true,
		FirstBadLine: 5, FirstBadSeq: 5,
		Reason: "partial last line (unterminated entry at seq 5: torn write or truncation)",
	})
	if !strings.Contains(out.String(), "rerun to confirm") {
		t.Fatalf("partial-line report lacks rerun hint:\n%s", out.String())
	}
}
