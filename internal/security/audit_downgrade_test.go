package security

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// M-G5 fix round 1 (P1): legacy (v0, unkeyed) entries are a PREFIX
// only. An attacker with log-write access but no audit key must not
// be able to append or substitute forged v0 entries — the unkeyed
// hash is recomputable by anyone — and have verification (read-only
// or the daemon's own) accept them. Likewise, once a key exists a
// non-empty log with no signed head is tamper-shaped (head deleted)
// and must fail, not degrade to chain-only.

// forgeLegacyEntry builds a v0 entry chaining from prevHash, exactly
// as an attacker without the key would.
func forgeLegacyEntry(seq int, prevHash, action, detail string) Entry {
	e := Entry{
		Seq: seq, Timestamp: time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC),
		Actor: "system", Action: action, Detail: detail, PrevHash: prevHash,
	}
	e.Hash = computeHash(e.PrevHash, e.Seq, e.Timestamp, e.Actor, e.Action, e.Detail)
	return e
}

func marshalEntry(t *testing.T, e Entry) string {
	t.Helper()
	line, err := json.Marshal(e)
	if err != nil {
		t.Fatalf("Marshal entry: %v", err)
	}
	return string(line)
}

func tipEntry(t *testing.T, path string) Entry {
	t.Helper()
	lines := readLines(t, path)
	var e Entry
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &e); err != nil {
		t.Fatalf("Unmarshal tip: %v", err)
	}
	return e
}

// A forged v0 approval_decision appended after an intact v2 tip
// (head present and matching the real tip) must fail verification,
// must not be listed, and the daemon must refuse to open/append
// over it (which would launder it under a fresh head).
func TestAuditVerifyRejectsForgedLegacyAppend(t *testing.T) {
	path := buildVerifyLog(t, 3)
	tip := tipEntry(t, path)
	forged := forgeLegacyEntry(4, tip.Hash, ApprovalDecisionAction,
		FormatApprovalDecisionDetail("shell_exec", "approved", "prompt", 4242))
	lines := append(readLines(t, path), marshalEntry(t, forged))
	writeLines(t, path, lines)

	entries, rep, err := ReadVerifiedAuditEntries(path)
	if err != nil {
		t.Fatalf("ReadVerifiedAuditEntries error = %v, want a failed report", err)
	}
	if rep.OK {
		t.Fatalf("forged legacy append verified OK: %+v", rep)
	}
	if entries != nil {
		t.Fatalf("entries from a failed verification must be nil, got %d", len(entries))
	}
	if rep.FirstBadLine != 4 || rep.FirstBadSeq != 4 {
		t.Fatalf("first bad = line %d seq %d, want 4/4 (%+v)", rep.FirstBadLine, rep.FirstBadSeq, rep)
	}
	if !strings.Contains(rep.Reason, "legacy") {
		t.Fatalf("Reason = %q, want it to name the legacy downgrade", rep.Reason)
	}
	if !rep.HeadPresent {
		t.Fatal("HeadPresent = false, but the head file exists (P2-1)")
	}
	// The daemon path applies the same rule: opening must refuse
	// rather than advance the head over the forged entry.
	if _, err := NewAuditLog(path); err == nil {
		t.Fatal("NewAuditLog over a forged legacy append = nil, want refusal")
	}
}

// Tail downgrade with a lagging head: the head checkpoint is behind
// the tip (crash between log fsync and head update), and the
// attacker replaces everything after the head with forged v0
// entries. Legacy entries past the head seq are never legitimate —
// a real append past the head is always v2.
func TestAuditVerifyRejectsTailDowngradeLaggingHead(t *testing.T) {
	// Legacy prefix entry, then v2 appends; head rewound to seq 1
	// to simulate the lagging checkpoint.
	dir := filepath.Join(t.TempDir(), "data")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "audit.jsonl")
	legacy := forgeLegacyEntry(1, "", "agent_run", "legacy prefix")
	writeLines(t, path, []string{marshalEntry(t, legacy)})
	al, err := NewAuditLog(path)
	if err != nil {
		t.Fatalf("NewAuditLog: %v", err)
	}
	for i := 0; i < 2; i++ {
		if _, err := al.Append("user", "agent_run", "v2 entry"); err != nil {
			t.Fatalf("Append: %v", err)
		}
	}
	if err := writeHead(path+".head", al.key, 1, legacy.Hash); err != nil {
		t.Fatalf("rewind head: %v", err)
	}
	// Sanity: the intact log with a lagging head verifies.
	if rep, err := VerifyAuditLogReadOnly(path); err != nil || !rep.OK {
		t.Fatalf("intact log with lagging head: rep=%+v err=%v, want OK", rep, err)
	}
	// Attacker replaces the v2 tail with forged v0 entries.
	f2 := forgeLegacyEntry(2, legacy.Hash, ApprovalDecisionAction,
		FormatApprovalDecisionDetail("shell_exec", "approved", "prompt", 4242))
	f3 := forgeLegacyEntry(3, f2.Hash, "agent_run", "forged")
	writeLines(t, path, []string{marshalEntry(t, legacy), marshalEntry(t, f2), marshalEntry(t, f3)})

	rep, err := VerifyAuditLogReadOnly(path)
	if err != nil {
		t.Fatalf("VerifyAuditLogReadOnly error = %v, want a failed report", err)
	}
	if rep.OK {
		t.Fatalf("tail downgrade behind a lagging head verified OK: %+v", rep)
	}
	if rep.FirstBadSeq != 2 {
		t.Fatalf("FirstBadSeq = %d, want 2 (first legacy entry past the head)", rep.FirstBadSeq)
	}
	if _, err := NewAuditLog(path); err == nil {
		t.Fatal("NewAuditLog over a tail downgrade = nil, want refusal")
	}
}

// Full downgrade: every entry rewritten as forged v0 and the head
// deleted, key still present. A keyed install always writes a head
// for a non-empty log, so key + entries + no head is tamper-shaped
// and must fail — for the read-only verifier and at daemon open.
func TestAuditVerifyRejectsFullDowngradeHeadDeleted(t *testing.T) {
	path := buildVerifyLog(t, 3)
	f1 := forgeLegacyEntry(1, "", "agent_run", "forged")
	f2 := forgeLegacyEntry(2, f1.Hash, ApprovalDecisionAction,
		FormatApprovalDecisionDetail("shell_exec", "approved", "prompt", 4242))
	f3 := forgeLegacyEntry(3, f2.Hash, "agent_run", "forged")
	writeLines(t, path, []string{marshalEntry(t, f1), marshalEntry(t, f2), marshalEntry(t, f3)})
	if err := os.Remove(path + ".head"); err != nil {
		t.Fatal(err)
	}

	rep, err := VerifyAuditLogReadOnly(path)
	if err != nil {
		t.Fatalf("VerifyAuditLogReadOnly error = %v, want a failed report", err)
	}
	if rep.OK {
		t.Fatalf("full downgrade with head deleted verified OK: %+v", rep)
	}
	if !strings.Contains(rep.Reason, "head") {
		t.Fatalf("Reason = %q, want it to name the missing head", rep.Reason)
	}
	if rep.HeadPresent {
		t.Fatal("HeadPresent = true, but the head file was deleted")
	}
	if _, err := NewAuditLog(path); err == nil {
		t.Fatal("NewAuditLog over a full downgrade = nil, want refusal")
	}
}

// The legitimate shapes must stay valid: a legacy prefix followed
// by v2 entries under a signed head (the live log's shape), and a
// pure-legacy log with no key and no head (never opened by a v2
// build — the documented caveat path).
func TestAuditVerifyLegacyPrefixIntact(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "audit.jsonl")
	legacy := forgeLegacyEntry(1, "", "agent_run", "legacy prefix")
	writeLines(t, path, []string{marshalEntry(t, legacy)})

	// Pure legacy, no key, no head: caveat path verifies OK.
	rep, err := VerifyAuditLogReadOnly(path)
	if err != nil || !rep.OK {
		t.Fatalf("pure-legacy log: rep=%+v err=%v, want OK", rep, err)
	}
	if rep.LegacyEntries != 1 || rep.HMACEntries != 0 || rep.HeadPresent {
		t.Fatalf("pure-legacy report = %+v, want 1 legacy / 0 hmac / no head", rep)
	}

	// First v2 open creates the key, writes the head over the
	// legacy prefix, and appends v2 entries: mixed chain verifies
	// read-only and through the daemon path.
	al, err := NewAuditLog(path)
	if err != nil {
		t.Fatalf("NewAuditLog on legacy log: %v", err)
	}
	for i := 0; i < 3; i++ {
		if _, err := al.Append("user", "agent_run", "v2 entry"); err != nil {
			t.Fatalf("Append: %v", err)
		}
	}
	rep, err = VerifyAuditLogReadOnly(path)
	if err != nil || !rep.OK {
		t.Fatalf("legacy-prefix + v2 log: rep=%+v err=%v, want OK", rep, err)
	}
	if rep.LegacyEntries != 1 || rep.HMACEntries != 3 || !rep.HeadPresent || rep.HeadSeq != 4 {
		t.Fatalf("mixed report = %+v, want 1 legacy / 3 hmac / head seq 4", rep)
	}
	if err := al.Verify(); err != nil {
		t.Fatalf("daemon Verify on mixed log: %v", err)
	}
	if _, err := NewAuditLog(path); err != nil {
		t.Fatalf("daemon reopen of mixed log: %v", err)
	}
}

// M-G5 fix round 2 (P2): Append must not launder a truncation that
// happened ahead of this handle's tip. Handle A last verified seq 2;
// a second writer B appends seq 3-4 (signed head seq 4); an attacker
// truncates the log back to seq 2. A's own tip is still present, so
// the round-1 guard passes — but the authentic head (seq 4) proves
// entries are missing. A's next append must refuse: appending seq 3
// would regress the head 4 -> 3 and flip verification back to OK,
// destroying the truncation evidence.
func TestAuditAppendRefusesTruncationAheadOfHandleTip(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	path := filepath.Join(dir, "audit.jsonl")
	a, err := NewAuditLog(path)
	if err != nil {
		t.Fatalf("NewAuditLog A: %v", err)
	}
	for i := 0; i < 2; i++ {
		if _, err := a.Append("user", "agent_run", "a entry"); err != nil {
			t.Fatalf("A Append %d: %v", i, err)
		}
	}
	b, err := NewAuditLog(path)
	if err != nil {
		t.Fatalf("NewAuditLog B: %v", err)
	}
	for i := 0; i < 2; i++ {
		if _, err := b.Append("user", "agent_run", "b entry"); err != nil {
			t.Fatalf("B Append %d: %v", i, err)
		}
	}
	// Attacker truncates B's entries; the head still records seq 4.
	writeLines(t, path, readLines(t, path)[:2])
	if rep, err := VerifyAuditLogReadOnly(path); err != nil || rep.OK {
		t.Fatalf("truncated log: rep=%+v err=%v, want verification failure", rep, err)
	}

	if _, err := a.Append("user", "agent_run", "laundering append"); err == nil {
		t.Fatal("A Append over a log truncated ahead of its tip = nil, want refusal (append would regress the head and launder the truncation)")
	}
	// Nothing landed and the evidence is intact: log still ends at
	// seq 2, head still records seq 4, verification still fails.
	if lines := readLines(t, path); len(lines) != 2 {
		t.Fatalf("log has %d lines after refused append, want 2", len(lines))
	}
	head, ok, err := readHead(path+".head", a.key)
	if err != nil || !ok || head.Seq != 4 {
		t.Fatalf("head after refused append = %+v ok=%v err=%v, want authentic seq 4", head, ok, err)
	}
	if rep, err := VerifyAuditLogReadOnly(path); err != nil || rep.OK {
		t.Fatalf("log after refused append: rep=%+v err=%v, want verification still failing", rep, err)
	}
}

// Same guard, hash-mismatch shape: the log reaches the head's seq
// but the entry there is not the one the head records (log replaced
// by a divergent chain — e.g. a restored fork — that still verifies
// entry by entry). A handle whose tip is a prefix of the fork must
// refuse to append over it and head-cover the divergence.
func TestAuditAppendRefusesHeadHashMismatch(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	path := filepath.Join(dir, "audit.jsonl")
	a, err := NewAuditLog(path)
	if err != nil {
		t.Fatalf("NewAuditLog A: %v", err)
	}
	for i := 0; i < 2; i++ {
		if _, err := a.Append("user", "agent_run", "a entry"); err != nil {
			t.Fatalf("A Append %d: %v", i, err)
		}
	}
	b, err := NewAuditLog(path)
	if err != nil {
		t.Fatalf("NewAuditLog B: %v", err)
	}
	for i := 0; i < 2; i++ {
		if _, err := b.Append("user", "agent_run", "b entry"); err != nil {
			t.Fatalf("B Append %d: %v", i, err)
		}
	}
	// Divergent tail from seq 2, valid v2 chain (built with the key
	// here only to construct a chain that verifies entry by entry;
	// the head still records B's seq-4 hash).
	lines := readLines(t, path)[:2]
	var seq2 Entry
	if err := json.Unmarshal([]byte(lines[1]), &seq2); err != nil {
		t.Fatalf("Unmarshal seq2: %v", err)
	}
	prevHash := seq2.Hash
	for seq := 3; seq <= 4; seq++ {
		e := Entry{
			Seq: seq, Timestamp: time.Date(2026, 12, 12, 0, 0, seq, 0, time.UTC),
			Actor: "user", Action: "agent_run", Detail: "fork entry",
			PrevHash: prevHash, Version: auditVersionHMAC,
		}
		e.Hash = computeHashHMAC(a.key, e.PrevHash, e.Seq, e.Timestamp, e.Actor, e.Action, e.Detail)
		lines = append(lines, marshalEntry(t, e))
		prevHash = e.Hash
	}
	writeLines(t, path, lines)
	if rep, err := VerifyAuditLogReadOnly(path); err != nil || rep.OK {
		t.Fatalf("divergent log: rep=%+v err=%v, want verification failure", rep, err)
	}

	if _, err := a.Append("user", "agent_run", "laundering append"); err == nil {
		t.Fatal("A Append over a log contradicting the signed head hash = nil, want refusal")
	}
	if lines := readLines(t, path); len(lines) != 4 {
		t.Fatalf("log has %d lines after refused append, want 4", len(lines))
	}
	head, ok, err := readHead(path+".head", a.key)
	if err != nil || !ok || head.Seq != 4 || head.Hash == prevHash {
		t.Fatalf("head after refused append = %+v ok=%v err=%v, want authentic seq 4 with B's hash", head, ok, err)
	}
	if rep, err := VerifyAuditLogReadOnly(path); err != nil || rep.OK {
		t.Fatalf("log after refused append: rep=%+v err=%v, want verification still failing", rep, err)
	}
}
