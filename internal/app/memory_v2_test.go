// Integration tests for Memory v2 wiring: the typed-store adapter
// (core's recall v2 source), the App-level typed-memory helpers, and
// the /compress variant that draws on session memory.
package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/irfan/orion/internal/memory"
	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/review"
)

func mustTypedStoreForApp(t *testing.T, dir string) *memory.TypedStore {
	t.Helper()
	s, err := memory.NewTypedStore(dir)
	if err != nil {
		t.Fatalf("NewTypedStore(%q): %v", dir, err)
	}
	return s
}

func TestTypedStoreAdapterFiltersStale(t *testing.T) {
	dir := t.TempDir()
	ts := mustTypedStoreForApp(t, dir)
	live := memory.TypedMemory{
		Name:        "Favourite number",
		Description: "The user's favourite number is 17",
		Type:        memory.TypeProject,
		Body:        "Favourite number is 17.",
	}
	stale := memory.TypedMemory{
		Name:        "Old deploy path",
		Description: "Deploy via the old script",
		Type:        memory.TypeProject,
		Body:        "Run `scripts/deploy.sh` to deploy.",
	}
	if err := ts.Save(live); err != nil {
		t.Fatalf("Save live: %v", err)
	}
	if err := ts.Save(stale); err != nil {
		t.Fatalf("Save stale: %v", err)
	}
	if err := ts.MarkStale("Old deploy path"); err != nil {
		t.Fatalf("MarkStale: %v", err)
	}
	ad := newTypedStoreAdapter(ts)
	listed, err := ad.ListTypedMemories()
	if err != nil {
		t.Fatalf("ListTypedMemories: %v", err)
	}
	if len(listed) != 1 || listed[0].Name != "Favourite number" {
		t.Fatalf("ListTypedMemories: got %+v, want only the live memory", listed)
	}
	if listed[0].Type != "project" {
		t.Fatalf("Type conversion: got %q want %q", listed[0].Type, "project")
	}
	got, err := ad.LoadTypedMemory("Favourite number")
	if err != nil {
		t.Fatalf("LoadTypedMemory: %v", err)
	}
	if got.Body != "Favourite number is 17." {
		t.Fatalf("LoadTypedMemory body: %q", got.Body)
	}
	if _, err := ad.LoadTypedMemory("No such memory"); err == nil {
		t.Fatalf("LoadTypedMemory missing: no error")
	}
	// The persistent stale marker goes through the adapter too.
	if err := ad.MarkTypedMemoryStale("Favourite number"); err != nil {
		t.Fatalf("MarkTypedMemoryStale: %v", err)
	}
	after, found, err := ts.Load("Favourite number")
	if err != nil || !found || !after.Stale {
		t.Fatalf("stale not persisted: found=%v stale=%v err=%v", found, after.Stale, err)
	}
	listed, err = ad.ListTypedMemories()
	if err != nil {
		t.Fatalf("ListTypedMemories after mark: %v", err)
	}
	if len(listed) != 0 {
		t.Fatalf("ListTypedMemories after mark: got %d, want 0", len(listed))
	}
}

func TestAppTypedMemoryHelpers(t *testing.T) {
	a := testApp(t)
	// Unwired App degrades gracefully: empty listing, "" session
	// memory, and a clear error on forget.
	if got, err := a.TypedMemories(); err != nil || len(got) != 0 {
		t.Fatalf("unwired TypedMemories: %v, %v", got, err)
	}
	if _, err := a.ForgetTypedMemory("x"); err == nil {
		t.Fatalf("unwired ForgetTypedMemory: no error")
	}
	if got, err := a.SessionMemoryText(context.Background()); err != nil || got != "" {
		t.Fatalf("unwired SessionMemoryText: %q, %v", got, err)
	}
	// Wire the store + session log directly (same package).
	dir := a.Config.DataDir
	a.typedStore = mustTypedStoreForApp(t, dir)
	slog, err := memory.NewSessionLog(dir)
	if err != nil {
		t.Fatalf("NewSessionLog: %v", err)
	}
	a.sessionLog = slog
	if err := a.typedStore.Save(memory.TypedMemory{
		Name:        "Favourite number",
		Description: "The user's favourite number is 17",
		Type:        memory.TypeProject,
		Body:        "Favourite number is 17.",
	}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	listed, err := a.TypedMemories()
	if err != nil || len(listed) != 1 || listed[0].Name != "Favourite number" {
		t.Fatalf("TypedMemories: %+v, %v", listed, err)
	}
	if err := slog.Append("Decision: use DeepSeek as the default provider."); err != nil {
		t.Fatalf("SessionLog Append: %v", err)
	}
	text, err := a.SessionMemoryText(context.Background())
	if err != nil || !strings.Contains(text, "DeepSeek") {
		t.Fatalf("SessionMemoryText: %q, %v", text, err)
	}
	name, err := a.ForgetTypedMemory("Favourite number")
	if err != nil || name != "Favourite number" {
		t.Fatalf("ForgetTypedMemory: %q, %v", name, err)
	}
	listed, err = a.TypedMemories()
	if err != nil || len(listed) != 0 {
		t.Fatalf("TypedMemories after forget: %+v, %v", listed, err)
	}
}

func TestCompressWithSessionMemory(t *testing.T) {
	a := testApp(t)
	ctx := context.Background()
	// The script provider's summary preserves the seeded turns
	// (project plan / build), so the /compress preservation
	// check (F-A7-P2-4) passes; the stub provider's "ok" shares
	// nothing with any history and is refused. The seeded turns
	// are varied for the same reason — one repeated phrase has
	// only two distinct content tokens to share.
	a.Provider = &compressScriptProvider{usage: model.Usage{}}
	// 12 messages so compression has something to drop (keep 10).
	for i := 0; i < 12; i++ {
		if err := a.Memory.AddMessage(model.Message{Role: "user", Content: compressFixtureMessages[i%len(compressFixtureMessages)]}); err != nil {
			t.Fatalf("AddMessage: %v", err)
		}
	}
	before, after, _, err := a.CompressWithSessionMemory(ctx, 10, "## 2026-11-13\nDecision: use DeepSeek as the default provider.")
	if err != nil {
		t.Fatalf("CompressWithSessionMemory: %v", err)
	}
	if before != 12 || after != 10 {
		t.Fatalf("CompressWithSessionMemory: before=%d after=%d, want 12/10", before, after)
	}
	fact, found, err := a.Memory.GetFact("conversation-summary")
	if err != nil || !found {
		t.Fatalf("summary fact: found=%v err=%v", found, err)
	}
	if !strings.Contains(fact.Value, "(Drew on session memory.)") {
		t.Fatalf("summary fact lacks the session-memory citation: %q", fact.Value)
	}
	// Plain Compress (empty session memory) has no citation.
	a2 := testApp(t)
	a2.Provider = &compressScriptProvider{usage: model.Usage{}}
	for i := 0; i < 12; i++ {
		if err := a2.Memory.AddMessage(model.Message{Role: "user", Content: compressFixtureMessages[i%len(compressFixtureMessages)]}); err != nil {
			t.Fatalf("AddMessage: %v", err)
		}
	}
	if _, _, _, err := a2.Compress(ctx, 10); err != nil {
		t.Fatalf("Compress: %v", err)
	}
	fact, found, err = a2.Memory.GetFact("conversation-summary")
	if err != nil || !found {
		t.Fatalf("plain summary fact: found=%v err=%v", found, err)
	}
	if strings.Contains(fact.Value, "session memory") {
		t.Fatalf("plain Compress cited session memory: %q", fact.Value)
	}
}

// M-D4 (P3-3): the mistake ledger is wired only under the same
// opt-in as the background-review loop (background_review.enabled,
// default OFF). Disabled: no recorder and no review directory is
// created. Enabled: the adapter records findings into the ledger
// and the second distinct source creates one pending proposal.
func TestWireMistakeLedgerOptIn(t *testing.T) {
	dir := t.TempDir()
	if rec := wireMistakeLedger(nil, dir, false); rec != nil {
		t.Fatalf("disabled wiring returned recorder %v, want nil", rec)
	}
	if _, err := os.Stat(filepath.Join(dir, "review")); !os.IsNotExist(err) {
		t.Fatalf("disabled wiring created the review dir (stat err = %v)", err)
	}
	rec := wireMistakeLedger(nil, dir, true)
	if rec == nil {
		t.Fatal("enabled wiring returned nil recorder")
	}
	rule := "Do not rely on memory \"deploy-notes\" without re-verifying its references (flag:--old-flag) against the current tree."
	if err := rec.RecordMistake("drift", "deploy-notes", rule, "Re-verify first.", "session:a"); err != nil {
		t.Fatal(err)
	}
	store, err := review.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if all, err := store.List(""); err != nil || len(all) != 0 {
		t.Fatalf("proposals after one source = %v (err %v), want none", all, err)
	}
	if err := rec.RecordMistake("drift", "deploy-notes", rule, "Re-verify first.", "session:b"); err != nil {
		t.Fatal(err)
	}
	all, err := store.List(review.StatusPending)
	if err != nil || len(all) != 1 {
		t.Fatalf("pending proposals after two distinct sources = %v (err %v), want 1", all, err)
	}
	if all[0].Source != review.ProposalSourceMistakeLedger || all[0].OccurrenceCount != 2 {
		t.Fatalf("proposal = %+v, want mistake-ledger proposal at count 2", all[0])
	}
}

// M-I3: a finding whose subject/rule matches the never-store list
// (e.g. an extracted user correction naming a secret) must be
// dropped at the adapter — never persisted in the ledger file,
// never proposed. The gate code itself is untouched (freeze line);
// this only calls it.
func TestMistakeAdapterNeverStoreGuard(t *testing.T) {
	dir := t.TempDir()
	rec := wireMistakeLedger(nil, dir, true)
	if rec == nil {
		t.Fatal("enabled wiring returned nil recorder")
	}
	subject := "use the wifi password sunshine42"
	rule := "The user has corrected this in multiple sessions: do not " + subject + "."
	for _, src := range []string{"session:a", "session:b"} {
		if err := rec.RecordMistake("user-correction", subject, rule, "Follow it.", src); err != nil {
			t.Fatalf("RecordMistake(%s): %v (guard drops silently, never breaks a turn)", src, err)
		}
	}
	store, err := review.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if all, err := store.List(""); err != nil || len(all) != 0 {
		t.Fatalf("proposals = %v (err %v), want none for a never-store finding", all, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "review", "mistake-ledger.json"))
	if err == nil && strings.Contains(string(data), "sunshine42") {
		t.Fatalf("ledger file persisted the secret: %s", data)
	}
}

// M-I3: when a finding crosses the threshold and creates a
// proposal, the adapter reports it through onProposed so the app
// can deliver an approve/deny card. Below threshold: no call.
func TestMistakeAdapterOnProposed(t *testing.T) {
	dir := t.TempDir()
	rec := wireMistakeLedger(nil, dir, true)
	if rec == nil {
		t.Fatal("enabled wiring returned nil recorder")
	}
	// Delivery is async (M-I3 fix 1 P2-7): RecordMistake must
	// not block the turn on the hook.
	gotCh := make(chan review.Proposal, 2)
	rec.setOnProposed(func(p review.Proposal) { gotCh <- p })
	rule := "Tool \"calculator\" has failed in multiple sessions; verify before retrying."
	if err := rec.RecordMistake("tool-failure", "calculator", rule, "Check first.", "session:a"); err != nil {
		t.Fatal(err)
	}
	select {
	case p := <-gotCh:
		t.Fatalf("onProposed below threshold = %+v, want none", p)
	default:
	}
	if err := rec.RecordMistake("tool-failure", "calculator", rule, "Check first.", "session:b"); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-gotCh:
		if got.Status != review.StatusPending || got.Source != review.ProposalSourceMistakeLedger {
			t.Fatalf("onProposed = %+v, want one pending mistake-ledger proposal", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("onProposed never fired after threshold crossing")
	}
}

// M-I3 regression: the exact core tool-failure wording for a real
// tool name must survive proposal validation (never-store field
// splices included) and actually propose.
func TestMistakeAdapterToolFailureWordingProposes(t *testing.T) {
	dir := t.TempDir()
	rec := wireMistakeLedger(nil, dir, true)
	if rec == nil {
		t.Fatal("enabled wiring returned nil recorder")
	}
	rule := "Tool \"web_fetch\" has failed in multiple sessions; verify its inputs and preconditions before retrying, and do not repeat the same failing call unchanged."
	how := "Before calling \"web_fetch\", check the arguments and environment it needs; after a failure, change something material or report the blocker instead of retrying identically."
	for _, src := range []string{"session:a", "session:b"} {
		if err := rec.RecordMistake("tool-failure", "the web_fetch tool", rule, how, src); err != nil {
			t.Fatalf("RecordMistake(%s): %v", src, err)
		}
	}
	store, err := review.NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	all, err := store.List(review.StatusPending)
	if err != nil || len(all) != 1 {
		t.Fatalf("pending = %v (err %v), want 1 tool-failure proposal", all, err)
	}
}
