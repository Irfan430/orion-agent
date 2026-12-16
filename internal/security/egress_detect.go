package security

import (
	"net/url"
	"path/filepath"
	"strings"
)

// Egress detection (egress/script contract r61, D3/D6): the gate
// and the shell tool need to know whether a command carries a
// network form so it can be fresh-approved with its destination
// named on the card, instead of riding a standing always-allow
// earned on a benign command. This is a heuristic disclosure
// control, never containment: variable/substitution-built
// destinations, configured git remotes without a URL literal and
// script-internal egress are stated non-goals (only the sandbox
// proxy contract contains those).
//
// Slice 2 ships the STUB grammar (contract §8.2): known network
// binaries in command position plus URL literals in any segment
// argument, reusing the denylist tokenisation (tokenize /
// splitSegmentInfos / segmentCommand) so there is no second
// parser to drift. Slice 3 widens this to the full D3 grammar
// (wrappers, substitution recursion, package/interpreter forms)
// and the D2 absolute-refusal set; slice 4 adds script forms.
// Until then a form this stub misses is simply not detected —
// the card/docs must not claim otherwise.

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
)

// EgressForm is one detected network form, in segment order.
type EgressForm struct {
	Kind   EgressFormKind
	Binary string // EgressFormNetworkBinary only
	URL    string // EgressFormURL only, literal as written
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

// DetectEgressForms returns the detected network forms in cmd, in
// segment order, or nil when none is detected. It is a pure string
// function: no filesystem, no DNS, no execution.
func DetectEgressForms(cmd string) []EgressForm {
	if strings.TrimSpace(cmd) == "" {
		return nil
	}
	var forms []EgressForm
	for _, seg := range splitSegmentInfos(tokenize(cmd)) {
		toks := segmentCommand(seg.toks)
		if len(toks) == 0 {
			continue
		}
		if binary, ok := networkBinaryForm(toks); ok {
			forms = append(forms, EgressForm{Kind: EgressFormNetworkBinary, Binary: binary})
		}
		// URL literal in any segment argument (D3): the literal
		// alone detects even in argument position (`echo
		// https://…`), because the destination is what the
		// approver must see; a bare host/IP literal does not
		// (innocent literals stay innocent until slice 3's
		// destination-position rules).
		for _, tok := range toks[1:] {
			if u := urlLiteral(tok); u != "" {
				forms = append(forms, EgressForm{Kind: EgressFormURL, URL: u})
			}
		}
	}
	return forms
}

// networkBinaryForm reports whether the segment's command token is
// a known network binary. Binary identity is filepath.Base, so
// /usr/bin/curl detects; a relative path (./curl, bin/curl) is a
// local file form, not the network binary (D3, slice 4 binds it
// as a script/binary identity). A quoted command token detects:
// the shell removes the quotes before exec.
func networkBinaryForm(toks []string) (string, bool) {
	raw := strings.Trim(toks[0], `"'`)
	if raw == "" {
		return "", false
	}
	if strings.Contains(raw, "/") && !filepath.IsAbs(raw) {
		return "", false
	}
	base := filepath.Base(raw)
	switch {
	case networkBinaries[base]:
		return base, true
	case base == "git":
		if sub := gitSubcommand(toks[1:]); gitNetworkSubcommands[sub] {
			return base, true
		}
	case base == "openssl":
		for _, a := range toks[1:] {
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

// urlLiteral returns tok when it is a URL literal with a host, or
// "" otherwise. Trailing shell punctuation the tokenizer kept
// (a closing paren/bracket from prose) is not stripped here —
// slice 3 canonicalisation owns that; the stub only needs the
// destination to reach the card, where hygiene rendering parses
// it again.
func urlLiteral(tok string) string {
	tok = strings.Trim(tok, `"'`)
	i := strings.Index(tok, "://")
	if i <= 0 {
		return ""
	}
	u, err := url.Parse(tok)
	if err != nil || u.Host == "" || u.Scheme == "" {
		return ""
	}
	return tok
}
