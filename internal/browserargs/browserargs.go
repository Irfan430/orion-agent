// Package browserargs is the SINGLE decode+validate path for the
// browser tool's arguments, shared by the permission gate (which
// renders the approval card and decides whether an "always allow"
// rule may cover the call) and the tool itself (which executes).
//
// Why one strict parser: Go's encoding/json struct decoding is
// case-insensitive on keys and last-duplicate-wins, while a map
// lookup is exact-key. When the gate summarised from a map and
// the tool executed from a struct, {"action":"extract",
// "Action":"click"} showed "extract" on the approval card and
// executed click in the operator's logged-in session; a type
// error in one duplicate made the gate see no action at all
// (always-allow eligible) while the tool still dispatched.
// Anything the two sides could read differently is therefore
// refused here, once, for both:
//
//   - exact lowercase keys only; duplicate keys (exact or
//     case-variant) refused; unknown fields refused; fields
//     irrelevant to the action refused (nothing hidden rides
//     along unshown on the card);
//   - exact JSON types: strings are strings, integers are
//     integer literals, explicit null is refused everywhere;
//   - one top-level object, no trailing data, bounded size,
//     valid UTF-8;
//   - action normalised (trim+lower) so the card names exactly
//     what will run; deleted surface (type, session screenshot,
//     engine selection, tab selection) is refused here, so it
//     cannot be reached by any spelling;
//   - per-action required fields and caps validated here, so a
//     call the gate approves is a call the tool accepts as-is
//     (config/SSRF checks remain the tool's, at execution time);
//   - URLs with spaces, controls or backslashes refused (except
//     inline data: markup): browsers canonicalise those in ways
//     Go's url.Parse does not, so card, guard and browser could
//     each see a different host.
package browserargs

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Caps, shared so the approval card can always show the whole
// decision-relevant target (selector/text/host).
const (
	MaxArgsBytes    = 64 * 1024
	MaxURLBytes     = 32 * 1024 // data: URLs carry markup inline
	MaxSelectorByte = 192
	MaxTextBytes    = 192
	DefaultMaxChars = 8000
	MaxMaxChars     = 32000
	DefaultWaitMs   = 500
	MaxWaitMs       = 5000
)

// Args is the canonical, validated browser call. MaxChars and
// WaitMs are resolved (defaults applied). Session actions are
// navigate/snapshot/click against the first Firefox tab only:
// no type, no session screenshot, no engine or tab selection.
type Args struct {
	Action   string // extract|auto|navigate|snapshot|click
	URL      string // extract/navigate, trimmed
	Selector string // click target (exactly one of Selector/Text)
	Text     string
	MaxChars int
	WaitMs   int
}

// IsSession reports whether the call drives the operator's
// logged-in existing session (everything but headless extract).
func (a Args) IsSession() bool { return a.Action != "extract" }

// allowed fields per action: anything else is refused, so no
// field can ride along hidden from the approval card.
var allowed = map[string]map[string]bool{
	"extract":  {"action": true, "url": true, "max_chars": true, "wait_ms": true},
	"auto":     {"action": true, "url": true, "max_chars": true, "wait_ms": true},
	"navigate": {"action": true, "url": true, "max_chars": true, "wait_ms": true},
	"snapshot": {"action": true, "max_chars": true, "wait_ms": true},
	"click":    {"action": true, "selector": true, "text": true, "wait_ms": true},
}

var knownKeys = map[string]bool{
	"action": true, "url": true, "selector": true,
	"text": true, "max_chars": true, "wait_ms": true,
}

// Parse strictly decodes and validates one browser call. Errors
// name fields, never values.
func Parse(raw []byte) (Args, error) {
	if len(raw) == 0 || len(raw) > MaxArgsBytes {
		return Args{}, fmt.Errorf("browser args must be a JSON object of at most %d bytes", MaxArgsBytes)
	}
	if !utf8.Valid(raw) {
		return Args{}, fmt.Errorf("browser args are not valid UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		return Args{}, fmt.Errorf("browser args must be a JSON object")
	}
	strs := map[string]string{}
	ints := map[string]int{}
	seen := map[string]bool{}
	for dec.More() {
		ktok, err := dec.Token()
		if err != nil {
			return Args{}, fmt.Errorf("browser args do not parse")
		}
		key, ok := ktok.(string)
		if !ok || !knownKeys[key] {
			return Args{}, fmt.Errorf("unknown browser arg field (use exact lowercase field names: action, url, selector, text, max_chars, wait_ms)")
		}
		if seen[key] {
			return Args{}, fmt.Errorf("duplicate browser arg field %q", key)
		}
		seen[key] = true
		var val json.RawMessage
		if err := dec.Decode(&val); err != nil {
			return Args{}, fmt.Errorf("browser arg %q does not parse", key)
		}
		if string(val) == "null" {
			return Args{}, fmt.Errorf("browser arg %q must not be null", key)
		}
		if key == "max_chars" || key == "wait_ms" {
			n, err := strconv.ParseInt(string(val), 10, 64)
			if err != nil {
				return Args{}, fmt.Errorf("browser arg %q must be an integer", key)
			}
			ints[key] = int(n)
			continue
		}
		var s string
		if err := json.Unmarshal(val, &s); err != nil {
			return Args{}, fmt.Errorf("browser arg %q must be a string", key)
		}
		strs[key] = s
	}
	if _, err := dec.Token(); err != nil { // closing }
		return Args{}, fmt.Errorf("browser args do not parse")
	}
	// Strict EOF: dec.More() reports false before a trailing
	// "}" or "]", which would silently accept trailing data.
	if tok, err := dec.Token(); err != io.EOF {
		_ = tok
		return Args{}, fmt.Errorf("browser args have trailing data after the object")
	}

	a := Args{
		Action:   strings.ToLower(strings.TrimSpace(strs["action"])),
		URL:      strings.TrimSpace(strs["url"]),
		Selector: strs["selector"],
		Text:     strs["text"],
		MaxChars: DefaultMaxChars,
	}
	if a.Action == "" {
		a.Action = "extract"
	}
	fields, ok := allowed[a.Action]
	if !ok {
		return Args{}, fmt.Errorf("unknown action %q: use extract, auto, navigate, snapshot or click (there is no type, session-screenshot or arbitrary-JavaScript action)", a.Action)
	}
	for key := range seen {
		if !fields[key] {
			return Args{}, fmt.Errorf("browser arg %q is not used by action %q; remove it", key, a.Action)
		}
	}
	if n, ok := ints["max_chars"]; ok {
		if n < 1 || n > MaxMaxChars {
			return Args{}, fmt.Errorf("max_chars must be between 1 and %d", MaxMaxChars)
		}
		a.MaxChars = n
	}
	switch a.Action {
	case "extract", "auto", "navigate", "click":
		a.WaitMs = DefaultWaitMs
	}
	if n, ok := ints["wait_ms"]; ok {
		if n < 0 || n > MaxWaitMs {
			return Args{}, fmt.Errorf("wait_ms must be between 0 and %d", MaxWaitMs)
		}
		a.WaitMs = n
	}
	switch a.Action {
	case "extract", "auto", "navigate":
		if a.URL == "" {
			return Args{}, fmt.Errorf("%s needs url", a.Action)
		}
		if len(a.URL) > MaxURLBytes {
			return Args{}, fmt.Errorf("url is over the %d-byte cap", MaxURLBytes)
		}
		if err := validateURL(a.Action, a.URL); err != nil {
			return Args{}, err
		}
	case "click":
		if (seen["selector"] && a.Selector == "") || (seen["text"] && a.Text == "") {
			return Args{}, fmt.Errorf("%s selector/text must not be empty", a.Action)
		}
		if (a.Selector == "") == (a.Text == "") {
			return Args{}, fmt.Errorf("%s needs exactly one of selector or text", a.Action)
		}
		if len(a.Selector) > MaxSelectorByte || len(a.Text) > MaxTextBytes {
			return Args{}, fmt.Errorf("selector/text target is over the %d-byte cap", MaxSelectorByte)
		}
		if hasControl(a.Selector) || hasControl(a.Text) ||
			hasAmbiguousFormat(a.Selector) || hasAmbiguousFormat(a.Text) {
			return Args{}, fmt.Errorf("selector/text contains control/format characters the approval card cannot show unambiguously")
		}
	}
	return a, nil
}

func hasControl(s string) bool {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

// validateURL aligns parser, card and tool by construction:
// session navigate is public https or about:blank only (no
// plaintext http into the logged-in session), extract adds
// inline data:text/html (exact MIME boundary); http(s) URLs
// must carry a host the card can show whole (DNS-length caps),
// no userinfo (the card strips it, the guard refuses it — so
// refuse here where both sides agree), a valid port, and no
// spaces/controls/backslashes/format characters browsers
// canonicalise differently from Go.
func validateURL(action, raw string) error {
	if action == "navigate" && raw == "about:blank" {
		return nil
	}
	lower := strings.ToLower(raw)
	if strings.HasPrefix(lower, "data:") {
		if action != "extract" {
			return fmt.Errorf("data: URLs are extract-only; navigate needs public https or about:blank")
		}
		rest := lower[len("data:"):]
		if rest == "text/html" || strings.HasPrefix(rest, "text/html;") ||
			strings.HasPrefix(rest, "text/html,") {
			return nil
		}
		return fmt.Errorf("refusing data: URL that is not text/html")
	}
	if strings.ContainsAny(raw, " \\") || hasControl(raw) || hasAmbiguousFormat(raw) {
		return fmt.Errorf("url contains spaces, controls or backslashes, which browsers canonicalise differently; give the canonical URL")
	}
	u, err := url.Parse(raw)
	scheme := ""
	if u != nil {
		scheme = strings.ToLower(u.Scheme)
	}
	if err != nil || (scheme != "https" && !((action == "extract" || action == "auto") && scheme == "http")) {
		return fmt.Errorf("url must be public %s%s", map[string]string{
			"extract": "http/https", "auto": "http/https", "navigate": "https"}[action], map[string]string{
			"extract": " or inline data:text/html", "auto": "", "navigate": " or about:blank"}[action])
	}
	if u.Host == "" || u.Opaque != "" {
		return fmt.Errorf("url has no host; give the canonical https://host/ form")
	}
	if u.User != nil {
		return fmt.Errorf("refusing url with embedded credentials")
	}
	host := u.Hostname()
	if len(host) == 0 || len(host) > 253 {
		return fmt.Errorf("url host is over the 253-byte DNS cap the approval card can show whole")
	}
	if !strings.Contains(host, ":") { // not an IPv6 literal
		for _, label := range strings.Split(strings.TrimSuffix(host, "."), ".") {
			if len(label) == 0 || len(label) > 63 {
				return fmt.Errorf("url host has an empty or over-63-byte label")
			}
		}
	}
	if port := u.Port(); port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return fmt.Errorf("url port is out of range")
		}
	} else if strings.HasSuffix(u.Host, ":") {
		return fmt.Errorf("url port is empty")
	}
	return nil
}

// hasAmbiguousFormat reports bidi/format characters that can
// make the approval card render a different target than the
// bytes execute (U+202E reorder, isolates, marks, separators).
// ZWJ/ZWNJ stay allowed (emoji/script shaping in text targets).
func hasAmbiguousFormat(s string) bool {
	for _, r := range s {
		switch {
		case r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069,
			r == 0x200e, r == 0x200f, r == 0x061c, r == 0x2028,
			r == 0x2029, r == 0xfeff, r == 0x00ad:
			return true
		}
	}
	return false
}
