package tools

import (
	"fmt"
	"os"
	"strings"

	"github.com/irfan/orion/internal/roles"
	"github.com/irfan/orion/internal/subagent"
)

// resolveRoleSpawn turns the spawn tool's role arguments into the
// RoleSpec the Manager runs with (S6a). Rules:
//   - a daemon with a role store wired (RoleSupport) REQUIRES a role;
//     without one (unit tests / hand-built tools) a role-less spawn
//     keeps the legacy plain behaviour, and naming a role is refused
//     loudly rather than run unrestricted;
//   - scope may only narrow the role's write scopes (canonical,
//     segment-aware subset check);
//   - budget_tokens above 30000 must be passed explicitly at spawn;
//   - a model pin must resolve to a configured provider.
func (t *subagentSpawnTool) resolveRoleSpawn(roleName string, scope []string, budgetTokens *int) (*subagent.RoleSpec, error) {
	name := strings.TrimSpace(roleName)
	if t.set.roleSupport == nil {
		if name != "" {
			return nil, &ToolError{Tool: t.Name(), Kind: "denied", Err: fmt.Errorf("subagent roles are not configured on this daemon: role %q refused (a role spawn never falls back to an unrestricted child)", name)}
		}
		return nil, nil
	}
	if name == "" {
		return nil, &ToolError{Tool: t.Name(), Kind: "invalid_args", Err: fmt.Errorf("role is required: name a role (it fixes the child's tool allowlist, write scopes and token budget)")}
	}
	r, err := t.set.roleSupport.Resolve(name)
	if err != nil {
		return nil, &ToolError{Tool: t.Name(), Kind: "invalid_args", Err: err}
	}
	scopes := r.WriteScopes
	if len(scope) > 0 {
		base, _ := os.Getwd()
		canon, err := roles.CanonicalScopes(scope, base)
		if err != nil {
			return nil, &ToolError{Tool: t.Name(), Kind: "invalid_args", Err: fmt.Errorf("scope: %w", err)}
		}
		if err := roles.Subset(canon, r.WriteScopes); err != nil {
			return nil, &ToolError{Tool: t.Name(), Kind: "denied", Err: fmt.Errorf("scope may only narrow role %q's write scopes: %w", r.Name, err)}
		}
		if dd := t.set.roleSupport.DataDir; dd != nil && strings.TrimSpace(dd()) != "" {
			if dataDir, derr := roles.Canonical(dd(), ""); derr == nil {
				for _, sc := range canon {
					if roles.InsideScope(sc, dataDir) || roles.InsideScope(dataDir, sc) {
						return nil, &ToolError{Tool: t.Name(), Kind: "denied", Err: fmt.Errorf("scope %q overlaps the data dir %q: refused", sc, dataDir)}
					}
				}
			}
		}
		scopes = canon
	}
	budget := r.BudgetTokens
	if budgetTokens != nil {
		if err := roles.ValidateBudget(*budgetTokens); err != nil {
			return nil, &ToolError{Tool: t.Name(), Kind: "invalid_args", Err: fmt.Errorf("budget_tokens: %w", err)}
		}
		budget = *budgetTokens
	} else if r.BudgetTokens > roles.ExplicitBudgetThreshold {
		return nil, &ToolError{Tool: t.Name(), Kind: "invalid_args", Err: fmt.Errorf("role %q sets budget_tokens %d above the %d default: pass budget_tokens explicitly on this spawn to confirm it", r.Name, r.BudgetTokens, roles.ExplicitBudgetThreshold)}
	}
	if r.Model != "" {
		if t.set.roleSupport.ResolveModel == nil {
			return nil, &ToolError{Tool: t.Name(), Kind: "denied", Err: fmt.Errorf("role %q pins model %q but this daemon cannot resolve model pins", r.Name, r.Model)}
		}
		if err := t.set.roleSupport.ResolveModel(r.Model); err != nil {
			return nil, &ToolError{Tool: t.Name(), Kind: "denied", Err: fmt.Errorf("role %q: %w", r.Name, err)}
		}
	}
	return &subagent.RoleSpec{
		Role:         r.Name,
		Prompt:       r.Prompt,
		Model:        r.Model,
		Tools:        r.Tools,
		WriteScopes:  scopes,
		BudgetTokens: budget,
		MaxSteps:     r.MaxSteps,
	}, nil
}
