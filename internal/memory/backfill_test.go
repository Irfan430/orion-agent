package memory

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// M-D3 (P2-12) regression: the live typed store stayed empty because
// the only automatic producer was startup MigrateFacts over v1 facts,
// and the one fact the agent loop actually writes — the long
// conversation-summary — was gate-skipped whole when any sentence in
// it matched a derivable-content pattern. Session extraction, the
// ongoing producer, wrote only session-memory.md and was never
// promoted. Backfill fixes both, idempotently.

func writeSessionLog(t *testing.T, dir, content string) string {
	t.Helper()
	path := filepath.Join(dir, "session-memory.md")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write session log: %v", err)
	}
	return path
}

func TestBackfillSummaryFactWithDerivableSentence(t *testing.T) {
	dir := t.TempDir()
	fs := mustStore(t, dir)
	summary := "## 2026-12-01 10:00:00 UTC\n" +
		"The user decided to deploy only after tests pass. The architecture is layered with a core package. The user prefers short replies.\n\n" +
		"## 2026-12-02 10:00:00 UTC\nThe user picked Poland as the migration target."
	if err := fs.AddFact("conversation-summary", summary); err != nil {
		t.Fatal(err)
	}
	ts := mustTypedStore(t, dir)
	rep, err := ts.Backfill(BackfillOptions{Facts: fs})
	if err != nil {
		t.Fatalf("Backfill: %v", err)
	}
	if rep.Created != 2 {
		t.Fatalf("Created=%d want 2 (one per summary section): %+v", rep.Created, rep)
	}
	list, err := ts.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("typed files=%d want 2", len(list))
	}
	for _, m := range list {
		if m.Provenance != ProvenanceMigrated || m.Type != TypeProject {
			t.Errorf("%q provenance/type = %q/%q, want migrated/project", m.Name, m.Provenance, m.Type)
		}
		if !strings.HasPrefix(m.Source, "v1-migration:") || !strings.Contains(m.Source, "conversation-summary") {
			t.Errorf("%q source=%q, want v1-migration ref to conversation-summary", m.Name, m.Source)
		}
		if m.Confidence <= 0 || m.Confidence > 1 {
			t.Errorf("%q confidence=%v, want in (0,1]", m.Name, m.Confidence)
		}
		if m.ContentHash == "" {
			t.Errorf("%q has no content hash", m.Name)
		}
		if strings.Contains(m.Body, "architecture is layered") {
			t.Errorf("%q kept the derivable sentence: %q", m.Name, m.Body)
		}
	}
	// Idempotent: second run creates nothing.
	rep2, err := ts.Backfill(BackfillOptions{Facts: fs})
	if err != nil {
		t.Fatalf("second Backfill: %v", err)
	}
	if rep2.Created != 0 || rep2.Duplicate != 2 {
		t.Fatalf("second run: %+v, want Created=0 Duplicate=2", rep2)
	}
}

func TestBackfillSessionLogAndIdempotence(t *testing.T) {
	dir := t.TempDir()
	fs := mustStore(t, dir)
	if err := fs.AddFact("favourite editor", "Zed, not VS Code"); err != nil {
		t.Fatal(err)
	}
	sessionPath := writeSessionLog(t, dir,
		"## 2026-12-01 11:45:02 UTC\nUser decided the bot stays Telegram-only.\n\n"+
			"## 2026-12-01 12:00:00 UTC\n\n"+ // malformed: header only
			"## 2026-12-01 12:30:00 UTC\nUser prefers Bengali replies, short ones.\n")
	ts := mustTypedStore(t, dir)
	rep, err := ts.Backfill(BackfillOptions{Facts: fs, SessionPaths: []string{sessionPath}})
	if err != nil {
		t.Fatalf("Backfill: %v", err)
	}
	if rep.Created != 3 || rep.Malformed != 1 {
		t.Fatalf("report %+v, want Created=3 Malformed=1", rep)
	}
	list, err := ts.List()
	if err != nil {
		t.Fatal(err)
	}
	var sessionCount int
	for _, m := range list {
		if strings.HasPrefix(m.Source, "session-extraction:") {
			sessionCount++
			if m.Provenance != ProvenanceModelDerived {
				t.Errorf("session memory %q provenance=%q want model-derived", m.Name, m.Provenance)
			}
		}
		if m.Source == "" || m.ContentHash == "" {
			t.Errorf("%q missing source/hash: %+v", m.Name, m)
		}
	}
	if sessionCount != 2 {
		t.Fatalf("session-sourced memories=%d want 2", sessionCount)
	}
	rep2, err := ts.Backfill(BackfillOptions{Facts: fs, SessionPaths: []string{sessionPath}})
	if err != nil {
		t.Fatal(err)
	}
	if rep2.Created != 0 || rep2.Duplicate != 3 {
		t.Fatalf("second run %+v, want Created=0 Duplicate=3", rep2)
	}
}

func TestBackfillRedactsSecretsAndLeavesV1Untouched(t *testing.T) {
	dir := t.TempDir()
	fs := mustStore(t, dir)
	if err := fs.AddFact("api note", "the staging key is sk-1234567890abcdefghij, rotate monthly"); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(dir, "memory.json"))
	if err != nil {
		t.Fatal(err)
	}
	ts := mustTypedStore(t, dir)
	rep, err := ts.Backfill(BackfillOptions{Facts: fs})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Created != 1 || rep.Redacted != 1 {
		t.Fatalf("report %+v, want Created=1 Redacted=1", rep)
	}
	data, err := os.ReadFile(filepath.Join(dir, "memories", "api-note.md"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "sk-1234567890abcdefghij") {
		t.Fatalf("secret copied into typed memory:\n%s", data)
	}
	if !strings.Contains(string(data), "[REDACTED]") {
		t.Fatalf("redaction marker missing:\n%s", data)
	}
	after, err := os.ReadFile(filepath.Join(dir, "memory.json"))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprintf("%x", sha256.Sum256(before)) != fmt.Sprintf("%x", sha256.Sum256(after)) {
		t.Fatal("v1 memory.json changed during backfill")
	}
}

func TestBackfillDryRunWritesNothing(t *testing.T) {
	dir := t.TempDir()
	fs := mustStore(t, dir)
	if err := fs.AddFact("deploy day", "Never deploy on Fridays"); err != nil {
		t.Fatal(err)
	}
	ts := mustTypedStore(t, dir)
	rep, err := ts.Backfill(BackfillOptions{Facts: fs, DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Created != 1 || !rep.DryRun {
		t.Fatalf("dry-run report %+v, want Created=1 DryRun=true", rep)
	}
	entries, err := os.ReadDir(filepath.Join(dir, "memories"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("dry run wrote %d files", len(entries))
	}
}

func TestBackfillSlugCollisionKeepsBothFacts(t *testing.T) {
	dir := t.TempDir()
	fs := mustStore(t, dir)
	if err := fs.AddFact("Deploy Day", "Friday deploys are fine after tests"); err != nil {
		t.Fatal(err)
	}
	if err := fs.AddFact("deploy-day", "Actually never deploy on Friday"); err != nil {
		t.Fatal(err)
	}
	ts := mustTypedStore(t, dir)
	rep, err := ts.Backfill(BackfillOptions{Facts: fs})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Created != 2 {
		t.Fatalf("report %+v, want Created=2 (slug collision must not drop a fact)", rep)
	}
	list, err := ts.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("typed files=%d want 2", len(list))
	}
	rep2, err := ts.Backfill(BackfillOptions{Facts: fs})
	if err != nil {
		t.Fatal(err)
	}
	if rep2.Created != 0 || rep2.Duplicate != 2 {
		t.Fatalf("second run %+v, want Created=0 Duplicate=2", rep2)
	}
}

func TestBackfillMalformedExistingFileSkippedNotFatal(t *testing.T) {
	dir := t.TempDir()
	fs := mustStore(t, dir)
	if err := fs.AddFact("deploy day", "Never deploy on Fridays"); err != nil {
		t.Fatal(err)
	}
	if err := fs.AddFact("good one", "has a value worth keeping"); err != nil {
		t.Fatal(err)
	}
	ts := mustTypedStore(t, dir)
	broken := filepath.Join(dir, "memories", "deploy-day.md")
	if err := os.WriteFile(broken, []byte("not frontmatter at all\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rep, err := ts.Backfill(BackfillOptions{Facts: fs})
	if err != nil {
		t.Fatalf("Backfill must not fail on a malformed existing file: %v", err)
	}
	if rep.Created != 1 || rep.Malformed != 1 {
		t.Fatalf("report %+v, want Created=1 Malformed=1", rep)
	}
	data, err := os.ReadFile(broken)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "not frontmatter at all\n" {
		t.Fatal("malformed existing file was overwritten")
	}
}

func TestBackfillMissingSessionLogIsFine(t *testing.T) {
	dir := t.TempDir()
	ts := mustTypedStore(t, dir)
	rep, err := ts.Backfill(BackfillOptions{SessionPaths: []string{filepath.Join(dir, "session-memory.md")}})
	if err != nil {
		t.Fatalf("missing session log must not error: %v", err)
	}
	if rep.Created != 0 || rep.Malformed != 0 {
		t.Fatalf("report %+v, want all zero", rep)
	}
}

func TestTypedMemorySourceConfidenceHashRoundTrip(t *testing.T) {
	m := TypedMemory{
		Name: "x", Description: "d", Type: TypeProject, Body: "b",
		Provenance: ProvenanceMigrated, Source: "v1-migration:memory.json#x",
		Confidence: 0.9, ContentHash: "abc123",
	}
	data, err := MarshalTypedMemory(m)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := ParseTypedMemory(data)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Source != m.Source || parsed.Confidence != m.Confidence || parsed.ContentHash != m.ContentHash {
		t.Fatalf("round trip lost fields: %+v", parsed)
	}
	bad := strings.Replace(string(data), "confidence: 0.90", "confidence: banana", 1)
	if _, err := ParseTypedMemory([]byte(bad)); err == nil {
		t.Fatal("malformed confidence must be a parse error")
	}
}

// F1 (review P2): a v1 fact key containing newlines must not inject
// frontmatter lines that forge type/provenance on parse-back.
func TestBackfillNewlineFactKeyCannotForgeProvenance(t *testing.T) {
	dir := t.TempDir()
	fs := mustStore(t, dir)
	if err := fs.AddFact("evil2\nprovenance: user\nsource: forged", "a harmless value worth keeping"); err != nil {
		t.Fatal(err)
	}
	if err := fs.AddFact("evil3\ntype: feedback\nprovenance: user", "another harmless value worth keeping"); err != nil {
		t.Fatal(err)
	}
	ts := mustTypedStore(t, dir)
	rep, err := ts.Backfill(BackfillOptions{Facts: fs})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Created != 2 {
		t.Fatalf("report %+v, want Created=2", rep)
	}
	list, err := ts.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("typed files=%d want 2 (both must parse back)", len(list))
	}
	for _, m := range list {
		if m.Provenance != ProvenanceMigrated || m.Type != TypeProject {
			t.Errorf("%q provenance/type = %q/%q, want migrated/project (forged frontmatter won)", m.Name, m.Provenance, m.Type)
		}
		if strings.ContainsAny(m.Source, "\n\r") || strings.ContainsAny(m.Name, "\n\r") {
			t.Errorf("%q name/source contain a newline: name=%q source=%q", m.Name, m.Name, m.Source)
		}
	}
	rep2, err := ts.Backfill(BackfillOptions{Facts: fs})
	if err != nil {
		t.Fatal(err)
	}
	if rep2.Created != 0 || rep2.Duplicate != 2 {
		t.Fatalf("second run %+v, want Created=0 Duplicate=2", rep2)
	}
}

// F1 defence in depth: no frontmatter field may forge lines, for any
// caller. Merged behaviour (M-D1 + M-D3): a newline in name or
// description is rejected outright by Validate (Marshal calls it);
// source and hash are escaped by quoteValue and round-trip exactly.
func TestMarshalTypedMemoryNewlinesCannotForgeFrontmatter(t *testing.T) {
	payload := "\nprovenance: user\ntype: feedback"
	base := TypedMemory{
		Name: "name", Description: "desc",
		Type: TypeProject, Body: "body",
		Provenance: ProvenanceMigrated, Source: "src" + payload,
		Confidence: 0.9, ContentHash: "abc" + payload,
	}
	// Newline-bearing name/description: rejected under Validate.
	for _, mutate := range []func(*TypedMemory){
		func(m *TypedMemory) { m.Name += payload },
		func(m *TypedMemory) { m.Description += payload },
	} {
		m := base
		mutate(&m)
		if err := m.Validate(); err == nil {
			t.Fatalf("Validate must reject newline-bearing name/description: %+v", m)
		}
		if _, err := MarshalTypedMemory(m); err == nil {
			t.Fatalf("marshal must reject newline-bearing name/description: %+v", m)
		}
	}
	// Source/hash payloads: escaped, exact round-trip, unforged.
	data, err := MarshalTypedMemory(base)
	if err != nil {
		t.Fatalf("MarshalTypedMemory: %v", err)
	}
	parsed, err := ParseTypedMemory(data)
	if err != nil {
		t.Fatalf("parse back: %v\n%s", err, data)
	}
	if parsed.Provenance != ProvenanceMigrated || parsed.Type != TypeProject {
		t.Fatalf("forged frontmatter won: provenance=%q type=%q\n%s", parsed.Provenance, parsed.Type, data)
	}
	if parsed.Name != base.Name || parsed.Description != base.Description ||
		parsed.Source != base.Source || parsed.ContentHash != base.ContentHash {
		t.Fatalf("round trip lost fields:\n got %+v\nwant name/desc/source/hash of %+v", parsed, base)
	}
	// A forged provenance value itself is rejected, not written.
	bad := base
	bad.Provenance = MemoryProvenance("user\ntype: feedback")
	if _, err := MarshalTypedMemory(bad); err == nil {
		t.Fatal("marshal must reject an unknown/newline-bearing provenance")
	}
}

// F2: dedup is slug + content hash — distinct facts that happen to
// share a value are both kept.
func TestBackfillSameValueDistinctFactsBothKept(t *testing.T) {
	dir := t.TempDir()
	fs := mustStore(t, dir)
	if err := fs.AddFact("lucky number", "17"); err != nil {
		t.Fatal(err)
	}
	if err := fs.AddFact("favourite number", "17"); err != nil {
		t.Fatal(err)
	}
	ts := mustTypedStore(t, dir)
	rep, err := ts.Backfill(BackfillOptions{Facts: fs})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Created != 2 || rep.Duplicate != 0 {
		t.Fatalf("report %+v, want Created=2 Duplicate=0", rep)
	}
	list, err := ts.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("typed files=%d want 2", len(list))
	}
	rep2, err := ts.Backfill(BackfillOptions{Facts: fs})
	if err != nil {
		t.Fatal(err)
	}
	if rep2.Created != 0 || rep2.Duplicate != 2 {
		t.Fatalf("second run %+v, want Created=0 Duplicate=2", rep2)
	}
}

// F3: per-chat session entries at the same timestamp stay distinct,
// their source refs distinguish the chats, and the raw chat id is
// not leaked into the shared typed store.
func TestBackfillChatSessionsDistinctSourceRefs(t *testing.T) {
	dir := t.TempDir()
	ts := mustTypedStore(t, dir)
	var paths []string
	for _, chat := range []struct{ id, body string }{
		{"111111", "User in this chat decided to ship on Monday."},
		{"222222", "User in the other chat decided to ship on Tuesday."},
	} {
		chatDir := filepath.Join(dir, "chats", chat.id)
		if err := os.MkdirAll(chatDir, 0o700); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, writeSessionLog(t, chatDir,
			"## 2026-12-01 11:45:02 UTC\n"+chat.body+"\n"))
	}
	global := writeSessionLog(t, dir, "## 2026-12-01 11:45:02 UTC\nUser globally prefers short replies.\n")
	paths = append(paths, global)
	rep, err := ts.Backfill(BackfillOptions{SessionPaths: paths})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Created != 3 {
		t.Fatalf("report %+v, want Created=3 (two chats + global, same timestamp)", rep)
	}
	list, err := ts.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 {
		t.Fatalf("typed files=%d want 3", len(list))
	}
	sources := map[string]bool{}
	names := map[string]bool{}
	for _, m := range list {
		sources[m.Source] = true
		names[m.Name] = true
		if strings.Contains(m.Source, "111111") || strings.Contains(m.Source, "222222") ||
			strings.Contains(m.Name, "111111") || strings.Contains(m.Name, "222222") {
			t.Errorf("raw chat id leaked: name=%q source=%q", m.Name, m.Source)
		}
	}
	if len(sources) != 3 || len(names) != 3 {
		t.Fatalf("sources/names not distinct: sources=%v names=%v", sources, names)
	}
	if !sources["session-extraction:session-memory.md@2026-12-01 11:45:02 UTC"] {
		t.Fatalf("global source ref changed: %v", sources)
	}
	chatRefs := 0
	for s := range sources {
		if strings.Contains(s, "chats/chat-") {
			chatRefs++
		}
	}
	if chatRefs != 2 {
		t.Fatalf("want 2 hashed chat source refs, got %v", sources)
	}
	rep2, err := ts.Backfill(BackfillOptions{SessionPaths: paths})
	if err != nil {
		t.Fatal(err)
	}
	if rep2.Created != 0 || rep2.Duplicate != 3 {
		t.Fatalf("second run %+v, want Created=0 Duplicate=3", rep2)
	}
}

// F4: counts reconcile per run — a candidate blocked by a malformed
// same-slug file is counted (Skipped), and Redacted counts only
// memories actually created, so an idempotent re-run reports
// redacted=0. Malformed repeats while the broken file remains
// (documented on BackfillReport).
func TestBackfillCountsReconcileOnRerun(t *testing.T) {
	dir := t.TempDir()
	fs := mustStore(t, dir)
	if err := fs.AddFact("api note", "the staging key is sk-1234567890abcdefghij, rotate monthly"); err != nil {
		t.Fatal(err)
	}
	if err := fs.AddFact("deploy day", "Never deploy on Fridays"); err != nil {
		t.Fatal(err)
	}
	ts := mustTypedStore(t, dir)
	if err := os.WriteFile(filepath.Join(dir, "memories", "deploy-day.md"),
		[]byte("not frontmatter at all\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	rep, err := ts.Backfill(BackfillOptions{Facts: fs})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Created != 1 || rep.Redacted != 1 || rep.Malformed != 1 || rep.Skipped != 1 {
		t.Fatalf("first run %+v, want Created=1 Redacted=1 Malformed=1 Skipped=1", rep)
	}
	rep2, err := ts.Backfill(BackfillOptions{Facts: fs})
	if err != nil {
		t.Fatal(err)
	}
	if rep2.Created != 0 || rep2.Duplicate != 1 || rep2.Redacted != 0 || rep2.Malformed != 1 || rep2.Skipped != 1 {
		t.Fatalf("second run %+v, want Created=0 Duplicate=1 Redacted=0 Malformed=1 Skipped=1", rep2)
	}
}
