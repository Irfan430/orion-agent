package tools

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/roles"
)

func roleSpawnToolWith(support *RoleSupport) *subagentSpawnTool {
	return &subagentSpawnTool{set: &subagentTools{roleSupport: support}}
}

func testRoleSupport(r roles.Role, modelErr error) *RoleSupport {
	return &RoleSupport{
		Resolve: func(name string) (roles.Role, error) {
			if name != r.Name {
				return roles.Role{}, fmt.Errorf("roles: unknown role %q", name)
			}
			return r, nil
		},
		ResolveModel: func(pin string) error {
			if modelErr != nil {
				return modelErr
			}
			if pin != "openai/gpt-x" {
				return fmt.Errorf("model pin %q is not a configured provider/route", pin)
			}
			return nil
		},
	}
}

func TestRoleSpawnRequiresARoleWhenRolesConfigured(t *testing.T) {
	tool := roleSpawnToolWith(testRoleSupport(roles.Role{Name: "research", BudgetTokens: 30000}, nil))
	_, err := tool.resolveRoleSpawn("", nil, nil)
	if err == nil || !strings.Contains(err.Error(), "role is required") {
		t.Fatalf("err = %v, want a loud role-required refusal", err)
	}
}

func TestRoleSpawnRefusesRoleWithoutRoleStore(t *testing.T) {
	tool := roleSpawnToolWith(nil)
	_, err := tool.resolveRoleSpawn("research", nil, nil)
	if err == nil || !strings.Contains(err.Error(), "not configured") {
		t.Fatalf("err = %v, want a loud not-configured refusal (never an unrestricted fallback)", err)
	}
	// legacy plain spawn (no role, no role store) still resolves to nil
	spec, err := tool.resolveRoleSpawn("", nil, nil)
	if err != nil || spec != nil {
		t.Fatalf("legacy spawn: spec=%v err=%v, want nil,nil", spec, err)
	}
}

func TestRoleSpawnUnknownRoleIsLoud(t *testing.T) {
	tool := roleSpawnToolWith(testRoleSupport(roles.Role{Name: "research", BudgetTokens: 30000}, nil))
	_, err := tool.resolveRoleSpawn("nope", nil, nil)
	if err == nil || !strings.Contains(err.Error(), "unknown role") {
		t.Fatalf("err = %v, want an unknown-role error", err)
	}
}

func TestRoleSpawnScopeMayNarrowNotWiden(t *testing.T) {
	scope := t.TempDir()
	role := roles.Role{Name: "coding", Tools: []string{"file_write"}, WriteScopes: []string{scope}, BudgetTokens: 30000}
	tool := roleSpawnToolWith(testRoleSupport(role, nil))
	// narrowing: a subdirectory of the role's scope is allowed
	sub := filepath.Join(scope, "sub")
	spec, err := tool.resolveRoleSpawn("coding", []string{sub}, nil)
	if err != nil {
		t.Fatalf("narrow scope: %v", err)
	}
	if len(spec.WriteScopes) != 1 || spec.WriteScopes[0] != sub {
		t.Fatalf("write scopes = %v, want [%s]", spec.WriteScopes, sub)
	}
	// widening: a scope outside the role's scopes is refused
	if _, err := tool.resolveRoleSpawn("coding", []string{t.TempDir()}, nil); err == nil || !strings.Contains(err.Error(), "narrow") {
		t.Fatalf("widening scope err = %v, want a narrowing refusal", err)
	}
	// prefix lookalike is refused (segment-aware)
	lookalike := scope + "2"
	if _, err := tool.resolveRoleSpawn("coding", []string{lookalike}, nil); err == nil {
		t.Fatalf("prefix-lookalike scope %q accepted, want refusal", lookalike)
	}
}

func TestRoleSpawnBudgetAbove30kMustBeExplicit(t *testing.T) {
	role := roles.Role{Name: "engineer", Tools: []string{"shell_exec"}, WriteScopes: []string{t.TempDir()}, BudgetTokens: 60000}
	tool := roleSpawnToolWith(testRoleSupport(role, nil))
	if _, err := tool.resolveRoleSpawn("engineer", nil, nil); err == nil || !strings.Contains(err.Error(), "budget_tokens") {
		t.Fatalf("implicit >30k err = %v, want an explicit-budget refusal", err)
	}
	b := 60000
	spec, err := tool.resolveRoleSpawn("engineer", nil, &b)
	if err != nil {
		t.Fatalf("explicit budget: %v", err)
	}
	if spec.BudgetTokens != 60000 {
		t.Fatalf("budget = %d, want 60000", spec.BudgetTokens)
	}
	over := 150001
	if _, err := tool.resolveRoleSpawn("engineer", nil, &over); err == nil {
		t.Fatalf("budget over hard cap accepted, want refusal")
	}
}

func TestRoleSpawnModelPinMustResolve(t *testing.T) {
	role := roles.Role{Name: "research", Tools: []string{"file_read"}, WriteScopes: []string{t.TempDir()}, BudgetTokens: 30000, Model: "nope/model"}
	tool := roleSpawnToolWith(testRoleSupport(role, nil))
	if _, err := tool.resolveRoleSpawn("research", nil, nil); err == nil || !strings.Contains(err.Error(), "model pin") {
		t.Fatalf("unresolvable pin err = %v, want a loud refusal", err)
	}
	role.Model = "openai/gpt-x"
	tool = roleSpawnToolWith(testRoleSupport(role, nil))
	spec, err := tool.resolveRoleSpawn("research", nil, nil)
	if err != nil || spec.Model != "openai/gpt-x" {
		t.Fatalf("resolved pin: spec=%v err=%v", spec, err)
	}
	// no model resolver at all → a pinned role is refused, not run unpinned
	tool = roleSpawnToolWith(&RoleSupport{Resolve: func(name string) (roles.Role, error) { return role, nil }})
	if _, err := tool.resolveRoleSpawn("research", nil, nil); err == nil {
		t.Fatalf("pinned role with no model resolver accepted, want refusal")
	}
}

func TestRoleSpawnScopeRejectsDataDir(t *testing.T) {
	dd := t.TempDir()
	role := roles.Role{Name: "coding", Tools: []string{"file_write"}, WriteScopes: []string{"/tmp"}, BudgetTokens: 30000}
	sup := testRoleSupport(role, nil)
	sup.DataDir = func() string { return dd }
	tool := roleSpawnToolWith(sup)
	// a spawn scope that overlaps the data dir is refused even when
	// it would otherwise be a subset of the role's scopes
	if _, err := tool.resolveRoleSpawn("coding", []string{dd}, nil); err == nil || !strings.Contains(err.Error(), "data dir") {
		t.Fatalf("data-dir scope err = %v, want a data-dir refusal", err)
	}
}
