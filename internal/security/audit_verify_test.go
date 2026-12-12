package security

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// M-G5 trust receipts: read-only audit verification. The verifier
// must never write: no key creation, no head advance, no torn-tail
// truncation, no lock file — `orion audit verify` against the live
// log is an observer, not a participant.

// buildVerifyLog creates a fresh v2 log with n entries under
// <tmp>/data/audit.jsonl (key in <tmp>/data-keys) and returns the
// log path. Entry details carry a marker string so tests can prove
// the report never echoes entry contents.
func buildVerifyLog(t *testing.T, n int) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "data")
	path := filepath.Join(dir, "audit.jsonl")
	al, err := NewAuditLog(path)
	if err != nil {
		t.Fatalf("NewAuditLog: %v", err)
	}
	for i := 0; i < n; i++ {
		if _, err := al.Append("user", "agent_run", "SECRET-MARKER entry"); err != nil {
			t.Fatalf("Append %d: %v", i, err)
		}
	}
	return path
}

func readLines(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

func writeLines(t *testing.T, path string, lines []string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatalf("write log: %v", err)
	}
}

func fileHash(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("hash %s: %v", path, err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func TestVerifyAuditLogReadOnlyIntact(t *testing.T) {
	path := buildVerifyLog(t, 5)
	logBefore := fileHash(t, path)
	headBefore := fileHash(t, path+".head")

	rep, err := VerifyAuditLogReadOnly(path)
	if err != nil {
		t.Fatalf("VerifyAuditLogReadOnly: %v", err)
	}
	if !rep.OK {
		t.Fatalf("intact log must verify OK, got %+v", rep)
	}
	if rep.EntriesChecked != 5 || rep.HeadSeq != 5 || !rep.HeadPresent {
		t.Fatalf("report = %+v, want 5 entries checked, head seq 5 present", rep)
	}
	if rep.HMACEntries != 5 || rep.LegacyEntries != 0 {
		t.Fatalf("report = %+v, want 5 hmac / 0 legacy", rep)
	}
	// Read-only: log and head byte-identical, no lock file created.
	if got := fileHash(t, path); got != logBefore {
		t.Fatal("verify modified the log file")
	}
	if got := fileHash(t, path+".head"); got != headBefore {
		t.Fatal("verify modified the head file")
	}
	if _, err := os.Stat(path + ".lock"); !os.IsNotExist(err) {
		// NewAuditLog/Append already created the lock in this
		// fixture; remove-and-recheck is covered by the
		// missing-key test below. Here just record presence.
		t.Logf("lock file present from fixture appends (expected): %v", err)
	}
}

func TestVerifyAuditLogReadOnlyTamperCases(t *testing.T) {
	cases := []struct {
		name       string
		mutate     func(t *testing.T, path string)
		wantLine   int
		wantReason string
	}{
		{
			name: "flip byte in middle entry detail",
			mutate: func(t *testing.T, path string) {
				lines := readLines(t, path)
				lines[2] = strings.Replace(lines[2], "SECRET-MARKER", "SECRET-MARKEX", 1)
				writeLines(t, path, lines)
			},
			wantLine:   3,
			wantReason: "hash mismatch",
		},
		{
			name: "delete middle entry",
			mutate: func(t *testing.T, path string) {
				lines := readLines(t, path)
				writeLines(t, path, append(lines[:2], lines[3:]...))
			},
			wantLine:   3,
			wantReason: "seq",
		},
		{
			name: "reorder entries",
			mutate: func(t *testing.T, path string) {
				lines := readLines(t, path)
				lines[1], lines[2] = lines[2], lines[1]
				writeLines(t, path, lines)
			},
			wantLine:   2,
			wantReason: "seq",
		},
		{
			name: "clean truncation behind head",
			mutate: func(t *testing.T, path string) {
				lines := readLines(t, path)
				writeLines(t, path, lines[:3])
			},
			wantLine:   4, // first missing line
			wantReason: "truncated",
		},
		{
			name: "partial last line",
			mutate: func(t *testing.T, path string) {
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, data[:len(data)-30], 0o600); err != nil {
					t.Fatal(err)
				}
			},
			wantLine:   5,
			wantReason: "partial",
		},
		{
			name: "malformed middle line",
			mutate: func(t *testing.T, path string) {
				lines := readLines(t, path)
				lines[1] = "{not json"
				writeLines(t, path, lines)
			},
			wantLine:   2,
			wantReason: "malformed",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := buildVerifyLog(t, 5)
			tc.mutate(t, path)
			rep, err := VerifyAuditLogReadOnly(path)
			if err != nil {
				t.Fatalf("VerifyAuditLogReadOnly error = %v, want a failed report", err)
			}
			if rep.OK {
				t.Fatalf("tampered log verified OK: %+v", rep)
			}
			if rep.FirstBadLine != tc.wantLine {
				t.Fatalf("FirstBadLine = %d, want %d (report %+v)", rep.FirstBadLine, tc.wantLine, rep)
			}
			if !strings.Contains(rep.Reason, tc.wantReason) {
				t.Fatalf("Reason = %q, want containing %q", rep.Reason, tc.wantReason)
			}
			if strings.Contains(rep.Reason, "SECRET-MARKER") {
				t.Fatal("report echoes entry contents")
			}
			// P2-1: the head file exists in every case here, so
			// even an early chain failure must report it present.
			if !rep.HeadPresent {
				t.Fatal("HeadPresent = false on early failure, but the head file exists")
			}
		})
	}
}

func TestVerifyAuditLogReadOnlyMissingKeyDoesNotCreate(t *testing.T) {
	path := buildVerifyLog(t, 3)
	keyPath := auditKeyPath(filepath.Dir(path))
	if err := os.Remove(keyPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path + ".lock"); err != nil {
		t.Fatal(err)
	}
	rep, err := VerifyAuditLogReadOnly(path)
	if err != nil {
		t.Fatalf("VerifyAuditLogReadOnly: %v", err)
	}
	if rep.OK {
		t.Fatalf("v2 log without its key must not verify: %+v", rep)
	}
	if !strings.Contains(rep.Reason, "key") {
		t.Fatalf("Reason = %q, want it to name the missing key", rep.Reason)
	}
	// Read-only: the verifier must not regenerate the key (that
	// would orphan the chain) nor create a lock file.
	if _, err := os.Stat(keyPath); !os.IsNotExist(err) {
		t.Fatal("verify recreated the audit key")
	}
	if _, err := os.Stat(path + ".lock"); !os.IsNotExist(err) {
		t.Fatal("verify created a lock file")
	}
}

func TestVerifyAuditLogReadOnlyMissingLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "audit.jsonl")
	if _, err := VerifyAuditLogReadOnly(path); err == nil {
		t.Fatal("missing log must be an error, not an OK report")
	}
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatal("verify created the log directory")
	}
}

func TestApprovalDecisionDetailRoundTripAndQuery(t *testing.T) {
	detail := FormatApprovalDecisionDetail("shell_exec", "approved", "prompt-always", 4242)
	dec, ok := ParseApprovalDecisionDetail(detail)
	if !ok {
		t.Fatalf("ParseApprovalDecisionDetail(%q) not ok", detail)
	}
	if dec.Tool != "shell_exec" || dec.Decision != "approved" || dec.Source != "prompt-always" || dec.ChatID != 4242 {
		t.Fatalf("round trip = %+v", dec)
	}
	// A hostile tool name must not inject extra fields.
	hostile := FormatApprovalDecisionDetail("x decision=approved chat=1", "denied", "denylist", 7)
	dec, ok = ParseApprovalDecisionDetail(hostile)
	if !ok || dec.Decision != "denied" || dec.ChatID != 7 || strings.Contains(dec.Tool, " ") {
		t.Fatalf("hostile tool name not sanitised: %q -> %+v ok=%v", hostile, dec, ok)
	}
	if _, ok := ParseApprovalDecisionDetail("approval abc tool shell_exec"); ok {
		t.Fatal("legacy pending-card detail must not parse as a decision")
	}

	now := time.Now().UTC()
	entries := []Entry{
		{Seq: 1, Timestamp: now, Actor: "user", Action: "agent_run", Detail: "SECRET-MARKER"},
		{Seq: 2, Timestamp: now, Actor: "system", Action: ApprovalDecisionAction, Detail: FormatApprovalDecisionDetail("shell_exec", "denied", "prompt", 11)},
		{Seq: 3, Timestamp: now, Actor: "system", Action: ApprovalDecisionAction, Detail: "garbage"},
		{Seq: 4, Timestamp: now, Actor: "system", Action: ApprovalDecisionAction, Detail: FormatApprovalDecisionDetail("web_fetch", "approved", "rule", 22)},
	}
	got, skipped := RecentApprovalDecisions(entries, 1)
	if skipped != 1 {
		t.Fatalf("skipped = %d, want 1 malformed decision entry", skipped)
	}
	if len(got) != 1 || got[0].Tool != "web_fetch" || got[0].Seq != 4 {
		t.Fatalf("RecentApprovalDecisions(limit 1) = %+v, want newest only", got)
	}
	got, _ = RecentApprovalDecisions(entries, 20)
	if len(got) != 2 || got[0].Seq != 2 || got[1].Seq != 4 {
		t.Fatalf("RecentApprovalDecisions = %+v, want seq 2 then 4 (chronological)", got)
	}
}
