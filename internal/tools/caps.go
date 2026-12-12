// Package tools — central tool-result size cap.
//
// Every tool result that reaches the model passes through
// Registry.Execute, which is the single choke point for output size:
// per-tool caps (shell 64 KiB, file_read 1 MiB, web_fetch 256 KiB)
// bound memory while a tool runs, but only the registry cap bounds
// what the model actually sees, uniformly, for every tool —
// including tools added later. A result over the cap is truncated,
// never dropped and never an error, and the truncation is always
// marked with the omitted size so the model knows data was cut.
// Truncation keeps the head and the tail (P2-7): the ending of a
// long result — a command's final status line, a file's last
// lines, an error's conclusion — is usually the part that matters
// most, and head-only truncation silently discarded it.
package tools

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// DefaultMaxToolResultBytes is the default per-result cap: 256 KiB.
// It mirrors config.DefaultMaxToolResultBytes (keep the two in sync):
// the config value is what NewAgent pushes into the registry, this
// value is what a registry enforces when no agent ever configured
// it. 256 KiB is the default web_fetch already used, and it keeps one
// result at ~64K estimated tokens — large enough for real file and
// command output, small enough that a single result cannot exhaust
// a provider context window on its own.
const DefaultMaxToolResultBytes = 256 * 1024

// Truncation notice formats. The full notice states the omitted
// byte count and where it came from (the middle, between the kept
// head and tail), plus the kept head/tail sizes and the original
// total, so the model can judge how much it is missing. The short
// notice is for limits too small to carry the full text plus a
// useful amount of content; every real caller (config minimum
// 1 KiB, hooks 64 KiB) always gets the full notice.
const (
	truncNoticeFull  = "\n[truncated: omitted %d bytes from the middle; showing first %d bytes and last %d bytes of %d total bytes]\n"
	truncNoticeShort = "\n[truncated: omitted %d bytes]\n"
	// minTruncContent is the least kept content (head+tail) worth
	// carrying the full notice for; below it the short notice
	// leaves more room for actual result bytes.
	minTruncContent = 32
)

// TruncateToolResult cuts s to at most limit bytes in total —
// notice included — keeping the first 40% of the content budget
// and the last 60%, with an omitted-count notice between them, so
// the model sees both how the result starts and how it ends and
// knows exactly how much of the middle is missing. A result at or
// under the limit is returned unchanged (byte-identical, no
// notice). A non-positive limit means the default cap.
//
// Both cuts land on UTF-8 rune boundaries (a split rune is dropped
// whole, never half-emitted), and invalid UTF-8 in the kept head
// or tail (binary-ish output) is dropped, so the result is always
// valid UTF-8. The cuts are plain byte cuts, not line-snapped:
// snapping could discard far more than the budget on long-line or
// binary output and would blur the 40/60 split, while the notice
// already tells the model the middle is missing.
//
// A limit too small for even the short notice plus one content
// byte (never a real caller: config enforces >= 1 KiB) returns a
// sanitised head cut to the limit with no notice — staying within
// the limit and valid UTF-8 is the only promise that fits.
func TruncateToolResult(s string, limit int) string {
	if limit <= 0 {
		limit = DefaultMaxToolResultBytes
	}
	if len(s) <= limit {
		return s
	}
	// Reserve the notice budget up front, sized with the largest
	// numbers the notice can carry, so the finished result —
	// notice included — never exceeds the limit. The reserve can
	// overshoot the real notice by a few bytes when a count has
	// fewer digits than the maximum; that slack is the price of
	// a hard total bound without a fixed-point iteration.
	full := true
	reserve := len(fmt.Sprintf(truncNoticeFull, len(s), limit, limit, len(s)))
	if limit-reserve < minTruncContent {
		full = false
		reserve = len(fmt.Sprintf(truncNoticeShort, len(s)))
	}
	content := limit - reserve
	if content < 1 {
		return strings.ToValidUTF8(s[:limit], "")
	}
	headBudget := content * 2 / 5 // head 40%, tail the remaining 60%
	tailBudget := content - headBudget

	headEnd := headBudget
	for steps := 0; steps < 3 && headEnd > 0 && headEnd < len(s) && !utf8.RuneStart(s[headEnd]); steps++ {
		headEnd--
	}
	tailStart := len(s) - tailBudget
	for steps := 0; steps < 3 && tailStart < len(s) && !utf8.RuneStart(s[tailStart]); steps++ {
		tailStart++
	}
	head := strings.ToValidUTF8(s[:headEnd], "")
	tail := strings.ToValidUTF8(s[tailStart:], "")
	// Omitted is the exact middle span between the two cuts. For
	// valid UTF-8 input that is also len(s)-len(head)-len(tail);
	// binary-ish input additionally loses its invalid bytes inside
	// the kept head/tail to the sanitiser above.
	omitted := tailStart - headEnd
	if full {
		return head + fmt.Sprintf(truncNoticeFull, omitted, len(head), len(tail), len(s)) + tail
	}
	return head + fmt.Sprintf(truncNoticeShort, omitted) + tail
}
