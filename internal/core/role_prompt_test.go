package core

import (
	"strings"
	"testing"
)

// S6: the role section is appended after the operating instructions
// and the personality, and says the instructions still win.
func TestRolePromptSection(t *testing.T) {
	a := &Agent{}
	if strings.Contains(a.SystemPrompt(), "Role — a delegated child role") {
		t.Fatal("zero-value agent already has a role section")
	}
	a.SetRolePrompt("You are a research child: cite file:line.")
	sp := a.SystemPrompt()
	iPers := strings.Index(sp, "Personality —")
	iRole := strings.Index(sp, "Role — a delegated child role")
	if iRole < 0 {
		t.Fatal("role section missing from SystemPrompt")
	}
	if iPers < 0 || iRole < iPers {
		t.Errorf("role section at %d, personality at %d — role must come after the personality block", iRole, iPers)
	}
	if !strings.Contains(sp, "cite file:line") {
		t.Error("role prompt text missing")
	}
	if !strings.Contains(sp[iRole:], "take precedence on any conflict") {
		t.Error("role section does not state that the operating instructions take precedence")
	}
	a.SetRolePrompt("")
	if strings.Contains(a.SystemPrompt(), "Role — a delegated child role") {
		t.Error("clearing the role prompt left the section in place")
	}
}
