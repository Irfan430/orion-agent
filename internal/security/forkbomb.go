package security

import (
	"strconv"
	"strings"
)

// F-21 denylist leg (round 205, fix-forward after review
// FAIL/HOLD): plain-shell fork-bomb shapes.
//
// Root cause: the only fork-bomb pattern (`:\(\)\s*\{`) lived in
// interpreterDestructiveShell, reached only from interpreter
// payload analysis; the plain-shell path (IsBlockedCommand) never
// consulted it, so the classic bomb and every renamed variant
// passed. This leg analyses the tokenized segments instead of a
// raw regex: quoted text tokenizes as one word and cannot match,
// and renamed functions match by name identity, not spelling.
//
// This is a denylist leg only. It cannot enumerate every spelling
// (for ((;;)) / while ((1)) / while (true) / while [ 1 ] constant
// loops, a condition list deciding on a compound command
// (`while if check; then true; fi; do …`), $0 self-re-exec
// outside a constant-true loop, xargs fan-out, eval-constructed
// names, calls to functions defined outside the command). The
// resource leg (RLIMIT_NPROC via prlimit, internal/tools
// spawnlimit*.go) now bounds spawns on Linux; F-21 stays open
// where that leg is degraded (prlimit absent, macOS) and for
// aggregate memory. Known
// FP classes: legit bounded parallel recursion (parallel tree
// walk, parallel fib with a base case) — a base-case exemption is
// unsafe because a decorative guard with non-decrementing calls
// is indistinguishable without proving the guard variable and
// decrement; a spawn paced only by a conditional or inner-loop
// sleep in the same branch (pacing credit requires an
// unconditional sleep, because a conditional sleep beside an
// unconditional spawn paces nothing); a redefined function whose
// earlier definition could have run before the redefinition.
// Bounded pacing model: a sleep of unknown duration (variable,
// flags) still paces; only a statically-zero duration does not.
// Unquoted-heredoc body text also stays checked (expansions in it
// execute); quoted-heredoc bodies are literal data and are
// dropped before this leg (security.go).

// blockedForkBombShape reports whether the segments contain a
// recursive-function self-pipe/background shape or a
// constant-true loop spawning background jobs unpaced.
func blockedForkBombShape(segs []segmentInfo) bool {
	return blockedRecursiveFunction(segs) || blockedSpawnLoop(segs)
}

// dropLiteralHeredocBodies removes quoted-heredoc body lines from
// the command text: the body is literal data the shell never
// parses as code, so bomb-shaped text in it is not a bomb.
// Reports false when there is nothing to drop.
func dropLiteralHeredocBodies(cmd string, docs []heredoc) (string, bool) {
	drop := map[int]bool{}
	for _, doc := range docs {
		if !doc.literal || doc.bodyStart < 0 {
			continue
		}
		for i := doc.bodyStart; i <= doc.bodyEnd; i++ {
			drop[i] = true
		}
	}
	if len(drop) == 0 {
		return "", false
	}
	lines := strings.Split(cmd, "\n")
	var kept []string
	for i, line := range lines {
		if !drop[i] {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n"), true
}

// compoundOpeners are the compound-command keywords that can be a
// function body or nest inside one; compoundClosers end them.
var compoundOpeners = map[string]bool{
	"if": true, "while": true, "until": true,
	"for": true, "select": true, "case": true,
}

var compoundClosers = map[string]bool{
	"fi": true, "done": true, "esac": true,
}

// segmentLeadKeyword is the first token of a segment after the
// body leaders then/else/do/elif. Unlike segmentCommandWord it
// keeps while/until/if, so loop/compound depth tracking can see
// nested headers: [do,while,read,x] leads with "while", [done]
// with "done", [echo,done] with "echo".
func segmentLeadKeyword(seg segmentInfo) string {
	toks := seg.toks
	for len(toks) > 0 {
		switch toks[0] {
		case "then", "else", "do", "elif":
			toks = toks[1:]
		default:
			return toks[0]
		}
	}
	return ""
}

// forkBombFuncDef is functionDefName plus the names it rejects:
// the classic `:` and bash's wider function names (`my-func()`).
// compoundKw is non-empty when the body is a compound command
// starting in the header segment itself (`function f if true; …`,
// one segment [function,f,if,true]).
func forkBombFuncDef(seg segmentInfo) (name, compoundKw string, ok bool) {
	if n, isDef := functionDefName(seg); isDef {
		return n, "", true
	}
	toks := stripLeadingKeywords(seg.toks)
	parenHeader := len(seg.sepsAfter) >= 2 &&
		seg.sepsAfter[0] == "(" && seg.sepsAfter[1] == ")"
	if len(toks) == 1 && parenHeader && isForkBombName(toks[0]) {
		return toks[0], "", true
	}
	if len(toks) >= 2 && toks[0] == "function" && isForkBombName(toks[1]) {
		if len(toks) == 2 {
			return toks[1], "", true
		}
		if compoundOpeners[toks[2]] {
			return toks[1], toks[2], true
		}
	}
	return "", "", false
}

func isForkBombName(s string) bool {
	if s == "" || shellKeywords[s] {
		return false
	}
	hasNameChar := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || c == ':':
			hasNameChar = true
		case c >= '0' && c <= '9' && i > 0 || c == '-' || c == '.' || c == '+':
		default:
			return false
		}
	}
	return hasNameChar
}

// stripLeadingKeywords drops compound-command keywords that can
// lead a segment (`then f`, `do worker`, `! cmd`, `time cmd`).
func stripLeadingKeywords(toks []string) []string {
	for len(toks) > 0 {
		switch toks[0] {
		case "then", "else", "do", "elif", "if", "while", "until", "!":
			toks = toks[1:]
		case "time":
			toks = toks[1:]
			if len(toks) > 0 && toks[0] == "-p" {
				toks = toks[1:]
			}
		default:
			return toks
		}
	}
	return toks
}

// segmentCommandWord is the command word of a segment: leading
// keywords and VAR=value assignment prefixes stripped.
func segmentCommandWord(seg segmentInfo) string {
	toks := stripLeadingKeywords(seg.toks)
	for len(toks) > 0 && isAssignmentPrefix(toks[0]) {
		toks = toks[1:]
	}
	if len(toks) == 0 {
		return ""
	}
	return toks[0]
}

func isAssignmentPrefix(tok string) bool {
	eq := strings.IndexByte(tok, '=')
	if eq <= 0 || !isVarStart(tok[0]) {
		return false
	}
	for i := 0; i < eq; i++ {
		if !isVarNameChar(tok[i]) {
			return false
		}
	}
	return true
}

// segmentBackgrounded reports whether segment i runs in the
// background: directly (`cmd &`) or as part of a pipeline the
// shell backgrounds as a whole (`cmd | cat &`).
func segmentBackgrounded(segs []segmentInfo, i int) bool {
	k := i
	for hasSep(segs[k].sepsAfter, "|") && k+1 < len(segs) {
		k++
	}
	return hasSep(segs[k].sepsAfter, "&")
}

func segmentSpawnContext(segs []segmentInfo, i int) bool {
	return hasSep(segs[i].sepsBefore, "|") ||
		hasSep(segs[i].sepsAfter, "|") ||
		segmentBackgrounded(segs, i)
}

// functionBodySegs returns the indices of the segments inside the
// body of the function definition whose header is segs[header],
// or nil if no body opens in this command. Bodies: brace group,
// subshell, or any compound command (`f() if …; then …; fi`,
// `f() for …; do …; done`, `function f case … esac`).
func functionBodySegs(segs []segmentInfo, header int, compoundKw string) []int {
	if compoundKw != "" {
		// The header segment itself carries the compound
		// opener (`function f if …`): its lead keyword is
		// "function", so depth starts at 1 or the first
		// nested closer would end the body early.
		return compoundBodySegs(segs, header, 1)
	}
	var opener, closer string
	seenOpen, seenClose := false, false
	for _, s := range segs[header].sepsAfter {
		switch {
		case s == "(" && !seenOpen:
			seenOpen = true // the `()` of the header itself
		case s == ")" && seenOpen && !seenClose:
			seenClose = true
		case s == ";" || s == "\n" || s == "\r":
			continue
		case s == "{":
			opener, closer = "{", "}"
		case s == "(":
			opener, closer = "(", ")" // subshell body `f() ( … )`
		default:
			return nil
		}
		if opener != "" {
			break
		}
	}
	if opener == "" {
		// Compound body in the following segment:
		// `f() if true; then …; fi`.
		if header+1 < len(segs) && compoundOpeners[segmentLeadKeyword(segs[header+1])] {
			return compoundBodySegs(segs, header+1, 0)
		}
		return nil
	}
	var body []int
	depth := 1
	for j := header + 1; j < len(segs); j++ {
		body = append(body, j)
		for _, s := range segs[j].sepsAfter {
			switch s {
			case opener:
				depth++
			case closer:
				depth--
			}
		}
		if depth <= 0 {
			break
		}
	}
	return body
}

// compoundBodySegs returns segment indices from segs[start]
// through the matching closer of the compound command that opens
// there, counting nested compound commands by lead keyword.
// initDepth is 1 when segs[start] is a `function f <compound>`
// header whose lead keyword is "function" rather than the opener
// itself. Properly nested shell keeps one depth counter exact
// across if/while/for/case.
func compoundBodySegs(segs []segmentInfo, start, initDepth int) []int {
	var body []int
	depth := initDepth
	for j := start; j < len(segs); j++ {
		body = append(body, j)
		lead := segmentLeadKeyword(segs[j])
		switch {
		case compoundOpeners[lead]:
			depth++
		case compoundClosers[lead]:
			depth--
			if depth <= 0 {
				return body
			}
		}
	}
	return body
}

// forkBombCall is one call site from a defined function to
// another (or itself).
type forkBombCall struct {
	from, to   string
	spawn      bool // piped or backgrounded
	background bool
	// indirection: command/builtin/exec prefix. Those do not
	// invoke shell functions in POSIX shells (command suppresses
	// function lookup, builtin runs only builtins, exec runs
	// external programs — verified in bash and dash), so they
	// count only toward the branching-spawn rule, never the
	// lone-backgrounded-chain rule: `worker(){ command worker
	// --daemon & }` is a legit self-name wrapper.
	indirection bool
	// pacedBefore: a foreground sleep precedes this call in the
	// same body. Sleep after a background spawn paces nothing.
	pacedBefore bool
}

// segmentCallTarget resolves the function a segment calls:
// command word after keywords/assignments, unwrapping one
// command/builtin/exec indirection. `command -v/-V` is a query,
// not a call. env/nice/nohup/timeout run external programs only
// and are not unwrapped.
func segmentCallTarget(seg segmentInfo) (target string, indirection bool) {
	toks := stripLeadingKeywords(seg.toks)
	for len(toks) > 0 && isAssignmentPrefix(toks[0]) {
		toks = toks[1:]
	}
	if len(toks) == 0 {
		return "", false
	}
	switch toks[0] {
	case "command":
		rest := toks[1:]
		for len(rest) > 0 {
			switch {
			case rest[0] == "--":
				rest = rest[1:]
				if len(rest) > 0 {
					return rest[0], true
				}
				return "", false
			case isFlagCluster(rest[0], "pvV"):
				if strings.ContainsAny(rest[0], "vV") {
					return "", false // query, not a call
				}
				rest = rest[1:]
			case strings.HasPrefix(rest[0], "-") && rest[0] != "-":
				return "", true // unknown flag: no target
			default:
				return rest[0], true
			}
		}
		return "", false
	case "builtin":
		if len(toks) > 1 {
			return toks[1], true
		}
		return "", false
	case "exec":
		rest := toks[1:]
		for len(rest) > 0 {
			switch {
			case rest[0] == "--":
				rest = rest[1:]
				if len(rest) > 0 {
					return rest[0], true
				}
				return "", false
			case isFlagCluster(rest[0], "cla"):
				// Combined flags (`exec -cl f`); a trailing
				// -a consumes the next token as argv[0].
				cluster := rest[0]
				rest = rest[1:]
				if strings.HasSuffix(cluster, "a") && len(rest) > 0 {
					rest = rest[1:]
				}
			case strings.HasPrefix(rest[0], "-a") && len(rest[0]) > 2:
				rest = rest[1:] // -aname attached argv[0]
			case strings.HasPrefix(rest[0], "-") && rest[0] != "-":
				return "", true // unknown flag: no target
			default:
				return rest[0], true
			}
		}
		return "", false
	}
	return toks[0], false
}

// isFlagCluster reports whether tok is a combined short-flag
// cluster using only letters from allowed (`-cl`, `-pv`).
func isFlagCluster(tok, allowed string) bool {
	if len(tok) < 2 || tok[0] != '-' {
		return false
	}
	for i := 1; i < len(tok); i++ {
		if !strings.ContainsRune(allowed, rune(tok[i])) {
			return false
		}
	}
	return true
}

// sleepPaces reports whether a sleep segment actually delays:
// a statically-zero total duration (`sleep 0`, `sleep 0.0s`)
// paces nothing. Unknown durations (variables, flags) pace —
// the bounded model in the file header.
func sleepPaces(seg segmentInfo) bool {
	toks := stripLeadingKeywords(seg.toks)
	for len(toks) > 0 && isAssignmentPrefix(toks[0]) {
		toks = toks[1:]
	}
	if len(toks) == 0 || toks[0] != "sleep" {
		return false
	}
	total := 0.0
	seen := false
	for _, arg := range toks[1:] {
		if arg == "inf" || arg == "infinity" {
			return true
		}
		num := arg
		if n := len(num); n > 0 {
			switch num[n-1] {
			case 's', 'm', 'h', 'd':
				num = num[:n-1]
			}
		}
		v, err := strconv.ParseFloat(num, 64)
		if err != nil {
			return true // unknown duration: bounded, paces
		}
		seen = true
		total += v
	}
	return !seen || total > 0
}

// pacingContext tracks conditional nesting while scanning a body:
// a sleep/wait earns pacing credit only at the top level of the
// body (not inside an if/case branch or a nested loop, where it
// may never run) and not joined by &&/|| (conditional). A sleep
// in a compound header itself (`if sleep 60; then …`) is
// evaluated unconditionally, so credit is checked before the
// header's depth increment.
type pacingContext struct {
	loopDepth int
	condDepth int
}

// observe updates depths for seg's lead keyword. Call creditOK
// before observe for the same segment, except closers, which
// observe handles first via closeFirst.
func (p *pacingContext) closeFirst(lead string) {
	switch lead {
	case "fi", "esac":
		if p.condDepth > 0 {
			p.condDepth--
		}
	case "done":
		if p.loopDepth > 0 {
			p.loopDepth--
		}
	}
}

func (p *pacingContext) open(lead string) {
	switch lead {
	case "if", "case":
		p.condDepth++
	case "while", "until", "for", "select":
		p.loopDepth++
	}
}

func (p *pacingContext) creditOK(segs []segmentInfo, j int) bool {
	return p.loopDepth == 0 && p.condDepth == 0 &&
		!hasSep(segs[j].sepsBefore, "&&") &&
		!hasSep(segs[j].sepsBefore, "||") &&
		!segmentBackgrounded(segs, j)
}

// blockedRecursiveFunction builds the defined-function call graph
// and analyses each recursion cycle (strongly connected component
// with a cycle, self-loop included):
//   - branching (some member has >=2 cycle-internal call sites)
//     with any spawn site: exponential, blocks even when paced
//     or wait-bounded. A definition alone still blocks — the call
//     can hide behind eval/variables later in the command, and a
//     bomb-shaped body has no legitimate use.
//   - simple chain (every member exactly 1 internal call site)
//     with a direct backgrounded internal call and no pacing
//     sleep before an internal call: unbounded spawning chain.
//     A single piped foreground call (recursive walk through a
//     formatter), foreground mutual recursion, and a paced
//     self-reschedule (`poll(){ sleep 60; poll & }`) stay allowed.
//     `wait` does not pace: the child spawns before the wait.
type forkBombDef struct {
	header int
	body   []int
}

func blockedRecursiveFunction(segs []segmentInfo) bool {
	defs := map[string][]forkBombDef{}
	var names []string
	inBody := map[int]bool{}
	for i, seg := range segs {
		name, compoundKw, ok := forkBombFuncDef(seg)
		if !ok {
			continue
		}
		body := functionBodySegs(segs, i, compoundKw)
		if body == nil {
			continue
		}
		if _, seen := defs[name]; !seen {
			names = append(names, name)
		}
		defs[name] = append(defs[name], forkBombDef{header: i, body: body})
		for _, j := range body {
			inBody[j] = true
		}
	}
	if len(names) == 0 {
		return false
	}
	// Redefinition: the last definition wins in shell, so an
	// earlier bomb-shaped body is dead — unless something could
	// have called a defined function (or eval'd) at top level
	// before the redefinition, in which case every body stays
	// analysed (bounded; see file header).
	for _, name := range names {
		ds := defs[name]
		if len(ds) < 2 {
			continue
		}
		last := ds[len(ds)-1]
		calledBefore := false
		for j := 0; j < last.header && !calledBefore; j++ {
			if inBody[j] {
				continue
			}
			if _, _, isDef := forkBombFuncDef(segs[j]); isDef {
				continue
			}
			target, _ := segmentCallTarget(segs[j])
			if _, defined := defs[target]; defined || target == "eval" {
				calledBefore = true
			}
		}
		if !calledBefore {
			defs[name] = ds[len(ds)-1:]
		}
	}
	var calls []forkBombCall
	adj := map[string][]string{}
	for _, from := range names {
		for _, def := range defs[from] {
			slept := false
			var pace pacingContext
			skip := map[int]bool{}
			for _, j := range def.body {
				if skip[j] {
					continue
				}
				if j == def.header {
					continue // compound body includes its header
				}
				if _, compoundKw, isDef := forkBombFuncDef(segs[j]); isDef {
					// Nested definition: its body is
					// analysed under its own name, not
					// attributed to this function.
					for _, k := range functionBodySegs(segs, j, compoundKw) {
						skip[k] = true
					}
					continue
				}
				lead := segmentLeadKeyword(segs[j])
				pace.closeFirst(lead)
				if segmentCommandWord(segs[j]) == "sleep" &&
					pace.creditOK(segs, j) && sleepPaces(segs[j]) {
					slept = true
				} else if target, indirection := segmentCallTarget(segs[j]); defs[target] != nil {
					calls = append(calls, forkBombCall{
						from:        from,
						to:          target,
						spawn:       segmentSpawnContext(segs, j),
						background:  segmentBackgrounded(segs, j),
						indirection: indirection,
						pacedBefore: slept,
					})
					adj[from] = append(adj[from], target)
				}
				pace.open(lead)
			}
		}
	}
	for _, scc := range stronglyConnected(names, adj) {
		inSCC := make(map[string]bool, len(scc))
		for _, n := range scc {
			inSCC[n] = true
		}
		var internal []forkBombCall
		outCount := map[string]int{}
		for _, c := range calls {
			if inSCC[c.from] && inSCC[c.to] {
				internal = append(internal, c)
				outCount[c.from]++
			}
		}
		if len(internal) == 0 {
			continue // no cycle
		}
		branching := false
		for _, n := range scc {
			if outCount[n] >= 2 {
				branching = true
			}
		}
		if branching {
			for _, c := range internal {
				if c.spawn {
					return true
				}
			}
			continue
		}
		// Simple chain: every member has exactly one internal
		// call site (outCount is 1 for members on the cycle; a
		// member with 0 cannot be in a cycle SCC).
		paced := false
		for _, c := range internal {
			if c.pacedBefore {
				paced = true
			}
		}
		if paced {
			continue
		}
		for _, c := range internal {
			if c.background && !c.indirection {
				return true
			}
		}
	}
	return false
}

// stronglyConnected is Tarjan's algorithm over the (small)
// defined-function graph.
func stronglyConnected(names []string, adj map[string][]string) [][]string {
	index := map[string]int{}
	low := map[string]int{}
	onStack := map[string]bool{}
	var stack []string
	var sccs [][]string
	counter := 0
	var visit func(v string)
	visit = func(v string) {
		index[v] = counter
		low[v] = counter
		counter++
		stack = append(stack, v)
		onStack[v] = true
		for _, w := range adj[v] {
			if _, seen := index[w]; !seen {
				visit(w)
				if low[w] < low[v] {
					low[v] = low[w]
				}
			} else if onStack[w] && index[w] < low[v] {
				low[v] = index[w]
			}
		}
		if low[v] == index[v] {
			var scc []string
			for {
				w := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				onStack[w] = false
				scc = append(scc, w)
				if w == v {
					break
				}
			}
			sccs = append(sccs, scc)
		}
	}
	for _, n := range names {
		if _, seen := index[n]; !seen {
			visit(n)
		}
	}
	return sccs
}

// constVal is the three-valued truth of a condition element:
// statically true, statically false, or unknown.
type constVal int

const (
	constUnknown constVal = iota
	constTrue
	constFalse
)

func (v constVal) negate() constVal {
	switch v {
	case constTrue:
		return constFalse
	case constFalse:
		return constTrue
	}
	return constUnknown
}

// foldAnd/foldOr are three-valued && / ||: `check || true` and
// `check && false` are constant whatever check does; short-circuit
// makes the fold exact for a left-associative AND-OR list.
func foldAnd(a, b constVal) constVal {
	if a == constFalse || b == constFalse {
		return constFalse
	}
	if a == constTrue && b == constTrue {
		return constTrue
	}
	return constUnknown
}

func foldOr(a, b constVal) constVal {
	if a == constTrue || b == constTrue {
		return constTrue
	}
	if a == constFalse && b == constFalse {
		return constFalse
	}
	return constUnknown
}

// knownBuiltins are names `command -v` always resolves, so the
// query exits 0. External programs are excluded: their presence
// is not statically known.
var knownBuiltins = map[string]bool{
	":": true, ".": true, "break": true, "continue": true,
	"eval": true, "exec": true, "exit": true, "export": true,
	"readonly": true, "return": true, "set": true, "shift": true,
	"times": true, "trap": true, "unset": true, "alias": true,
	"bg": true, "cd": true, "command": true, "fc": true,
	"fg": true, "getopts": true, "hash": true, "jobs": true,
	"kill": true, "newgrp": true, "pwd": true, "read": true,
	"test": true, "[": true, "type": true, "ulimit": true,
	"umask": true, "unalias": true, "wait": true, "true": true,
	"false": true, "echo": true, "printf": true, "local": true,
	"declare": true, "typeset": true, "let": true, "source": true,
	"builtin": true, "help": true, "enable": true,
}

// segmentConstant evaluates one condition segment: the constant
// builtins (:/true/false, arguments ignored) under optional
// assignments, `!` negation, time, or command/builtin prefix;
// an assignment-only segment (status 0, unless a substitution
// supplies the status); and `command -v <builtin>` (status 0).
// header=true for the segment carrying the while/until keyword.
func segmentConstant(seg segmentInfo, header bool) constVal {
	toks := seg.toks
	for len(toks) > 0 {
		switch toks[0] {
		case "then", "else", "do", "elif":
			toks = toks[1:]
		default:
			goto leaders
		}
	}
leaders:
	if header && len(toks) > 0 && (toks[0] == "while" || toks[0] == "until") {
		toks = toks[1:]
	}
	negated := false
	sawAssignment, sawSubst := false, false
	for len(toks) > 0 {
		switch {
		case toks[0] == "!":
			negated = !negated
			toks = toks[1:]
		case isAssignmentPrefix(toks[0]):
			sawAssignment = true
			if strings.Contains(toks[0], "$(") || strings.Contains(toks[0], "`") {
				sawSubst = true
			}
			toks = toks[1:]
		case toks[0] == "time":
			toks = toks[1:]
			if len(toks) > 0 && toks[0] == "-p" {
				toks = toks[1:]
			}
		case toks[0] == "command":
			rest := toks[1:]
			query := false
			for len(rest) > 0 && isFlagCluster(rest[0], "pvV") {
				if strings.ContainsAny(rest[0], "vV") {
					query = true
				}
				rest = rest[1:]
			}
			if len(rest) > 0 && rest[0] == "--" && !query {
				rest = rest[1:]
			}
			if query {
				if len(rest) > 0 && knownBuiltins[rest[0]] {
					return applyNegation(constTrue, negated)
				}
				return constUnknown
			}
			toks = rest
		case toks[0] == "builtin":
			toks = toks[1:]
		default:
			goto constant
		}
	}
constant:
	if len(toks) == 0 {
		if sawAssignment && !sawSubst {
			return applyNegation(constTrue, negated)
		}
		return constUnknown
	}
	switch toks[0] {
	case ":", "true":
		return applyNegation(constTrue, negated)
	case "false":
		return applyNegation(constFalse, negated)
	}
	return constUnknown
}

func applyNegation(v constVal, negated bool) constVal {
	if negated {
		return v.negate()
	}
	return v
}

// pipelineNegated counts leading `!` on a pipeline's first
// segment (negation binds the whole pipeline, whose status is
// its last command's).
func pipelineNegated(seg segmentInfo, header bool) bool {
	toks := seg.toks
	for len(toks) > 0 {
		switch toks[0] {
		case "then", "else", "do", "elif":
			toks = toks[1:]
		default:
			goto leaders
		}
	}
leaders:
	if header && len(toks) > 0 && (toks[0] == "while" || toks[0] == "until") {
		toks = toks[1:]
	}
	negated := false
	for len(toks) > 0 {
		switch toks[0] {
		case "!":
			negated = !negated
			toks = toks[1:]
		case "time":
			toks = toks[1:]
		case "-p":
			toks = toks[1:]
		default:
			return negated
		}
	}
	return negated
}

// segmentStartsDo reports whether a segment begins with the
// `do` keyword. segmentLeadKeyword strips do, so it cannot be
// used to find a loop body.
func segmentStartsDo(seg segmentInfo) bool {
	return len(seg.toks) > 0 && seg.toks[0] == "do"
}

// loopCondition finds the `do` belonging to the while/until
// header at segs[i] and evaluates the whole condition list up to
// it: `;`-separated AND-OR lists, only the last deciding
// (`while check; :; do …` is unconditional, `while :; check; do
// …` is not), with ||/&& constant folding and pipeline status
// from the last command. A backgrounded deciding list exits 0.
// ok=false when segs[i] is not a loop header or no matching `do`
// exists. unconditional reports a loop that can never exit by
// its condition.
func loopCondition(segs []segmentInfo, i int) (doIdx int, unconditional, ok bool) {
	toks := segs[i].toks
	for len(toks) > 0 && (toks[0] == "then" || toks[0] == "else" || toks[0] == "do") {
		toks = toks[1:]
	}
	if len(toks) == 0 || (toks[0] != "while" && toks[0] != "until") {
		return 0, false, false
	}
	until := toks[0] == "until"
	// A compound command opening inside the header segment
	// (`while if check; …`) nests its own do/then/fi.
	depth := 0
	if len(toks) > 1 && compoundOpeners[toks[1]] {
		depth = 1
	}
	doIdx = -1
	for j := i + 1; j < len(segs); j++ {
		lead := segmentLeadKeyword(segs[j])
		switch {
		case segmentStartsDo(segs[j]) && depth == 0:
			doIdx = j
		case compoundOpeners[lead]:
			depth++
		case compoundClosers[lead]:
			depth--
			if depth < 0 {
				return 0, false, false
			}
		}
		if doIdx >= 0 {
			break
		}
	}
	if doIdx < 0 {
		return 0, false, false
	}
	// Evaluate condition segments i..doIdx-1. Elements are
	// pipelines (joined by |); elements join into AND-OR lists
	// by && / ||; lists separate by ; / newline / & / braces.
	// Only the last list decides.
	deciding := constUnknown
	listVal := constUnknown
	listStarted := false
	var elem []int // pipeline segment indices
	flushElem := func(joiner string) {
		if len(elem) == 0 {
			return
		}
		last := elem[len(elem)-1]
		v := segmentConstant(segs[last], last == i)
		if len(elem) > 1 {
			v = applyNegation(v, pipelineNegated(segs[elem[0]], elem[0] == i))
		}
		if !listStarted {
			listVal = v
			listStarted = true
		} else if joiner == "&&" {
			listVal = foldAnd(listVal, v)
		} else {
			listVal = foldOr(listVal, v)
		}
		elem = nil
	}
	joiner := ""
	for j := i; j < doIdx; j++ {
		elem = append(elem, j)
		seps := segs[j].sepsAfter
		switch {
		case hasSep(seps, "|"):
			// pipeline continues
		case hasSep(seps, "&&"):
			flushElem(joiner)
			joiner = "&&"
		case hasSep(seps, "||"):
			flushElem(joiner)
			joiner = "||"
		default:
			flushElem(joiner)
			joiner = ""
			deciding = listVal
			if hasSep(seps, "&") {
				deciding = constTrue // async list exits 0
			}
			listVal = constUnknown
			listStarted = false
		}
	}
	flushElem(joiner)
	if listStarted {
		deciding = listVal
	}
	unconditional = !until && deciding == constTrue ||
		until && deciding == constFalse
	return doIdx, unconditional, true
}

// blockedSpawnLoop catches an unconditional loop spawning a
// background job every iteration with no pacing:
// `while :; do cmd & done`. Input-bounded loops
// (`while read …; do process "$line" & done`) and paced loops
// (unconditional foreground sleep or wait in the body) stay
// allowed.
func blockedSpawnLoop(segs []segmentInfo) bool {
	var inDefBody map[int]bool // lazy: sleep inside a def paces nothing
	for i := range segs {
		doIdx, unconditional, ok := loopCondition(segs, i)
		if !ok || !unconditional {
			continue
		}
		if inDefBody == nil {
			inDefBody = map[int]bool{}
			for j, seg := range segs {
				if _, compoundKw, isDef := forkBombFuncDef(seg); isDef {
					for _, k := range functionBodySegs(segs, j, compoundKw) {
						inDefBody[k] = true
					}
				}
			}
		}
		spawns := false
		paced := false
		depth := 1
		var pace pacingContext
		pace.loopDepth = 1 // credit only at this loop's own level
		for j := doIdx; j < len(segs); j++ {
			// Depth by lead keyword, including the do segment
			// itself when it carries a nested header
			// ([do,while,read,x]). segmentCommandWord strips
			// while/until and must not be used here.
			lead := segmentLeadKeyword(segs[j])
			if lead == "done" {
				depth--
				if depth <= 0 {
					// The loop's own done; `done &`
					// backgrounds the loop once, it is
					// not a per-iteration spawn.
					break
				}
			}
			pace.closeFirst(lead)
			if hasSep(segs[j].sepsAfter, "&") {
				spawns = true
			}
			if word := segmentCommandWord(segs[j]); !inDefBody[j] &&
				pace.loopDepth == 1 && pace.condDepth == 0 &&
				!hasSep(segs[j].sepsBefore, "&&") &&
				!hasSep(segs[j].sepsBefore, "||") &&
				!segmentBackgrounded(segs, j) &&
				(word == "wait" || word == "sleep" && sleepPaces(segs[j])) {
				paced = true
			}
			switch lead {
			case "while", "until", "for", "select":
				depth++
			}
			pace.open(lead)
		}
		if spawns && !paced {
			return true
		}
	}
	return false
}
