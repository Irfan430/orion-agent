package security

import (
	"testing"

	"github.com/irfan/orion/internal/accessmode"
)

// F-21 denylist leg (round 205). SAFETY: every case is a STRING
// passed to IsBlockedCommand directly — never executed, no live
// fork bomb on any host. The resource leg (RLIMIT class) remains
// open; these tests cover only the plain-shell denylist shapes.

// forkBombBlocked are recursive-function / self-pipe / background
// spawn shapes the plain-shell checker must refuse. Before this
// leg, the only fork-bomb pattern lived in the interpreter
// payload list, so every one of these passed IsBlockedCommand.
var forkBombBlocked = []string{
	// Classic and renamed recursive self-pipe/background.
	`:(){ :|:& };:`,
	`:() { : | : & }; :`,
	`bomb(){ bomb|bomb& };bomb`,
	`f(){ f|f& };f`,
	`function f { f|f&; }; f`,
	`function f() { f | f & }; f`,
	// Branching recursion with a backgrounded self-call.
	`f(){ f&f; };f`,
	`f(){ f & f & wait; };f`,
	`f(){ (f)&(f)& };f`,
	`f(){ f; f& };f`,
	// Single self-call, piped and backgrounded.
	`f(){ f|cat& };f`,
	`f(){ cat|f& };f`,
	// Single backgrounded self-call, unpaced.
	`f(){ f& };f`,
	// Definition alone: bomb-shaped body, call can hide behind
	// eval/variables later in the command.
	`bomb(){ bomb|bomb& }`,
	// Nested entry points re-enter the same checker.
	`sh -c 'bomb(){ bomb|bomb& };bomb'`,
	`bash -c ':(){ :|:& };:'`,
	`eval 'f(){ f|f& };f'`,
	// Constant-true loop spawning background jobs, unpaced.
	`while :; do sh -c 'sleep 1' & done`,
	`while true; do sleep 1 & done`,
	`until false; do worker & done`,
	`while :; do bomb & done`,
	// Fix-forward (review FAIL/HOLD): nested loop depth was dead
	// because segmentCommandWord strips while/until, so the inner
	// done ended the scan before the outer spawn.
	`while true; do while read -r x; do echo "$x"; done; worker & done`,
	`while true; do echo start; while read -r x; do echo "$x"; done; worker & done`,
	`while :; do until check; do echo waiting; done; worker & done`,
	`while true; do for i in 1 2; do echo "$i"; done; worker & done`,
	// Constant-true header with arguments / negation: the constant
	// builtins ignore arguments, `!` flips polarity.
	`while : x; do worker & done`,
	`while true x; do worker & done`,
	`until false x; do worker & done`,
	`while ! false; do worker & done`,
	`until ! true; do worker & done`,
	`while ! ! true; do worker & done`,
	// Mutual recursion: branching spawn and unpaced chain.
	`f(){ g|g& }; g(){ f|f& }; f`,
	`f(){ g& }; g(){ f& }; f`,
	`f(){ g& }; g(){ f; }; f`,
	// Indirection counted toward branching spawn (defense in
	// depth; command/builtin/exec do not invoke functions in
	// POSIX shells, so a lone backgrounded indirection call is
	// allowed below).
	`f(){ command f|command f& }; f`,
	`f(){ builtin f|builtin f& }; f`,
	`f(){ exec f|exec f& }; f`,
	// Sleep after the background spawn paces nothing.
	`f(){ f&; sleep 60; }; f`,
	// Non-brace compound function bodies.
	`f() if true; then f|f&; fi; f`,
	`function f if true; then f|f&; fi; f`,
	`f() for i in 1 2; do f|f&; done; f`,
	`f() case $1 in x) f|f&;; esac; f`,
	// Hyphenated function name (bash allows it).
	`my-func(){ my-func|my-func& }; my-func`,
	// Real bomb after a quoted heredoc still blocks.
	"cat <<'EOF'\nhello\nEOF\nf(){ f|f& }; f",
}

// forkBombAllowed is the FP corpus: legitimate function
// definitions, recursion, pipelines and background jobs that must
// stay allowed. Each is the innocent pair of a blocked shape.
var forkBombAllowed = []string{
	// Ordinary function definition and call.
	`greet(){ echo "hi $1"; }; greet world`,
	`function greet { echo hi; }; greet`,
	// Legit recursion: single foreground self-call, base case.
	`count(){ [ "$1" -le 0 ] && return; echo "$1"; count $(($1-1)); }; count 3`,
	`retry(){ curl -fsS https://example.com || retry; }; retry`,
	// Divide and conquer: two foreground self-calls, no spawn.
	`qs(){ [ $# -le 1 ] && return; qs left; qs right; }; qs a b`,
	// Recursive walk piping its single self-call through a
	// formatter (piped, but foreground and non-branching).
	`walk(){ for d in */; do walk "$d" | sed 's/^/  /'; done; }; walk .`,
	// Function calling a different function in a pipeline.
	`producer(){ cat file.txt; }; producer | sort | uniq`,
	// Ordinary pipelines and background jobs.
	`make -j4 & wait`,
	`sort file.txt | uniq -c | head`,
	`for i in 1 2 3; do job "$i" & done; wait`,
	// Input-bounded loop backgrounding per line.
	`while read -r line; do process "$line" & done < list.txt; wait`,
	// Paced constant-true loops: foreground, or wait-bounded.
	`while true; do sleep 60; check; done`,
	`while true; do worker & wait; sleep 5; done`,
	// Paced self-reschedule: sleep in the body before the
	// backgrounded self-call.
	`poll(){ sleep 60; check; poll & }; poll`,
	// Quoted bomb text is data, not code.
	`echo ':(){ :|:& };:'`,
	`grep -F 'bomb(){ bomb|bomb& }' notes.txt`,
	// Fix-forward innocent pairs. Paced outer loop with a nested
	// input-bounded loop backgrounding per line.
	`while true; do while read -r x; do process "$x" & done < list.txt; sleep 60; done`,
	`while read -r x; do while read -r y; do process "$y" & done < inner.txt; done < outer.txt; wait`,
	// Negated constant loops that never run, paced constant loop
	// with arguments, non-constant condition, and a condition list
	// whose status is the last command's.
	`while ! true; do worker & done`,
	`until ! false; do worker & done`,
	`while : x; do worker & wait; sleep 5; done`,
	`while check x; do worker & done`,
	`while :; check; do worker & done`,
	// Mutual recursion, foreground only; paced mutual chain.
	`expr(){ term; }; term(){ expr; }; expr`,
	`poll(){ sleep 60; check; notify & }; notify(){ poll; }; poll`,
	// Self-name wrappers via command: single foreground or lone
	// backgrounded indirection call, and command -v query.
	`ls(){ command ls --color=auto "$@"; }; ls`,
	`worker(){ command worker --daemon & }; worker`,
	`f(){ command -v f >/dev/null; }; f`,
	// Non-brace compound bodies, innocent and legit recursion.
	`greet() if [ -n "$1" ]; then echo "hi $1"; fi; greet world`,
	`count() if [ "$1" -le 0 ]; then return; else echo "$1"; count $(($1-1)); fi; count 3`,
	// Hyphenated function name, innocent.
	`my-func(){ echo hi; }; my-func`,
	// Quoted-heredoc body is literal data, not code.
	"cat <<'EOF'\n:(){ :|:& };:\nEOF",
	"cat <<'EOF'\nwhile :; do worker & done\nEOF",
}

func TestIsBlockedCommandForkBombShapes(t *testing.T) {
	for _, cmd := range forkBombBlocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (fork-bomb shape)", cmd)
		}
		// Destructive shapes stay hard-blocked in full mode,
		// like the rest of the destructive denylist.
		if !IsBlockedCommandMode(cmd, accessmode.Full) {
			t.Errorf("IsBlockedCommandMode(%q, Full) = false, want true", cmd)
		}
	}
}

func TestIsBlockedCommandForkBombFalsePositives(t *testing.T) {
	for _, cmd := range forkBombAllowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (false positive)", cmd)
		}
	}
}
