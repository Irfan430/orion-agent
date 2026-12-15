// S6a: a subagent_spawn call that names a role gets a role-aware
// approval card (resolved scopes, tools, budget, model, shell and
// sandbox flags). When the role includes a destructive tool the call
// prompts every time and never honours/persists an "always allow"
// rule — a standing allow earned on a benign spawn must not cover a
// role that can run shell or write files.
package permissions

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
// rule: a role spawn whose role can do destructive work never honours
// and never persists an "always allow" rule.
func (g *Gate) callNeedsFreshApproval(tool, argsJSON string) bool {
	if sessionSensitiveCall(tool, argsJSON) {
		return true
	}
	if NormalizeToolName(tool) == "subagent_spawn" {
		if _, fresh := g.spawnCard(argsJSON); fresh {
			return true
		}
	}
	return false
}
