package security

import "strings"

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
// loops, $0 self-re-exec outside a constant-true loop, xargs
// fan-out, eval-constructed names, calls to functions defined
// outside the command), so F-21 stays open until the resource leg
// (RLIMIT class) lands. Known FP class: legit bounded parallel
// recursion (parallel tree walk, parallel fib with a base case) —
// a base-case exemption is unsafe because a decorative guard with
// non-decrementing calls is indistinguishable without proving the
// guard variable and decrement. Unquoted-heredoc body text also
// stays checked (expansions in it execute); quoted-heredoc bodies
// are literal data and are dropped before this leg (security.go).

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
		return compoundBodySegs(segs, header)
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
			return compoundBodySegs(segs, header+1)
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

// compoundBodySegs returns segment indices from the compound
// opener at segs[start] through its matching closer, counting
// nested compound commands by lead keyword. Properly nested
// shell keeps one depth counter exact across if/while/for/case.
func compoundBodySegs(segs []segmentInfo, start int) []int {
	var body []int
	depth := 0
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
			switch rest[0] {
			case "-p", "--":
				rest = rest[1:]
			case "-v", "-V":
				return "", false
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
			case rest[0] == "-a" && len(rest) > 1:
				rest = rest[2:]
			case rest[0] == "-c" || rest[0] == "-l" || rest[0] == "--":
				rest = rest[1:]
			default:
				return rest[0], true
			}
		}
		return "", false
	}
	return toks[0], false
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
func blockedRecursiveFunction(segs []segmentInfo) bool {
	bodies := map[string][][]int{}
	var names []string
	for i, seg := range segs {
		name, compoundKw, ok := forkBombFuncDef(seg)
		if !ok {
			continue
		}
		body := functionBodySegs(segs, i, compoundKw)
		if body == nil {
			continue
		}
		if _, seen := bodies[name]; !seen {
			names = append(names, name)
		}
		bodies[name] = append(bodies[name], body)
	}
	if len(names) == 0 {
		return false
	}
	var calls []forkBombCall
	adj := map[string][]string{}
	for _, from := range names {
		for _, body := range bodies[from] {
			slept := false
			for _, j := range body {
				if _, _, isDef := forkBombFuncDef(segs[j]); isDef {
					continue // nested definition header, not a call
				}
				if segmentCommandWord(segs[j]) == "sleep" &&
					!segmentBackgrounded(segs, j) {
					slept = true
					continue
				}
				target, indirection := segmentCallTarget(segs[j])
				if _, defined := bodies[target]; !defined {
					continue
				}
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

// constantTrueLoopHeader reports whether a segment is a
// while/until header whose condition is a constant builtin
// (:/true/false, arguments ignored) under optional assignments,
// `!` negation, time, or command/builtin prefix, making the loop
// unconditional: `while : x`, `until false x`, `while ! false`.
func constantTrueLoopHeader(seg segmentInfo) bool {
	toks := seg.toks
	// Only body keywords may lead the loop header; the
	// while/until itself must stay.
	for len(toks) > 0 && (toks[0] == "then" || toks[0] == "else" || toks[0] == "do") {
		toks = toks[1:]
	}
	if len(toks) < 2 || (toks[0] != "while" && toks[0] != "until") {
		return false
	}
	// The header must end the condition list: `while true && x`
	// or `while true | cat` is not constant.
	for _, s := range seg.sepsAfter {
		if s != ";" && s != "\n" && s != "\r" {
			return false
		}
	}
	negated := false
	rest := toks[1:]
	for len(rest) > 0 {
		switch {
		case rest[0] == "!":
			negated = !negated
			rest = rest[1:]
		case isAssignmentPrefix(rest[0]):
			rest = rest[1:]
		case rest[0] == "time":
			rest = rest[1:]
			if len(rest) > 0 && rest[0] == "-p" {
				rest = rest[1:]
			}
		case rest[0] == "command" || rest[0] == "builtin":
			rest = rest[1:]
			for len(rest) > 0 && (rest[0] == "-p" || rest[0] == "--") {
				rest = rest[1:]
			}
		default:
			goto constant
		}
	}
constant:
	if len(rest) == 0 {
		return false
	}
	var truth bool
	switch rest[0] {
	case ":", "true":
		truth = true
	case "false":
		truth = false
	default:
		return false
	}
	if negated {
		truth = !truth
	}
	return toks[0] == "while" && truth || toks[0] == "until" && !truth
}

// blockedSpawnLoop catches a constant-true loop spawning a
// background job every iteration with no pacing:
// `while :; do cmd & done`. Input-bounded loops
// (`while read …; do process "$line" & done`) and paced loops
// (foreground sleep or wait in the body) stay allowed.
func blockedSpawnLoop(segs []segmentInfo) bool {
	for i, seg := range segs {
		if !constantTrueLoopHeader(seg) {
			continue
		}
		// The do segment must immediately follow the header; an
		// intervening segment is part of the condition list
		// (`while :; check; do …` exits when check fails).
		doIdx := i + 1
		if doIdx >= len(segs) || len(segs[doIdx].toks) == 0 ||
			segs[doIdx].toks[0] != "do" {
			continue
		}
		spawns := false
		paced := false
		depth := 1
		for j := doIdx; j < len(segs); j++ {
			// Depth by lead keyword, including the do segment
			// itself when it carries a nested header
			// ([do,while,read,x]). segmentCommandWord strips
			// while/until and must not be used here.
			switch lead := segmentLeadKeyword(segs[j]); {
			case lead == "while" || lead == "until" ||
				lead == "for" || lead == "select":
				depth++
			case lead == "done":
				depth--
				if depth <= 0 {
					// The loop's own done; `done &`
					// backgrounds the loop once, it is
					// not a per-iteration spawn.
					j = len(segs)
					continue
				}
			}
			if hasSep(segs[j].sepsAfter, "&") {
				spawns = true
			}
			if word := segmentCommandWord(segs[j]); (word == "sleep" || word == "wait") &&
				!segmentBackgrounded(segs, j) {
				paced = true
			}
		}
		if spawns && !paced {
			return true
		}
	}
	return false
}
