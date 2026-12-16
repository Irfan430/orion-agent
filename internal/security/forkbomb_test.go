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
	// Fix-forward 2 (re-review FAIL P2x2 P3x4). P2-1: condition
	// list up to `do` — deciding segment constant, or ||/&&
	// constant folding, makes the loop unconditional.
	`while check; :; do worker & done`,
	`while check; true; do worker & done`,
	`until check; false; do worker & done`,
	`while check || true; do worker & done`,
	`while true || check; do worker & done`,
	`while false || true; do worker & done`,
	`until true && false; do worker & done`,
	`until check && false; do worker & done`,
	`until false && check; do worker & done`,
	`while check | true; do worker & done`,
	`until ! check | true; do worker & done`,
	`while check; check2 || true; do worker & done`,
	// P2-2: `function f <compound>` body must span nested
	// compound closers, not end at the first one.
	`function f if a; then if b; then echo; fi; f|f&; fi; f`,
	`function f for i in 1; do for j in 2; do echo; done; f|f&; done; f`,
	`function f while check; do while read -r x; do echo "$x"; done; f&; done; f`,
	// P3-1: exec combined flags still unwrap to the target.
	`f(){ exec -cl f|exec -lc f& }; f`,
	// P3-2: sleep 0 / conditional sleep / inner-loop sleep pace
	// nothing.
	`while true; do worker & sleep 0; done`,
	`while true; do worker & sleep 0.0s; done`,
	`while true; do if check; then sleep 60; fi; worker & done`,
	`while true; do while read -r x; do sleep 60; done < list.txt; worker & done`,
	`f(){ sleep 0; f&; }; f`,
	`f(){ if check; then sleep 60; fi; f&; }; f`,
	`f(){ check && sleep 60; f&; }; f`,
	// P3-3: assignment-only and command -v of a builtin are
	// constant-true conditions.
	`while X=1; do worker & done`,
	`while command -v true; do worker & done`,
	`while check; X=1; do worker & done`,
	// P3-4 reverse order: last definition is the bomb.
	`f(){ echo hi; }; f(){ f|f& }; f`,
	`f(){ f|f& }; f; f(){ echo hi; }`,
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
	// Fix-forward 2 innocent pairs. P2-1: deciding segment
	// non-constant, or folding stays unknown / never runs.
	`while check; check2; do worker & done`,
	`until check; true; do worker & done`,
	`while check || false; do worker & done`,
	`while false || check; do worker & done`,
	`while check && true; do worker & done`,
	`while true && check; do worker & done`,
	`while check && false; do worker & done`,
	`while true | check; do worker & done`,
	`while ! check | true; do worker & done`,
	`while check; true; do worker & wait; sleep 5; done`,
	// P2-2 innocent: nested compound body, no spawn recursion.
	`function f if a; then if b; then echo; fi; echo ok; fi; f`,
	`function count if [ "$1" -le 0 ]; then return; else if true; then count $(($1-1)); fi; fi; count 3`,
	// P3-1 innocent: exec combined flags to an external program.
	`f(){ exec -cl ls; }; f`,
	// P3-2 innocent: real unconditional pacing still counts.
	`while true; do worker & sleep 0.5; done`,
	`while true; do worker & sleep 1m; done`,
	`poll(){ sleep 5; check; poll & }; poll`,
	// P3-3 innocent: assignment prefix on a real command,
	// command -v of an unknown name, assignment from a
	// substitution (status is the substitution's), until with
	// constant-true never runs.
	`while X=1 check; do worker & done`,
	`while command -v nonexistent-xyz; do worker & done`,
	`while X=$(check); do worker & done`,
	`until X=1; do worker & done`,
	// P3-4: last definition wins when nothing called the bomb
	// definition first.
	`f(){ f|f& }; f(){ echo hi; }; f`,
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
