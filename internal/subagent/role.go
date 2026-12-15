package subagent

// S6 role plumbing: a role-spec spawn carries the role's allowlist,
// prompt, write scopes, budget and max_steps to a RoleExecutor. The
// Manager does not interpret the spec — it records it on the task and
// wraps the role executor into the task's executor at spawn time.

import "context"

// RoleSpec is the S6 role a task is spawned with (design: roles are
// prompt + restricted tools + declared write scopes + budget).
type RoleSpec struct {
	Role string `json:"role"`
	// Prompt is the role's system-prompt section. Not persisted in the
	// snapshot (the role file is the source of truth on reload).
	Prompt string `json:"-"`
	// Model optionally pins a configured provider/model.
	Model        string   `json:"model,omitempty"`
	Tools        []string `json:"tools,omitempty"`
	WriteScopes  []string `json:"write_scopes,omitempty"`
	BudgetTokens int      `json:"budget_tokens,omitempty"`
	MaxSteps     int      `json:"max_steps,omitempty"`
}

// RoleExecutor runs a task spawned with a RoleSpec.
type RoleExecutor func(ctx context.Context, brief string, role *RoleSpec) (output string, usage Usage, err error)

// SetRoleExecutor installs the executor used for role-spec tasks (S6).
// It does not replace the plain executor: tasks spawned without a role
// keep using it.
func (m *Manager) SetRoleExecutor(exec RoleExecutor) {
	m.mu.Lock()
	m.roleExecutor = exec
	m.mu.Unlock()
}

// RoleExecutor returns the installed role executor (nil when unset).
func (m *Manager) RoleExecutor() RoleExecutor {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.roleExecutor
}
