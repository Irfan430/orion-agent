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
