package security

import (
	"net"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
)

// Egress detection (egress/script contract r61, D2/D3): the gate
// and the shell tool need to know whether a command carries a
// network/script form so it can be fresh-approved with its
// destination/script named on the card, instead of riding a
// standing always-allow earned on a benign command — and whether
// its destination is in the D2 absolute-refusal set (metadata +
// loopback), refused pre-prompt with no rule/--yes rescue. This
// is a heuristic disclosure control, never containment:
// variable/substitution-built destinations, DNS names resolving
// into the set, configured git remotes without a URL literal and
// script-internal egress are stated non-goals (only the sandbox
// proxy contract contains those; script hash/scan binding is
// slice 4, launch argv slice 5).
//
// The detector reuses the denylist tokenisation (tokenize /
// splitSegmentInfos / segmentCommand / interpreterKind) so there
// is no second parser to drift. It is a pure string function: no
// filesystem, no DNS, no execution.

// EgressFormKind classifies one detected egress form.
type EgressFormKind int

const (
	// EgressFormNetworkBinary is a known network binary in
	// command position (curl, wget, git clone, ...). Binary
	// names it; the destination may not be a literal.
	EgressFormNetworkBinary EgressFormKind = iota
	// EgressFormURL is a URL literal in a segment argument.
	// URL carries the literal as written; rendering hygiene
	// (userinfo/query/fragment stripping) is the caller's job.
	EgressFormURL
	// EgressFormHost is a destination host literal in
	// destination position (network-binary operand, host:port,
	// user@host). Host carries it as written.
	EgressFormHost
	// EgressFormScript is a script/interpreter/direct-exec
	// form. Binary names the interpreter/command, Detail the
	// script path, "-m module", "stdin" or "inline". Fresh in
	// slice 3; hash binding to the approved bytes is slice 4 —
	// this form does not claim it.
	EgressFormScript
	// EgressFormPackage is a package-install form. Binary
	// names the package tool, Detail the subcommand.
	EgressFormPackage
)

// EgressForm is one detected network/script form, in segment order.
type EgressForm struct {
	Kind   EgressFormKind
	Binary string // network/script/package forms
	URL    string // EgressFormURL only, literal as written
	Host   string // EgressFormHost only, literal as written
	Detail string // script/package forms
}

// EgressVerdict is the S1 detector verdict: absolute (D2, refuse
// pre-prompt), fresh (D3, prompt every time) or none. Category
// names the absolute class only ("metadata"/"loopback") — the
// destination literal is never echoed into a refusal reason.
type EgressVerdict struct {
	Absolute bool
	Category string
	Forms    []EgressForm
}

// networkBinaries is the D3 minimum set that detects on the binary
// alone. git and openssl are subcommand-gated below (git status /
// openssl version are innocent); scp/ssh/nc are denylist-blocked
// already and never reach detection as an approval question.
var networkBinaries = map[string]bool{
	"curl": true, "wget": true, "yt-dlp": true, "youtube-dl": true,
	"ping": true, "dig": true, "nslookup": true, "host": true,
	"ftp": true, "telnet": true, "aria2c": true,
	"http": true, "https": true, "httpie": true, "rsync": true,
}

// gitNetworkSubcommands are the git subcommands that talk to a
// remote (D3). Local subcommands (status/diff/log/...) never
// detect.
var gitNetworkSubcommands = map[string]bool{
	"clone": true, "fetch": true, "pull": true, "push": true,
	"ls-remote": true,
}

// DetectEgressForms returns the detected forms in cmd (the slice-2
// API, kept for callers that only need the form set).
func DetectEgressForms(cmd string) []EgressForm {
	return DetectEgress(cmd).Forms
}

// DetectEgress returns the D2/D3 verdict for cmd.
func DetectEgress(cmd string) EgressVerdict {
	return detectEgress(cmd, 0)
}

// DetectEgressArgv returns the D2/D3 verdict for one argv segment
// (egress slice 5, D7c): the canonical launch segment is judged
// token-wise exactly as a shell segment, never joined and
// reparsed — shell grammar inside one argv element is inert data
// the launched program receives, not syntax. The URL-literal scan
// matches the shell path (a URL literal detects wherever written;
// a D2 host in it is absolute).
func DetectEgressArgv(tokens []string) EgressVerdict {
	var v EgressVerdict
	add := func(f EgressForm) {
		for _, e := range v.Forms {
			if e == f {
				return
			}
		}
		v.Forms = append(v.Forms, f)
	}
	abs := func(cat string) {
		if cat != "" && !v.Absolute {
			v.Absolute = true
			v.Category = cat
		}
	}
	if len(tokens) == 0 {
		return v
	}
	detectSegment(tokens, 0, add, abs)
	for _, tok := range tokens {
		for _, u := range extractURLs(tok) {
			add(EgressForm{Kind: EgressFormURL, URL: u})
			abs(classifyURLHost(u))
		}
	}
	return v
}

// shellOpenForm reports the D7b shell-open form: xdg-open /
// gio open with an operand delegates to a handler/browser, and a
// browser binary with a URL operand opens that destination. A
// bare browser (no URL) is an app launch, not an egress form.
// The D2 host check rides the URL-literal scan, as in shell.
func shellOpenForm(base string, args []string) (string, bool) {
	operand := ""
	for _, a := range args {
		a = strings.Trim(a, `"'`)
		if a == "--" {
			continue
		}
		if !strings.HasPrefix(a, "-") {
			operand = a
			break
		}
	}
	switch base {
	case "xdg-open":
		if operand != "" {
			return base, true
		}
	case "gio":
		if len(args) > 1 && strings.Trim(args[0], `"'`) == "open" {
			for _, a := range args[1:] {
				if a = strings.Trim(a, `"'`); a != "" && !strings.HasPrefix(a, "-") {
					return "gio open", true
				}
			}
		}
	case "firefox", "chromium", "chromium-browser", "google-chrome",
		"google-chrome-stable", "brave-browser":
		for _, a := range args {
			if len(extractURLs(strings.Trim(a, `"'`))) > 0 {
				return base, true
			}
		}
	}
	return "", false
}

func detectEgress(cmd string, depth int) EgressVerdict {
	if strings.TrimSpace(cmd) == "" || depth > maxSubstDepth {
		return EgressVerdict{}
	}
	// Heredoc bodies and comments are not command grammar (D3):
	// a curl line inside either is text, not a destination.
	cleaned := stripShellComments(stripHeredocBodies(cmd))
	var v EgressVerdict
	add := func(f EgressForm) {
		for _, e := range v.Forms {
			if e == f {
				return // exact duplicates carry no new identity
			}
		}
		v.Forms = append(v.Forms, f)
	}
	abs := func(cat string) {
		if cat != "" && !v.Absolute {
			v.Absolute = true
			v.Category = cat
		}
	}
	for _, seg := range splitSegmentInfos(tokenize(cleaned)) {
		detectSegment(seg.toks, depth, add, abs)
		// URL literal in any segment token (D2/D3): the literal
		// alone detects even in argument position (`echo
		// https://…`), and a D2 host in it is absolute wherever
		// written. A bare host/IP literal does not — innocent
		// literals stay innocent outside destination position.
		// Scanned after the segment form so form order matches
		// slice 2 (binary, then its URL).
		for _, tok := range seg.toks {
			for _, u := range extractURLs(tok) {
				add(EgressForm{Kind: EgressFormURL, URL: u})
				abs(classifyURLHost(u))
			}
		}
	}
	scanHeredocStdin(cmd, cleaned, depth, add, abs)
	// Command/process substitution inner segments are scanned
	// recursively (quoted too; single-quoted is literal text).
	// Unquoted substitutions already surfaced as segments above;
	// exact-duplicate forms are dropped by add.
	for _, inner := range substitutionBodies(cleaned) {
		sub := detectEgress(inner, depth+1)
		for _, f := range sub.Forms {
			add(f)
		}
		if sub.Absolute {
			abs(sub.Category)
		}
	}
	return v
}

// detectSegment classifies one segment's command form.
func detectSegment(toks []string, depth int, add func(EgressForm), abs func(string)) {
	toks, inners := resolveWrappers(toks)
	for _, inner := range inners {
		sub := detectEgress(inner, depth+1)
		for _, f := range sub.Forms {
			add(f)
		}
		if sub.Absolute {
			abs(sub.Category)
		}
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

	// find … -exec <cmd> … : the exec'd command is a segment of
	// its own (the segment already ends at the escaped \;).
	if base == "find" && !relative {
		for i, a := range args {
			if (a == "-exec" || a == "-execdir") && i+1 < len(args) {
				inner := args[i+1:]
				if j := indexOf(inner, "+"); j >= 0 {
					inner = inner[:j]
				}
				detectSegment(inner, depth, add, abs)
			}
		}
		return
	}
	if relative {
		// ./curl is a local file form, not the network binary
		// (D3): direct relative-path execution is a script form.
		add(EgressForm{Kind: EgressFormScript, Binary: raw})
		return
	}
	if binary, ok := networkBinaryForm(base, args); ok {
		if versionHelpArg(binary, args) {
			return // curl --version / git clone --help: no egress
		}
		add(EgressForm{Kind: EgressFormNetworkBinary, Binary: binary})
		scanDestinationOperands(binary, args, add, abs)
		return
	}
	if binary, ok := shellOpenForm(base, args); ok {
		// D7b: shell-open delegates to handler/browser; the
		// destination identity is the URL literal scan's job.
		add(EgressForm{Kind: EgressFormNetworkBinary, Binary: binary})
		return
	}
	if form, ok := packageForm(base, args); ok {
		add(form)
		scanDestinationOperands(base, args, add, abs)
		return
	}
	if _, ok := interpreterKind(base); ok {
		detectInterpreter(base, args, add)
		return
	}
	switch base {
	case "bash", "sh", "dash", "zsh", "ksh", "fish":
		detectShellScript(base, args, depth, add, abs)
	case "source", ".":
		if len(args) > 0 {
			add(EgressForm{Kind: EgressFormScript, Binary: base, Detail: strings.Trim(args[0], `"'`)})
		}
	case "make", "gmake":
		detectMake(base, args, add)
	case "go":
		if len(args) > 0 && args[0] == "run" {
			add(EgressForm{Kind: EgressFormScript, Binary: "go", Detail: "run"})
		}
	case "java":
		for i, a := range args {
			if a == "-jar" && i+1 < len(args) {
				add(EgressForm{Kind: EgressFormScript, Binary: "java", Detail: strings.Trim(args[i+1], `"'`)})
				return
			}
			if strings.HasSuffix(a, ".java") {
				add(EgressForm{Kind: EgressFormScript, Binary: "java", Detail: strings.Trim(a, `"'`)})
				return
			}
		}
	default:
		// Direct execution of a script-extension path (absolute
		// or bare name); /usr/bin/ls stays innocent.
		if hasScriptExtension(base) {
			add(EgressForm{Kind: EgressFormScript, Binary: raw})
		}
	}
}

func indexOf(list []string, want string) int {
	for i, s := range list {
		if s == want {
			return i
		}
	}
	return -1
}

func hasScriptExtension(base string) bool {
	for _, ext := range []string{".sh", ".bash", ".zsh", ".py", ".js", ".mjs", ".ts", ".pl", ".rb", ".php", ".lua", ".awk", ".r", ".ps1"} {
		if strings.HasSuffix(strings.ToLower(base), ext) {
			return true
		}
	}
	return false
}

// networkBinaryForm reports whether base is a known network
// binary (git/openssl subcommand-gated).
func networkBinaryForm(base string, args []string) (string, bool) {
	switch {
	case networkBinaries[base]:
		return base, true
	case base == "git":
		if gitNetworkSubcommands[gitSubcommand(args)] {
			return base, true
		}
	case base == "openssl":
		for _, a := range args {
			if a == "s_client" {
				return base, true
			}
			if !strings.HasPrefix(a, "-") {
				break // first non-flag operand is the subcommand
			}
		}
	}
	return "", false
}

// versionHelpArg reports a --version/--help argument (and -h,
// except rsync where -h is --human-readable): the binary prints
// and exits without egress. A URL literal in the same command
// still detects via the URL scan.
func versionHelpArg(binary string, args []string) bool {
	for _, a := range args {
		if a == "--version" || a == "--help" || (a == "-h" && binary != "rsync") {
			return true
		}
	}
	return false
}

// gitSubcommand finds the git subcommand after global options
// (D3): -C/-c take an operand, --git-dir/--work-tree/--namespace/
// --exec-path take one attached (=) or separate, the rest are
// flags. An unknown global option before a known network
// subcommand still detects (fail towards fresh, never silent):
// the scan keeps looking for a network subcommand token.
func gitSubcommand(args []string) string {
	operandOpts := map[string]bool{
		"-C": true, "-c": true, "--git-dir": true,
		"--work-tree": true, "--namespace": true, "--exec-path": true,
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		if operandOpts[a] {
			i++ // skip its operand
			continue
		}
		if strings.HasPrefix(a, "-") {
			continue // flag or --opt=value
		}
		return a
	}
	return ""
}

// packageSubcommands are the egress subcommands per package
// binary (canonical name; pip is versioned, apt covers apt-get).
var packageSubcommands = map[string]map[string]bool{
	"pip":   {"install": true, "download": true},
	"apt":   {"install": true, "update": true, "upgrade": true, "dist-upgrade": true, "download": true, "source": true},
	"npm":   {"install": true, "i": true, "ci": true, "add": true, "update": true, "upgrade": true, "exec": true, "dlx": true, "create": true},
	"yarn":  {"install": true, "add": true, "upgrade": true, "update": true, "dlx": true, "exec": true, "create": true},
	"pnpm":  {"install": true, "add": true, "upgrade": true, "update": true, "dlx": true, "exec": true, "create": true},
	"cargo": {"install": true, "add": true, "update": true, "fetch": true},
	"brew":  {"install": true, "upgrade": true, "update": true, "tap": true},
	"go":    {"get": true, "install": true},
	"bun":   {"install": true, "add": true},
}

// innocentSubcommands stop the package scan: a package word
// after one is its argument (`pip3 show install`, `npm run
// install`), never the subcommand.
var innocentSubcommands = map[string]map[string]bool{
	"pip":   {"list": true, "show": true, "freeze": true, "check": true, "config": true, "cache": true, "debug": true, "hash": true, "help": true, "search": true, "uninstall": true, "wheel": true, "completion": true, "index": true},
	"apt":   {"policy": true, "show": true, "search": true, "list": true, "depends": true, "rdepends": true, "changelog": true, "clean": true, "autoclean": true, "check": true, "moo": true, "help": true, "purge": true, "remove": true, "autoremove": true, "edit-sources": true, "satisfies": true},
	"npm":   {"list": true, "ls": true, "show": true, "view": true, "info": true, "run": true, "test": true, "start": true, "stop": true, "restart": true, "publish": true, "pack": true, "init": true, "login": true, "logout": true, "whoami": true, "config": true, "cache": true, "fund": true, "audit": true, "outdated": true, "prune": true, "dedupe": true, "link": true, "unlink": true, "root": true, "prefix": true, "bin": true, "docs": true, "home": true, "repo": true, "bugs": true, "search": true, "explore": true, "help": true, "ping": true, "doctor": true, "set": true, "get": true, "edit": true, "version": true, "diff": true, "dist-tag": true, "owner": true, "team": true, "token": true, "profile": true, "access": true, "deprecate": true, "unpublish": true, "star": true, "stars": true, "unstar": true},
	"yarn":  {"run": true, "list": true, "info": true, "why": true, "outdated": true, "audit": true, "publish": true, "pack": true, "init": true, "login": true, "logout": true, "config": true, "cache": true, "check": true, "licenses": true, "owner": true, "team": true, "version": true, "help": true, "workspace": true, "workspaces": true, "node": true, "set": true, "plugin": true, "remove": true},
	"pnpm":  {"run": true, "list": true, "ls": true, "why": true, "outdated": true, "audit": true, "publish": true, "pack": true, "init": true, "login": true, "logout": true, "config": true, "store": true, "env": true, "setup": true, "remove": true, "prune": true, "rebuild": true, "root": true, "bin": true, "doctor": true, "licenses": true},
	"cargo": {"build": true, "check": true, "test": true, "run": true, "doc": true, "clean": true, "new": true, "init": true, "search": true, "publish": true, "login": true, "logout": true, "owner": true, "yank": true, "version": true, "help": true, "bench": true, "metadata": true, "tree": true, "fmt": true, "clippy": true, "remove": true, "uninstall": true},
	"brew":  {"list": true, "ls": true, "info": true, "search": true, "outdated": true, "doctor": true, "config": true, "home": true, "uninstall": true, "remove": true, "cleanup": true, "pin": true, "unpin": true, "link": true, "unlink": true, "services": true, "desc": true, "deps": true, "uses": true, "leaves": true, "analytics": true, "shellenv": true, "env": true},
	"go":    {"build": true, "run": true, "test": true, "vet": true, "fmt": true, "doc": true, "env": true, "version": true, "list": true, "mod": true, "work": true, "tool": true, "generate": true, "clean": true, "bug": true, "fix": true},
	"bun":   {"run": true, "build": true, "test": true, "dev": true, "init": true, "publish": true, "pm": true},
}

// packageBooleanFlags take no operand, so the next token is in
// subcommand position. Unknown flags are NOT assumed boolean:
// their next token may be an operand (egrev198 P2).
var packageBooleanFlags = map[string]bool{
	"-q": true, "--quiet": true, "-v": true, "--verbose": true,
	"-y": true, "--yes": true, "--assume-yes": true,
	"-g": true, "--global": true, "--silent": true,
	"--no-color": true, "--disable-pip-version-check": true,
	"--no-input": true, "--isolated": true,
	"--require-virtualenv": true, "--no-cache-dir": true,
	"--force": true, "--offline": true, "--locked": true,
	"--frozen-lockfile": true, "--ignore-scripts": true,
	"--no-audit": true, "--no-fund": true,
}

func packageCanonical(base string) string {
	switch {
	case versionedName(base, "pip"):
		return "pip"
	case base == "apt" || base == "apt-get":
		return "apt"
	default:
		return base
	}
}

// packageSubcommand scans the leading flag/operand tokens for a
// known subcommand instead of trusting the first non-flag token:
// an unlisted operand-taking global flag (`pip3 --timeout 5
// install`, `npm --cache /tmp install`) otherwise makes its
// operand pose as the subcommand and the install goes silent
// (egrev198 P2). First known token wins: a package subcommand
// detects, an innocent one stops the scan. An innocent word
// immediately after an unknown flag may be that flag's operand,
// so it does not stop the scan; an unknown word in subcommand
// position (start, after a boolean/--opt=value/known-operand
// flag or --) is an unknown subcommand and stops it.
func packageSubcommand(base string, args []string) string {
	canon := packageCanonical(base)
	pkg, ok := packageSubcommands[canon]
	if !ok {
		return ""
	}
	innocent := innocentSubcommands[canon]
	subPos := true // next non-flag token is in subcommand position
	afterUnknownFlag := false
	for i := 0; i < len(args); i++ {
		a := strings.Trim(args[i], `"'`)
		switch {
		case a == "--":
			subPos, afterUnknownFlag = true, false
		case strings.HasPrefix(a, "+") && len(a) > 1:
			// cargo +nightly install: toolchain selector
		case strings.HasPrefix(a, "-") && a != "-":
			switch {
			case packageOperandFlags[a]:
				i++ // skip its operand
				subPos, afterUnknownFlag = true, false
			case packageBooleanFlags[a] || strings.Contains(a, "=") || shortBooleanCluster(a):
				// No separate operand follows.
				subPos, afterUnknownFlag = true, false
			default:
				subPos, afterUnknownFlag = false, true
			}
		default:
			if pkg[a] {
				return a
			}
			if innocent[a] && !afterUnknownFlag {
				return ""
			}
			if subPos {
				return "" // unknown subcommand
			}
			// Operand of an unknown flag: keep scanning.
			afterUnknownFlag = false
		}
	}
	return ""
}

// shortBooleanCluster reports a combined short-flag token made
// only of known boolean letters (-yq, -qv).
func shortBooleanCluster(a string) bool {
	if len(a) < 3 || a[0] != '-' || a[1] == '-' {
		return false
	}
	for _, c := range a[1:] {
		if c != 'q' && c != 'v' && c != 'y' && c != 'g' {
			return false
		}
	}
	return true
}

// packageForm detects D3 package-install forms. Innocent
// subcommands (pip3 list, apt-get policy, npm list) never detect.
func packageForm(base string, args []string) (EgressForm, bool) {
	if sub := packageSubcommand(base, args); sub != "" {
		return EgressForm{Kind: EgressFormPackage, Binary: base, Detail: sub}, true
	}
	return EgressForm{}, false
}

// packageOperandFlags take a value before the subcommand
// (pip --index-url URL install, apt-get -o X install): skipping
// the flag but not its operand loses the subcommand entirely.
var packageOperandFlags = map[string]bool{
	"--index-url": true, "--extra-index-url": true, "--registry": true,
	"-o": true, "--option": true, "-c": true, "--config": true,
	"-C": true, "--prefix": true, "--proxy": true, "--cache-dir": true,
	"--target-dir": true, "--manifest-path": true,
}

// firstOperand returns the first non-flag token, skipping known
// flag operands and cargo +toolchain selectors. It is a
// heuristic for subcommand position only.
func firstOperand(args []string) string {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			if i+1 < len(args) {
				return args[i+1]
			}
			return ""
		}
		if strings.HasPrefix(a, "+") && len(a) > 1 {
			continue // cargo +nightly install
		}
		if strings.HasPrefix(a, "-") && a != "-" {
			if packageOperandFlags[a] && i+1 < len(args) {
				i++ // skip the flag's operand
			}
			continue
		}
		return strings.Trim(a, `"'`)
	}
	return ""
}

// inlineEgressMarkers are the heuristic markers that make inline
// interpreter code a detected egress form (D3). Local inline code
// without them (`python3 -c 'print(1)'`) stays innocent (§6).
var inlineEgressMarkers = []string{
	"socket", "urllib", "requests.", "http.client", "httpx", "aiohttp",
	"fetch(", "xmlhttprequest", "net/http", "lwp", "io::socket",
	"fsockopen", "tcpsocket", "net::http", "open-uri", "file_get_contents",
	"require('http", `require("http`, "net.connect", "gethostbyname",
	"inetaddress", "openconnection", "/inet/", "curl", "wget",
}

func inlineEgress(code string) bool {
	lower := strings.ToLower(code)
	for _, m := range inlineEgressMarkers {
		if strings.Contains(lower, m) {
			return true
		}
	}
	return false
}

// detectInterpreter classifies an interpreterKind invocation:
// script-file, stdin, -m module and inline-egress forms detect;
// version/help and marker-free inline code stay innocent.
func detectInterpreter(base string, args []string, add func(EgressForm)) {
	kind, _ := interpreterKind(base)
	script := func(detail string) {
		add(EgressForm{Kind: EgressFormScript, Binary: base, Detail: detail})
	}
	// Heredoc/herestring stdin is a script form whatever else
	// the flags say (the body itself is not grammar, D3/D5).
	for _, a := range args {
		if strings.HasPrefix(a, "<<") {
			script("stdin")
			return
		}
	}
	if kind == "deno" || base == "bun" {
		if len(args) > 0 && args[0] == "run" {
			script(firstOperand(args[1:]))
			return
		}
		if len(args) > 0 && (args[0] == "eval" || args[0] == "-e") {
			if len(args) > 1 && inlineEgress(args[1]) {
				script("inline")
			}
			return
		}
	}
	if len(args) == 1 && (args[0] == "-v" || args[0] == "-V") {
		return // node -v / python3 -V: version print, no script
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
			script("-m " + mod)
			return
		case kind == "php" && a == "-f":
			if i+1 < len(args) {
				script(strings.Trim(args[i+1], `"'`))
			}
			return
		case kind == "awk" && a == "-f":
			if i+1 < len(args) {
				script(strings.Trim(args[i+1], `"'`))
			}
			return
		case isCodeFlag(a, spec):
			code := codeFlagValue(a, args, &i, spec)
			if inlineEgress(code) {
				script("inline")
			}
			return
		case strings.HasPrefix(a, "-") && a != "-":
			if flagTakesOperand(a, spec) && !strings.Contains(a, "=") && len(a) == 2 {
				i++ // skip the flag's operand
			}
			continue
		case a == "-":
			script("stdin")
			return
		default:
			if kind == "awk" {
				// The awk program operand is inline code:
				// marker-gated like -c.
				if inlineEgress(a) {
					script("inline")
				}
				return
			}
			script(a)
			return
		}
	}
	// Bare interpreter: reads its program from stdin.
	script("stdin")
}

func isCodeFlag(a string, spec interpreterSpec) bool {
	if strings.HasPrefix(a, "--") {
		name := strings.TrimPrefix(a, "--")
		if j := strings.Index(name, "="); j >= 0 {
			name = name[:j]
		}
		return containsString(spec.codeLong, name)
	}
	if len(a) >= 2 && a[0] == '-' && spec.codeShort != "" {
		return strings.ContainsRune(spec.codeShort, rune(a[1]))
	}
	return false
}

func codeFlagValue(a string, args []string, i *int, spec interpreterSpec) string {
	if j := strings.Index(a, "="); j >= 0 {
		return a[j+1:]
	}
	if !strings.HasPrefix(a, "--") && len(a) > 2 {
		return a[2:] // glued -ccode
	}
	if *i+1 < len(args) {
		*i++
		return stripOuterQuotes(args[*i])
	}
	return ""
}

func flagTakesOperand(a string, spec interpreterSpec) bool {
	if strings.HasPrefix(a, "--") {
		name := strings.TrimPrefix(a, "--")
		return containsString(spec.argLong, name)
	}
	if len(a) >= 2 && a[0] == '-' && spec.argShort != "" {
		return strings.ContainsRune(spec.argShort, rune(a[1]))
	}
	// Common operand flags outside the denylist spec.
	switch a {
	case "-W", "-X", "-v", "-F", "-I", "-M", "-r", "-l", "-d", "-c":
		return true
	}
	return false
}

// detectShellScript classifies bash/sh script forms. `bash -c`
// recurses into the inner command (its forms name themselves);
// a script file or stdin form is fresh (denylist may already
// block some of these — detection is the approval question for
// the rest).
func detectShellScript(base string, args []string, depth int, add func(EgressForm), abs func(string)) {
	for i := 0; i < len(args); i++ {
		a := strings.Trim(args[i], `"'`)
		switch {
		case a == "--version" || a == "--help" || a == "-h":
			return
		case isShellCommandFlag(a):
			if i+1 < len(args) {
				sub := detectEgress(stripOuterQuotes(args[i+1]), depth+1)
				for _, f := range sub.Forms {
					add(f)
				}
				if sub.Absolute {
					abs(sub.Category)
				}
			}
			return
		case strings.HasPrefix(a, "<<"):
			add(EgressForm{Kind: EgressFormScript, Binary: base, Detail: "stdin"})
			return
		case strings.HasPrefix(a, "-") && a != "-":
			continue
		case a == "-":
			add(EgressForm{Kind: EgressFormScript, Binary: base, Detail: "stdin"})
			return
		default:
			add(EgressForm{Kind: EgressFormScript, Binary: base, Detail: a})
			return
		}
	}
	add(EgressForm{Kind: EgressFormScript, Binary: base, Detail: "stdin"})
}

// isShellCommandFlag reports -c alone or combined with other
// boolean shell flags (bash -lc, sh -xc): the next argument is
// the command string either way. -o/-O take an operand, so a
// cluster containing them is not read as -c.
func isShellCommandFlag(a string) bool {
	if len(a) < 2 || a[0] != '-' || a[1] == '-' {
		return false
	}
	hasC := false
	for i := 1; i < len(a); i++ {
		c := a[i]
		if c == 'o' || c == 'O' {
			return false
		}
		if c == 'c' {
			hasC = true
		} else if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			return false
		}
	}
	return hasC
}

func detectMake(base string, args []string, add func(EgressForm)) {
	target := ""
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--version" || a == "--help" || a == "-h" || a == "-v":
			return
		case a == "-C" || a == "-f" || a == "-j" || a == "--directory" || a == "--file" || a == "--jobs":
			i++
		case strings.HasPrefix(a, "-"):
			continue
		default:
			if target == "" && !strings.Contains(a, "=") {
				target = strings.Trim(a, `"'`)
			}
		}
	}
	add(EgressForm{Kind: EgressFormScript, Binary: base, Detail: target})
}

// resolveWrappers strips the exact D3 wrapper list (env, timeout,
// nice, nohup, setsid, stdbuf, command, exec, xargs) so the real
// command position is classified. Any other wrapper is a stated
// non-goal. inners carries command strings a wrapper embeds
// (env -S) for recursive detection. A wrapper with no command
// (env, command -v curl, xargs alone) returns nil tokens.
func resolveWrappers(toks []string) ([]string, []string) {
	var inners []string
	for n := 0; n < 8; n++ {
		// Redirections may precede the command (and interleave
		// with assignments): >out.txt curl ..., FOO=1 >out curl.
		for {
			next := stripRedirections(segmentCommand(toks))
			if len(next) == len(toks) {
				toks = next
				break
			}
			toks = next
		}
		if len(toks) == 0 {
			return nil, inners
		}
		raw := strings.Trim(toks[0], `"'`)
		if strings.Contains(raw, "/") && !filepath.IsAbs(raw) {
			return toks, inners
		}
		base := filepath.Base(raw)
		args := toks[1:]
		switch base {
		case "env":
			rest, inner, ok := unwrapEnv(args)
			if inner != "" {
				inners = append(inners, inner)
			}
			if !ok {
				return nil, inners
			}
			toks = rest
		case "timeout":
			rest, ok := unwrapTimeout(args)
			if !ok {
				return nil, inners
			}
			toks = rest
		case "nice":
			rest := skipFlagOperands(args, map[string]bool{"-n": true, "--adjustment": true})
			// A bare -NUM adjustment is a flag, not a command.
			for len(rest) > 0 && isNiceAdjustment(rest[0]) {
				rest = rest[1:]
			}
			if len(rest) == 0 {
				return nil, inners
			}
			toks = rest
		case "nohup":
			rest := args
			for len(rest) > 0 && rest[0] == "--" {
				rest = rest[1:]
			}
			if len(rest) == 0 || rest[0] == "--help" || rest[0] == "--version" {
				return nil, inners
			}
			toks = rest
		case "setsid":
			rest := skipFlagsOnly(args)
			if len(rest) == 0 {
				return nil, inners
			}
			toks = rest
		case "stdbuf":
			rest := skipFlagOperands(args, map[string]bool{"-i": true, "-o": true, "-e": true, "--input": true, "--output": true, "--error": true})
			if len(rest) == 0 {
				return nil, inners
			}
			toks = rest
		case "command":
			rest := args
			for len(rest) > 0 && (rest[0] == "-p" || rest[0] == "--") {
				rest = rest[1:]
			}
			if len(rest) == 0 || rest[0] == "-v" || rest[0] == "-V" {
				return nil, inners // lookup, not execution
			}
			toks = rest
		case "exec":
			// exec [redirections] [-a name] [command]: a
			// redirection first does not make it commandless.
			rest := args
			for i := 0; i < 3; i++ {
				rest = stripRedirections(rest)
				rest = skipFlagOperands(rest, map[string]bool{"-a": true})
				rest = skipFlagsOnly(rest)
			}
			rest = stripRedirections(rest)
			if len(rest) == 0 {
				return nil, inners // redirection-only exec
			}
			toks = rest
		case "xargs":
			// GNU -i/-l take only glued optional args (-i{},
			// -l1); bare -i/-l never eat the command token.
			rest := skipFlagOperands(args, map[string]bool{
				"-I": true, "-n": true, "-P": true, "-s": true,
				"-L": true, "-d": true, "-E": true, "-a": true,
				"-J": true, "--max-args": true, "--max-procs": true,
				"--max-lines": true, "--delimiter": true, "--replace": true,
				"--eof": true, "--arg-file": true, "--max-chars": true,
			})
			if len(rest) == 0 {
				return nil, inners // xargs alone runs echo
			}
			toks = rest
		default:
			return toks, inners
		}
	}
	return toks, inners
}

// stripRedirections drops leading redirection tokens (glued
// >out.txt, 2>err.txt, >&2 or separate > out.txt) so the real
// command position is classified. Process substitution <(...)
// is not a redirection target here; its body is scanned by the
// substitution recursion.
func stripRedirections(toks []string) []string {
	for len(toks) > 0 {
		consumed, ok := redirectionConsumed(toks[0])
		if !ok {
			return toks
		}
		if consumed == 2 && len(toks) > 1 {
			toks = toks[2:]
		} else {
			toks = toks[1:]
		}
	}
	return toks
}

func redirectionConsumed(tok string) (int, bool) {
	if tok == "" || strings.Contains(tok, "(") {
		return 0, false
	}
	i := 0
	for i < len(tok) && tok[i] >= '0' && tok[i] <= '9' {
		i++
	}
	rest := tok[i:]
	for _, op := range []string{">>>", ">>", "<<-", "<<<", "<<", "<>", ">&", "<&", "&>>", "&>", ">|", "<", ">"} {
		if strings.HasPrefix(rest, op) {
			if rest == op {
				return 2, true // separate target token
			}
			return 1, true // glued target
		}
	}
	return 0, false
}

func isNiceAdjustment(a string) bool {
	if len(a) < 2 || a[0] != '-' {
		return false
	}
	_, err := strconv.Atoi(a[1:])
	return err == nil
}

// skipFlagsOnly drops leading flag tokens (no operands).
func skipFlagsOnly(args []string) []string {
	for len(args) > 0 && strings.HasPrefix(args[0], "-") && args[0] != "-" {
		if args[0] == "--" {
			return args[1:]
		}
		args = args[1:]
	}
	return args
}

// skipFlagOperands drops leading flags, consuming the operand of
// flags named in operandFlags (separate or --flag=value form;
// glued short forms like -oL are single tokens already).
func skipFlagOperands(args []string, operandFlags map[string]bool) []string {
	for len(args) > 0 {
		a := args[0]
		if a == "--" {
			return args[1:]
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			return args
		}
		name := a
		if j := strings.Index(a, "="); j >= 0 {
			name = a[:j]
			args = args[1:]
			continue
		}
		args = args[1:]
		if operandFlags[name] && len(args) > 0 {
			args = args[1:]
		}
	}
	return args
}

func unwrapEnv(args []string) (rest []string, inner string, ok bool) {
	for len(args) > 0 {
		a := args[0]
		switch {
		case a == "--":
			args = args[1:]
			return args, inner, len(args) > 0
		case strings.HasPrefix(a, "--split-string="):
			inner = stripOuterQuotes(strings.TrimPrefix(a, "--split-string="))
			args = args[1:]
		case strings.HasPrefix(a, "-S="):
			inner = stripOuterQuotes(a[3:])
			args = args[1:]
		case a == "-S" || a == "--split-string":
			if len(args) > 1 {
				inner = stripOuterQuotes(args[1])
				args = args[2:]
				continue
			}
			return nil, inner, false
		case strings.HasPrefix(a, "-S") && len(a) > 2:
			inner = a[2:]
			args = args[1:]
		case a == "-u" || a == "--unset" || a == "-C" || a == "--chdir":
			if len(args) < 2 {
				return nil, inner, false
			}
			args = args[2:]
		case strings.HasPrefix(a, "-"):
			args = args[1:] // -i, --ignore-environment, -0, ...
		case isAssignment(a):
			args = args[1:]
		default:
			return args, inner, true
		}
	}
	return nil, inner, false // env alone prints the environment
}

func unwrapTimeout(args []string) ([]string, bool) {
	args = skipFlagOperands(args, map[string]bool{
		"-k": true, "--kill-after": true, "-s": true, "--signal": true,
	})
	if len(args) < 2 {
		return nil, false // duration with no command
	}
	return args[1:], true // drop the duration operand
}

// destinationFlags take a destination value (separate or glued):
// its host is a destination position even though it is a flag
// value (proxy/connect-to/resolve/openssl -connect).
var destinationFlags = map[string]bool{
	"--proxy": true, "-x": true, "--connect-to": true,
	"--resolve": true, "--socks5": true, "--socks5-hostname": true,
	"-connect": true, "--host": true, "--server": true, "--url": true,
	"--index-url": true, "--extra-index-url": true, "--registry": true,
}

// operandFlags take a non-destination value that must not be
// mistaken for a host operand (headers, data, credentials, ...).
var operandFlags = map[string]bool{
	"-o": true, "-O": true, "--output": true, "-H": true, "--header": true,
	"-d": true, "--data": true, "--data-raw": true, "--data-binary": true,
	"--data-urlencode": true, "--json": true, "-X": true, "--request": true,
	"-u": true, "--user": true, "-A": true, "--user-agent": true,
	"-e": true, "--referer": true, "--cacert": true, "--cert": true,
	"--key": true, "-K": true, "--config": true, "-m": true,
	"--max-time": true, "--connect-timeout": true, "--retry": true,
	"-w": true, "--write-out": true, "-F": true, "--form": true,
	"-T": true, "--upload-file": true, "-P": true, "--directory-prefix": true,
	"--interface": true, "-b": true, "--cookie": true, "-c": true,
	"--cookie-jar": true, "-E": true, "--cert-type": true, "-r": true,
	"--range": true, "-Y": true, "--speed-limit": true, "-y": true,
	"--speed-time": true, "-z": true, "--time-cond": true,
	"--limit-rate": true, "--local-port": true, "-t": true, "-p": true,
	"-i": true, "-W": true, "-s": true, "-a": true, "--append-output": true,
	"--output-document": true, "--post-data": true, "--post-file": true,
	"--body-data": true, "--body-file": true,
	"-U": true, "--proxy-user": true, "--noproxy": true,
	"--depth": true, "--max-redirs": true, "--format": true,
	"--branch": true, "--bind-address": true, "--jobs": true, "-j": true,
}

// scanDestinationOperands examines a network/package segment's
// arguments for destination-position host literals: operands and
// destination-flag values. A D2 host there is absolute; any IP /
// host:port / user@host literal becomes a host form so the card
// names the destination. Plain hostname operands add no form
// (the binary form already names the act; identity rendering
// says so) — but localhost/metadata hostnames are absolute.
func scanDestinationOperands(binary string, args []string, add func(EgressForm), abs func(string)) {
	consider := func(tok string) {
		// httpie localhost shorthand: http :8080/path.
		if (binary == "http" || binary == "https" || binary == "httpie") && isHTTPieLocalhost(tok) {
			abs("loopback")
			add(EgressForm{Kind: EgressFormHost, Host: "localhost" + tok})
			return
		}
		host, cat, isHost := destinationHost(tok)
		if cat != "" {
			abs(cat)
		}
		if isHost {
			add(EgressForm{Kind: EgressFormHost, Host: host})
		}
	}
	// Destination-flag values are parsed in their real format:
	// --connect-to h1:p1:h2:p2 and --resolve h:p:addr[,addr]
	// carry the destination in the third field, not the whole.
	considerValue := func(flag, val string) {
		switch flag {
		case "--connect-to":
			if h, ok := connectToDest(val); ok {
				consider(h)
			}
		case "--resolve":
			for _, h := range resolveDests(val) {
				consider(h)
			}
		default:
			consider(val)
		}
	}
	// A token after an unknown flag is that flag's operand, not
	// a destination position (git clone --depth 1, curl
	// --max-redirs 5): it is absolute only when unambiguously
	// destination-shaped, so a boolean flag before a real
	// destination (curl -k 127.0.0.1) still refuses while bare
	// integers/version triples never do.
	prevUnknownFlag := false
	for i := 0; i < len(args); i++ {
		a := strings.Trim(args[i], `"'`)
		if a == "--" {
			for _, rest := range args[i+1:] {
				consider(strings.Trim(rest, `"'`))
			}
			return
		}
		if strings.HasPrefix(a, "@") && len(a) > 1 {
			consider(a[1:]) // dig @server
			prevUnknownFlag = false
			continue
		}
		if strings.HasPrefix(a, "-") && a != "-" {
			name, glued := a, ""
			if j := strings.Index(a, "="); j >= 0 {
				name, glued = a[:j], a[j+1:]
			}
			// -x is a destination flag only for curl; for
			// aria2c it is --max-connection-per-server.
			isDest := destinationFlags[name] && (name != "-x" || binary == "curl")
			isOperand := operandFlags[name] || (name == "-x" && binary != "curl")
			switch {
			case isDest:
				if glued != "" {
					considerValue(name, glued)
				} else if i+1 < len(args) {
					i++
					considerValue(name, strings.Trim(args[i], `"'`))
				}
				prevUnknownFlag = false
			case isOperand:
				if glued == "" && i+1 < len(args) {
					i++
				}
				prevUnknownFlag = false
			case len(name) > 2 && !strings.HasPrefix(name, "--") && destinationFlags[name[:2]] && (name[:2] != "-x" || binary == "curl"):
				considerValue(name[:2], name[2:]) // glued -xhost:port
				prevUnknownFlag = false
			case len(name) > 2 && !strings.HasPrefix(name, "--") && (operandFlags[name[:2]] || name[:2] == "-x"):
				prevUnknownFlag = false // glued operand value
			default:
				prevUnknownFlag = glued == ""
			}
			continue
		}
		if prevUnknownFlag && !destinationShaped(a) {
			// Unknown-flag operand: not a destination.
		} else {
			consider(a)
		}
		prevUnknownFlag = false
	}
}

// isHTTPieLocalhost reports the httpie :port[/path] shorthand.
func isHTTPieLocalhost(tok string) bool {
	if !strings.HasPrefix(tok, ":") {
		return false
	}
	port := tok[1:]
	if j := strings.Index(port, "/"); j >= 0 {
		port = port[:j]
	}
	return port != "" && isAllDigits(port)
}

// destinationShaped reports whether a token is unambiguously a
// destination literal (dotted-quad, localhost/metadata name,
// user@host, host:port, bracketed/bare v6, URL) as opposed to a
// bare integer, short inet_aton form or version triple.
func destinationShaped(tok string) bool {
	if strings.Contains(tok, "://") || strings.HasPrefix(tok, "[") || strings.Contains(tok, "::") {
		return true
	}
	s := tok
	if j := strings.Index(s, "/"); j >= 0 {
		s = s[:j]
	}
	if j := strings.LastIndex(s, "@"); j >= 0 {
		h := s[j+1:]
		return strings.Contains(h, ".") || isAbsoluteHostname(h) || isIPLiteral(h)
	}
	if strings.Count(s, ":") == 1 {
		h, port, _ := strings.Cut(s, ":")
		return isAllDigits(port) && (strings.Contains(h, ".") || isAbsoluteHostname(h) || isIPLiteral(h))
	}
	if isAbsoluteHostname(s) {
		return true
	}
	// Dotted-quad only: 127.0.0.1 yes, 127.1 / 0.1.0 / 2130706433 no.
	return strings.Count(s, ".") == 3 && isIPLiteral(s)
}

// splitColonFields splits a colon-field flag value, keeping a
// bracketed IPv6 field whole.
func splitColonFields(s string) []string {
	var fields []string
	for len(s) > 0 {
		if s[0] == '[' {
			if j := strings.Index(s, "]"); j >= 0 {
				fields = append(fields, s[:j+1])
				s = s[j+1:]
				if strings.HasPrefix(s, ":") {
					s = s[1:]
					if s == "" {
						fields = append(fields, "")
					}
				}
				continue
			}
		}
		if j := strings.Index(s, ":"); j >= 0 {
			fields = append(fields, s[:j])
			s = s[j+1:]
			if s == "" {
				fields = append(fields, "")
			}
			continue
		}
		fields = append(fields, s)
		break
	}
	return fields
}

// connectToDest extracts h2 from --connect-to h1:p1:h2:p2.
func connectToDest(val string) (string, bool) {
	fields := splitColonFields(val)
	if len(fields) >= 3 && fields[2] != "" {
		return fields[2], true
	}
	return "", false
}

// resolveDests extracts the addr list from --resolve
// [+]host:port:addr[,addr...] (addr may be bracketed v6).
func resolveDests(val string) []string {
	val = strings.TrimPrefix(val, "+")
	// Strip host:port off the front of the raw value so a bare
	// IPv6 addr (example.com:80:::1) keeps its colons intact.
	rest := val
	for n := 0; n < 2; n++ {
		j := strings.Index(rest, ":")
		if j < 0 {
			return nil
		}
		rest = rest[j+1:]
	}
	var out []string
	for _, addr := range strings.Split(rest, ",") {
		if addr = strings.TrimSpace(addr); addr != "" {
			out = append(out, addr)
		}
	}
	return out
}

// destinationHost extracts and classifies the host of one
// destination-position token: URL (handled by the URL scan, so
// skipped here), scp-like user@host:path, user@host, host:port,
// [v6]:port, host/path, or a bare host/IP literal. isHost reports
// whether the literal should reach the card as a host form.
func destinationHost(tok string) (host, category string, isHost bool) {
	if tok == "" || strings.Contains(tok, "://") || strings.Contains(tok, "$") {
		return "", "", false
	}
	s := tok
	// host/path: the host is the first component.
	if j := strings.Index(s, "/"); j >= 0 {
		s = s[:j]
		if s == "" {
			return "", "", false
		}
	}
	userAt := false
	user := ""
	if j := strings.LastIndex(s, "@"); j >= 0 {
		userAt = true
		user = s[:j]
		s = s[j+1:]
	}
	display := s
	// scp-like host:path — only when the host part looks like a
	// host (user@, dotted, IP, localhost), not a local filename.
	hostPart := s
	hasPort := false
	if strings.HasPrefix(s, "[") {
		if j := strings.Index(s, "]"); j >= 0 {
			hostPart = s[:j+1]
			hasPort = j+1 < len(s) && s[j+1] == ':'
		}
	} else if j := strings.Index(s, "::"); j > 0 && (userAt || strings.Contains(s[:j], ".") || isIPLiteral(s[:j]) || isAbsoluteHostname(s[:j])) {
		// rsync daemon form host::module (bare ::1 is IPv6,
		// j == 0, and never reaches here).
		hostPart, hasPort = s[:j], true
		display = hostPart
		if userAt {
			display = user + "@" + hostPart
		}
	} else if strings.Count(s, ":") == 1 {
		h, p, _ := strings.Cut(s, ":")
		if isAllDigits(p) {
			hostPart, hasPort = h, true
		} else if userAt || strings.Contains(h, ".") || isIPLiteral(h) || isAbsoluteHostname(h) {
			hostPart = h // scp-like path after the colon
		} else {
			return "", "", false
		}
	}
	cat, ipLike := classifyHost(hostPart)
	if cat != "" {
		return hostPart, cat, true
	}
	if ipLike || hasPort || userAt {
		return display, "", true
	}
	return "", "", false
}

func isAbsoluteHostname(h string) bool {
	h = strings.TrimSuffix(strings.ToLower(h), ".")
	return h == "localhost" || h == "metadata.google.internal"
}

func isIPLiteral(h string) bool {
	if _, ok := parseInetAton(h); ok {
		return true
	}
	return net.ParseIP(strings.Trim(h, "[]")) != nil
}

// classifyURLHost returns the D2 category of a URL literal's
// host, or "" when it is not in the absolute set. Userinfo is
// stripped by real host extraction (example.com@127.0.0.1 is
// loopback; 127.0.0.1@example.com is not).
func classifyURLHost(raw string) string {
	i := strings.Index(raw, "://")
	if i < 0 {
		return ""
	}
	rest := raw[i+3:]
	if j := strings.IndexAny(rest, "/?#"); j >= 0 {
		rest = rest[:j]
	}
	if j := strings.LastIndex(rest, "@"); j >= 0 {
		rest = rest[j+1:]
	}
	cat, _ := classifyHost(rest)
	return cat
}

// classifyHost canonicalises one host literal (case-fold,
// trailing dot, percent-decode once, zone strip, inet_aton and
// IPv6-mapped forms) and returns its D2 category ("" = not
// absolute) plus whether it is IP-like (a destination literal
// the card should name even when fresh).
func classifyHost(raw string) (category string, ipLike bool) {
	h := strings.TrimSpace(raw)
	// Strip port.
	if strings.HasPrefix(h, "[") {
		if j := strings.Index(h, "]"); j >= 0 {
			h = h[1:j]
		}
	} else if strings.Count(h, ":") == 1 {
		if host, port, ok := strings.Cut(h, ":"); ok && isAllDigits(port) {
			h = host
		}
	}
	if decoded, err := url.PathUnescape(h); err == nil {
		h = decoded
	}
	if j := strings.Index(h, "%"); j >= 0 {
		h = h[:j] // zone id: fe80::1%eth0 classifies as fe80::1
	}
	h = strings.TrimSuffix(strings.ToLower(h), ".")
	switch h {
	case "localhost":
		return "loopback", true
	case "metadata.google.internal":
		return "metadata", true
	}
	if ip, ok := parseInetAton(h); ok {
		return classifyIPv4(ip), true
	}
	if ip := net.ParseIP(h); ip != nil {
		if v4 := ip.To4(); v4 != nil {
			return classifyIPv4(v4), true
		}
		switch {
		case ip.IsLoopback() || ip.IsUnspecified():
			return "loopback", true
		case ip.Equal(net.ParseIP("fd00:ec2::254")):
			return "metadata", true
		default:
			return "", true // link-local/private/public v6: fresh
		}
	}
	return "", false
}

func classifyIPv4(ip net.IP) string {
	ip = ip.To4()
	if ip == nil {
		return ""
	}
	switch {
	case ip[0] == 169 && ip[1] == 254:
		return "metadata" // link-local /16 incl. 169.254.169.254, .170.2
	case ip.Equal(net.IPv4(100, 100, 100, 200)):
		return "metadata"
	case ip[0] == 127 || ip[0] == 0:
		return "loopback" // 127/8, 0/8 incl. unspecified 0.0.0.0
	default:
		return ""
	}
}

// parseInetAton parses inet_aton IPv4 forms net.ParseIP rejects:
// 1–4 dot parts, each decimal, octal (leading 0) or hex (0x),
// the last part filling the remaining bytes (127.1, 2130706433,
// 0x7f000001, 0177.0.0.1).
func parseInetAton(s string) (net.IP, bool) {
	if s == "" {
		return nil, false
	}
	parts := strings.Split(s, ".")
	if len(parts) > 4 {
		return nil, false
	}
	vals := make([]uint64, len(parts))
	for i, p := range parts {
		if p == "" {
			return nil, false
		}
		base := 10
		digits := p
		switch {
		case strings.HasPrefix(p, "0x") || strings.HasPrefix(p, "0X"):
			base, digits = 16, p[2:]
		case len(p) > 1 && p[0] == '0':
			base, digits = 8, p[1:]
		}
		if digits == "" {
			vals[i] = 0
			continue
		}
		v, err := strconv.ParseUint(digits, base, 64)
		if err != nil {
			return nil, false
		}
		vals[i] = v
	}
	n := len(vals)
	for i := 0; i < n-1; i++ {
		if vals[i] > 255 {
			return nil, false
		}
	}
	last := vals[n-1]
	if last >= uint64(1)<<(8*(5-n)) {
		return nil, false
	}
	ip := make(net.IP, 4)
	for i := 0; i < n-1; i++ {
		ip[i] = byte(vals[i])
	}
	for i := 3; i >= n-1; i-- {
		ip[i] = byte(last & 0xff)
		last >>= 8
	}
	return ip, true
}

// extractURLs returns URL literals inside one token, including
// inside quoted inline code (`urlopen('http://…')`). A URL ends
// at whitespace or a quote/bracket/comma terminator.
func extractURLs(tok string) []string {
	var out []string
	for i := 0; i+2 < len(tok); i++ {
		if tok[i:i+3] != "://" {
			continue
		}
		start := i
		for start > 0 && isSchemeChar(tok[start-1]) {
			start--
		}
		if start == i || !isSchemeStart(tok[start]) {
			continue
		}
		end := i + 3
		// ] and } are not terminators: a bracketed IPv6 host
		// (http://[::1]/) must survive extraction whole.
		for end < len(tok) && !strings.ContainsRune(" \t'\"`)<>,;|&", rune(tok[end])) {
			end++
		}
		u := tok[start:end]
		// Host part must be non-empty.
		rest := u[strings.Index(u, "://")+3:]
		if rest == "" || strings.HasPrefix(rest, "/") {
			continue
		}
		out = append(out, u)
		i = end
	}
	return out
}

func isSchemeStart(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func isSchemeChar(c byte) bool {
	return isSchemeStart(c) || c >= '0' && c <= '9' || c == '+' || c == '-' || c == '.'
}

// substitutionBodies extracts $(...), <(...), >(...) and `...`
// bodies for recursive detection, mirroring blockedSubstitution:
// single-quoted text is literal, double-quoted still executes.
func substitutionBodies(cmd string) []string {
	var out []string
	r := []rune(cmd)
	var inSingle, inDouble bool
	for i := 0; i < len(r); i++ {
		c := r[i]
		if inSingle {
			if c == '\'' {
				inSingle = false
			}
			continue
		}
		if c == '\\' {
			i++
			continue
		}
		switch {
		case c == '\'' && !inDouble:
			inSingle = true
		case c == '"':
			inDouble = !inDouble
		case c == '`':
			end := i + 1
			for end < len(r) && r[end] != '`' {
				if r[end] == '\\' {
					end++
				}
				end++
			}
			if end < len(r) {
				out = append(out, string(r[i+1:end]))
				i = end
			}
		case c == '$' && i+1 < len(r) && r[i+1] == '(':
			if i+2 < len(r) && r[i+2] == '(' {
				continue // arithmetic $((...)), not a command
			}
			if content, end, ok := captureParen(r, i+2); ok {
				out = append(out, content)
				i = end
			}
		case (c == '<' || c == '>') && i+1 < len(r) && r[i+1] == '(' && !inDouble:
			if content, end, ok := captureParen(r, i+2); ok {
				out = append(out, content)
				i = end
			}
		}
	}
	return out
}

// stripHeredocBodies removes heredoc body and delimiter lines,
// keeping the command lines. Operator recognition mirrors
// parseHeredocs (quotes/comments/herestrings excluded).
func stripHeredocBodies(cmd string) string {
	type pendingDoc struct {
		delim string
		strip bool
	}
	var pending []pendingDoc
	var kept []string
	for _, rawLine := range strings.Split(cmd, "\n") {
		line := strings.TrimSuffix(rawLine, "\r")
		if len(pending) > 0 {
			doc := pending[0]
			body := line
			if doc.strip {
				body = strings.TrimLeft(body, "\t")
			}
			if strings.TrimSpace(body) == doc.delim && (doc.strip || body == doc.delim || strings.TrimRight(body, " \t") == doc.delim) {
				pending = pending[1:]
			}
			continue // body and delimiter lines are not grammar
		}
		kept = append(kept, rawLine)
		var quote byte
		for i := 0; i < len(line); i++ {
			c := line[i]
			if quote != 0 {
				if c == '\\' && quote == '"' {
					i++
				} else if c == quote {
					quote = 0
				}
				continue
			}
			switch {
			case c == '\\':
				i++
			case c == '\'' || c == '"':
				quote = c
			case c == '#' && (i == 0 || line[i-1] == ' ' || line[i-1] == '\t' || line[i-1] == ';'):
				i = len(line)
			case c == '<' && i+1 < len(line) && line[i+1] == '<':
				j := i + 2
				if j < len(line) && line[j] == '<' {
					i = j // herestring
					continue
				}
				doc := pendingDoc{}
				if j < len(line) && line[j] == '-' {
					doc.strip = true
					j++
				}
				for j < len(line) && (line[j] == ' ' || line[j] == '\t') {
					j++
				}
				delim, end, _, ok := heredocDelimAt(line, j)
				if !ok {
					i = end
					continue
				}
				doc.delim = delim
				pending = append(pending, doc)
				i = end - 1
			}
		}
	}
	return strings.Join(kept, "\n")
}

// stripShellComments removes # comments (word-start #, outside
// quotes) so a commented-out curl is text, not a destination.
// A # inside a word (URL fragment, ${#x}, $#) is kept.
func stripShellComments(cmd string) string {
	var b strings.Builder
	r := []rune(cmd)
	var quote rune
	for i := 0; i < len(r); i++ {
		c := r[i]
		if quote != 0 {
			b.WriteRune(c)
			if c == '\\' && quote == '"' && i+1 < len(r) {
				i++
				b.WriteRune(r[i])
			} else if c == quote {
				quote = 0
			}
			continue
		}
		switch {
		case c == '\\' && i+1 < len(r):
			b.WriteRune(c)
			i++
			b.WriteRune(r[i])
		case c == '\'' || c == '"':
			quote = c
			b.WriteRune(c)
		case c == '#' && (i == 0 || strings.ContainsRune(" \t;|&(\n", r[i-1])):
			for i < len(r) && r[i] != '\n' {
				i++
			}
			if i < len(r) {
				b.WriteRune('\n')
			}
		default:
			b.WriteRune(c)
		}
	}
	return b.String()
}

// heredocDelimAt parses a heredoc delimiter word at line[j]: a
// quoted delimiter verbatim ('END-OF-FILE'), or a full shell
// word — delimiters may contain -, ., +, / and : and must not
// truncate at the first non-identifier char, or the real
// delimiter line never matches and the rest of the script is
// swallowed as body. A digit-first word is not a delimiter
// (arithmetic shift). Returns the delimiter, the index just
// past it, whether it was quoted/escaped (literal body), ok.
func heredocDelimAt(line string, j int) (string, int, bool, bool) {
	if j >= len(line) {
		return "", j, false, false
	}
	if line[j] == '\'' || line[j] == '"' {
		q := line[j]
		k := j + 1
		for k < len(line) && line[k] != q {
			k++
		}
		if k == j+1 {
			return "", k, true, false
		}
		end := k + 1
		if end > len(line) {
			end = len(line)
		}
		return line[j+1 : k], end, true, true
	}
	literal := false
	if line[j] == '\\' {
		literal = true
		j++
		if j >= len(line) {
			return "", j, literal, false
		}
	}
	start := j
	for j < len(line) && isHeredocDelimChar(line[j]) {
		j++
	}
	if j == start || (line[start] >= '0' && line[start] <= '9') {
		return "", j, literal, false
	}
	return line[start:j], j, literal, true
}

func isHeredocDelimChar(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' ||
		c >= '0' && c <= '9' || c == '_' || c == '-' || c == '.' ||
		c == '+' || c == '/' || c == ':'
}

// scanHeredocStdin classifies heredoc bodies fed to an executed
// stdin script: a shell body is shell grammar (recurse in
// full); an interpreter body's D2 URL host is absolute
// (contract D2 metadata/loopback-in-script; deeper code scan
// is slice 4/D5). Bodies fed to cat/read/etc. stay text.
func scanHeredocStdin(cmd, cleaned string, depth int, add func(EgressForm), abs func(string)) {
	shellBody, interpBody := false, false
	for _, seg := range splitSegmentInfos(tokenize(cleaned)) {
		hasHeredoc := false
		for _, tok := range seg.toks {
			if strings.HasPrefix(tok, "<<") && !strings.HasPrefix(tok, "<<<") {
				hasHeredoc = true
			}
		}
		if !hasHeredoc {
			continue
		}
		toks, _ := resolveWrappers(seg.toks)
		if len(toks) == 0 {
			continue
		}
		base := filepath.Base(strings.Trim(toks[0], `"'`))
		switch base {
		case "bash", "sh", "dash", "zsh", "ksh", "fish":
			shellBody = true
		default:
			if _, ok := interpreterKind(base); ok {
				interpBody = true
			}
		}
	}
	if !shellBody && !interpBody {
		return
	}
	for _, doc := range parseHeredocs(cmd) {
		body := strings.Join(doc.lines, "\n")
		if shellBody {
			sub := detectEgress(body, depth+1)
			for _, f := range sub.Forms {
				add(f)
			}
			if sub.Absolute {
				abs(sub.Category)
			}
		}
		if interpBody {
			for _, u := range extractURLs(body) {
				abs(classifyURLHost(u))
			}
		}
	}
}
