package security

import "strings"

// F-21 denylist leg (round 205): plain-shell fork-bomb shapes.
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
// (for ((;;)) background spawn, $0 self-re-exec outside a
// constant-true loop, xargs fan-out, eval-constructed names), so
// F-21 stays open until the resource leg (RLIMIT class) lands.

// blockedForkBombShape reports whether the segments contain a
// recursive-function self-pipe/background shape or a
// constant-true loop spawning background jobs unpaced.
func blockedForkBombShape(segs []segmentInfo) bool {
	return blockedRecursiveFunction(segs) || blockedSpawnLoop(segs)
}

// forkBombFuncDef is functionDefName plus the names it rejects:
// the classic `:` and bash's wider function names (`my-func()`).
func forkBombFuncDef(seg segmentInfo) (string, bool) {
	if name, ok := functionDefName(seg); ok {
		return name, true
	}
	toks := stripLeadingKeywords(seg.toks)
	parenHeader := len(seg.sepsAfter) >= 2 &&
		seg.sepsAfter[0] == "(" && seg.sepsAfter[1] == ")"
	if len(toks) == 1 && parenHeader && isForkBombName(toks[0]) {
		return toks[0], true
	}
	if len(toks) == 2 && toks[0] == "function" && isForkBombName(toks[1]) {
		return toks[1], true
	}
	return "", false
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
// or nil if no brace/paren body opens in this command.
func functionBodySegs(segs []segmentInfo, header int) []int {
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

func blockedRecursiveFunction(segs []segmentInfo) bool {
	for i, seg := range segs {
		name, ok := forkBombFuncDef(seg)
		if !ok {
			continue
		}
		body := functionBodySegs(segs, i)
		if body == nil {
			continue
		}
		selfCalls := 0
		anySpawn := false
		anyBackgrounded := false
		paced := false
		for _, j := range body {
			switch segmentCommandWord(segs[j]) {
			case name:
				selfCalls++
				if segmentSpawnContext(segs, j) {
					anySpawn = true
				}
				if segmentBackgrounded(segs, j) {
					anyBackgrounded = true
				}
			case "sleep":
				// A foreground sleep paces a self-reschedule
				// (`poll(){ sleep 60; poll & }`); a backgrounded
				// sleep paces nothing. `wait` does not pace
				// recursion: the child spawns before the wait.
				if !segmentBackgrounded(segs, j) {
					paced = true
				}
			}
		}
		// Branching recursion with a spawn: exponential.
		// A definition alone still blocks — the call can hide
		// behind eval/variables later in the command, and a
		// bomb-shaped body has no legitimate use.
		if selfCalls >= 2 && anySpawn {
			return true
		}
		// Single backgrounded self-call, unpaced: unbounded
		// spawning chain. A single piped foreground self-call
		// (recursive walk through a formatter) stays allowed.
		if selfCalls == 1 && anyBackgrounded && !paced {
			return true
		}
	}
	return false
}

// blockedSpawnLoop catches a constant-true loop spawning a
// background job every iteration with no pacing:
// `while :; do cmd & done`. Input-bounded loops
// (`while read …; do process "$line" & done`) and paced loops
// (foreground sleep or wait in the body) stay allowed.
func blockedSpawnLoop(segs []segmentInfo) bool {
	for i, seg := range segs {
		// Only body keywords may lead the loop header; the
		// while/until itself must stay.
		toks := seg.toks
		for len(toks) > 0 && (toks[0] == "then" || toks[0] == "else" || toks[0] == "do") {
			toks = toks[1:]
		}
		if len(toks) != 2 {
			continue
		}
		constantTrue := toks[0] == "while" && (toks[1] == ":" || toks[1] == "true") ||
			toks[0] == "until" && toks[1] == "false"
		if !constantTrue {
			continue
		}
		// Find the do segment; the body runs to the matching
		// done, counting nested loops.
		doIdx := -1
		for j := i + 1; j < len(segs); j++ {
			if len(segs[j].toks) > 0 && segs[j].toks[0] == "do" {
				doIdx = j
				break
			}
			if len(segs[j].toks) > 0 && segs[j].toks[0] == "done" {
				break
			}
		}
		if doIdx < 0 {
			continue
		}
		spawns := false
		paced := false
		depth := 1
		for j := doIdx; j < len(segs); j++ {
			word := segmentCommandWord(segs[j])
			if j > doIdx {
				switch word {
				case "while", "until", "for":
					depth++
				case "done":
					depth--
					if depth <= 0 {
						j = len(segs)
						continue
					}
				}
			}
			if hasSep(segs[j].sepsAfter, "&") {
				spawns = true
			}
			if (word == "sleep" || word == "wait") && !segmentBackgrounded(segs, j) {
				paced = true
			}
		}
		if spawns && !paced {
			return true
		}
	}
	return false
}
