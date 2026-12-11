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
