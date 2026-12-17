package security

import (
	"path/filepath"
	"strings"

	"github.com/irfan/orion/internal/accessmode"
)

// Script-form extraction + scan (egress/script contract r61, D5
// slice 4). DetectEgress (slices 2-3) says a command carries a
// script form and names it; this file says exactly which bytes
// that form will execute, so the tools-layer resolver can hash,
// scan and bind them at gate time and re-check at the exec seam.
// Pure string analysis, reusing the detector tokenisation — no
// filesystem, no DNS, no execution. Forms the detector does not
// detect are not returned (parity: binding never invents a form
// the fresh-approval set does not know), except clean inline code,
// which is returned so the exec seam can still refuse a metadata
// literal inside it (D5 table) without making it fresh-approved.

// ScriptFormKind values for ScriptForm.Form.
const (
	ScriptFormFile         = "file"          // interpreter/source/direct script file operand
	ScriptFormInline       = "inline"        // -c/-e/--eval/awk program; Code carries bytes
	ScriptFormModule       = "module"        // python -m module: unbound by construction
	ScriptFormStdinUnbound = "stdin-unbound" // code from an unbound stdin producer
	ScriptFormStdinNetwork = "stdin-network" // code from a network producer: refuse
	ScriptFormStdinFile    = "stdin-file"    // < file / plain cat file | interp: Operand binds
	ScriptFormHeredoc      = "heredoc"       // Code carries body bytes
	ScriptFormHerestring   = "herestring"    // Code carries the word bytes
	ScriptFormMake         = "make"          // Operand = -f file or "" (search), Target set
	ScriptFormGoRun        = "go-run"        // Files = named .go operands
	ScriptFormGoPackage    = "go-package"    // go run . / dir: package unbound
	ScriptFormJar          = "jar"           // java -jar: unscanned binary
	ScriptFormDirect       = "direct"        // ./exe or script-extension path
	ScriptFormRemote       = "remote"        // deno/bun run https://…: remote code unbound
)

// ScriptForm is one script execution form with its identity
// operand. Cwds is the possible-cwd union at that segment, as
// written relative to the resolver base ("" = base, "?" =
// unresolvable, otherwise a relative or absolute path): a failed
// `cd` leaves the shell where it was, so every possible cwd's
// file is part of the identity (contract D3 cd rule).
type ScriptForm struct {
	Binary  string
	Kind    string // payload-scan kind: python/node/…/shell/awk/java/go/make/""
	Form    string
	Operand string
	Code    string
	Files   []string
	Dir     string // make -C directory as written
	Target  string // make target
	Cwds    []string
}

// ScriptForms returns the script forms in cmd in segment order.
func ScriptForms(cmd string) []ScriptForm {
	var out []ScriptForm
	scriptForms(cmd, 0, []string{""}, &out)
	return out
}

// ScriptFormsArgv returns the script forms in one argv segment
// (egress slice 5, D7c launch binary/app argv): same extraction
// as the shell path, token-wise. Argv carries no redirections,
// heredocs or pipe producer, so stdin forms are unbound by
// construction and redirection-shaped tokens are ordinary
// operands, never stripped.
func ScriptFormsArgv(tokens []string) []ScriptForm {
	if len(tokens) == 0 {
		return nil
	}
	var out []ScriptForm
	scriptSegment(tokens, nil, nil, 0, []string{""}, &out, true)
	return out
}

type cdPending struct {
	prev    []string
	targets []string
}

func scriptForms(cmd string, depth int, cwds []string, out *[]ScriptForm) {
	if strings.TrimSpace(cmd) == "" || depth > maxSubstDepth {
		return
	}
	cleaned := stripShellComments(stripHeredocBodies(cmd))
	segs := splitSegmentInfos(tokenize(cleaned))
	docs := parseHeredocs(cmd)
	docIdx := 0
	var pending *cdPending
	var shadow []string // cwds before an &&-applied cd; union returns at chain break
	type frame struct {
		cwds, shadow []string
		pending      *cdPending
	}
	var stack []frame
	for i, seg := range segs {
		if hasSep(seg.sepsBefore, "(") {
			stack = append(stack, frame{cwds, shadow, pending})
			shadow, pending = nil, nil
		}
		if hasSep(seg.sepsBefore, ")") && len(stack) > 0 {
			f := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			cwds, shadow, pending = f.cwds, f.shadow, f.pending
		}
		if pending != nil {
			switch {
			case hasSep(seg.sepsBefore, "&&"):
				shadow = pending.prev
				cwds = pending.targets
			case hasSep(seg.sepsBefore, "||"):
				cwds = pending.prev // script runs only if cd failed
			default:
				cwds = unionCwds(pending.prev, pending.targets)
			}
			pending = nil
		} else if shadow != nil && (hasSep(seg.sepsBefore, ";") || hasSep(seg.sepsBefore, "\n")) {
			// Chain break: the cd may have failed, so both the
			// pre-cd and post-cd directories are possible again.
			cwds = unionCwds(cwds, shadow)
			shadow = nil
		}
		// Heredoc bodies are consumed in operator order.
		var doc *heredoc
		for _, tok := range seg.toks {
			if isHeredocOp(tok) && docIdx < len(docs) {
				d := docs[docIdx]
				doc = &d
				docIdx++
				break
			}
		}
		var producer []string
		if hasSep(seg.sepsBefore, "|") && i > 0 {
			producer = segs[i-1].toks
		}
		if cd := cdTarget(seg.toks); cd != nil {
			pending = &cdPending{prev: cwds, targets: cdTargets(cwds, *cd)}
			continue
		}
		scriptSegment(seg.toks, producer, doc, depth, cwds, out, false)
	}
	for _, inner := range substitutionBodies(cleaned) {
		scriptForms(inner, depth+1, cwds, out)
	}
}

func unionCwds(a, b []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, c := range append(append([]string{}, a...), b...) {
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	if len(out) > 4 {
		return []string{"?"} // union overflow: unresolvable, fail closed
	}
	return out
}

// cdTarget returns the literal cd/pushd target, "?" for an
// unresolvable cd form, or nil when the segment is not a cd.
func cdTarget(toks []string) *string {
	toks, _ = resolveWrappers(stripAllRedirections(toks))
	if len(toks) == 0 {
		return nil
	}
	base := filepath.Base(strings.Trim(toks[0], `"'`))
	switch base {
	case "popd":
		q := "?"
		return &q
	case "cd", "pushd":
	default:
		return nil
	}
	for _, a := range toks[1:] {
		a = strings.Trim(a, `"'`)
		if a == "--" {
			continue
		}
		if strings.HasPrefix(a, "-") && a != "-" {
			continue
		}
		if a == "-" || strings.ContainsAny(a, "$`~*?[") {
			q := "?"
			return &q
		}
		return &a
	}
	q := "?" // bare cd goes home: not the resolver base
	return &q
}

func cdTargets(cwds []string, target string) []string {
	if target == "?" {
		return []string{"?"}
	}
	var out []string
	for _, cwd := range cwds {
		switch {
		case filepath.IsAbs(target):
			out = append(out, filepath.Clean(target))
		case cwd == "?":
			out = append(out, "?")
		case cwd == "":
			out = append(out, filepath.Clean(target))
		case filepath.IsAbs(cwd):
			out = append(out, filepath.Join(cwd, target))
		default:
			out = append(out, filepath.Join(cwd, target))
		}
	}
	return unionCwds(out, nil)
}

func isHeredocOp(tok string) bool {
	t := tok
	for len(t) > 0 && t[0] >= '0' && t[0] <= '9' {
		t = t[1:]
	}
	return strings.HasPrefix(t, "<<") && !strings.HasPrefix(t, "<<<")
}

// stripAllRedirections drops redirection tokens (glued or
// separate-target) so operand extraction sees the real arguments.
// Process substitution <(...) is kept: it is not a redirection.
func stripAllRedirections(toks []string) []string {
	var out []string
	for i := 0; i < len(toks); i++ {
		if strings.Contains(toks[i], "(") {
			out = append(out, toks[i])
			continue
		}
		if consumed, ok := redirectionConsumed(toks[i]); ok {
			if consumed == 2 {
				i++ // skip separate target
			}
			continue
		}
		out = append(out, toks[i])
	}
	return out
}

// stdinSource classifies where a segment's stdin code comes from:
// heredoc/herestring/redirect-file in the segment itself, else a
// pipe producer (plain cat file binds, network producer refuses,
// anything else is unbound), else "" (terminal/unknown stdin).
func stdinSource(toks, producer []string, doc *heredoc) (form, operand, code string) {
	for i, tok := range toks {
		t := tok
		for len(t) > 0 && t[0] >= '0' && t[0] <= '9' {
			t = t[1:]
		}
		switch {
		case strings.HasPrefix(t, "<<<"):
			word := strings.TrimPrefix(t, "<<<")
			if word == "" && i+1 < len(toks) {
				word = toks[i+1]
			}
			return ScriptFormHerestring, "", stripOuterQuotes(strings.Trim(word, `"'`)) + "\n"
		case strings.HasPrefix(t, "<<"):
			if doc != nil {
				body := strings.Join(doc.lines, "\n")
				if len(doc.lines) > 0 {
					body += "\n"
				}
				return ScriptFormHeredoc, "", body
			}
			return ScriptFormStdinUnbound, "", ""
		case strings.HasPrefix(t, "<") && !strings.HasPrefix(t, "<(") && !strings.HasPrefix(t, "<&"):
			target := strings.TrimPrefix(t, "<")
			if target == "" && i+1 < len(toks) {
				target = toks[i+1]
			}
			target = strings.Trim(target, `"'`)
			if target != "" && !strings.HasPrefix(target, "/dev/") {
				return ScriptFormStdinFile, target, ""
			}
			return ScriptFormStdinUnbound, "", ""
		}
	}
	if producer != nil {
		ptoks, _ := resolveWrappers(stripAllRedirections(producer))
		if len(ptoks) > 0 {
			pbase := filepath.Base(strings.Trim(ptoks[0], `"'`))
			pargs := ptoks[1:]
			if pbase == "cat" {
				var files []string
				for _, a := range pargs {
					if !strings.HasPrefix(a, "-") {
						files = append(files, strings.Trim(a, `"'`))
					}
				}
				if len(files) == 1 {
					return ScriptFormStdinFile, files[0], ""
				}
				return ScriptFormStdinUnbound, "", ""
			}
			if _, ok := networkBinaryForm(pbase, pargs); ok {
				return ScriptFormStdinNetwork, pbase, ""
			}
			if _, ok := packageForm(pbase, pargs); ok {
				return ScriptFormStdinNetwork, pbase, ""
			}
			for _, tok := range ptoks {
				if len(extractURLs(tok)) > 0 {
					return ScriptFormStdinNetwork, pbase, ""
				}
			}
		}
		return ScriptFormStdinUnbound, "", ""
	}
	return "", "", ""
}

func scriptSegment(toks, producer []string, doc *heredoc, depth int, cwds []string, out *[]ScriptForm, argv bool) {
	var stdinForm, stdinOperand, stdinCode string
	if !argv {
		stdinForm, stdinOperand, stdinCode = stdinSource(toks, producer, doc)
		toks = stripAllRedirections(toks)
	}
	toks, inners := resolveWrappers(toks)
	for _, inner := range inners {
		scriptForms(inner, depth+1, cwds, out)
	}
	if len(toks) == 0 {
		return
	}
	raw := strings.Trim(toks[0], `"'`)
	if raw == "" {
		return
	}
	args := toks[1:]
	relative := strings.Contains(raw, "/") && !filepath.IsAbs(raw)
	base := filepath.Base(raw)
	add := func(f ScriptForm) {
		f.Cwds = append([]string{}, cwds...)
		*out = append(*out, f)
	}
	// stdinCodeForm builds the stdin form for an interpreter/shell
	// reading its program from stdin.
	stdinCodeForm := func(binary, kind string) ScriptForm {
		switch stdinForm {
		case ScriptFormHeredoc, ScriptFormHerestring:
			return ScriptForm{Binary: binary, Kind: kind, Form: stdinForm, Code: stdinCode}
		case ScriptFormStdinFile:
			return ScriptForm{Binary: binary, Kind: kind, Form: stdinForm, Operand: stdinOperand}
		case ScriptFormStdinNetwork:
			return ScriptForm{Binary: binary, Kind: kind, Form: stdinForm, Operand: stdinOperand}
		default:
			return ScriptForm{Binary: binary, Kind: kind, Form: ScriptFormStdinUnbound}
		}
	}

	if base == "find" && !relative {
		for i, a := range args {
			if (a == "-exec" || a == "-execdir") && i+1 < len(args) {
				inner := args[i+1:]
				if j := indexOf(inner, "+"); j >= 0 {
					inner = inner[:j]
				}
				scriptSegment(inner, nil, nil, depth, cwds, out, argv)
			}
		}
		return
	}
	if relative {
		// ./python3 x.py executes x.py: the interpreter form, not
		// merely the local binary, is the identity to bind.
		if kind, ok := interpreterKind(base); ok {
			scriptInterpreter(base, kind, args, stdinCodeForm, add)
			return
		}
		add(ScriptForm{Binary: raw, Kind: scriptKindForPath(raw), Form: ScriptFormDirect, Operand: raw})
		return
	}
	if kind, ok := interpreterKind(base); ok {
		scriptInterpreter(base, kind, args, stdinCodeForm, add)
		return
	}
	switch base {
	case "bash", "sh", "dash", "zsh", "ksh", "fish":
		for i := 0; i < len(args); i++ {
			a := strings.Trim(args[i], `"'`)
			switch {
			case a == "--version" || a == "--help" || a == "-h":
				return
			case isShellCommandFlag(a):
				if i+1 < len(args) {
					scriptForms(stripOuterQuotes(args[i+1]), depth+1, cwds, out)
				}
				return
			case strings.HasPrefix(a, "-") && a != "-":
				continue
			case a == "-":
				add(stdinCodeForm(base, "shell"))
				return
			default:
				add(ScriptForm{Binary: base, Kind: "shell", Form: ScriptFormFile, Operand: a})
				return
			}
		}
		add(stdinCodeForm(base, "shell"))
	case "source", ".":
		if len(args) > 0 {
			add(ScriptForm{Binary: base, Kind: "shell", Form: ScriptFormFile, Operand: strings.Trim(args[0], `"'`)})
		}
	case "make", "gmake":
		if f, ok := makeForm(base, args); ok {
			add(f)
		}
	case "go":
		if len(args) > 0 && args[0] == "run" {
			add(goRunForm(args[1:]))
		}
	case "java":
		for i, a := range args {
			if a == "-jar" && i+1 < len(args) {
				add(ScriptForm{Binary: "java", Form: ScriptFormJar, Operand: strings.Trim(args[i+1], `"'`)})
				return
			}
			if strings.HasSuffix(a, ".java") {
				add(ScriptForm{Binary: "java", Kind: "java", Form: ScriptFormFile, Operand: strings.Trim(a, `"'`)})
				return
			}
		}
	default:
		if hasScriptExtension(base) {
			add(ScriptForm{Binary: raw, Kind: scriptKindForPath(raw), Form: ScriptFormDirect, Operand: raw})
		}
	}
}

func scriptKindForPath(p string) string {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".py":
		return "python"
	case ".js", ".mjs", ".ts":
		return "node"
	case ".pl":
		return "perl"
	case ".rb":
		return "ruby"
	case ".php":
		return "php"
	case ".lua":
		return "lua"
	case ".awk":
		return "awk"
	case ".r":
		return "Rscript"
	case ".sh", ".bash", ".zsh":
		return "shell"
	case ".go":
		return "go"
	}
	return ""
}

func scriptInterpreter(base, kind string, args []string, stdinCodeForm func(string, string) ScriptForm, add func(ScriptForm)) {
	payloadKind := kind
	if kind == "deno" || base == "bun" {
		payloadKind = "node"
	}
	if kind == "deno" || base == "bun" {
		if len(args) > 0 && args[0] == "run" {
			operand := firstOperand(args[1:])
			if strings.Contains(operand, "://") {
				add(ScriptForm{Binary: base, Kind: payloadKind, Form: ScriptFormRemote, Operand: operand})
			} else if operand != "" {
				add(ScriptForm{Binary: base, Kind: payloadKind, Form: ScriptFormFile, Operand: operand})
			} else {
				add(ScriptForm{Binary: base, Kind: payloadKind, Form: ScriptFormStdinUnbound})
			}
			return
		}
		if len(args) > 0 && (args[0] == "eval" || args[0] == "-e") {
			code := ""
			if len(args) > 1 {
				code = stripOuterQuotes(args[1])
			}
			add(ScriptForm{Binary: base, Kind: payloadKind, Form: ScriptFormInline, Code: code})
			return
		}
		if base == "bun" && len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			add(ScriptForm{Binary: base, Kind: payloadKind, Form: ScriptFormFile, Operand: strings.Trim(args[0], `"'`)})
			return
		}
	}
	if len(args) == 1 && (args[0] == "-v" || args[0] == "-V") {
		return
	}
	// Inline code args (denylist extraction, no second flag table).
	if kind != "awk" {
		if spec, ok := interpreterSpecs[kind]; ok {
			if codes := extractCodeArgs(args, spec); len(codes) > 0 {
				add(ScriptForm{Binary: base, Kind: payloadKind, Form: ScriptFormInline, Code: strings.Join(codes, "\n")})
				return
			}
		}
	}
	spec := interpreterSpecs[kind]
	for i := 0; i < len(args); i++ {
		a := strings.Trim(args[i], `"'`)
		switch {
		case a == "--version" || a == "-version" || a == "--help" || a == "-h" || a == "--check":
			return
		case kind == "python" && a == "-m":
			mod := ""
			if i+1 < len(args) {
				mod = strings.Trim(args[i+1], `"'`)
			}
			add(ScriptForm{Binary: base, Kind: kind, Form: ScriptFormModule, Operand: mod})
			return
		case (kind == "php" || kind == "awk") && (a == "-f" || strings.HasPrefix(a, "-f") && len(a) > 2):
			file := strings.TrimPrefix(a, "-f")
			if file == "" && i+1 < len(args) {
				i++
				file = strings.Trim(args[i], `"'`)
			}
			if file != "" {
				add(ScriptForm{Binary: base, Kind: kind, Form: ScriptFormFile, Operand: file})
			}
			if kind == "php" {
				return
			}
			// awk may carry several -f files; keep scanning.
		case isCodeFlag(a, spec):
			return // inline handled above; no code operand found
		case strings.HasPrefix(a, "-") && a != "-":
			if flagTakesOperand(a, spec) && !strings.Contains(a, "=") && len(a) == 2 {
				i++
			}
			continue
		case a == "-":
			add(stdinCodeForm(base, payloadKind))
			return
		default:
			if kind == "awk" {
				add(ScriptForm{Binary: base, Kind: kind, Form: ScriptFormInline, Code: stripOuterQuotes(args[i])})
				return
			}
			add(ScriptForm{Binary: base, Kind: payloadKind, Form: ScriptFormFile, Operand: a})
			return
		}
	}
	// Bare interpreter (or awk -f only): program from stdin / files.
	if kind == "awk" {
		return // -f forms already added; bare awk reads data, program required
	}
	add(stdinCodeForm(base, payloadKind))
}

func makeForm(base string, args []string) (ScriptForm, bool) {
	f := ScriptForm{Binary: base, Kind: "make", Form: ScriptFormMake}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--version" || a == "--help" || a == "-h" || a == "-v":
			return f, false
		case a == "-C" || a == "--directory":
			if i+1 < len(args) {
				i++
				f.Dir = strings.Trim(args[i], `"'`)
			}
		case strings.HasPrefix(a, "--directory="):
			f.Dir = strings.TrimPrefix(a, "--directory=")
		case a == "-f" || a == "--file" || a == "--makefile":
			if i+1 < len(args) {
				i++
				f.Operand = strings.Trim(args[i], `"'`)
			}
		case strings.HasPrefix(a, "--file="):
			f.Operand = strings.TrimPrefix(a, "--file=")
		case strings.HasPrefix(a, "--makefile="):
			f.Operand = strings.TrimPrefix(a, "--makefile=")
		case a == "-j" || a == "--jobs" || a == "-o" || a == "-W" || a == "-I" || a == "--include-dir":
			i++ // skip operand
		case strings.HasPrefix(a, "-"):
			continue
		default:
			if f.Target == "" && !strings.Contains(a, "=") {
				f.Target = strings.Trim(a, `"'`)
			}
		}
	}
	return f, true
}

func goRunForm(args []string) ScriptForm {
	f := ScriptForm{Binary: "go", Kind: "go", Form: ScriptFormGoPackage, Operand: "."}
	operandFlags := map[string]bool{
		"-tags": true, "-ldflags": true, "-gcflags": true, "-asmflags": true,
		"-exec": true, "-overlay": true, "-mod": true, "-modfile": true,
		"-p": true, "-toolexec": true, "-coverpkg": true, "-workfile": true,
	}
	for i := 0; i < len(args); i++ {
		a := strings.Trim(args[i], `"'`)
		if strings.HasPrefix(a, "-") && a != "-" {
			if operandFlags[a] && !strings.Contains(a, "=") {
				i++
			}
			continue
		}
		if strings.HasSuffix(a, ".go") {
			f.Files = append(f.Files, a)
			continue
		}
		if len(f.Files) == 0 {
			f.Operand = a // package path / dir
		}
		break // first non-.go operand ends the file list
	}
	if len(f.Files) > 0 {
		f.Form = ScriptFormGoRun
		f.Operand = ""
	}
	return f
}

// ScriptScan is the D5 scan verdict over script bytes.
type ScriptScan struct {
	Blocked  bool // blocked-payload analysis: absolute deny
	Metadata bool // D2 metadata literal anywhere in scanned bytes: deny
	Loopback bool // loopback literal: card disclosure, fresh-approved
	Egress   bool // egress/subprocess markers: card disclosure
}

// subprocessMarkers extend the inline egress markers for file
// scan (contract D5: URL literal, socket/http client tokens,
// subprocess/exec tokens).
var subprocessMarkers = []string{
	"subprocess", "os.system", "popen", "child_process", "execsync",
	"runtime.exec", "processbuilder", "shell_exec", "passthru",
	"net.dial", "http.get", "http.post", "urlopen", "webclient",
	"invoke-webrequest", "invoke-restmethod", "downloadstring",
}

// ScanScriptBytes scans script text (already capped by the
// caller at 1 MiB) for blocked payload, D2 literals and egress
// markers. Heuristic disclosure except Blocked/Metadata, which
// are denylist-class refusals.
func ScanScriptBytes(code, kind string, mode accessmode.Mode) ScriptScan {
	// A shebang line is a kernel directive, not a command: fed to
	// the denylist as text it tokenises as `sh <operand>` and
	// blocks every shell script file.
	if strings.HasPrefix(code, "#!") {
		if j := strings.IndexByte(code, '\n'); j >= 0 {
			code = code[j+1:]
		} else {
			code = ""
		}
	}
	var s ScriptScan
	// P0-5: the destructive-shell regex leg is mode-aware like
	// the token checker — full hard-blocks only catastrophic
	// spellings; the gate asks fresh for the rest.
	shellBlocked := destructiveShellCommand
	if mode.Full() {
		shellBlocked = catastrophicShellCommand
	}
	switch kind {
	case "shell":
		s.Blocked = shellBlocked(code) || IsBlockedCommandMode(code, mode)
	case "java", "go", "make", "":
		s.Blocked = shellBlocked(code)
	default:
		s.Blocked = blockedInterpreterPayload(code, kind, &checkCtx{accessMode: mode})
	}
	for _, u := range extractURLs(code) {
		switch classifyURLHost(u) {
		case "metadata":
			s.Metadata = true
		case "loopback":
			s.Loopback = true
		}
	}
	// Bare literals (no scheme): metadata anywhere denies,
	// loopback discloses (contract D2 script-scan asymmetry).
	for _, tok := range strings.FieldsFunc(code, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' ||
			r == '.' || r == ':' || r == '-' || r == '[' || r == ']')
	}) {
		// Bare-literal shape only: a dotted/IP/hostname token, not
		// a version number, time or ratio (12:30, 1.2).
		if !strings.Contains(tok, ".") && !strings.HasPrefix(tok, "[") &&
			!isAbsoluteHostname(tok) {
			continue
		}
		switch cat, _ := classifyHost(tok); cat {
		case "metadata":
			s.Metadata = true
		case "loopback":
			s.Loopback = true
		}
	}
	if inlineEgress(code) {
		s.Egress = true
	} else {
		lower := strings.ToLower(code)
		for _, m := range subprocessMarkers {
			if strings.Contains(lower, m) {
				s.Egress = true
				break
			}
		}
	}
	return s
}
