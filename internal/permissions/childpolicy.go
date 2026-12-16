// S6a child-gate policy: a subagent child's gate is an explicit
// role allowlist intersected with what a child may actually do —
//
//	allowlist ∩ (ClassSafe + in-scope file_write/file_edit + shell_exec
//	             only when the sandbox is active and its writable view
//	             is inside the effective write scopes)
//
// Everything else is denied outright (no rule lookup, no prompt, no
// always-allow): a role naming a network or destructive tool other
// than file_write/file_edit/shell_exec can load (the spawn card flags
// it) but the call is denied here. `denied` is terminal for the tool
// layer — there is no fallback to a less-guarded mode.
package permissions

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
)

// ChildPolicy is the S6a child allowlist + scope policy.
type ChildPolicy struct {
	// AllowTools is the role's tool allowlist (normalised names).
	AllowTools map[string]bool
	// WriteCheck decides file_write / file_edit (args is the raw model
	// arguments JSON). It returns allowed + the denial reason. Nil
	// means no writes are allowed.
	WriteCheck func(tool, args string) (bool, string)
	// ShellCheck decides shell_exec (sandbox active AND its writable
	// view inside the effective scopes). Nil means no shell.
	ShellCheck func() (bool, string)
}

// SetChildPolicy installs the child policy on a child gate. Only
// meaningful on a gate built by NewChildGate (a parent gate has no
// policy). Passing nil clears it.
func (g *Gate) SetChildPolicy(p *ChildPolicy) {
	if g == nil {
		return
	}
	g.mu.Lock()
	g.childPolicy = p
	g.mu.Unlock()
}

func (g *Gate) childPolicyFor() *ChildPolicy {
	if g == nil {
		return nil
	}
	g.mu.Lock()
	p := g.childPolicy
	g.mu.Unlock()
	return p
}

// childDecide is the policy decision body: (approved, reason,
// source, identity). The child-contained marker (D6 cell iii,
// egress slice 5) mints ONLY on the shell_exec allow path below:
// ShellCheck passing asserts M1 posture (sandbox active, writable
// view in scope, and — since D9a — allow_network=false; if
// ShellCheck's meaning ever widens, marker minting must be
// re-decided, because the marker asserts M1). No env var, file or
// model-visible argument can mint it; it travels only in
// approvedCtx, bound to this tool and the exact command hash.
func (g *Gate) childDecide(p *ChildPolicy, tool, args string) (bool, string, string, *EgressIdentity) {
	if !p.AllowTools[tool] {
		return false, fmt.Sprintf("denied: tool %q is not in this child role's allowlist", tool), "child-allowlist", nil
	}
	switch tool {
	case "file_write", "file_edit":
		if p.WriteCheck == nil {
			return false, fmt.Sprintf("denied: %q has no declared write scope for this child role", tool), "child-scope", nil
		}
		ok, reason := p.WriteCheck(tool, args)
		if ok {
			return true, "", "child-scope", nil
		}
		if reason == "" {
			reason = fmt.Sprintf("denied: %q target is outside this child role's write scope", tool)
		}
		return false, reason, "child-scope", nil
	case "shell_exec":
		if p.ShellCheck == nil {
			return false, "denied: shell_exec is not allowed for this child role", "child-shell", nil
		}
		ok, reason := p.ShellCheck()
		if ok {
			var marker *EgressIdentity
			if cmd, hasCmd := shellCommandArg(args); hasCmd {
				sum := sha256.Sum256([]byte(strings.TrimSpace(cmd))) // exec seam hashes the trimmed command
				marker = &EgressIdentity{
					State:       EgressIdentityChildContained,
					Tool:        "shell_exec",
					CommandHash: hex.EncodeToString(sum[:]),
				}
			}
			return true, "", "child-shell", marker
		}
		if reason == "" {
			reason = "denied: shell_exec needs the sandbox active with its writable view inside the role's scopes"
		}
		return false, reason, "child-shell", nil
	}
	// Any other tool: safe tools only. destructive/network tools stay
	// denied even when the role named them (the allowlist does not
	// widen what a child may do).
	class, known := ClassifyKnown(tool)
	if !known {
		return false, fmt.Sprintf("denied: tool %q is not in the permission-gate classification", tool), "child-unclassified", nil
	}
	if class != ClassSafe {
		return false, fmt.Sprintf("denied: tool %q is not allowed in a child role (only safe tools, in-scope file_write/file_edit, and a scope-bounded shell_exec)", tool), "child-class", nil
	}
	return true, "", "child-safe", nil
}
