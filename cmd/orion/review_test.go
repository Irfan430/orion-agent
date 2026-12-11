package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/memory"
	"github.com/irfan/orion/internal/review"
)

// `orion review` (P2-10): owner-gated background-review proposals.
// run is opt-in (disabled config = no model call, clear message);
// list/apply/reject are provider-free.

func writeReviewConfig(t *testing.T, extra string) string {
	t.Helper()
	home := scratchHome(t)
	dataDir := filepath.Join(home, ".orion")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	cfgJSON := `{
  "default_provider": "ollama",
  "providers": {
    "ollama": {"name": "ollama", "api_key": "", "base_url": "http://127.0.0.1:11434/v1", "model": "test-model"}
  },
  ` + extra + `
  "telegram_token": "",
  "data_dir": "` + dataDir + `",
  "max_steps": 20,
  "timeout_seconds": 120,
  "sandbox": {"enabled": false}
}`
	if err := os.WriteFile(filepath.Join(dataDir, "config.json"), []byte(cfgJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	return dataDir
}

func TestReviewRunDisabledByDefault(t *testing.T) {
	writeReviewConfig(t, ``)
	out, _, err := captureOutput(func() error { return cmdReview(context.Background(), []string{"run"}) })
	if err != nil {
		t.Fatalf("review run (disabled): %v", err)
	}
	if !strings.Contains(out, "disabled") || !strings.Contains(out, "background_review") {
		t.Fatalf("output does not explain the opt-in:\n%s", out)
	}
}

func TestReviewListApplyReject(t *testing.T) {
	dataDir := writeReviewConfig(t, ``)
	store, err := review.NewStore(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	p, deduped, err := store.Add(review.Proposal{
		Kind: review.KindFeedback, Title: "Short replies",
		Description: "Reply style", Body: "Reply short.",
		Rule: "Reply short.", Why: "Owner asked.", How: "Summarise.",
		SaveKind: "correction", Confidence: 0.9,
		SessionID: "sess-1", TurnRefs: []int{1, 3},
	})
	if err != nil || deduped {
		t.Fatalf("seed proposal: deduped=%v err=%v", deduped, err)
	}

	out, _, err := captureOutput(func() error { return cmdReview(context.Background(), []string{"list"}) })
	if err != nil {
		t.Fatalf("review list: %v", err)
	}
	if !strings.Contains(out, p.ID) || !strings.Contains(out, "Short replies") || !strings.Contains(out, "pending") {
		t.Fatalf("list output missing proposal:\n%s", out)
	}
	// Listing must not apply anything.
	if entries, _ := os.ReadDir(filepath.Join(dataDir, "memories")); len(entries) != 0 {
		t.Fatalf("list applied a proposal: %v", entries)
	}

	out, _, err = captureOutput(func() error { return cmdReview(context.Background(), []string{"apply", p.ID}) })
	if err != nil {
		t.Fatalf("review apply: %v", err)
	}
	if !strings.Contains(out, "applied") {
		t.Fatalf("apply output:\n%s", out)
	}
	if entries, _ := os.ReadDir(filepath.Join(dataDir, "memories")); len(entries) != 1 {
		t.Fatalf("memories after apply = %v, want 1", entries)
	}
	// Pending list is now empty; --all still shows it as applied.
	out, _, err = captureOutput(func() error { return cmdReview(context.Background(), []string{"list"}) })
	if err != nil || !strings.Contains(out, "no pending") {
		t.Fatalf("pending list after apply: err=%v out:\n%s", err, out)
	}
	out, _, err = captureOutput(func() error { return cmdReview(context.Background(), []string{"list", "--all"}) })
	if err != nil || !strings.Contains(out, "applied") {
		t.Fatalf("list --all: err=%v out:\n%s", err, out)
	}
	if err := cmdReview(context.Background(), []string{"reject", p.ID}); err == nil {
		t.Fatal("reject after apply must fail")
	}
}

func TestReviewUnknownSubcommand(t *testing.T) {
	writeReviewConfig(t, ``)
	if err := cmdReview(context.Background(), []string{"frobnicate"}); err == nil {
		t.Fatal("unknown subcommand must fail")
	}
	if err := cmdReview(context.Background(), []string{"apply"}); err == nil {
		t.Fatal("apply without id must fail")
	}
}

func TestConfigShowPrintsBackgroundReviewState(t *testing.T) {
	writeReviewConfig(t, ``)
	out, _, err := captureOutput(func() error { return cmdConfig([]string{"show"}) })
	if err != nil {
		t.Fatalf("config show: %v", err)
	}
	if !strings.Contains(out, "background_review: disabled (not configured)") {
		t.Fatalf("config show missing background_review line:\n%s", out)
	}

	writeReviewConfig(t, `"background_review": {"enabled": true, "token_budget": 2500, "min_turns": 5},`)
	out, _, err = captureOutput(func() error { return cmdConfig([]string{"show"}) })
	if err != nil {
		t.Fatalf("config show: %v", err)
	}
	if !strings.Contains(out, "background_review: enabled token_budget=2500 min_turns=5") {
		t.Fatalf("config show missing enabled background_review line:\n%s", out)
	}
}

// Fix round 1 (P2): list warns when a pending proposal would collide
// with an existing memory, plain apply refuses and leaves the
// user-written memory intact, and only explicit --force replaces it.
func TestReviewApplyOverwriteWarningAndForce(t *testing.T) {
	dataDir := writeReviewConfig(t, ``)
	typed, err := memory.NewTypedStore(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	if err := typed.Save(memory.TypedMemory{
		Name: "Editor choice", Description: "User-written note",
		Type: memory.TypeUser, Body: "ORIGINAL USER TEXT",
		Provenance: memory.ProvenanceUser,
	}); err != nil {
		t.Fatal(err)
	}
	store, err := review.NewStore(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	p, _, err := store.Add(review.Proposal{
		Kind: review.KindMemory, Title: "Editor choice",
		Description: "Replacement", Body: "REPLACEMENT",
		MemoryType: "user", Confidence: 0.9,
		SessionID: "sess-1", TurnRefs: []int{1},
	})
	if err != nil {
		t.Fatal(err)
	}

	out, _, err := captureOutput(func() error { return cmdReview(context.Background(), []string{"list"}) })
	if err != nil {
		t.Fatalf("review list: %v", err)
	}
	if !strings.Contains(out, "WARNING") || !strings.Contains(out, "already exists") {
		t.Fatalf("list missing overwrite warning:\n%s", out)
	}

	if err := cmdReview(context.Background(), []string{"apply", p.ID}); err == nil {
		t.Fatal("plain apply over existing memory must fail")
	}
	loaded, found, err := typed.Load("Editor choice")
	if err != nil || !found || !strings.Contains(loaded.Body, "ORIGINAL USER TEXT") {
		t.Fatalf("user memory not intact after refused apply: found=%v err=%v body=%q", found, err, loaded.Body)
	}

	out, _, err = captureOutput(func() error {
		return cmdReview(context.Background(), []string{"apply", "--force", p.ID})
	})
	if err != nil {
		t.Fatalf("apply --force: %v", err)
	}
	if !strings.Contains(out, "applied") {
		t.Fatalf("apply --force output:\n%s", out)
	}
	loaded, found, err = typed.Load("Editor choice")
	if err != nil || !found || !strings.Contains(loaded.Body, "REPLACEMENT") {
		t.Fatalf("after --force: found=%v err=%v body=%q", found, err, loaded.Body)
	}
	if err := cmdReview(context.Background(), []string{"apply", ""}); err == nil {
		t.Fatal(`apply "" must fail`)
	}
}
