// S6a: a subagent_spawn call that names a role gets a role-aware
// approval card (resolved scopes, tools, budget, model, shell and
// sandbox flags). When the role includes a destructive tool the call
// prompts every time and never honours/persists an "always allow"
// rule — a standing allow earned on a benign spawn must not cover a
// role that can run shell or write files.
package permissions

import "github.com/irfan/orion/internal/accessmode"

// SpawnCarder renders the S6a spawn card for a subagent_spawn call.
// fresh=true means the call must be prompted every time and never
// honour or persist an "always allow" rule.
type SpawnCarder func(argsJSON string) (text string, fresh bool)

// SetSpawnCarder installs the role-aware spawn card hook. nil clears
// it (the old brief-only card then applies).
func (g *Gate) SetSpawnCarder(fn SpawnCarder) {
	if g == nil {
		return
	}
	g.mu.Lock()
	g.spawnCarder = fn
	g.mu.Unlock()
}

// spawnCard consults the installed hook. A nil hook, a non-spawn tool
// or an empty answer yields ("", false).
func (g *Gate) spawnCard(argsJSON string) (string, bool) {
	if g == nil {
		return "", false
	}
	g.mu.Lock()
	fn := g.spawnCarder
	g.mu.Unlock()
	if fn == nil {
		return "", false
	}
	return fn(argsJSON)
}

// callNeedsFreshApproval is sessionSensitiveCall plus the S6a spawn
// rule and the P0-5 full-mode denylist lift: a role spawn whose
// role can do destructive work, and a shell/code/launch call the
// denylist would hard-block in default mode but full mode lifts,
// never honour and never persist an "always allow" rule — the
// owner taps fresh every time (critical actions still ask).
func (g *Gate) callNeedsFreshApproval(tool, argsJSON string) bool {
	if sessionSensitiveCall(tool, argsJSON) {
		return true
	}
	if g.denylistLiftedCall(tool, argsJSON) {
		return true
	}
	if NormalizeToolName(tool) == "subagent_spawn" {
		if _, fresh := g.spawnCard(argsJSON); fresh {
			return true
		}
	}
	return false
}

// denylistLiftedCall reports whether this call is a denylist hit
// that full mode lifts out of the hard block (P0-5): blocked in
// default sense, not blocked (not catastrophic) in full sense.
// Only shell_exec/code_exec/launch carry a denylist leg. In
// default mode it is always false — the pre-deny already refused
// the call, so fresh-approval semantics there are unchanged.
func (g *Gate) denylistLiftedCall(tool, argsJSON string) bool {
	if g == nil || !g.accessMode.Full() {
		return false
	}
	switch NormalizeToolName(tool) {
	case "shell_exec":
		return isDenylistedCommandMode(argsJSON, accessmode.Default) &&
			!isDenylistedCommandMode(argsJSON, accessmode.Full)
	case "code_exec":
		return isDenylistedCodeMode(argsJSON, accessmode.Default) &&
			!isDenylistedCodeMode(argsJSON, accessmode.Full)
	case "launch":
		return launchDenylisted(argsJSON, accessmode.Default) &&
			!launchDenylisted(argsJSON, accessmode.Full)
	}
	return false
}
