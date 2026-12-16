package permissions

// Egress identity plumbing (egress/script contract r61, D6):
// a detected network/script form (shell_exec, and launch argv
// since slice 5 D7c) is fresh-approved with its destination
// named FIRST on the card, and the approved identity travels to
// the tool in approvedCtx — never via model-visible arguments —
// so execution binds to what was approved (D5 hash-binding) and
// absent identity refuses at the exec seam (slice 5, with the
// child-contained marker for M1 child shell). Friction +
// disclosure, labelled heuristic: it is not containment.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/irfan/orion/internal/accessmode"
	"github.com/irfan/orion/internal/launchargs"
	"github.com/irfan/orion/internal/security"
)

// EgressIdentityState is the three-state identity value D6
// decided: a bound set (prompt/--yes approved), a child-contained
// marker (minted only by the child gate's shell allow path), or
// absent (no value in ctx).
type EgressIdentityState int

const (
	// EgressIdentityBound: the approver saw this identity and
	// approved this call.
	EgressIdentityBound EgressIdentityState = iota
	// EgressIdentityChildContained: no approver exists (child
	// turn); M1 sandbox containment is the control.
	EgressIdentityChildContained
)

// EgressIdentity is the resolved identity of one detected call:
// the hygienic line the card showed (and the persisted summary
// keeps), the detected forms it was rendered from, and the hash
// of the exact command string the gate parsed (the future
// child-marker binding, D6).
type EgressIdentity struct {
	State       EgressIdentityState
	Tool        string
	Line        string
	Forms       []security.EgressForm
	CommandHash string
	// Scripts is the D5 bound set (slice 4): one entry per
	// resolved script form (per possible cwd / named file), in
	// segment order. The exec seam re-resolves and compares the
	// whole set; an entry with Bound=false is a labelled unbound
	// form (module, remote code, stdin) that claims no hash.
	Scripts []BoundScript
}

// BoundScript is one D5 per-form identity entry. Hash is the full
// SHA-256 hex of the bound bytes (empty when unbound); Path is
// the canonical resolved path (empty for inline/heredoc/unbound);
// Verdict is the scan/label wording the card showed.
type BoundScript struct {
	Label   string
	Path    string
	Hash    string
	Size    int64
	Verdict string
	Bound   bool
}

// IdentityRefusal is a resolver refusal with its decision-record
// source (contract §6: `script-scan` for blocked/metadata/
// network-stdin refusals, `identity-unresolved` otherwise). Msg
// is category-only: it never echoes a destination literal.
type IdentityRefusal struct {
	Source string
	Msg    string
}

func (e *IdentityRefusal) Error() string { return e.Msg }

// egressIdentityContextKey carries the bound identity in
// approvedCtx. Unexported: no env var, file or model-visible
// argument can mint it, and there is no exported constructor —
// only the gate creates one. TransferEgressIdentity copies an
// existing value between contexts (the parallel path's decide
// ctx is cancelled before execution); it cannot fabricate one.
type egressIdentityContextKey struct{}

// EgressIdentityFrom reads the bound identity carried by ctx.
// ok is false when ctx carries none (innocent call, denied call,
// nil gate, or a turn ctx that never went through Check).
func EgressIdentityFrom(ctx context.Context) (EgressIdentity, bool) {
	if ctx == nil {
		return EgressIdentity{}, false
	}
	v, ok := ctx.Value(egressIdentityContextKey{}).(EgressIdentity)
	return v, ok
}

// TransferEgressIdentity returns `to` carrying the identity `from`
// carries, or `to` unchanged when `from` carries none. It exists
// for the agent loop: Check runs under a decision ctx that is
// cancelled before the execution phase, so the identity value —
// not the cancelled ctx — must move to the exec ctx.
func TransferEgressIdentity(from, to context.Context) context.Context {
	if to == nil {
		to = context.Background()
	}
	id, ok := EgressIdentityFrom(from)
	if !ok {
		return to
	}
	return context.WithValue(to, egressIdentityContextKey{}, id)
}

func withEgressIdentity(ctx context.Context, id EgressIdentity) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, egressIdentityContextKey{}, id)
}

// IdentityResolver maps detected forms to the identity the card
// shows and approvedCtx binds. It is injected from the app/tools
// layer, which owns sandbox config/root/cwd, because permissions
// must not grow filesystem knowledge (D6 plumbing (2)): script
// forms (slice 4) resolve by reading files at gate time. An
// error denies the call with no card — an identity that cannot
// be resolved cannot be approved.
type IdentityResolver func(tool, argsJSON string, forms []security.EgressForm) (EgressIdentity, error)

// SetIdentityResolver installs the identity resolver. Nil restores
// the default network renderer (destination identity needs no
// filesystem, so slice 2's stub forms resolve in-package; the
// app/tools FS resolver wires in with script forms, slice 4).
func (g *Gate) SetIdentityResolver(fn IdentityResolver) {
	if g == nil {
		return
	}
	g.mu.Lock()
	g.identityResolver = fn
	g.mu.Unlock()
}

func (g *Gate) resolveIdentity(tool, argsJSON string, forms []security.EgressForm) (EgressIdentity, error) {
	g.mu.Lock()
	fn := g.identityResolver
	g.mu.Unlock()
	var (
		id  EgressIdentity
		err error
	)
	if fn != nil {
		id, err = fn(tool, argsJSON, forms)
	} else {
		id = renderEgressIdentity(tool, forms)
	}
	if err != nil {
		return EgressIdentity{}, err
	}
	// The gate owns the binding fields whatever the resolver
	// returned: state, tool, forms and the command hash are
	// facts about this call, not resolver opinion.
	id.State = EgressIdentityBound
	id.Tool = tool
	id.Forms = forms
	if cmd, ok := shellCommandArg(argsJSON); ok {
		sum := sha256.Sum256([]byte(cmd))
		id.CommandHash = hex.EncodeToString(sum[:])
	}
	if NormalizeToolName(tool) == "launch" {
		if a, err := launchargs.Parse([]byte(argsJSON)); err == nil {
			id.CommandHash = a.IdentityHash()
		}
	}
	return id, nil
}

// shellCommandArg extracts the command string from shell_exec
// args. ok is false when the args do not parse or carry no
// command string.
func shellCommandArg(argsJSON string) (string, bool) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(argsJSON), &raw); err != nil {
		return "", false
	}
	v, ok := raw["command"]
	if !ok {
		return "", false
	}
	var cmd string
	if err := json.Unmarshal(v, &cmd); err != nil {
		return "", false
	}
	return cmd, true
}

// egressFormsFor returns the detected forms for a call, or nil
// when the call carries none. shell_exec commands and the
// canonical launch segment (D7c) are detected. Unparseable shell
// args fail closed as detected with no forms: the gate cannot
// prove the call innocent, so it prompts fresh and the tool then
// refuses the invalid call (browser-session precedent).
// Unparseable launch args form no segment (D7d): the existing
// launchRestrictedCall fresh prompt stands and the tool's
// identical parse refuses before exec. A plain public http/https
// launch URL carries no forms (D7a: today's rule behaviour; only
// the D2 absolute set judges it).
func egressFormsFor(tool, argsJSON string) (forms []security.EgressForm, detected bool) {
	switch NormalizeToolName(tool) {
	case "shell_exec":
		cmd, ok := shellCommandArg(argsJSON)
		if !ok {
			return nil, true
		}
		forms = security.DetectEgress(cmd).Forms
		return forms, len(forms) > 0
	case "launch":
		a, err := launchargs.Parse([]byte(argsJSON))
		if err != nil {
			return nil, false
		}
		seg, ok := a.Segment()
		if !ok {
			return nil, false
		}
		forms = security.DetectEgressArgv(seg).Forms
		return forms, len(forms) > 0
	}
	return nil, false
}

// launchDenylisted reports whether a launch call's canonical
// segment is denylisted token-wise (D7d parity). Unparseable
// args form no segment and are not denylisted here; the tool
// parse refuses them before exec.
func launchDenylisted(argsJSON string, mode accessmode.Mode) bool {
	a, err := launchargs.Parse([]byte(argsJSON))
	if err != nil {
		return false
	}
	seg, ok := a.Segment()
	return ok && security.IsBlockedArgvMode(seg, mode)
}

// egressAbsoluteFor reports the D2 category when a call's
// destination is in the absolute-refusal set: shell_exec
// destinations, launch segment destinations (D7c) and launch URL
// targets (D7). Unparseable args are not absolute here: shell
// stays fresh-detected formless (egressFormsFor), launch stays
// restricted-fresh, and the tool refuses the invalid call.
func egressAbsoluteFor(tool, argsJSON string) (string, bool) {
	switch NormalizeToolName(tool) {
	case "shell_exec":
		cmd, ok := shellCommandArg(argsJSON)
		if !ok {
			return "", false
		}
		v := security.DetectEgress(cmd)
		return v.Category, v.Absolute
	case "launch":
		a, err := launchargs.Parse([]byte(argsJSON))
		if err != nil {
			return "", false
		}
		if seg, ok := a.Segment(); ok {
			v := security.DetectEgressArgv(seg)
			return v.Category, v.Absolute
		}
		if a.IsURLTarget() {
			v := security.DetectEgressArgv([]string{a.Target})
			return v.Category, v.Absolute
		}
	}
	return "", false
}

// egressFreshCall reports whether a call is a detected egress
// form: prompt every time, never honour or persist an
// always-allow rule (D6, sessionSensitiveCall union).
func egressFreshCall(tool, argsJSON string) bool {
	_, detected := egressFormsFor(tool, argsJSON)
	return detected
}

// maxIdentityDestinations caps the destinations named on the
// identity line (D6): beyond it a "+N more" count leads the line
// so truncation can never hide that destinations were elided.
const maxIdentityDestinations = 8

// renderEgressIdentity is the default resolver: destination
// identity from the forms alone. URL destinations win; a network
// binary with no literal destination names the binary. The line
// is `shell network: <destinations>` — identity first on the
// card, before the command (D6).
// DestinationEntries renders the network-destination identity
// entries (URL/host/package/network-binary) for the tools-layer
// script resolver to combine with D5 script entries in one line.
func DestinationEntries(forms []security.EgressForm) []string {
	var dests []string
	seen := map[string]bool{}
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			dests = append(dests, s)
		}
	}
	for _, f := range forms {
		switch f.Kind {
		case security.EgressFormURL:
			add(hygienicURL(f.URL))
		case security.EgressFormHost:
			add(hygienicHost(f.Host))
		case security.EgressFormPackage:
			add(f.Binary + " " + f.Detail + " (package install)")
		}
	}
	if len(dests) == 0 {
		for _, f := range forms {
			if f.Kind == security.EgressFormNetworkBinary {
				add(f.Binary + " (no literal destination)")
			}
		}
	}
	return dests
}

// PathDisplay renders a path for identity lines (D6 amend2):
// secret-redacted segment-wise, capped at 160 runes by marked
// middle elision keeping the basename whole when it fits, with
// the full byte length shown when elided. One rendering for the
// live card, persisted summary, --yes log and result line.
func PathDisplay(p string) string {
	redacted := security.RedactSecrets(p)
	r := []rune(redacted)
	if len(r) <= 160 {
		return cleanSummaryText(redacted)
	}
	base := redacted
	if j := len(redacted) - 1; j >= 0 {
		if k := lastSlash(redacted); k >= 0 {
			base = redacted[k+1:]
		}
	}
	br := []rune(base)
	var out string
	if len(br) <= 100 {
		head := 160 - len(br) - 1
		out = string(r[:head]) + "…" + base
	} else {
		out = string(r[:80]) + "…" + string(r[len(r)-79:])
	}
	return cleanSummaryText(fmt.Sprintf("path(%dB): %s", len(p), out))
}

func lastSlash(s string) int {
	for i := len(s) - 1; i >= 0; i-- {
		if s[i] == '/' {
			return i
		}
	}
	return -1
}

func renderEgressIdentity(tool string, forms []security.EgressForm) EgressIdentity {
	var dests []string
	seen := map[string]bool{}
	add := func(s string) {
		if s != "" && !seen[s] {
			seen[s] = true
			dests = append(dests, s)
		}
	}
	scriptOnly := len(forms) > 0
	for _, f := range forms {
		switch f.Kind {
		case security.EgressFormURL:
			add(hygienicURL(f.URL))
			scriptOnly = false
		case security.EgressFormHost:
			add(hygienicHost(f.Host))
			scriptOnly = false
		case security.EgressFormScript:
			entry := "script " + f.Binary
			if f.Detail != "" {
				entry += " " + capRunes(security.RedactSecrets(cleanSummaryText(f.Detail)), 120)
			}
			add(entry)
		case security.EgressFormPackage:
			add(f.Binary + " " + f.Detail + " (package install)")
			scriptOnly = false
		}
	}
	if len(dests) == 0 {
		scriptOnly = false
		for _, f := range forms {
			if f.Kind == security.EgressFormNetworkBinary {
				add(f.Binary + " (no literal destination)")
			}
		}
	}
	if len(dests) == 0 {
		// Detected but formless (unparseable args): name the
		// uncertainty, never a guessed destination.
		dests = append(dests, "unparseable shell call (destination unknown)")
	}
	kind := "network"
	if scriptOnly {
		kind = "script"
	}
	line := NormalizeToolName(tool) + " " + kind + ": "
	if NormalizeToolName(tool) == "shell_exec" {
		line = "shell " + kind + ": "
	}
	if extra := len(dests) - maxIdentityDestinations; extra > 0 {
		line += fmt.Sprintf("+%d more; ", extra)
		dests = dests[:maxIdentityDestinations]
	}
	line += strings.Join(dests, ", ")
	return EgressIdentity{State: EgressIdentityBound, Tool: tool, Line: sanitizeSummaryText(line), Forms: forms}
}

// hygienicURL renders a URL destination for the card/persisted
// summary (D6 URL hygiene): scheme + host + port + path only.
// Userinfo and fragment are always stripped; a query is shown as
// ?query-redacted (presence named, values never — a token in the
// query is the common secret shape). The host is exempt from
// secret redaction (it is the decision being approved, browser
// expect_origin precedent N-01); the path is secret-redacted and
// capped with a marked elision so one long path cannot push
// other destinations off the line.
func hygienicURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return security.RedactSecrets(cleanSummaryText(raw))
	}
	hidden := u.RawQuery != "" || u.ForceQuery
	path := security.RedactSecrets(u.Path)
	if r := []rune(path); len(r) > 120 {
		path = string(r[:120]) + "…"
	}
	out := u.Scheme + "://" + u.Host + path
	if hidden {
		out += "?query-redacted"
	}
	return cleanSummaryText(out)
}

// capRunes truncates s to n runes with a marked elision.
func capRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// hygienicHost renders a host destination for the card: any
// userinfo credential is stripped (never rendered raw, unlike
// the URL/script paths it previously bypassed), then the same
// redaction/cleaning/cap as script detail.
func hygienicHost(raw string) string {
	s := raw
	if j := strings.LastIndex(s, "@"); j >= 0 {
		s = s[j+1:]
	}
	return capRunes(security.RedactSecrets(cleanSummaryText(s)), 120)
}

// fileCardSummary renders file_write/file_edit cards with labelled
// hashes first (D6 exact operands, slice 4): file_write binds
// SHA-256 of the decoded content bytes — comparable to a later
// script-run hash; file_edit shows old/new operand hashes and
// claims no resulting-file hash (the gate cannot know the
// pre-image). ok is false for other tools or unparseable args
// (the generic summary then applies).
func fileCardSummary(tool, argsJSON string) (string, bool) {
	tool = NormalizeToolName(tool)
	if tool != "file_write" && tool != "file_edit" {
		return "", false
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(argsJSON), &raw); err != nil {
		return "", false
	}
	str := func(key string) (string, bool) {
		v, ok := raw[key]
		if !ok {
			return "", false
		}
		var s string
		if err := json.Unmarshal(v, &s); err != nil {
			return "", false
		}
		return s, true
	}
	path, ok := str("path")
	if !ok {
		return "", false
	}
	hash16 := func(s string) string {
		sum := sha256.Sum256([]byte(s))
		return hex.EncodeToString(sum[:])[:16]
	}
	if tool == "file_write" {
		content, ok := str("content")
		if !ok {
			return "", false
		}
		return sanitizeSummaryText(fmt.Sprintf("%s (%s): sha256:%s %dB %s",
			tool, Classify(tool), hash16(content), len(content), PathDisplay(path))), true
	}
	oldText, ok1 := str("old_text")
	newText, ok2 := str("new_text")
	if !ok1 || !ok2 {
		return "", false
	}
	return sanitizeSummaryText(fmt.Sprintf("%s (%s): old sha256:%s %dB, new sha256:%s %dB (operand hashes, not a resulting-file hash) %s",
		tool, Classify(tool), hash16(oldText), len(oldText), hash16(newText), len(newText), PathDisplay(path))), true
}
