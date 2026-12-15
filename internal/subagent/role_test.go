package subagent

import (
	"context"
	"strings"
	"testing"
	"time"
)

// S6: a role-spec spawn goes to the role executor with the spec; a
// plain spawn keeps the plain executor.
func TestRoleSpawnUsesRoleExecutorWithSpec(t *testing.T) {
	m := NewManagerWithExecutor(2, func(ctx context.Context, brief string) (string, Usage, error) {
		return "plain:" + brief, Usage{Tokens: 1}, nil
	})
	var gotRole string
	var gotTools []string
	m.SetRoleExecutor(func(ctx context.Context, brief string, role *RoleSpec) (string, Usage, error) {
		gotRole = role.Role
		gotTools = role.Tools
		return "role:" + role.Role + ":" + brief, Usage{Tokens: 2}, nil
	})
	spec := &RoleSpec{Role: "research", Prompt: "p", Tools: []string{"file_read"}, BudgetTokens: 30000, MaxSteps: 5}
	id, err := m.SpawnRoleForChat(42, "look this up", 5*time.Second, spec)
	if err != nil {
		t.Fatalf("SpawnRoleForChat: %v", err)
	}
	res, err := m.Wait(context.Background(), id)
	if err != nil {
		t.Fatalf("Wait: %v", err)
	}
	if res.Output != "role:research:look this up" {
		t.Errorf("output = %q, want the role executor's output", res.Output)
	}
	if gotRole != "research" || len(gotTools) != 1 || gotTools[0] != "file_read" {
		t.Errorf("role executor got role %q tools %v", gotRole, gotTools)
	}
	// Plain spawn still uses the plain executor.
	id2, err := m.SpawnForChat(42, "plain job", 5*time.Second)
	if err != nil {
		t.Fatalf("SpawnForChat: %v", err)
	}
	res2, err := m.Wait(context.Background(), id2)
	if err != nil {
		t.Fatalf("Wait plain: %v", err)
	}
	if res2.Output != "plain:plain job" {
		t.Errorf("plain output = %q", res2.Output)
	}
}

// A role spec with no role executor and no plain executor is refused
// loudly (never runs without the role's restrictions).
func TestRoleSpawnWithoutRoleExecutorRefused(t *testing.T) {
	m := NewManager(2)
	if _, err := m.SpawnRoleForChat(1, "x", time.Second, &RoleSpec{Role: "research"}); err == nil || !strings.Contains(err.Error(), "no role executor") {
		t.Fatalf("SpawnRoleForChat without executor err = %v, want no-role-executor refusal", err)
	}
	// A nameless role spec is refused before anything runs.
	m2 := NewManagerWithExecutor(2, func(ctx context.Context, brief string) (string, Usage, error) { return "x", Usage{}, nil })
	if _, err := m2.SpawnRoleForChat(1, "x", time.Second, &RoleSpec{}); err == nil || !strings.Contains(err.Error(), "name a role") {
		t.Fatalf("nameless role spec err = %v, want name-a-role", err)
	}
}
