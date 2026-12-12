package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/review"
)

// P2-6 (M-I4 fix round): `orion review propose-improve` is the
// production caller for ProposeSkillImprove. The owner supplies
// the drafted body from a file; the deterministic layer never
// invents one. Stores a pending proposal, touches no skill file.
func TestReviewProposeImproveFromBodyFile(t *testing.T) {
	dataDir := writeReviewConfig(t, ``)
	skillsDir := filepath.Join(dataDir, "skills")
	if err := os.MkdirAll(skillsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	original := "# good-skill\n\nDoes a good thing.\n\nOld body.\n\n## Tools\n\n- file_read\n"
	if err := os.WriteFile(filepath.Join(skillsDir, "good-skill.md"), []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	bodyFile := filepath.Join(t.TempDir(), "draft.md")
	if err := os.WriteFile(bodyFile, []byte("New drafted body, step by step.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, _, err := captureOutput(func() error {
		return cmdReview(context.Background(), []string{"propose-improve", "good-skill", "--body-file", bodyFile})
	})
	if err != nil {
		t.Fatalf("propose-improve: %v\n%s", err, out)
	}
	if !strings.Contains(out, "pending") && !strings.Contains(out, "Nothing was applied") {
		t.Fatalf("output must say proposal is pending/unapplied:\n%s", out)
	}
	store, err := review.NewStore(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	pending, err := store.List(review.StatusPending)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 1 {
		t.Fatalf("pending = %+v, want 1 improve proposal", pending)
	}
	p := pending[0]
	if p.Kind != review.KindSkillLifecycle || p.LifecycleAction != review.LifecycleImprove ||
		p.TargetSkill != "good-skill" || !strings.Contains(p.Body, "New drafted body") {
		t.Fatalf("proposal = %+v", p)
	}
	// Defaults carried from the existing skill: description and
	// declared tools, so the owner only drafts the body.
	if p.Description != "Does a good thing." || len(p.Tools) != 1 || p.Tools[0] != "file_read" {
		t.Fatalf("defaults not carried: desc=%q tools=%v", p.Description, p.Tools)
	}
	// Skill file untouched until owner applies.
	data, _ := os.ReadFile(filepath.Join(skillsDir, "good-skill.md"))
	if string(data) != original {
		t.Fatalf("skill file changed before apply:\n%s", data)
	}
	// Unknown skill and missing body file are loud errors.
	if _, _, err := captureOutput(func() error {
		return cmdReview(context.Background(), []string{"propose-improve", "nope", "--body-file", bodyFile})
	}); err == nil {
		t.Fatal("propose-improve for unknown skill must error")
	}
	if _, _, err := captureOutput(func() error {
		return cmdReview(context.Background(), []string{"propose-improve", "good-skill"})
	}); err == nil {
		t.Fatal("propose-improve without --body-file must error (no invented body)")
	}
}
