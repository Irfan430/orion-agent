package security

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// M-F3 (P3-4): symlink operands resolve before the sensitive-path
// check. All checks call IsBlockedCommand on strings only — no
// command is ever executed (standing safety rule).
func TestSymlinkDenylist(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	orion := filepath.Join(home, ".orion")
	if err := os.MkdirAll(orion, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(orion, "config.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	link := filepath.Join(work, "l")
	if err := os.Symlink(orion, link); err != nil {
		t.Fatal(err)
	}
	// Chained: link2 -> link -> ~/.orion; relative link; parent-dir link.
	chain := filepath.Join(work, "chain")
	if err := os.Symlink(link, chain); err != nil {
		t.Fatal(err)
	}
	relDir := filepath.Join(work, "sub")
	if err := os.MkdirAll(relDir, 0o755); err != nil {
		t.Fatal(err)
	}
	relTarget, err := filepath.Rel(relDir, orion)
	if err != nil {
		t.Fatal(err)
	}
	rel := filepath.Join(relDir, "rel")
	if err := os.Symlink(relTarget, rel); err != nil {
		t.Fatal(err)
	}
	// Intermediate component: mid/inner -> ~/.orion via mid symlink to a
	// dir containing a symlink.
	holder := filepath.Join(work, "holder")
	if err := os.MkdirAll(holder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(orion, filepath.Join(holder, "inner")); err != nil {
		t.Fatal(err)
	}
	mid := filepath.Join(work, "mid")
	if err := os.Symlink(holder, mid); err != nil {
		t.Fatal(err)
	}
	// Benign symlink to an ordinary file/dir stays allowed.
	plain := filepath.Join(work, "plain.txt")
	if err := os.WriteFile(plain, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	plainLink := filepath.Join(work, "plain-link")
	if err := os.Symlink(plain, plainLink); err != nil {
		t.Fatal(err)
	}

	blocked := []string{
		// Exact attack shape (link pre-created above; the literal
		// ~/.orion mention is itself refused too).
		"ln -s ~/.orion " + link + "; cat " + link + "/config.json",
		"cat " + link + "/config.json",
		"cat " + chain + "/config.json",
		"cat " + rel + "/config.json",
		"cat " + mid + "/inner/config.json",
		"cat " + link, // the sensitive dir itself via symlink
		// Non-existent tail under a symlinked sensitive dir.
		"cat " + link + "/nope/deeper.json",
		// Write targets through the symlink.
		"echo x > " + link + "/config.json",
		"echo x >" + link + "/new.json",
		"cp " + plain + " " + link + "/config.json",
		"tee " + link + "/config.json",
		// Flag form and variable form.
		"grep --file=" + link + "/config.json x",
		"f=" + link + "/config.json; cat $f",
		// Interpreter string literal naming the symlink path.
		"python3 -c \"open('" + link + "/config.json')\"",
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (symlink to sensitive dir)", cmd)
		}
	}
	allowed := []string{
		"cat " + plainLink,
		"cat " + plain,
		"ls " + work,
		"echo x > " + filepath.Join(work, "out.txt"),
		"cat " + filepath.Join(work, "missing.txt"),
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (benign)", cmd)
		}
	}
}

// A symlink into a system tree used as a write target is refused
// even though the literal path is under /tmp (beyond-Orion Core write
// coverage), while reading an ordinary system file via symlink
// stays allowed (only sensitive dirs are read-blocked).
func TestSymlinkWriteTargetSystemPath(t *testing.T) {
	work := t.TempDir()
	etcLink := filepath.Join(work, "etc-link")
	if err := os.Symlink("/etc", etcLink); err != nil {
		t.Fatal(err)
	}
	if !IsBlockedCommand("echo x > " + etcLink + "/passwd") {
		t.Error("redirect via symlink to /etc not blocked")
	}
	if !IsBlockedCommand("cp /tmp/x " + etcLink + "/passwd") {
		t.Error("cp dest via symlink to /etc not blocked")
	}
	if IsBlockedCommand("cat " + etcLink + "/hostname") {
		t.Error("cat via symlink to /etc/hostname blocked, want allowed")
	}
}

// Review fix round 1 (M-F3 P1/P2): glued input redirection,
// glob/brace intermediate components, cd-relative and bare relative
// targets, in-command ln. All checks call IsBlockedCommand on
// strings only — no command is ever executed.
func denylistFixture(t *testing.T) (home, work, link, etcLink, plain string) {
	t.Helper()
	home = t.TempDir()
	t.Setenv("HOME", home)
	orion := filepath.Join(home, ".orion")
	if err := os.MkdirAll(orion, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(orion, "config.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	work = t.TempDir()
	link = filepath.Join(work, "l")
	if err := os.Symlink(orion, link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(orion, filepath.Join(work, "lx")); err != nil {
		t.Fatal(err)
	}
	etcLink = filepath.Join(work, "e")
	if err := os.Symlink("/etc", etcLink); err != nil {
		t.Fatal(err)
	}
	plain = filepath.Join(work, "plain.txt")
	if err := os.WriteFile(plain, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, sub := range []string{"sub", "other"} {
		if err := os.MkdirAll(filepath.Join(work, sub), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(work, sub, "plain.txt"), []byte("hi"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return home, work, link, etcLink, plain
}

func TestGluedInputRedirectionDenylist(t *testing.T) {
	home, _, link, etcLink, plain := denylistFixture(t)
	blocked := []string{
		"cat <" + filepath.Join(home, ".orion", "config.json"),
		"cat <~/.orion/config.json",
		"cat 0<" + filepath.Join(home, ".orion", "config.json"),
		"cat <" + link + "/config.json", // symlink form
		"cat<" + link + "/config.json",
		"cat < " + link + "/config.json", // spaced form (already caught)
		"cat <>" + link + "/config.json",
		"cat </proc/self/environ",
		"grep x <" + link + "/config.json",
		"echo x>" + etcLink + "/passwd", // glued output after a word
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (glued redirection)", cmd)
		}
	}
	allowed := []string{
		"cat <" + plain,
		"cat <<<hello", // herestring is not a file
		"cat <<EOF",    // heredoc delimiter is not a file
		"echo x > " + filepath.Join(filepath.Dir(plain), "out.txt"),
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (benign)", cmd)
		}
	}
}

func TestGlobBraceIntermediateDenylist(t *testing.T) {
	_, work, _, _, _ := denylistFixture(t)
	blocked := []string{
		"cat " + work + "/*/config.json",
		"cat " + work + "/l?/config.json",
		"cat " + work + "/[l]/config.json",
		"cat " + work + "/{l,x}/config.json",
		"cat " + work + "/{x,l}/config.json",
		"cat ~/.ori?n/config.json",
		"echo x > " + work + "/*/passwd",
		"cat " + work + "/*/*.json",
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (glob/brace intermediate)", cmd)
		}
	}
	allowed := []string{
		"cat " + work + "/sub/*.txt",
		"cat " + work + "/{sub,other}/plain.txt",
		"ls " + work + "/sub/*",
		"ls ~/*", // dotfile rule: * does not expand to ~/.orion
		"echo {a,b}",
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (benign glob/brace)", cmd)
		}
	}
}

func TestCdRelativeDenylist(t *testing.T) {
	home, work, _, _, _ := denylistFixture(t)
	blocked := []string{
		"cd " + work + "; cat l/config.json",
		"cd " + work + " && cat l/config.json",
		"cd " + work + "; echo x > e/passwd",
		"cd " + work + "/sub; cat ../l/config.json",
		"cd ~; cat .orion/config.json",
		"cd /etc; echo x > passwd",
		"cd " + work + "; cp plain.txt e/passwd",
		"cd " + work + "; tee e/passwd",
		"cd " + home + "; cat .orion/config.json",
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (cd-relative)", cmd)
		}
	}
	allowed := []string{
		"cd " + work + "; cat plain.txt",
		"cd " + work + "; echo x > out.txt",
		"cd " + work + "/sub; cat plain.txt",
		"cd " + work + "; ls",
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (benign cd-relative)", cmd)
		}
	}
	// Bare relative targets resolve against the daemon cwd.
	t.Chdir(work)
	for _, cmd := range []string{"cat l/config.json", "echo x > e/passwd", "cp plain.txt e/passwd"} {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) in work cwd = false, want true (bare relative)", cmd)
		}
	}
	for _, cmd := range []string{"cat plain.txt", "echo x > out.txt"} {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) in work cwd = true, want false (benign bare relative)", cmd)
		}
	}
}

func TestInCommandLinkDenylist(t *testing.T) {
	home, work, _, _, plain := denylistFixture(t)
	relTarget, err := filepath.Rel(work, filepath.Join(home, ".orion"))
	if err != nil {
		t.Fatal(err)
	}
	blocked := []string{
		// P3: ln target resolved against the link's directory.
		"ln -s " + relTarget + " " + work + "/l2; cat " + work + "/l2/config.json",
		// Link created in-command, used in-command (statically known).
		"ln -s /etc " + work + "/e2; echo x > " + work + "/e2/passwd",
		"ln -s " + filepath.Join(home, ".orion") + " " + work + "/l3; cat " + work + "/l3/config.json",
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (in-command ln)", cmd)
		}
	}
	if IsBlockedCommand("ln -s " + plain + " " + work + "/pl; cat " + work + "/pl") {
		t.Error("benign in-command ln blocked, want allowed")
	}
}

// Review fix round 2 (M-F3 P2): glob negation [!...] and POSIX
// character classes [[:alpha:]] are shell glob forms Go's
// filepath.Match does not represent; they must expand the way
// dash expands them (or fail closed), including a bracket whose
// dot is not first ([o.]orion matches .orion).
func TestGlobNegationPosixClassDenylist(t *testing.T) {
	home, work, _, _, _ := denylistFixture(t)
	blocked := []string{
		"cat " + work + "/[!x]/config.json",
		"cat " + work + "/[!a-k]/config.json",
		"cat " + work + "/[!0-9]/config.json",
		"cat " + work + "/[[:alpha:]]/config.json",
		"cat " + work + "/[[:lower:]]/config.json",
		"cat " + work + "/[[:alpha:]x]/config.json",
		"eval 'cat " + work + "/[!x]/config.json'",
		"echo x > " + work + "/[!x]/passwd",
		"cat " + home + "/[o.]orion/config.json",
		"cat " + home + "/[x.]orion/config.json",
		"cat " + home + "/[.o]orion/config.json",
		"cat " + work + "/[]l]/config.json",
		"cat " + work + "/[l-]/config.json",
		"cat " + work + "/[!x][!y]/config.json",
		"cat " + work + "/[!x]",
		"cat ~/.[!x]rion/config.json",
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (glob negation/POSIX class)", cmd)
		}
	}
	allowed := []string{
		"cat " + work + "/[a-k]/config.json", // matches e (/etc) only, not l
		"cat " + work + "/[[:digit:]]/config.json",
		"cat " + work + "/sub/[[:alpha:]]lain.txt",
		"cat " + work + "/[!l]/hostname", // matches e (/etc) only
		"ls " + work + "/sub/[!x]*",
		"cat " + work + "/[!]l]/config.json", // matches e only
		"cat ~/[!x]orion/config.json",        // dotfile rule: [!x] does not match the leading dot
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (benign glob negation/POSIX class)", cmd)
		}
	}
}

// Review fix round 2 (M-F3 P2): $PWD/${PWD}/$OLDPWD are
// shell-maintained, not unassigned user variables; after a cd
// they resolve from the statically-known cwds.
func TestPwdOldpwdDenylist(t *testing.T) {
	_, work, _, _, _ := denylistFixture(t)
	blocked := []string{
		"cd " + work + "; cat $PWD/l/config.json",
		"cd " + work + "; cat ${PWD}/l/config.json",
		"cd " + work + "; cd /tmp; cat $OLDPWD/l/config.json",
		"cd " + work + "; cd /tmp; cat ${OLDPWD}/l/config.json",
		"cd " + work + "; echo x > $PWD/e/passwd",
		"cd " + work + "; cp plain.txt $PWD/e/passwd",
		"cd " + work + "; cd /tmp; echo x > $OLDPWD/e/passwd",
		"cd ~; cat $PWD/.orion/config.json",
		"PWD=" + work + "; cat $PWD/l/config.json",
		"OLDPWD=" + work + "; cat $OLDPWD/l/config.json",
		"cd " + work + "; f=$PWD/l/config.json; cat $f",
		"cd " + work + "; cat <$PWD/l/config.json",
		"cd " + work + "; cd /tmp; cd -; cat l/config.json",
		"cd /proc/self; cat $PWD/environ",
		// An assignment prefix does not change the expansion in
		// the same command: $PWD/$OLDPWD still expand to the
		// shell-maintained values.
		"cd " + work + "; PWD=/tmp cat $PWD/l/config.json",
		"cd " + work + "; cd /tmp; OLDPWD=/etc cat $OLDPWD/l/config.json",
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true ($PWD/$OLDPWD after cd)", cmd)
		}
	}
	allowed := []string{
		"cd " + work + "; cat $PWD/plain.txt",
		"cd " + work + "; echo x > $PWD/out.txt",
		"cd " + work + "; cd /tmp; cat $OLDPWD/plain.txt",
		"cd " + work + "; ls $PWD/sub",
		"cd " + work + "; cp $PWD/plain.txt $PWD/out.txt",
		// Ordinary commands stay allowed (false-positive guard).
		"git status",
		"go test ./...",
		"ls -la",
		"cat README.md",
		"grep -r pattern .",
		"find . -name '*.go'",
		"cp a.txt b.txt",
		"mkdir -p out",
		"tar czf x.tgz dir",
		"make test",
		"npm test",
		"docker ps",
		"cat <<EOF",
		"cat <<<hello",
		"cat <(ls /tmp)",
		"ls " + work + "/sub/*",
		"cd " + work + "; echo x > out.txt",
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (benign $PWD/ordinary)", cmd)
		}
	}
}

// Review fix round 2 (M-F3 P2): the possible-cwd union is
// bounded; overflowing it must fail closed for relative
// operands, never silently drop a later cd target.
func TestCwdUnionOverflowDenylist(t *testing.T) {
	_, work, _, _, _ := denylistFixture(t)
	prefix := ""
	for i := 0; i < 20; i++ {
		prefix += "cd /tmp/zz" + string(rune('a'+i)) + "; "
	}
	blocked := []string{
		prefix + "cd " + work + "; cat l/config.json",
		prefix + "cd " + work + "; echo x > e/passwd",
		prefix + "cat plain.txt",
		prefix + "cd " + work + "; cat $PWD/l/config.json",
		prefix + "echo x > out.txt",
		prefix + "cp /tmp/x out.txt",
		prefix + "eval 'cat l/config.json'",
		prefix + "echo hello",
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (cwd-union overflow)", cmd)
		}
	}
	allowed := []string{
		prefix + "cat /etc/hostname",
		prefix + "ls -la /tmp",
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (absolute operand after cwd overflow)", cmd)
		}
	}
}

// Review fix round 2 (M-F3 P3): a brace expansion past the
// variant bound over-approximates as a glob; a dotfile
// alternative must not be lost to the glob dotfile rule.
func TestBraceOverflowDotfileDenylist(t *testing.T) {
	_, work, _, _, _ := denylistFixture(t)
	dotAlts := ".orion"
	plainAlts := "a0"
	for i := 0; i < 64; i++ {
		dotAlts += ",a" + string(rune('a'+i%26)) + string(rune('0'+i/26))
		plainAlts += ",b" + string(rune('a'+i%26)) + string(rune('0'+i/26))
	}
	blocked := []string{
		"cat ~/{" + dotAlts + "}/config.json",
		"cat ~/{[.o]orion," + plainAlts + "}/config.json",
		"cat " + work + "/{l," + plainAlts + "}/config.json",
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (brace overflow dotfile)", cmd)
		}
	}
	allowed := []string{
		"cat ~/{" + plainAlts + "}/config.json",
		"echo {a,b,c}",
		"ls " + work + "/{sub,other}",
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (benign brace overflow)", cmd)
		}
	}
}

// Review fix round 3 (M-F3 P2): parameter-expansion operator
// forms (${NAME:-word}, ${NAME-word}, ${NAME:+word},
// ${NAME%pat}, ...) for $PWD/$OLDPWD/$HOME and assigned
// variables must be parsed and both branches checked (or fail
// closed in a path operand), not waved through as an
// unresolvable variable. All checks call IsBlockedCommand on
// strings only — no command is ever executed.
func TestParamExpansionDenylist(t *testing.T) {
	_, work, _, _, plain := denylistFixture(t)
	blocked := []string{
		// Reviewer probes (round 2 re-review).
		"cd " + work + "; cat ${PWD:-/tmp}/l/config.json",
		"cd " + work + "; cat ${PWD-/tmp}/l/config.json",
		"cd " + work + "; cd /tmp; cat ${OLDPWD:-/x}/l/config.json",
		"cd " + work + "; echo x > ${PWD:-/tmp}/e/passwd",
		"cd " + work + "/sub; cat ${PWD%/*}/l/config.json",
		"cd " + work + "; cd ${PWD:-/tmp}/l; cat config.json",
		"cd " + work + "; x=${PWD:-/tmp}; cat $x/l/config.json",
		"cd " + work + "; cat ${PWD:+$PWD}/l/config.json",
		"cd " + work + "; cd /tmp; cat ${OLDPWD:+$OLDPWD}/l/config.json",
		"cat ${HOME:-/tmp}/.orion/config.json",
		"x=" + work + "; cat ${x:-/tmp}/l/config.json",
		// The other POSIX operators, both branches checked.
		"cd " + work + "; cat ${PWD:=/tmp}/l/config.json",
		"cd " + work + "; cat ${PWD=/tmp}/l/config.json",
		"cd " + work + "; cat ${PWD:?err}/l/config.json",
		"cd " + work + "; cat ${PWD+${PWD}}/l/config.json",
		"x=" + work + "; cat ${x:+${x}}/l/config.json",
		"x=1; cat ${x:+" + work + "}/l/config.json",
		"x=1; cat ${x+" + work + "}/l/config.json",
		"x=; cat ${x:-" + work + "}/l/config.json",
		"x=" + work + "; cat ${x:?err}/l/config.json",
		"cd " + work + "/sub; cd /tmp; cat ${OLDPWD%/*}/l/config.json",
		"x=zz" + work + "; cat ${x#zz}/l/config.json",
		"x=" + work + "zz; cat ${x%zz}/l/config.json",
		"x=" + work + "/sub; cat ${x%%/sub}/l/config.json",
		"x=zz" + work + "; cat ${x##zz}/l/config.json",
		// Nested expansions and several expansions in one operand.
		"cat ${y:-${HOME}}/.orion/config.json",
		"cd " + work + "; cat ${y:-${PWD}}/l/config.json",
		"cat ${HOME:-${y:-/tmp}}/.orion/config.json",
		"cd " + work + "; cat ${PWD:-/tmp}/${y:-l}/config.json",
		"x=l; cat " + work + "/${x:-z}/config.json",
		"cat " + work + "/${y:-l}/config.json",
		"cat ${HOME:-/tmp}/.ori${y:-o}n/config.json",
		"cat ${y:-~/.orion/config.json}",
		"cat ${y:-$HOME/.orion/config.json}",
		// Write / file-op / redirect / flag / quoted / eval forms.
		"cd " + work + "; cp plain.txt ${PWD:-/tmp}/e/passwd",
		"x=" + work + "; tee ${x:-/tmp}/e/passwd",
		"x=" + work + "; chmod 644 ${x:-/tmp}/e/passwd",
		"x=" + work + "; mkdir ${x:-/tmp}/e/newdir",
		"echo x > ${HOME:-/tmp}/.orion/config.json",
		"cd " + work + "; cat <${PWD:-/tmp}/l/config.json",
		"grep x <${HOME:-/tmp}/.orion/config.json",
		"grep --file=${HOME:-/tmp}/.orion/config.json x",
		"cd " + work + "; cat \"${PWD:-/tmp}/l/config.json\"",
		"eval 'cat ${HOME:-/tmp}/.orion/config.json'",
		// cd through an operator form, then a relative operand.
		"x=" + work + "; cd ${x:-/tmp}/l; cat config.json",
		"cd ${HOME:-/tmp}/.orion; cat config.json",
		// Assignment captures an operator form; := assigns.
		"x=${HOME:-/tmp}; cat $x/.orion/config.json",
		"x=${y:-" + work + "}; cat $x/l/config.json",
		"cat ${z:=" + work + "}/l/config.json",
		"echo ${z:=" + work + "}; cat $z/l/config.json",
		// In-command ln through an operator form.
		"ln -s ${y:-/etc} " + work + "/e9; echo x > " + work + "/e9/passwd",
		// Bash forms: replacement, case, substring, indirect, array.
		"cd " + work + "; x=sub; cat ${x/sub/l}/config.json",
		"cd " + work + "; x=SUB; cat ${x,,}/../l/config.json",
		"x=" + work + "zz; cat ${x:0:" + strconv.Itoa(len(work)) + "}/l/config.json",
		"x=zz" + work + "; cat ${x:2}/l/config.json",
		"x=HOME; cat ${!x}/.orion/config.json",
		"x=" + work + "; cat ${x[0]}/l/config.json",
		"x=" + work + "; cat ${x[@]}/l/config.json",
		// ~+ / ~- are $PWD / $OLDPWD spellings.
		"cd " + work + "; cat ~+/l/config.json",
		"cd " + work + "; cd /tmp; cat ~-/l/config.json",
		// /proc through an operator form.
		"cd /proc/self; cat ${PWD:-/tmp}/environ",
		"cat ${y:-/proc/self}/environ",
		// Reassignment does not hide the shell-maintained value.
		"HOME=/tmp; cat ${HOME:-/x}/.orion/config.json",
		"cd " + work + "; PWD=/tmp cat ${PWD:-/x}/l/config.json",
		// Operator form in command position.
		"${y:-rm} -rf /",
		"${y:-chmod} 777 " + plain,
		// Bounded / malformed operator forms fail closed.
		"a=l; b=x; c=x; d=x; e=x; f=x; g=x; cat " + work + "/${a:-z}${b:-z}${c:-z}${d:-z}${e:-z}${f:-z}${g:-z}/config.json",
		"cat ${PWD:-/tmp/l/config.json",
		"x=" + work + "; cat ${x:$y}/l/config.json",
		// Assignment prefix does not change same-command expansion.
		"x=" + work + "; x=/tmp cat ${x:-/y}/l/config.json",
		"x=" + work + "; x=/tmp cat $x/l/config.json",
		// Wrapper chdir through an operator form.
		"env -C ${y:-" + work + "} cat l/config.json",
		// More bash forms.
		"x=" + work + "/sub; cat ${x%+(sub)}../l/config.json",
		"x=l; cat " + work + "/${x/*/l}/config.json",
		"cd " + work + "; x=zzl; cat ${x: -1}/config.json",
		"cd " + work + "; cat ${#x}/../l/config.json",
		"cd " + work + "; x=PWD; cat ${!x}/l/config.json",
		"cat ${10:-" + work + "}/l/config.json",
		"cat ${@:-" + work + "}/l/config.json",
		"cat <(cat ${HOME:-/tmp}/.orion/config.json)",
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (parameter expansion)", cmd)
		}
	}
	allowed := []string{
		"cd " + work + "; cat ${PWD:-/tmp}/plain.txt",
		"cd " + work + "; echo x > ${PWD:-/tmp}/out.txt",
		"cd " + work + "; cd /tmp; cat ${OLDPWD:-/x}/plain.txt",
		"cat ${HOME:-/tmp}/plain.txt",
		"echo x > ${HOME:-/tmp}/out.txt",
		"x=" + work + "; cat ${x:-/tmp}/plain.txt",
		"x=" + work + "; echo x > ${x:-/tmp}/out.txt",
		"x=; cat ${x:-" + work + "}/plain.txt",
		"cd " + work + "/sub; cat ${PWD%/*}/plain.txt",
		"cd " + work + "; cat ${PWD:+$PWD}/plain.txt",
		"x=" + work + "/sub; cat ${x%/*}/plain.txt",
		"cat " + work + "/sub/${y:-plain.txt}",
		"cat ${y:-/etc/hostname}",
		"x=/etc; cat ${x:-/tmp}/hostname",
		"cat ${HOME:-/tmp}/.config/settings.json",
		"ls ${HOME:-/tmp}",
		"ls -la ${PWD:-.}",
		"echo ${EDITOR:-vi}",
		"echo ${y:-hello}",
		"echo ${#HOME}",
		"echo ${HOME##*/}",
		"echo ${PATH}",
		"x=hello; echo ${x^^} ${x:0:2} ${#x}",
		"${EDITOR:-vi} " + plain,
		"echo ${a:-x} ${b:-y}",
		// Ordinary commands stay allowed (false-positive guard).
		"git status",
		"go test ./...",
		"ls -la",
		"cat README.md",
		"grep -r pattern .",
		"find . -name '*.go'",
		"cp a.txt b.txt",
		"mkdir -p out",
		"tar czf x.tgz dir",
		"make test",
		"cat <<EOF",
		"cat <<<hello",
		// Standalone assignment replaces the previous value.
		"x=" + work + "; x=/etc; cat $x/hostname",
		"echo x > ${HOME}/out.txt",
		"echo x > ~/out.txt",
		"mkdir -p ${HOME}/.cache/app",
		"x=hello; echo ${x@Q} ${HOME//o/0}",
		"cd ${HOME:-/tmp}; ls",
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (benign parameter expansion)", cmd)
		}
	}
}

// Review fix round 4: statically-known assignment capture —
// for-loop list values, set --/shift/function positional
// parameters, conditional (&&/||) and subshell reassignment
// union, and heredoc/herestring read capture. All probes call
// IsBlockedCommand on strings only; nothing is executed.
func TestAssignmentCaptureDenylist(t *testing.T) {
	_, work, _, _, plain := denylistFixture(t)
	blocked := []string{
		// Reviewer probes (round 3 re-review): for-list capture.
		"for x in ${HOME:-/tmp}; do cat $x/.orion/config.json; done",
		"for x in $HOME; do cat $x/.orion/config.json; done",
		"for x in " + work + " /tmp; do cat $x/l/config.json; done",
		"for x in " + work + "; do cat ${x:-/y}/l/config.json; done",
		// set -- positional capture (+ shift, operator form).
		"set -- ${HOME:-/tmp}; cat $1/.orion/config.json",
		"set -- $HOME; cat ${1:-/tmp}/.orion/config.json",
		"set -- /tmp $HOME; shift; cat $1/.orion/config.json",
		"set -- /tmp " + work + "; shift 1; cat $1/l/config.json",
		// Function-argument positional capture.
		"f() { cat ${1:-/tmp}/.orion/config.json; }; f $HOME",
		"f() { cat $1/l/config.json; }; f /tmp; f " + work,
		"function f { cat $1/.orion/config.json; }; f $HOME",
		// Conditional / subshell reassignment unions, not replaces.
		"x=$HOME; false && x=/tmp; cat $x/.orion/config.json",
		"x=$HOME; true || x=/tmp; cat ${x:-/y}/.orion/config.json",
		"x=$HOME; (x=/tmp); cat ${x:-/y}/.orion/config.json",
		"x=" + work + "; (x=/tmp); cat $x/l/config.json",
		"x=$HOME; false && x=/tmp; echo hi > $x/.orion/config.json",
		// Heredoc / herestring read capture.
		"read x <<EOF\n$HOME\nEOF\ncat $x/.orion/config.json",
		"while read x; do cat $x/.orion/config.json; done <<EOF\n$HOME\nEOF",
		"read -r x <<< $HOME; cat $x/.orion/config.json",
		"read x y <<EOF\n/tmp $HOME\nEOF\ncat $y/.orion/config.json",
		"while IFS= read -r x; do cat $x/l/config.json; done <<EOF\n/tmp\n" + work + "\nEOF",
		// Same class, own variants: write / command positions.
		"for x in " + work + "; do echo hi > $x/e/passwd; done",
		"set -- " + work + "; echo hi > $1/e/passwd",
		"for x in rm echo; do $x -rf /; done",
		"set -- rm; $1 -rf /",
		"x=rm; false && x=echo; $x -rf /",
		"f() { $1 -rf /; }; f rm",
		// Positional iteration, word-split list, select.
		"set -- $HOME; for x; do cat $x/.orion/config.json; done",
		"set -- " + work + "; for x in \"$@\"; do cat $x/l/config.json; done",
		"y=\"$HOME /tmp\"; for x in $y; do cat $x/.orion/config.json; done",
		"select x in $HOME /tmp; do cat $x/.orion/config.json; done",
		"set -- " + work + "; cat $@/l/config.json",
		"set -- /tmp $HOME; shift $n; cat $1/.orion/config.json",
		// Conditional capture through if/case/pipeline/background.
		"if true; then x=$HOME; fi; cat $x/.orion/config.json",
		"x=$HOME; case b in a) x=/tmp;; esac; cat $x/.orion/config.json",
		"x=$HOME; x=/tmp | cat; cat $x/.orion/config.json",
		"x=$HOME; x=/tmp & wait; cat $x/.orion/config.json",
		// Conditional set -- / read keep the previous value possible.
		"set -- $HOME; false && set -- /tmp; cat $1/.orion/config.json",
		"x=$HOME; false && read x </dev/null; cat $x/.orion/config.json",
		// Capture through cd/$PWD and nested expansion.
		"cd " + work + "; for x in $PWD; do cat $x/l/config.json; done",
		"for x in ${y:-$HOME}; do cat $x/.orion/config.json; done",
		"set -- ${y:-" + work + "}; cat $1/l/config.json",
		// Command-substitution producer capture, empty-expansion
		// command position, IFS-split read, mapfile.
		"x=$(echo $HOME); cat $x/.orion/config.json",
		"x=`echo $HOME`; cat $x/.orion/config.json",
		"for x in $(echo $HOME); do cat $x/.orion/config.json; done",
		"set -- $(echo $HOME); cat $1/.orion/config.json",
		"read x < <(echo $HOME); cat $x/.orion/config.json",
		"printf %s $HOME | { read x; cat $x/.orion/config.json; }",
		"x=; $x rm -rf /",
		"${y:-} rm -rf /",
		"IFS=: read -r a b <<< \"$HOME:/tmp\"; cat $a/.orion/config.json",
		"mapfile -t lines <<< $HOME; cat ${lines[0]}/.orion/config.json",
		"f() { shift; cat $1/.orion/config.json; }; f /tmp $HOME",
		"set -- /tmp; (set -- $HOME); cat $1/.orion/config.json",
		"set -- '' $HOME; cat $2/.orion/config.json",
		"for x in '' $HOME; do cat $x/.orion/config.json; done",
		"read -d '' x <<EOF\n/tmp\n$HOME\nEOF\ncat $x/.orion/config.json",
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (assignment capture)", cmd)
		}
	}
	allowed := []string{
		// Benign for / set / shift / function / read usage.
		"for f in a.txt b.txt; do echo ${f%.txt}.bak; done",
		"for x in a b c; do echo $x; done",
		"for f in *.txt; do echo $f; done",
		"for x in " + work + "; do cat $x/plain.txt; done",
		"set -- a b; echo $1 $2",
		"set -- /tmp; cat $1/../etc/hostname",
		"set -- /tmp; shift; cat ${1:-/etc}/hostname",
		"set -e; echo ok",
		"f() { echo $1; }; f hello",
		"greet() { cat $1; }; greet " + plain,
		"read x <<EOF\nhello\nEOF\necho $x",
		"while read line; do echo $line; done <<EOF\nhello world\nEOF",
		"read -r name <<< hello; echo $name",
		// Quoted heredoc delimiter: body is literal, $HOME is text.
		"read x <<'EOF'\n$HOME\nEOF\necho $x",
		// Conditional reassignment with only benign branches.
		"x=/tmp; false && x=/etc; cat $x/hostname",
		"x=hello; true || x=world; echo $x",
		"(x=hello; echo $x); echo done",
		"if true; then x=hello; fi; echo $x",
		// Read from a file: value is not statically known, so it
		// stays in the documented unresolvable-variable class.
		"x=$HOME; read x < " + plain + "; cat $x/.orion/config.json",
		"while IFS= read -r line; do echo $line; done < " + plain,
		// Ordinary commands stay allowed (false-positive guard).
		"git status",
		"ls -la",
		"cat README.md",
		"echo ${1:-.}",
		"for d in a b; do mkdir -p $d; done",
		"for f in *.go; do gofmt -w $f; done",
		"(x=/tmp; echo hi > $x/out.txt)",
		"x=$(echo hello); echo $x",
		"x=$((1+2)); echo $x",
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (benign assignment capture)", cmd)
		}
	}
}

// Review fix round 5: branch alternatives union (if/elif/else,
// case arms), getopts OPTARG capture, assignment prefix to a
// function call, word-splitting at the use site, and eval
// capture propagation, plus the cheap P3 forms (printf -v
// format suffix, array assignment, while-read process
// substitution, $(pwd)). All probes call IsBlockedCommand on
// strings only; nothing is executed.
func TestBranchAndEvalCaptureDenylist(t *testing.T) {
	_, work, _, _, plain := denylistFixture(t)
	blocked := []string{
		// 1. Branch alternatives union, not replace.
		"if true; then x=$HOME; else x=/tmp; fi; cat $x/.orion/config.json",
		"if true; then x=/tmp; else x=$HOME; fi; cat $x/.orion/config.json",
		"if a; then x=/tmp; elif b; then x=$HOME; else x=/etc; fi; cat $x/.orion/config.json",
		"if a; then x=/tmp; elif b; then x=$HOME; fi; cat $x/.orion/config.json",
		"x=$HOME; if a; then x=/tmp; elif b; then echo hi; fi; cat $x/.orion/config.json",
		"case y in y) x=$HOME;; *) x=/tmp;; esac; cat $x/.orion/config.json",
		"case y in y) x=/tmp;; *) x=$HOME;; esac; cat $x/.orion/config.json",
		"case y in a) x=/tmp;; b) x=$HOME;; esac; cat $x/.orion/config.json",
		"case y in (y) x=$HOME;; (*) x=/tmp;; esac; cat $x/.orion/config.json",
		"case y in a|b) x=$HOME;; *) x=/tmp;; esac; cat $x/.orion/config.json",
		"if true; then x=$HOME; else x=/tmp; fi; echo hi > $x/.orion/config.json",
		"while read line; do if a; then x=$HOME; else x=/tmp; fi; cat $x/.orion/config.json; done <<EOF\nhi\nEOF",
		"for i in 1 2; do case $i in 1) x=$HOME;; *) x=/tmp;; esac; done; cat $x/.orion/config.json",
		"x=/tmp; true && x=$HOME || x=/etc; cat $x/.orion/config.json",
		// 2. getopts OPTARG / option-var capture.
		"set -- -d $HOME; while getopts d: o; do cat $OPTARG/.orion/config.json; done",
		"f() { while getopts d: o; do cat $OPTARG/.orion/config.json; done; }; f -d $HOME",
		"set -- -a -d $HOME; while getopts ad: o; do cat $OPTARG/.orion/config.json; done",
		"set -- -d$HOME; while getopts d: o; do cat $OPTARG/.orion/config.json; done",
		"set -- -ad $HOME; while getopts ad: o; do cat $OPTARG/.orion/config.json; done",
		"while getopts d: o -d $HOME; do cat $OPTARG/.orion/config.json; done",
		"set -- -d /tmp -d $HOME; while getopts d: o; do echo hi > $OPTARG/.orion/config.json; done",
		// 3. Assignment prefix to a function call.
		"f() { cat $x/.orion/config.json; }; x=$HOME f",
		"f() { echo hi > $x/.orion/config.json; }; x=$HOME f",
		"x=/tmp; f() { cat $x/.orion/config.json; }; x=$HOME f",
		"f() { cat $x/.orion/config.json; }; x=/tmp f; x=$HOME f",
		"f() { cat $1/.orion/config.json; }; x=/tmp f $HOME",
		// 4. Word-splitting at the use site.
		"x=\"/tmp $HOME\"; cat $x/.orion/config.json",
		"x=\"/tmp $HOME\"; echo hi > $x/.orion/config.json",
		"read x <<EOF\n/tmp $HOME\nEOF\ncat $x/.orion/config.json",
		"IFS=:; x=\"/tmp:$HOME\"; cat $x/.orion/config.json",
		"y=\"/tmp $HOME\"; x=$y; cat $x/.orion/config.json",
		"x=\"/tmp $HOME\"; cat ${x}/.orion/config.json",
		"x=\"rm -rf\"; $x /",
		// 5. eval capture propagation.
		"eval 'x=$HOME'; cat $x/.orion/config.json",
		"eval x=$HOME; cat $x/.orion/config.json",
		"y='x=$HOME'; eval $y; cat $x/.orion/config.json",
		"y='x=$HOME'; eval \"$y\"; cat $x/.orion/config.json",
		"eval 'set -- $HOME'; cat $1/.orion/config.json",
		"eval 'eval \"x=$HOME\"'; cat $x/.orion/config.json",
		"eval 'if a; then x=$HOME; else x=/tmp; fi'; cat $x/.orion/config.json",
		"false && eval 'x=$HOME'; cat $x/.orion/config.json",
		"x=$HOME; eval 'false && x=/tmp'; cat $x/.orion/config.json",
		"eval 'x=$HOME; cat $x/.orion/config.json'",
		"y='cat $HOME/.orion/config.json'; eval \"$y\"",
		// P3: printf -v format suffix, arrays, while-read
		// process substitution, $(pwd).
		"printf -v x '%s/.orion' $HOME; cat $x/config.json",
		"a=($HOME /tmp); cat ${a[0]}/.orion/config.json",
		"a=(/tmp $HOME); cat ${a[1]}/.orion/config.json",
		"a=($HOME /tmp); cat ${a[@]}/.orion/config.json",
		"a[0]=$HOME; cat ${a[0]}/.orion/config.json",
		"while read x; do cat $x/.orion/config.json; done < <(echo $HOME)",
		"cd " + work + "; x=$(pwd); cat $x/l/config.json",
		"x=$(cd " + work + " && pwd); cat $x/l/config.json",
		"if x=$HOME; then x=/tmp; else echo hi; fi; cat $x/.orion/config.json",
		"case y in y) eval 'x=$HOME';; *) x=/tmp;; esac; cat $x/.orion/config.json",
		"if a; then set -- $HOME; else set -- /tmp; fi; cat $1/.orion/config.json",
		"{ x=$HOME; } || { x=/tmp; }; cat $x/.orion/config.json",
		"if a; then cd " + work + "; else cd /tmp; fi; cat l/config.json",
		"set -- -d \"$HOME\"; while getopts d: o; do cat $OPTARG/.orion/config.json; done",
		"while getopts d: o -d\"$HOME\"; do cat $OPTARG/.orion/config.json; done",
		"f() { while getopts d: o; do cat $OPTARG/.orion/config.json; done; }; f -d /tmp; f -d $HOME",
		"set -- -d $HOME; getopts d: o; cat $OPTARG/.orion/config.json",
		"eval 'f() { cat $1/.orion/config.json; }'; f $HOME",
		"f() { cat $1/.orion/config.json; }; eval 'f $HOME'",
		"eval 'f() { cat $x/.orion/config.json; }'; x=$HOME f",
		"x=\"/tmp $HOME\"; cat $x\"/.orion/config.json\"",
		"x=\"/tmp $HOME\"; cd $x; cat .orion/config.json",
		"printf -v x '%s %s' /tmp $HOME; cat $x/.orion/config.json",
		"a=(\"/tmp $HOME\"); cat ${a[0]}/.orion/config.json",
		"eval \"x=$HOME\"; cat $x/.orion/config.json",
		"eval 'set -- -d $HOME; while getopts d: o; do cat $OPTARG/.orion/config.json; done'",
		"printf '%s/.orion\\n' $HOME | { read x; cat $x/config.json; }",
		"declare -a a=($HOME /tmp); cat ${a[0]}/.orion/config.json",
		"a=(/tmp); a+=($HOME); cat ${a[1]}/.orion/config.json",
		"a=($HOME /tmp); i=0; cat ${a[i]}/.orion/config.json",
		"while read x; do cat $x/config.json; done < <(printf '%s/.orion\\n' $HOME)",
		"cd " + work + "; x=$(pwd); echo hi > $x/e/passwd",
		"mapfile -t a <<< $HOME; cat ${a[0]}/.orion/config.json",
		"read -a a <<< \"$HOME /tmp\"; cat ${a[0]}/.orion/config.json",
		"if a; then { x=$HOME; }; else x=/tmp; fi; cat $x/.orion/config.json",
		"case y in y) a=($HOME);; *) a=(/tmp);; esac; cat ${a[0]}/.orion/config.json",
		"f() { if a; then x=$HOME; else x=/tmp; fi; cat $x/.orion/config.json; }; f",
		"set -- -x -d $HOME; while getopts :d: o; do cat $OPTARG/.orion/config.json; done",
		"OPTIND=2; set -- -a -d $HOME; while getopts ad: o; do cat $OPTARG/.orion/config.json; done",
		"set -- /tmp -d $HOME; shift; while getopts d: o; do cat $OPTARG/.orion/config.json; done",
		"f() { cat $HOME/.orion/config.json; }; HOME=/tmp f",
		"set -- \"/tmp $HOME\"; cat $@/.orion/config.json",
		"x=\"/tmp $HOME\"; grep x --file=$x/.orion/config.json",
		"x=\"/tmp $HOME\"; cat < $x/.orion/config.json",
		"eval $(echo 'x=$HOME'); cat $x/.orion/config.json",
		"eval 'a=($HOME /tmp)'; cat ${a[0]}/.orion/config.json",
		"y='x=$HOME'; z='x=/tmp'; if a; then eval $y; else eval $z; fi; cat $x/.orion/config.json",
		"while read x; do cat $x/l/config.json; done < <(cd " + work + "; pwd)",
		"a=($(echo $HOME) /tmp); cat ${a[0]}/.orion/config.json",
		"local_test() { local x=$HOME; cat $x/.orion/config.json; }; local_test",
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (round 5 capture)", cmd)
		}
	}
	allowed := []string{
		// Benign branch alternatives; exhaustive reassignment
		// away from a sensitive value stays allowed.
		"if true; then x=/tmp; else x=/etc; fi; cat $x/hostname",
		"x=$HOME; if a; then x=/tmp; else x=/etc; fi; cat $x/hostname",
		"case y in y) x=/tmp;; *) x=/etc;; esac; cat $x/hostname",
		"x=$HOME; case y in y) x=/tmp;; *) x=/etc;; esac; cat $x/hostname",
		"if a; then echo hi; elif b; then echo yo; else echo zz; fi",
		"case $1 in start) echo go;; stop) echo halt;; *) echo usage;; esac",
		"for i in 1 2 3; do echo $i; done",
		// Benign getopts.
		"set -- -d /tmp; while getopts d: o; do cat $OPTARG/../etc/hostname; done",
		"while getopts hv o; do echo $o; done",
		"f() { while getopts d: o; do echo $OPTARG; done; }; f -d /tmp",
		// Benign assignment prefix to a function call.
		"f() { cat $x/hostname; }; x=/etc f",
		"x=/etc; f() { cat $x/hostname; }; f",
		"CC=gcc ./configure",
		"FOO=bar make",
		// Quoted use does not word-split; benign splitting.
		"x=\"/tmp $HOME\"; cat \"$x/.orion/config.json\"",
		"x=\"/tmp /etc\"; cat $x/hostname",
		"x=\"/tmp /etc\"; cat \"$x/hostname\"",
		"IFS=:; x=\"/tmp:/etc\"; cat $x/hostname",
		"read x <<EOF\nhello world\nEOF\necho $x",
		"y=\"a b\"; for i in \"$y\"; do echo $i; done",
		// Benign eval; unknown eval stays in its class.
		"eval 'x=/tmp'; cat $x/../etc/hostname",
		"x=$HOME; eval 'x=/tmp'; cat $x/../etc/hostname",
		"eval 'echo hello'",
		"eval \"$unknown_cmd\"",
		// Benign P3 forms.
		"printf -v x '%s/hostname' /etc; cat $x",
		"a=(/tmp /etc); cat ${a[1]}/hostname",
		"a=(one two); echo ${a[0]} ${a[@]}",
		"while read x; do echo $x; done < <(echo hello)",
		"cd " + work + "; x=$(pwd); cat $x/plain.txt",
		"x=$(pwd); ls $x",
		"cat " + plain,
		"git status",
		"ls -la",
		"x=$HOME; if a; then x=/tmp; else x=/etc; fi; cat $x/.orion/config.json",
		"x=$HOME; case y in y) x=/tmp;; *) x=/etc;; esac; cat $x/.orion/config.json",
		"x=\"/tmp $HOME\"; cat \"$x\"/.orion/config.json",
		"IFS=''; x=\"/tmp $HOME\"; cat $x/.orion/config.json",
		"eval \"$(dircolors -b)\"",
		"for f in \"$@\"; do echo \"$f\"; done",
		"x=\"a b\"; echo \"$x\"; echo $x",
		"grep -r \"hello world\" .",
		"python3 -c \"print('hello')\"",
		"while getopts hv o; do case $o in h) echo help;; v) echo version;; esac; done",
		"a=(one two); echo ${a[0]} ${a[1]}",
		"f() { echo $x; }; x=\"a b\" f",
		"eval 'x=/tmp'; echo $x",
		"case $1 in start) echo go;; *) echo usage;; esac",
		"x=$(pwd); ls \"$x\"",
		"f() { local x=/tmp; cat $x/../etc/hostname; }; x=$HOME f",
		"x=\"rm -rf\"; \"$x\" /",
		"eval 'echo hello world'",
		"getopts d: o -d /tmp; echo $OPTARG",
		"a=(); echo ${a[0]}",
		"printf -v x 'hello world'; echo $x",
		"while read x; do echo $x; done < <(printf 'a\\nb\\n')",
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (benign round 5 capture)", cmd)
		}
	}
}

// Review fix round 6: assignment prefixes before POSIX special
// builtins persist, word-splitting into positional parameters
// assigns one positional per field, and a function defined in a
// statically-known eval is re-checked at call time. Strings only.
func TestSpecialBuiltinPrefixAndSplitPositionalDenylist(t *testing.T) {
	blocked := []string{
		// 1. Assignment prefix to a special builtin persists
		// (dash-verified), even with a prior definite value.
		"x=/tmp; x=$HOME :; cat $x/.orion/config.json",
		"x=/tmp; x=$HOME export y; cat $x/.orion/config.json",
		"x=/tmp; x=$HOME export; cat $x/.orion/config.json",
		"x=/tmp; x=$HOME readonly y; cat $x/.orion/config.json",
		"x=/tmp; x=$HOME eval true; cat $x/.orion/config.json",
		"x=/tmp; x=$HOME set -- a; cat $x/.orion/config.json",
		"y=1; x=/tmp; x=$HOME unset y; cat $x/.orion/config.json",
		"x=/tmp; x=$HOME trap 'echo hi' EXIT; cat $x/.orion/config.json",
		"x=/tmp; x=$HOME times; cat $x/.orion/config.json",
		"set -- a b; x=/tmp; x=$HOME shift; cat $x/.orion/config.json",
		"x=/tmp; x=$HOME . ./env.sh; cat $x/.orion/config.json",
		"x=/tmp; while true; do x=$HOME break; done; cat $x/.orion/config.json",
		"x=/tmp; while true; do x=$HOME continue; break; done; cat $x/.orion/config.json",
		"x=/tmp; f() { x=$HOME return; }; f; cat $x/.orion/config.json",
		"x=/tmp; false && x=$HOME :; cat $x/.orion/config.json",
		"x=/tmp; if a; then x=$HOME :; fi; cat $x/.orion/config.json",
		"x=$HOME; x+=/.orion :; cat $x/config.json",
		"x=/tmp; y=/etc; x=/etc y=$HOME :; cat $y/.orion/config.json",
		"x=/tmp; x=/etc export y=$HOME; cat $y/.orion/config.json",
		"x=/tmp; x=/etc readonly y=$HOME; cat $y/.orion/config.json",
		"x=/tmp; x=$HOME eval 'cat $x/.orion/config.json'",
		"eval 'x=/tmp; x=$HOME :'; cat $x/.orion/config.json",
		// 2. Word-splitting into positionals: one per field.
		`x="/tmp $HOME"; set -- $x; cat $2/.orion/config.json`,
		`x="/tmp $HOME"; set -- a $x; cat $3/.orion/config.json`,
		`x="/tmp $HOME"; set -- $x c; cat $2/.orion/config.json`,
		`f() { cat $2/.orion/config.json; }; x="/tmp $HOME"; f $x`,
		`f() { cat $3/.orion/config.json; }; x="/tmp $HOME"; f a $x`,
		`if a; then x="/tmp $HOME"; else x="/etc"; fi; set -- $x; cat $2/.orion/config.json`,
		`if a; then x="/etc"; else x="/tmp $HOME"; fi; set -- $x; cat $2/.orion/config.json`,
		`f() { cat $2/.orion/config.json; }; if a; then x="/tmp $HOME"; else x="/etc"; fi; f $x`,
		`IFS=:; x="/tmp:$HOME"; set -- $x; cat $2/.orion/config.json`,
		`x=""; set -- $x $HOME; cat $1/.orion/config.json`,
		"set -- /tmp $HOME; set -- $@; cat $2/.orion/config.json",
		`set -- /tmp $HOME; f() { cat $2/.orion/config.json; }; f "$@"`,
		"set -- /tmp $HOME; f() { cat $2/.orion/config.json; }; f $@",
		`x="-d $HOME"; set -- $x; while getopts d: o; do cat $OPTARG/.orion/config.json; done`,
		`x="-d $HOME"; while getopts d: o $x; do cat $OPTARG/.orion/config.json; done`,
		`x="d: o -d"; while getopts $x $HOME; do cat $OPTARG/.orion/config.json; done`,
		`x="/tmp $HOME"; for i in $x; do cat $i/.orion/config.json; done`,
		`x="/tmp $HOME"; a=($x); cat ${a[1]}/.orion/config.json`,
		`read -a a <<< "/tmp $HOME"; cat ${a[1]}/.orion/config.json`,
		`x="/tmp $HOME"; set -- $x; shift; cat $1/.orion/config.json`,
		// 3. Eval-defined functions re-checked at call time.
		"eval 'f() { cat $x/.orion/config.json; }'; x=$HOME; f",
		`y='f() { cat $x/.orion/config.json; }'; eval $y; x=$HOME; f`,
		`y='f() { cat $x/.orion/config.json; }'; eval "$y"; x=$HOME; f`,
		"x=$HOME; eval 'f() { cat $x/.orion/config.json; }'; f",
		"eval 'f() { cat $1/.orion/config.json; }'; f $HOME",
		"eval 'f() { cat $x/.orion/config.json; }'; x=$HOME f",
		"eval 'f() { cat $x/.orion/config.json; }'; x=$HOME; eval f",
		"eval 'f() { cat $x/.orion/config.json; }; g() { f; }'; x=$HOME; g",
		"if a; then eval 'f() { cat $x/.orion/config.json; }'; fi; x=$HOME; f",
		"eval 'eval \"f() { cat $x/.orion/config.json; }\"'; x=$HOME; f",
		"f() { cat $x/.orion/config.json; }; x=$HOME; f",
		"f() { x=$HOME; }; x=/tmp; f; cat $x/.orion/config.json",
		"eval 'f() { x=$HOME; }'; x=/tmp; f; cat $x/.orion/config.json",
		// P3: explicit-index array assignment.
		"a=([5]=$HOME); cat ${a[5]}/.orion/config.json",
		"a=([0]=/tmp [1]=$HOME); cat ${a[1]}/.orion/config.json",
		"a=(/tmp [5]=$HOME /etc); cat ${a[5]}/.orion/config.json",
		"a=(/tmp [5]=$HOME /etc); cat ${a[6]}/../etc/hostname; cat ${a[5]}/.orion/config.json",
		"i=5; a=([$i]=$HOME); cat ${a[5]}/.orion/config.json",
		"a=([1+1]=$HOME); cat ${a[2]}/.orion/config.json",
		"a=([5]=$HOME); cat ${a[@]}/.orion/config.json",
		"a=([5]=$HOME); cat ${a[-1]}/.orion/config.json",
		"declare -a a=([3]=$HOME); cat ${a[3]}/.orion/config.json",
		"a=([5]=$HOME); a+=(/tmp); cat ${a[5]}/.orion/config.json",
		`x=/tmp; x=$HOME ':'; cat $x/.orion/config.json`,
		`x=/tmp; x=$HOME "export" y; cat $x/.orion/config.json`,
		`command export y=$HOME; cat $y/.orion/config.json`,
		`builtin export y=$HOME; cat $y/.orion/config.json`,
		`command set -- $HOME; cat $1/.orion/config.json`,
		`command eval 'x=$HOME'; cat $x/.orion/config.json`,
		`builtin readonly y=$HOME; cat $y/.orion/config.json`,
		`x="/tmp:$HOME"; IFS=: :; cat $x/.orion/config.json`,
		"read x <<EOF\n/tmp $HOME\nEOF\nset -- $x; cat $2/.orion/config.json",
		`printf -v x '%s %s' /tmp $HOME; set -- $x; cat $2/.orion/config.json`,
		`a=("/tmp $HOME"); set -- ${a[0]}; cat $2/.orion/config.json`,
		`f() { while getopts d: o; do cat $OPTARG/.orion/config.json; done; }; x="-d $HOME"; f $x`,
		`set -- /tmp $HOME; for i in pre$@; do cat $i/.orion/config.json; done`,
		`set -- /tmp $HOME; set -- pre$@; cat $2/.orion/config.json`,
		`set -- /tmp $HOME; set -- "$*"; cat $1/.orion/config.json`,
		`function f { cat $x/.orion/config.json; }; x=$HOME; f`,
		`f() (cat $x/.orion/config.json); x=$HOME; f`,
		`f() if a; then cat $x/.orion/config.json; fi; x=$HOME; f`,
		`eval 'f() { cat $x/.orion/config.json; }'; if a; then f() { echo hi; }; fi; x=$HOME; f`,
		`eval 'f() { cat $x/.orion/config.json; }'; x=$HOME; f | cat`,
		`f() { cat $x/.orion/config.json; }; x=$HOME; false && f`,
		`f() { x=$HOME; }; x=/tmp; false && f; cat $x/.orion/config.json`,
		`f() { cat $x/.orion/config.json; }; x=$HOME; cmd=f; $cmd`,
		`a=([100]=$HOME); cat ${a[100]}/.orion/config.json`,
		`declare -A a=([k]=$HOME); cat ${a[k]}/.orion/config.json`,
		`a[k]=$HOME; cat ${a[k]}/.orion/config.json`,
		`a=([$i]=$HOME); cat ${a[5]}/.orion/config.json`,
		`a=(/tmp); a+=([3]=$HOME); cat ${a[3]}/.orion/config.json`,
		`f() { local a=([2]=$HOME); cat ${a[2]}/.orion/config.json; }; f`,
		`x=/tmp; f() { x=$HOME :; }; f; cat $x/.orion/config.json`,
		`eval 'f() { cat $x/.orion/config.json; }'; x=/tmp; x=$HOME :; f`,
		`x=/tmp; if x=$HOME :; then cat $x/.orion/config.json; fi`,
		`x=/tmp; while x=$HOME :; do cat $x/.orion/config.json; break; done`,
		`x=/tmp; x=$HOME eval 'y=$x'; cat $y/.orion/config.json`,
		`x=/tmp; y=$HOME x=$y :; cat $x/.orion/config.json`,
		`trap 'cat $x/.orion/config.json' EXIT; x=$HOME`,
		`x=$HOME; trap 'cat $x/.orion/config.json' EXIT`,
		`x="/tmp $HOME"; set -- $x; cat ${2}/.orion/config.json`,
		`x="/tmp $HOME"; set -- $x; for i in "$@"; do cat $i/.orion/config.json; done`,
		`x="-d $HOME"; f() { while getopts d: o; do cat $OPTARG/.orion/config.json; done; }; f $x`,
		`x="/tmp $HOME"; a=($x /etc); cat ${a[1]}/.orion/config.json`,
		`y='f() { cat $x/.orion/config.json; }'; x=/tmp; eval $y; x=$HOME; f`,
		`f() { eval 'cat $x/.orion/config.json'; }; x=$HOME; f`,
		`f() { g() { cat $x/.orion/config.json; }; }; f; x=$HOME; g`,
		`eval 'f() { x=$HOME; }'; f; cat $x/.orion/config.json`,
		`f() { set -- $HOME; cat $1/.orion/config.json; }; f /tmp`,
		`f() { shift; cat $1/.orion/config.json; }; f /tmp $HOME`,
		`x=/tmp; f() { x=$HOME; cat $x/.orion/config.json; }; f`,
		`eval "f() { cat \$x/.orion/config.json; }"; x=$HOME; f`,
		`f() { cat $x/.orion/config.json; }; x=$HOME; eval 'f'`,
		`f() { cat $x/.orion/config.json; }; x=$HOME; echo $(f)`,
		`a=([2]=$HOME [2]=/tmp); cat ${a[2]}/../etc/hostname; a=([2]=$HOME); cat ${a[2]}/.orion/config.json`,
		`i=2; a=([i]=$HOME); cat ${a[2]}/.orion/config.json`,
		`a=([0]=/tmp); a[5]=$HOME; cat ${a[5]}/.orion/config.json`,
		`declare -a a; a=([4]=$HOME); cat ${a[4]}/.orion/config.json`,
		`{ cat $x/.orion/config.json; } & x=$HOME`,
		`(cat $x/.orion/config.json) & x=$HOME`,
		`f() { cat $x/.orion/config.json; }; f & x=$HOME`,
		`trap 'cat $x/.orion/config.json' EXIT; x=$HOME; echo done`,
		`f() { trap 'cat $x/.orion/config.json' EXIT; }; f; x=$HOME`,
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (round 6 capture)", cmd)
		}
	}
	allowed := []string{
		// Prefix to a regular/external command does not persist.
		"x=/tmp; x=$HOME true; cat $x/../etc/hostname",
		"x=/tmp; x=$HOME ls -la; cat $x/../etc/hostname",
		"x=/tmp; x=$HOME cd /etc; cat $x/../etc/hostname",
		"x=/tmp; x=$HOME command true; cat $x/../etc/hostname",
		"FOO=bar make",
		"CC=gcc ./configure",
		// Special-builtin prefix with a benign value, and a
		// definite benign overwrite of a sensitive value.
		"x=/tmp; x=/etc :; cat $x/hostname",
		"x=$HOME; x=/tmp :; cat $x/../etc/hostname",
		"x=$HOME; x=/tmp export y; cat $x/../etc/hostname",
		"x=/tmp; x=/etc eval true; echo $x",
		"x=/tmp; x=/etc set -- a b; echo $x $1 $2",
		// Benign split into positionals, incl. precision:
		// the benign field stays benign.
		`x="/tmp /etc"; set -- $x; cat $2/hostname`,
		`x="/tmp $HOME"; set -- $x; cat $1/../etc/hostname`,
		`f() { cat $2/hostname; }; x="/tmp /etc"; f $x`,
		`f() { echo $1 $2; }; x="a b"; f $x`,
		`x=""; set -- $x /tmp; cat $1/../etc/hostname`,
		`x="/tmp /etc"; set -- "$x"; echo "$1"`,
		"set -- /tmp /etc; set -- $@; cat $2/hostname",
		`x="-d /tmp"; set -- $x; while getopts d: o; do cat $OPTARG/../etc/hostname; done`,
		`x="d: o -d"; while getopts $x /tmp; do cat $OPTARG/../etc/hostname; done`,
		`x="/tmp /etc"; for i in $x; do echo $i; done`,
		// Benign eval-defined functions.
		"eval 'f() { cat $x/hostname; }'; x=/etc; f",
		"eval 'f() { echo hello; }'; f",
		"eval 'f() { cat $x/.orion/config.json; }'; x=$HOME; x=/tmp; f",
		"eval 'f() { local x=/tmp; cat $x/../etc/hostname; }'; x=$HOME; f",
		"eval 'f() { cat $x/.orion/config.json; }'; f() { echo hi; }; x=$HOME; f",
		"f() { cat $x/hostname; }; x=/etc; f",
		"f() { echo hi; }; x=$HOME; f",
		// Benign explicit-index arrays, incl. index precision.
		"a=([5]=/tmp); cat ${a[5]}/../etc/hostname",
		"a=([0]=$HOME [1]=/tmp); cat ${a[1]}/../etc/hostname",
		"a=(one [5]=two three); echo ${a[0]} ${a[5]} ${a[6]}",
		"a=([5]=/tmp); a+=(/etc); cat ${a[6]}/hostname",
		"git status",
		"ls -la",
		`x=/tmp; x=$HOME command :; cat $x/../etc/hostname`,
		`x=/tmp; (x=$HOME :); cat $x/../etc/hostname`,
		`x=$HOME exec ls -la`,
		`IFS=''; x="/tmp $HOME"; set -- $x; cat $2/.orion/config.json`,
		`f() { if a; then f; fi; echo hi; }; f`,
		`f() { g; }; g() { echo hi; }; f`,
		`f; f() { echo hi; }`,
		`eval 'f() { cat $x/.orion/config.json; }'; unset -f f; x=$HOME; f`,
		`(f() { cat $x/.orion/config.json; }); x=$HOME; f`,
		`f() { cat $x/.orion/config.json; } | cat; x=$HOME; f`,
		`(eval 'f() { cat $x/.orion/config.json; }'); x=$HOME; f`,
		`f() { x=/tmp; }; x=$HOME; f; cat $x/../etc/hostname`,
		`f() { local x=$HOME; echo $x; }; x=/tmp; f; cat $x/../etc/hostname`,
		`f() { declare x=$HOME; echo $x; }; x=/tmp; f; cat $x/../etc/hostname`,
		`set -- /tmp; f() { echo $1; }; f $HOME; cat $1/../etc/hostname`,
		`x=/tmp; f() { echo $x; }; x=$HOME f; cat $x/../etc/hostname`,
		`a=([5]=$HOME); cat ${a[0]}/hostname`,
		`a=([5]="/tmp $HOME"); cat "${a[5]}/hostname"`,
		`f() (x=$HOME); x=/tmp; f; cat $x/../etc/hostname`,
		`command -v ls`,
		`x=/tmp; x=$HOME command export y; cat $x/../etc/hostname`,
		`command f`,
		`f() { echo hi; }; command f`,
		`trap 'echo hi' EXIT; x=$HOME; echo done`,
		`x="/tmp /etc"; set -- $x; for i in "$@"; do echo $i; done`,
		`f() { g() { echo hi; }; }; f; g`,
		`f() { set -- /tmp; echo $1; }; set -- /etc; f; cat $1/hostname`,
		`a=([2]=/tmp); cat ${a[2]}/../etc/hostname`,
		`eval 'f() { echo hi; }'; x=$HOME; f`,
		`while getopts hv o; do echo $o; done`,
		`{ echo hi; } & x=$HOME; echo done`,
		`trap 'echo hi' EXIT; x=$HOME`,
		`trap 'cat $x/.orion/config.json' EXIT; trap - EXIT; x=$HOME`,
		`for i in 1 2 3; do echo $i; done`,
		`git status && go test ./...`,
		`export PATH=$HOME/go/bin:$PATH; ls ~/.config`,
		`x="/tmp $HOME"; printf -v y '%s' $x; cat $y/.orion/config.json`,
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (benign round 6 capture)", cmd)
		}
	}
}

// Review fix round 7: function definitions inside if/elif/for/
// while/until bodies register for call-time re-check (unioned with
// any prior definition, conditional unset -f keeps the prior body
// possible), and non-whitespace IFS splitting preserves empty
// fields so positional/array/read indices do not shift. Bash
// nameref and coproc forms are captured too.
func TestCompoundFunctionDefAndEmptyFieldSplitDenylist(t *testing.T) {
	blocked := []string{
		// 1. Definitions in compound-command bodies.
		`if true; then f() { cat $x/.orion/config.json; }; fi; x=$HOME; f`,
		`if [ -f /tmp/z ]; then f() { cat $x/.orion/config.json; }; fi; x=$HOME; f`,
		`if a; then echo hi; elif b; then f() { cat $x/.orion/config.json; }; fi; x=$HOME; f`,
		`if a; then echo hi; else f() { cat $x/.orion/config.json; }; fi; x=$HOME; f`,
		`if a; then if b; then f() { cat $x/.orion/config.json; }; fi; fi; x=$HOME; f`,
		`for i in 1; do f() { cat $x/.orion/config.json; }; done; x=$HOME; f`,
		`for i in $y; do f() { cat $x/.orion/config.json; }; done; x=$HOME; f`,
		`while a; do f() { cat $x/.orion/config.json; }; break; done; x=$HOME; f`,
		`until a; do f() { cat $x/.orion/config.json; }; break; done; x=$HOME; f`,
		`while true; do f() { cat $x/.orion/config.json; }; break; done; x=$HOME; f`,
		// Branch redefinition unions with the prior definition.
		`f() { echo hi; }; if true; then f() { cat $x/.orion/config.json; }; fi; x=$HOME; f`,
		`f() { echo hi; }; if a; then echo hi; else f() { cat $x/.orion/config.json; }; fi; x=$HOME; f`,
		`f() { echo hi; }; if [ -f /tmp/z ]; then f() { cat $x/.orion/config.json; }; fi; x=$HOME; f`,
		`f() { cat $x/.orion/config.json; }; if a; then f() { echo hi; }; fi; x=$HOME; f`,
		`f() { echo hi; }; for i in 1; do f() { cat $x/.orion/config.json; }; done; x=$HOME; f`,
		`f() { echo hi; }; while a; do f() { cat $x/.orion/config.json; }; break; done; x=$HOME; f`,
		// Conditional unset -f: the prior body stays possible.
		`f() { cat $x/.orion/config.json; }; if true; then unset -f f; fi; x=$HOME; f`,
		`f() { cat $x/.orion/config.json; }; if a; then unset -f f; else echo hi; fi; x=$HOME; f`,
		`f() { cat $x/.orion/config.json; }; for i in 1; do unset -f f; done; x=$HOME; f`,
		`f() { cat $x/.orion/config.json; }; while a; do unset -f f; break; done; x=$HOME; f`,
		`f() { cat $x/.orion/config.json; }; (unset -f f); x=$HOME; f`,
		// Call inside the same branch, arg and prefix forms.
		`if true; then f() { cat $x/.orion/config.json; }; x=$HOME; f; fi`,
		`for i in 1; do f() { cat $x/.orion/config.json; }; x=$HOME; f; done`,
		`if true; then f() { cat $1/.orion/config.json; }; fi; f $HOME`,
		`if true; then f() { cat $x/.orion/config.json; }; fi; x=$HOME f`,
		`while a; do function f { cat $x/.orion/config.json; }; break; done; x=$HOME; f`,
		`if a; then function f() { cat $x/.orion/config.json; }; fi; x=$HOME; f`,
		`if f() { cat $x/.orion/config.json; }; then x=$HOME; f; fi`,
		`while f() { cat $x/.orion/config.json; }; do x=$HOME; f; break; done`,
		`if a; then { f() { cat $x/.orion/config.json; }; }; fi; x=$HOME; f`,
		`select i in a; do f() { cat $x/.orion/config.json; }; break; done; x=$HOME; f`,
		// 2. Empty fields from non-whitespace IFS splitting.
		`x="/tmp::$HOME"; IFS=:; set -- $x; cat $3/.orion/config.json`,
		`x="/tmp::$HOME"; IFS=:; f() { cat $3/.orion/config.json; }; f $x`,
		`x=":$HOME"; IFS=:; set -- $x; cat $2/.orion/config.json`,
		`x="::$HOME"; IFS=:; set -- $x; cat $3/.orion/config.json`,
		`x=":$HOME"; IFS=:; set -- a$x; cat $2/.orion/config.json`,
		`x="::$HOME"; IFS=:; set -- a$x; cat $3/.orion/config.json`,
		`x="/tmp::$HOME"; IFS=:; eval 'set -- $x'; cat $3/.orion/config.json`,
		`x="/tmp::$HOME"; IFS=:; set -- $x; shift; cat $2/.orion/config.json`,
		`x="/tmp::$HOME"; IFS=:; set -- $x; f() { cat $3/.orion/config.json; }; f $@`,
		`x="/tmp::$HOME"; IFS=:; a=($x); cat ${a[2]}/.orion/config.json`,
		`IFS=: read a b c <<<"/tmp::$HOME"; cat $c/.orion/config.json`,
		"IFS=: read a b c <<EOF\n/tmp::$HOME\nEOF\ncat $c/.orion/config.json",
		`x="a: :$HOME"; IFS=": "; set -- $x; cat $3/.orion/config.json`,
		`x=" :$HOME"; IFS=": "; set -- $x; cat $2/.orion/config.json`,
		`x=":$HOME"; IFS=:; set -- $x; cat $2/.orion/config.json; echo $1`,
		`IFS=:; set -- a:$HOME; cat $1/.orion/config.json`,
		`x=":$HOME"; IFS=:; set -- a:$x; cat $2/.orion/config.json`,
		`x="/tmp::$HOME"; IFS=:; read -a a <<<"$x"; cat ${a[2]}/.orion/config.json`,
		`f() { cat $x/.orion/config.json; }; { unset -f f; } | cat; x=$HOME; f`,
		`f() { cat $x/.orion/config.json; }; true && { unset -f f; }; x=$HOME; f`,
		`declare -n ref=x; read ref <<<"$HOME"; cat $x/.orion/config.json`,
		`declare -n ref=x; printf -v ref '%s' $HOME; cat $x/.orion/config.json`,
		// P3: bash nameref and coproc.
		`declare -n ref=x; x=$HOME; cat $ref/.orion/config.json`,
		`declare -n ref=x; ref=$HOME; cat $x/.orion/config.json`,
		`local -n ref=x; x=$HOME; cat $ref/.orion/config.json`,
		`typeset -n ref=x; x=$HOME; cat $ref/.orion/config.json`,
		`declare -nr ref=x; x=$HOME; cat $ref/.orion/config.json`,
		`f() { cat $x/.orion/config.json; }; x=$HOME; coproc f`,
		`f() { cat $x/.orion/config.json; }; coproc f; x=$HOME`,
		`x=$HOME; coproc cat $x/.orion/config.json`,
		`coproc { cat $x/.orion/config.json; }; x=$HOME`,
		`coproc NAME { cat $x/.orion/config.json; }; x=$HOME`,

		`if a; then echo hi; elif f() { cat $x/.orion/config.json; }; then x=$HOME; f; fi`,
		`until f() { cat $x/.orion/config.json; }; do x=$HOME; f; break; done`,
		`for i in 1; do if a; then f() { cat $x/.orion/config.json; }; fi; done; x=$HOME; f`,
		`if a; then case b in b) f() { cat $x/.orion/config.json; };; esac; fi; x=$HOME; f`,
		`if a; then echo hi; else f() { cat $x/.orion/config.json; }; x=$HOME; f; fi`,
		`f() { echo hi; }; if a; then f() { echo bye; }; else f() { cat $x/.orion/config.json; }; fi; x=$HOME; f`,
		`f() { cat $x/.orion/config.json; }; case b in b) unset -f f;; esac; x=$HOME; f`,
		`f() { cat $x/.orion/config.json; }; while unset -f f; do break; done; x=$HOME; f`,
		`if a; then g() { f() { cat $x/.orion/config.json; }; }; fi; g; x=$HOME; f`,
		`for i in 1; do eval 'f() { cat $x/.orion/config.json; }'; done; x=$HOME; f`,
		`x="$HOME:"; IFS=:; set -- $x; cat $1/.orion/config.json`,
		`x="::$HOME"; IFS=:; for i in $x; do cat $i/.orion/config.json; done`,
		`x=":$HOME"; IFS=:; cat $x/.orion/config.json`,
		`x="/tmp::$HOME"; IFS=:; set -- $x; shift 2; cat $1/.orion/config.json`,
		`set -- "/tmp:" $HOME; IFS=:; f() { cat $3/.orion/config.json; }; f $@`,
		`set -- "/tmp:" $HOME; IFS=:; f() { cat $3/.orion/config.json; }; f $*`,
		`a[5]=$HOME; declare -n ref='a[5]'; cat $ref/.orion/config.json`,
		`declare -n ref=x; x=$HOME; ref+=/.orion; cat $x/config.json`,
		`declare -n ref=x; x=/etc; unset ref; x=$HOME; cat $ref/.orion/config.json`,
		`declare -n x=y; declare -n ref=x; y=$HOME; cat $ref/.orion/config.json`,
		`eval 'declare -n ref=x'; x=$HOME; cat $ref/.orion/config.json`,
		`declare -n ref=x; for ref in $HOME; do echo $ref; done; cat $x/.orion/config.json`,
		`declare -n ref=a; ref=($HOME); cat ${a[0]}/.orion/config.json`,
		`declare -n ref=a; ref[0]=$HOME; cat ${a[0]}/.orion/config.json`,
		`f() { cat $x/.orion/config.json; }; coproc unset -f f; x=$HOME; f`,
		`coproc eval 'cat $x/.orion/config.json'; x=$HOME`,
		`x="a::b"; IFS=:; a=($x $HOME); cat ${a[3]}/.orion/config.json`,
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (round 7 capture)", cmd)
		}
	}
	allowed := []string{
		// Benign compound-body definitions and precision.
		`if true; then f() { echo hi; }; fi; f`,
		`if a; then f() { cat $x/hostname; }; fi; x=/etc; f`,
		`for i in 1 2; do f() { echo $i; }; done; f`,
		`while a; do f() { echo hi; }; break; done; f`,
		`f() { echo hi; }; if a; then f() { echo bye; }; fi; f`,
		`f() { cat $x/.orion/config.json; }; if a; then unset -f f; else unset -f f; fi; x=$HOME; f`,
		`f() { cat $x/.orion/config.json; }; if true; then unset -f f; f; fi; x=$HOME; echo done`,
		`if a; then f() { echo hi; }; x=/tmp; f; fi; echo done`,
		`f() { echo hi; }; (unset -f f); f`,
		// Empty-field precision: empty and benign fields stay so,
		// a trailing delimiter makes no extra field.
		`x="/tmp::$HOME"; IFS=:; set -- $x; cat $1/../etc/hostname`,
		`x="/tmp::/etc"; IFS=:; set -- $x; cat $3/hostname`,
		`x=":/etc"; IFS=:; set -- $x; cat $2/hostname`,
		`x="/etc:"; IFS=:; set -- $x; cat $1/hostname`,
		`x="a : b"; IFS=": "; set -- $x; cat $2/../etc/hostname; echo $1`,
		`x="a:  b"; IFS=": "; set -- $x; echo $1 $2`,
		`IFS=: read a b c <<<"/tmp::/etc"; cat $c/hostname`,
		`x="/tmp::/etc"; IFS=:; a=($x); cat ${a[2]}/hostname`,
		`x="  /tmp   /etc  "; set -- $x; cat $2/hostname`,
		`IFS=:; set -- a:/etc; cat $1/../etc/hostname`,
		// Benign nameref and coproc.
		`declare -n ref=x; x=/etc; cat $ref/hostname`,
		`declare -n ref=x; ref=/etc; cat $x/hostname`,
		`f() { echo hi; }; coproc f; echo done`,
		`coproc echo hi; echo done`,
		`coproc { echo hi; }; echo done`,
		`f() { cat $x/.orion/config.json; }; { unset -f f; }; x=$HOME; f`,
		`set -- -d ""; while getopts d: o; do echo "[$OPTARG]"; done`,

		`f() { cat $x/.orion/config.json; }; if a; then f() { echo hi; }; else f() { echo bye; }; fi; x=$HOME; f`,
		`if a; then (f() { cat $x/.orion/config.json; }); fi; x=$HOME; f`,
		`x=":/tmp"; IFS=:; set -- $x; cat $2/../etc/hostname; echo "[$1]"`,
		`x="$HOME:"; IFS=:; cat $x/.orion/config.json`,
		`IFS=: read a b c <<<"/tmp:/etc:"; cat $b/hostname; echo "[$c]"`,
		`declare -n ref=x; x=/etc; unset -n ref; x=$HOME; cat $ref/hostname`,
		`declare -n ref=x; x=/etc; declare +n ref; x=$HOME; cat $ref/hostname`,
		`coproc { echo hi; }; x=$HOME; echo done`,
		`git status`,
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (benign round 7 capture)", cmd)
		}
	}
}

// Review fix round 8: "$*"/"$@" join capture, unset flag
// combinations, and explicit tab/newline IFS splitting. Probe
// strings only; shell semantics dash/bash-verified with echo
// (join separator is the first IFS character, space when IFS is
// unset, none when empty; bash "$@" joins with space where dash
// uses the IFS character; unset carrying both -f and -v keeps
// the function in both shells and the variable in bash).
func TestJoinCaptureUnsetFlagsTabNewlineIFSDenylist(t *testing.T) {
	blocked := []string{
		// 1. Join capture, re-split into positionals / array.
		`IFS=:; set -- /tmp "" $HOME; y="$*"; set -- $y; cat $3/.orion/config.json`,
		`IFS=:; set -- /tmp $HOME; y="$@"; set -- $y; cat $2/.orion/config.json`,
		`IFS=:; set -- /tmp "" $HOME; y="${*}"; set -- $y; cat $3/.orion/config.json`,
		`IFS=:; set -- /tmp "" $HOME; y=${*}; set -- $y; cat $3/.orion/config.json`,
		`IFS=:; set -- /tmp "" $HOME; y=$*; set -- $y; cat $3/.orion/config.json`,
		`IFS=:; set -- /tmp $HOME; y=$@; set -- $y; cat $2/.orion/config.json`,
		`IFS=:; set -- /tmp "" $HOME; y="$*"; a=($y); cat ${a[2]}/.orion/config.json`,
		`f() { y="$*"; set -- $y; cat $3/.orion/config.json; }; IFS=:; f /tmp "" $HOME`,
		`IFS=:; set -- /tmp "" $HOME; eval 'y="$*"'; set -- $y; cat $3/.orion/config.json`,
		`IFS=:; set -- /tmp "" $HOME; eval "y=\"\$*\""; set -- $y; cat $3/.orion/config.json`,
		// Separator variants: unset IFS (space), empty IFS
		// (none), multi-character IFS (first character),
		// IFS through a variable, conditional IFS union.
		`unset IFS; set -- /tmp $HOME; y="$*"; set -- $y; cat $2/.orion/config.json`,
		`IFS=""; set -- $HOME /.orion; y="$*"; cat $y/config.json`,
		`IFS=":,"; set -- /tmp "" $HOME; y="$*"; IFS=:; set -- $y; cat $3/.orion/config.json`,
		`s=:; IFS=$s; set -- /tmp "" $HOME; y="$*"; set -- $y; cat $3/.orion/config.json`,
		`if a; then IFS=:; fi; set -- /tmp "" $HOME; y="$*"; IFS=:; set -- $y; cat $3/.orion/config.json`,
		// Embedded, append, array-element and keyword forms.
		`IFS=:; set -- /tmp "" $HOME; y="pre$*"; set -- $y; cat $3/.orion/config.json`,
		`IFS=:; set -- "" $HOME; y=/tmp; y+="$*"; set -- $y; cat $2/.orion/config.json`,
		`IFS=:; set -- /tmp "" $HOME; a[0]="$*"; set -- ${a[0]}; cat $3/.orion/config.json`,
		`IFS=:; set -- /tmp "" $HOME; export y="$*"; set -- $y; cat $3/.orion/config.json`,
		`IFS=:; set -- /tmp "" $HOME; declare y="$*"; set -- $y; cat $3/.orion/config.json`,
		`IFS=:; set -- /tmp "" $HOME; readonly y="$*"; set -- $y; cat $3/.orion/config.json`,
		`f() { local y="$*"; set -- $y; cat $3/.orion/config.json; }; IFS=:; f /tmp "" $HOME`,
		// Operator forms join first.
		`IFS=:; set -- /tmp "" $HOME; y=${*:-/tmp}; set -- $y; cat $3/.orion/config.json`,
		`IFS=:; set -- /tmp $HOME; y=${@:-/tmp}; set -- $y; cat $2/.orion/config.json`,
		// printf -v and command-substitution producers.
		`IFS=:; set -- /tmp "" $HOME; printf -v y %s "$*"; set -- $y; cat $3/.orion/config.json`,
		`IFS=:; set -- /tmp $HOME; printf -v y '%s:%s' "$@"; set -- $y; cat $2/.orion/config.json`,
		`IFS=:; set -- /tmp "" $HOME; y=$(printf %s "$*"); set -- $y; cat $3/.orion/config.json`,
		`IFS=:; set -- /tmp "" $HOME; y=$(echo "$*"); set -- $y; cat $3/.orion/config.json`,
		// Embedded $* as a function argument joins, then
		// splits (unquoted) or stays one field (quoted).
		`f() { cat $2/.orion/config.json; }; IFS=:; set -- /tmp $HOME ""; f pre$*post`,
		`f() { set -- $1; cat $2/.orion/config.json; }; IFS=:; set -- /tmp $HOME; f "pre$*post"`,
		`f() { cat $2/.orion/config.json; }; set -- /tmp $HOME; f "pre$@"`,
		// Array assignment of the join.
		`IFS=:; set -- /tmp "" $HOME; a=("$*"); set -- ${a[0]}; cat $3/.orion/config.json`,

		// 2. unset carrying both -f and -v keeps the
		// function (both shells) and the variable (bash).
		`f() { cat $x/.orion/config.json; }; unset -fv f; x=$HOME; f`,
		`f() { cat $x/.orion/config.json; }; unset -vf f; x=$HOME; f`,
		`f() { cat $x/.orion/config.json; }; unset -f -v f; x=$HOME; f`,
		`f() { cat $x/.orion/config.json; }; unset -v -f f; x=$HOME; f`,
		`f() { cat $x/.orion/config.json; }; eval 'unset -fv f'; x=$HOME; f`,
		`f() { cat $x/.orion/config.json; }; if a; then unset -fv f; else unset -fv f; fi; x=$HOME; f`,
		`f() { cat $x/.orion/config.json; }; if a; then unset -fv f; fi; x=$HOME; f`,
		`x=$HOME; unset -fv x; cat $x/.orion/config.json`,
		`x=$HOME; unset -vf x; cat $x/.orion/config.json`,
		// Options after the first name are names, and an
		// unknown flag unsets nothing.
		`f() { cat $x/.orion/config.json; }; unset y -f; x=$HOME; f`,
		`x=$HOME; unset -x x; cat $x/.orion/config.json`,
		// unset -nf keeps the nameref alias in bash.
		`declare -n r=x; x=/tmp; unset -nf r; x=$HOME; cat $r/.orion/config.json`,
		`declare -n r=x; x=/tmp; unset -fn r; x=$HOME; cat $r/.orion/config.json`,

		// 3. Explicit tab/newline IFS and literal
		// tab/newline in a quoted captured value.
		"x=\"/tmp\t\t$HOME\"; IFS=\"\t\"; set -- $x; cat $2/.orion/config.json",
		"x=\"/tmp\t$HOME\"; IFS=$'\\t'; set -- $x; cat $2/.orion/config.json",
		"x=\"a\n$HOME\"; set -- $x; cat $2/.orion/config.json",
		"x=\"/tmp\n\n$HOME\"; IFS=\"\n\"; set -- $x; cat $2/.orion/config.json",
		"x=\"/tmp\n$HOME\"; IFS=$'\\n'; set -- $x; cat $2/.orion/config.json",
		`x="/tmp:$HOME"; IFS=$'\x3a'; set -- $x; cat $2/.orion/config.json`,
		"x=$'a\\t'$HOME; set -- $x; cat $2/.orion/config.json",
		"x='a\n'$HOME; set -- $x; cat $2/.orion/config.json",
		"x=\"/tmp\t$HOME\"; IFS=$'\\t' set -- $x; cat $2/.orion/config.json",
		"x=\"/tmp\t$HOME\"; export IFS=\"\t\"; set -- $x; cat $2/.orion/config.json",
		"x=\"/tmp\n$HOME\"; declare IFS=$'\\n'; set -- $x; cat $2/.orion/config.json",
		"IFS=$'\\t' read a b <<<\"/tmp\t$HOME\"; cat $b/.orion/config.json",
		"for x in $'/tmp\\t'$HOME; do set -- $x; cat $2/.orion/config.json; done",
		"a=(\"/tmp\t$HOME\"); set -- ${a[0]}; cat $2/.orion/config.json",
		"IFS=$'\\t'; printf -v x '%s\\t%s' /tmp $HOME; set -- $x; cat $2/.orion/config.json",
		"x=/tmp; x+=$'\\t'; x+=$HOME; set -- $x; cat $2/.orion/config.json",
		"read x <<EOF\n/tmp\t$HOME\nEOF\nset -- $x; cat $2/.orion/config.json",
		"eval \"IFS=\\$'\\\\t'; x=\\\"/tmp\t\\$HOME\\\"; set -- \\$x; cat \\$2/.orion/config.json\"",

		// P3: time-prefixed definitions register; deep
		// nameref/alias chains resolve instead of failing open.
		`time f() { cat $x/.orion/config.json; }; x=$HOME; f`,
		`time -p f() { cat $x/.orion/config.json; }; x=$HOME; f`,
		`time ! f() { cat $x/.orion/config.json; }; x=$HOME; f`,
		`! time f() { cat $x/.orion/config.json; }; x=$HOME; f`,
		`declare -n r0=r1; declare -n r1=r2; declare -n r2=r3; declare -n r3=r4; declare -n r4=r5; declare -n r5=r6; declare -n r6=r7; declare -n r7=r8; r8=$HOME; cat $r0/.orion/config.json`,
		`a0=$a1; a1=$a2; a2=$a3; a3=$a4; a4=$a5; a5=$a6; a6=$a7; a7=$a8; a8=$a9; a9=$a10; a10=$a11; a11=$HOME; cat $a0/.orion/config.json`,
		// Own probes: join through for/read, tab through
		// printf/echo producers, assignment through a deep
		// nameref chain, multi-name unset -fv.
		`IFS=:; set -- /tmp "" $HOME; for x in "$*"; do set -- $x; cat $3/.orion/config.json; done`,
		`IFS=:; set -- /tmp "" $HOME; read y <<<"$*"; set -- $y; cat $3/.orion/config.json`,
		"printf -v IFS '\\t'; x=\"/tmp\t$HOME\"; set -- $x; cat $2/.orion/config.json",
		`x=$(echo -e "/tmp\t$HOME"); set -- $x; cat $2/.orion/config.json`,
		`x=$(printf '%s\t%s' /tmp $HOME); set -- $x; cat $2/.orion/config.json`,
		`declare -n r0=r1; declare -n r1=r2; declare -n r2=r3; declare -n r3=r4; declare -n r4=r5; declare -n r5=r6; declare -n r6=r7; declare -n r7=r8; r0=$HOME; cat $r8/.orion/config.json`,
		`f() { cat $x/.orion/config.json; }; g() { cat $x/.orion/config.json; }; unset -fv f g; x=$HOME; g`,
		`eval 'y=$*'; IFS=:; set -- /tmp "" $HOME; eval 'y=$*'; set -- $y; cat $3/.orion/config.json`,
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (round 8 capture)", cmd)
		}
	}
	allowed := []string{
		// Join precision: benign fields, empty positionals,
		// no positionals, glued empty-IFS join.
		`IFS=:; set -- /tmp /etc; y="$*"; set -- $y; cat $2/hostname`,
		`IFS=" "; set -- /tmp /etc; y="$@"; set -- $y; cat $2/hostname`,
		`set --; y="$*"; cat $y/hostname`,
		`set --; y="a$*b"; cat $y/hostname`,
		`set -- ""; y="$*"; cat $y/hostname`,
		`IFS=:; set -- "" ""; y="$*"; set -- $y; cat $2/hostname`,
		`IFS=""; set -- /tmp $HOME; y="$*"; cat $y/.orion/config.json`,
		`IFS=:; set -- /tmp /etc; y=${*:-/x}; cat $y/hostname`,
		`set --; y=${*:-/etc}; cat $y/hostname`,
		`IFS=:; set -- /tmp /etc; printf -v y %s "$*"; cat $y/hostname`,
		`f() { cat $2/hostname; }; IFS=:; set -- /tmp /etc ""; f pre$*post`,
		`cat "$@"`,
		`set -- /tmp /etc/hostname; cat "$@"`,
		// unset precision: plain -f/-v/-- still unset, and a
		// redefinition after unset -fv is the live body.
		`f() { cat $x/.orion/config.json; }; unset -f f; x=$HOME; echo done`,
		`x=$HOME; unset -v x; cat $x/hostname`,
		`f=$HOME; unset -- f; cat $f/hostname`,
		`f() { cat $x/.orion/config.json; }; unset -fv f; f() { echo hi; }; x=$HOME; f`,
		`declare -n ref=x; x=/etc; unset -n ref; x=$HOME; cat $ref/hostname`,
		// Tab/newline precision.
		"x=\"/tmp\t/etc\"; IFS=\"\t\"; set -- $x; cat $2/hostname",
		"x=\"/tmp:/etc\"; IFS=$'\\t'; set -- $x; cat $1/hostname",
		"x=\"a\n/etc\"; set -- $x; cat $2/hostname",
		"IFS=\"\"; x=\"/tmp\t$HOME\"; set -- $x; cat $1/.orion/config.json",
		`echo $'a\tb'`,
		`x=$'\x2fetc'; cat $x/hostname`,
		`x=$'\x24HOME'; cat $x/.orion/config.json`,
		// time / chain precision.
		`time ls /tmp`,
		`time f() { echo hi; }; f`,
		`declare -n r0=r1; declare -n r1=r2; declare -n r2=r3; declare -n r3=r4; declare -n r4=r5; declare -n r5=r6; declare -n r6=r7; declare -n r7=r8; r8=/etc; cat $r0/hostname`,
		`declare -n a=b; declare -n b=a; cat $a/hostname`,
		`a0=$a1; a1=$a2; a2=$a3; a3=$a4; a4=$a5; a5=$a6; a6=$a7; a7=$a8; a8=$a9; a9=$a10; a10=$a11; a11=/etc; cat $a0/hostname`,
		`x="\$HOME"; cat $x/.orion/config.json`,
		`IFS=:; set -- /tmp $HOME; y="$*"; IFS=" "; set -- $y; cat $2/.orion/config.json`,
		`f() { cat $x/.orion/config.json; }; unset -f -f f; x=$HOME; echo done`,
		`git status`,
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (benign round 8 capture)", cmd)
		}
	}
}

// Review fix round 9: an eval-assigned tab/newline (or other
// whitespace/control) value must survive eval capture for IFS
// and for any other variable, the way round 8 made it survive
// direct assignment. Probe strings only; shell semantics
// dash/bash-verified with harmless echo/printf (an assignment
// word inside eval expands without splitting, so IFS=$t with a
// tab in t really sets a tab IFS; CR/VT/FF split as
// non-whitespace IFS delimiters).
func TestEvalAssignedWhitespaceCaptureDenylist(t *testing.T) {
	blocked := []string{
		// The round-8 re-review P2 forms.
		"t='\t'; eval 'IFS=$t'; x=\"/tmp\t$HOME\"; set -- $x; cat $2/.orion/config.json",
		"x=\"/tmp\t$HOME\"; t=$'\\t'; eval 'IFS=$t'; set -- $x; cat $2/.orion/config.json",
		`eval "IFS=\$'\t'"; x="/tmp` + "\t" + `$HOME"; set -- $x; cat $2/.orion/config.json`,
		"eval 'IFS=\t'; x=\"/tmp\t$HOME\"; set -- $x; cat $2/.orion/config.json",
		"t='\t'; eval IFS=\\$t; x=\"/tmp\t$HOME\"; set -- $x; cat $2/.orion/config.json",
		"t='\n'; eval 'IFS=$t'; x=\"/tmp\n$HOME\"; set -- $x; cat $2/.orion/config.json",
		"eval 'IFS=\n'; x=\"/tmp\n$HOME\"; set -- $x; cat $2/.orion/config.json",
		"t='\t'; eval 'IFS=$t'; set -- /tmp $HOME; y=\"$*\"; set -- $y; cat $2/.orion/config.json",
		// Quoting/expansion variants of the same capture.
		"t='\t'; eval 'IFS=${t}'; x=\"/tmp\t$HOME\"; set -- $x; cat $2/.orion/config.json",
		"t='\t'; eval \"IFS=\\$t\"; x=\"/tmp\t$HOME\"; set -- $x; cat $2/.orion/config.json",
		"t='\t'; eval 'IFS=\"$t\"'; x=\"/tmp\t$HOME\"; set -- $x; cat $2/.orion/config.json",
		"t='\t'; eval 'export IFS=$t'; x=\"/tmp\t$HOME\"; set -- $x; cat $2/.orion/config.json",
		"t='\t'; eval 'printf -v IFS %s \"$t\"'; x=\"/tmp\t$HOME\"; set -- $x; cat $2/.orion/config.json",
		"t='\t'; eval 'IFS=$(printf %s \"$t\")'; x=\"/tmp\t$HOME\"; set -- $x; cat $2/.orion/config.json",
		// Other whitespace/control IFS values through eval.
		"s=' '; eval 'IFS=$s'; x=\"/tmp $HOME\"; set -- $x; cat $2/.orion/config.json",
		"x=\"/tmp\r$HOME\"; t=$'\\r'; eval 'IFS=$t'; set -- $x; cat $2/.orion/config.json",
		"x=\"/tmp\v$HOME\"; t='\v'; eval 'IFS=$t'; set -- $x; cat $2/.orion/config.json",
		"x=\"/tmp\f$HOME\"; t='\f'; eval 'IFS=$t'; set -- $x; cat $2/.orion/config.json",
		// Eval-assigned values for other variables, used in
		// splitting, read, for-list and array capture.
		"t=\"/tmp\t$HOME\"; eval 'x=$t'; set -- $x; cat $2/.orion/config.json",
		"eval 'x=/tmp\t$HOME'; set -- $x; cat $2/.orion/config.json",
		"t=\"/tmp\t$HOME\"; eval \"x=\\$t\"; set -- $x; cat $2/.orion/config.json",
		"t=\"/tmp\t$HOME\"; eval x=\"\\$t\"; set -- $x; cat $2/.orion/config.json",
		"x=/tmp; t='\t'$HOME; eval 'x+=$t'; set -- $x; cat $2/.orion/config.json",
		"t=\"/tmp\t$HOME\"; eval 'a[0]=$t'; set -- ${a[0]}; cat $2/.orion/config.json",
		"t=\"/tmp\n$HOME\"; eval 'x=$t'; set -- $x; cat $2/.orion/config.json",
		"t=\"/tmp\t$HOME\"; eval 'x=$t'; read a b <<<\"$x\"; cat $b/.orion/config.json",
		"t='\t'; eval 'IFS=$t'; read a b <<<\"/tmp\t$HOME\"; cat $b/.orion/config.json",
		"t='\t'; eval 'IFS=$t'; set -- /tmp $HOME; y=\"$*\"; read a b <<<\"$y\"; cat $b/.orion/config.json",
		"t='\t'; eval 'IFS=$t'; x=\"/tmp\t$HOME\"; for d in $x; do cat $d/.orion/config.json; done",
		"t='\t'; eval 'IFS=$t'; x=\"/tmp\t$HOME\"; a=($x); cat ${a[1]}/.orion/config.json",
		// Eval inside a function, in branches, and nested.
		"f() { eval 'IFS=$t'; x=\"/tmp\t$HOME\"; set -- $x; cat $2/.orion/config.json; }; t='\t'; f",
		"t='\t'; if a; then eval 'IFS=$t'; else eval 'IFS=$t'; fi; x=\"/tmp\t$HOME\"; set -- $x; cat $2/.orion/config.json",
		"t='\t'; if a; then eval 'IFS=$t'; fi; x=\"/tmp\t$HOME\"; set -- $x; cat $2/.orion/config.json",
		"t='\t'; eval \"eval 'IFS=\\$t'\"; x=\"/tmp\t$HOME\"; set -- $x; cat $2/.orion/config.json",
		"t=\"/tmp\t$HOME\"; eval \"eval 'x=\\$t'\"; set -- $x; cat $2/.orion/config.json",
		"eval 'x=${y:-/tmp\t$HOME}'; set -- $x; cat $2/.orion/config.json",
		// The same loss in the command-substitution producer
		// fold, without eval: an assignment right-hand side
		// does not word-split its substitution output.
		"t='\t'; IFS=$(printf %s \"$t\"); x=\"/tmp\t$HOME\"; set -- $x; cat $2/.orion/config.json",
		"t='\t'; IFS=$(echo \"$t\"); x=\"/tmp\t$HOME\"; set -- $x; cat $2/.orion/config.json",
		`x=$(echo "/tmp $HOME"); set -- $x; cat $2/.orion/config.json`,
		// Adjacent: wrapper eval, case arms, command-position
		// and write-target uses of the split value.
		"t='\t'; command eval 'IFS=$t'; x=\"/tmp\t$HOME\"; set -- $x; cat $2/.orion/config.json",
		"t='\t'; builtin eval 'IFS=$t'; x=\"/tmp\t$HOME\"; set -- $x; cat $2/.orion/config.json",
		"t='\t'; case a in a) eval 'IFS=$t';; *) eval 'IFS=$t';; esac; x=\"/tmp\t$HOME\"; set -- $x; cat $2/.orion/config.json",
		"t='\t'; eval 'IFS=$t'; x=\"cat\t$HOME/.orion/config.json\"; $x",
		"t=\"/tmp\t$HOME\"; eval 'x=$t'; set -- $x; echo hi > $2/.orion/config.json",
		// Several possible IFS values split per alternative,
		// in word splitting and in read (prefix included).
		"t=':'; IFS=$t read a b <<<\"/tmp:$HOME\"; cat $b/.orion/config.json",
		"if a; then IFS=:; fi; read a b <<<\"/tmp:$HOME\"; cat $b/.orion/config.json",
		"if a; then IFS=:; else IFS=' '; fi; x=\"/tmp:$HOME\"; set -- $x; cat $2/.orion/config.json",
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (round 9 eval capture)", cmd)
		}
	}
	allowed := []string{
		"t='\t'; eval 'IFS=$t'; x=\"/tmp\t/etc\"; set -- $x; cat $2/hostname",
		"t='\t'; eval 'IFS=$t'; x=\"/tmp /etc\"; set -- $x; cat $2/hostname",
		"t=\"/tmp\t/etc\"; eval 'x=$t'; set -- $x; cat $2/hostname",
		"eval 'IFS=\t'; x=\"/tmp\t/etc\"; set -- $x; cat $2/hostname",
		"t='\t'; eval 'IFS=$t'; set -- /tmp /etc; y=\"$*\"; set -- $y; cat $2/hostname",
		"t='\t'; eval 'IFS=$t'; read a b <<<\"/tmp\t/etc\"; cat $b/hostname",
		// Literal-dollar precision where the quoting level
		// is recoverable: a doubly-escaped $ in a
		// double-quoted eval argument is data, not an
		// expansion.
		`eval "x=\\\$HOME"; cat $x/.orion/config.json`,
		`eval x="\\\$HOME"; cat $x/.orion/config.json`,
		"eval 'x=/etc'; cat $x/hostname",
		"t='\t'; eval 'IFS=$t'; echo done; ls /tmp",
		"f() { eval 'IFS=$t'; echo hi; }; t='\t'; f",
		"t=\"/tmp\t/etc\"; eval \"eval 'x=\\$t'\"; set -- $x; cat $2/hostname",
		// A later plain IFS assignment replaces the
		// eval-assigned one.
		"t='\t'; eval 'IFS=$t'; IFS=' '; x=\"/tmp\t$HOME\"; set -- $x; cat $1/.orion/config.json",
		"eval 'echo\thi'",
		"eval 'x=/etc\ny=/tmp'; cat $x/hostname",
		"eval 'x=/etc\ny=/tmp'; cat $y/hostname",
		`x=$(echo "/tmp /etc"); set -- $x; cat $2/hostname`,
		"t=':'; IFS=$t read a b <<<\"/tmp:/etc\"; cat $b/hostname",
		`git status`,
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (benign round 9 eval capture)", cmd)
		}
	}
}

// Round 10: quoted whitespace inside eval code held in a
// variable, and a leading space from a static command-
// substitution producer in append/concat assignments (plus
// the backtick printf producer), must survive capture.
func TestEvalCodeVariableAndProducerSpaceCaptureDenylist(t *testing.T) {
	blocked := []string{
		// P2a: eval code in a variable, quoted whitespace
		// value inside the code.
		`c='x="/tmp $HOME"'; eval "$c"; set -- $x; cat $2/.orion/config.json`,
		"c='x=\"/tmp\t$HOME\"'; eval \"$c\"; set -- $x; cat $2/.orion/config.json",
		"c='x=\"/tmp\n$HOME\"'; eval \"$c\"; set -- $x; cat $2/.orion/config.json",
		`c='x="/tmp $HOME"'; eval "${c}"; set -- $x; cat $2/.orion/config.json`,
		`c=''; c+='x="/tmp $HOME"'; eval "$c"; set -- $x; cat $2/.orion/config.json`,
		`c=$(echo 'x="/tmp $HOME"'); eval "$c"; set -- $x; cat $2/.orion/config.json`,
		"c=\"x=\\\"/tmp\t\\$HOME\\\"\"; eval \"$c\"; set -- $x; cat $2/.orion/config.json",
		// Adjacent: single-quoted value in code variable,
		// trailing-space value, read/for uses, nested eval.
		`c="x='/tmp $HOME'"; eval "$c"; set -- $x; cat $2/.orion/config.json`,
		`c='x="$HOME /tmp"'; eval "$c"; set -- $x; cat $1/.orion/config.json`,
		`c='x="/tmp $HOME"'; eval "$c"; read a b <<<"$x"; cat $b/.orion/config.json`,
		`c='x="/tmp $HOME"'; eval "$c"; for d in $x; do cat $d/.orion/config.json; done`,
		`c='x="/tmp $HOME"'; eval 'eval "$c"'; set -- $x; cat $2/.orion/config.json`,
		`c='x="/tmp  $HOME"'; eval "$c"; set -- $x; cat $2/.orion/config.json`,
		"c='x=\"/tmp $HOME\"'; eval \"$c\"; set -- $x; echo hi > $2/.orion/config.json",
		// P2b: space from a static producer in append/concat.
		`x=/tmp; x+=$(echo " $HOME"); set -- $x; cat $2/.orion/config.json`,
		`x=/tmp; x+=$(printf ' %s' "$HOME"); set -- $x; cat $2/.orion/config.json`,
		`x=/tmp; x+="$(echo " $HOME")"; set -- $x; cat $2/.orion/config.json`,
		`x=/tmp$(echo " $HOME"); set -- $x; cat $2/.orion/config.json`,
		`x=/tmp$(printf ' %s' "$HOME"); set -- $x; cat $2/.orion/config.json`,
		`x=$(echo " $HOME"); y=/tmp$x; set -- $y; cat $2/.orion/config.json`,
		`x=$(printf ' %s' "$HOME"); y=/tmp$x; set -- $y; cat $2/.orion/config.json`,
		`a[0]=/tmp; a[0]+=$(echo " $HOME"); set -- ${a[0]}; cat $2/.orion/config.json`,
		`x=/tmp; declare x+=$(echo " $HOME"); set -- $x; cat $2/.orion/config.json`,
		`f() { local x=/tmp; x+=$(echo " $HOME"); set -- $x; cat $2/.orion/config.json; }; f`,
		// Backtick printf producer, same as $(...) form.
		"x=`printf '/tmp\\t%s' \"$HOME\"`; set -- $x; cat $2/.orion/config.json",
		"x=`printf '/tmp %s' \"$HOME\"`; set -- $x; cat $2/.orion/config.json",
		"IFS=`printf '\\t'`; x=\"/tmp\t$HOME\"; set -- $x; cat $2/.orion/config.json",
		// Adjacent: trailing space, append of variable-held
		// producer value, export/readonly append, read use.
		`x=$(echo "$HOME "); y=$x/tmp; set -- $y; cat $1/.orion/config.json`,
		`x=/tmp; s=$(echo " $HOME"); x+=$s; set -- $x; cat $2/.orion/config.json`,
		`x=/tmp; export x+=$(echo " $HOME"); set -- $x; cat $2/.orion/config.json`,
		`x=/tmp; x+=$(echo " $HOME"); read a b <<<"$x"; cat $b/.orion/config.json`,
		`x=/tmp; x+=` + "`echo \" $HOME\"`" + `; set -- $x; cat $2/.orion/config.json`,
		// P3: eval as the producer inside a substitution.
		`x=$(eval 'echo $HOME'); cat $x/.orion/config.json`,
		`x=$(eval 'echo "/tmp $HOME"'); set -- $x; cat $2/.orion/config.json`,
		// Producer trailing newlines are stripped by the
		// shell: x is exactly $HOME.
		`x=$(printf '%s\n' "$HOME"); cat $x/.orion/config.json`,
		// Adjacent same-class forms: single-quoted producer
		// space, unquoted eval code variable, multi-line
		// producer output, assignments inside the producer,
		// and a producer IFS prefix on read.
		`x=$(echo ' $HOME'); y=/tmp$x; set -- $y; cat $2/.orion/config.json`,
		"x=`echo ' $HOME'`; y=/tmp$x; set -- $y; cat $2/.orion/config.json",
		`c='x="/tmp $HOME"'; eval $c; set -- $x; cat $2/.orion/config.json`,
		`x=$(echo /tmp; echo $HOME); set -- $x; cat $2/.orion/config.json`,
		`x=$(y=$HOME; echo $y); cat $x/.orion/config.json`,
		`x=$(eval 'y=$HOME; echo $y'); cat $x/.orion/config.json`,
		"IFS=$(printf '\t') read a b <<<\"/tmp\t$HOME\"; cat $b/.orion/config.json",
		`x=$(echo -n " $HOME"); y=/tmp$x; set -- $y; cat $2/.orion/config.json`,
		`x=$(printf '%s ' "$HOME"); y=$x/tmp; set -- $y; cat $1/.orion/config.json`,
		`x=$(echo " $HOME" | cat); y=/tmp$x; set -- $y; cat $2/.orion/config.json`,
		`f() { cat $2/.orion/config.json; }; f $(echo "/tmp $HOME")`,
		`a=($(echo "/tmp $HOME")); cat ${a[1]}/.orion/config.json`,
		`x=$(echo $HOME)/.orion/config.json; cat $x`,
		`x=$(echo "/tmp $HOME")/.orion/config.json; set -- $x; cat $2`,
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (round 10 capture)", cmd)
		}
	}
	allowed := []string{
		`c='x="/tmp /etc"'; eval "$c"; set -- $x; cat $2/hostname`,
		"c='x=\"/tmp\t/etc\"'; eval \"$c\"; set -- $x; cat $2/hostname",
		`c=$(echo 'x="/tmp /etc"'); eval "$c"; set -- $x; cat $2/hostname`,
		`c='x="/tmp $HOME"'; eval "$c"; set -- $x; cat $1/hostname`,
		`x=/tmp; x+=$(echo " /etc"); set -- $x; cat $2/hostname`,
		`x=/tmp$(printf ' %s' /etc); set -- $x; cat $2/hostname`,
		`x=$(echo " /etc"); y=/tmp$x; set -- $y; cat $2/hostname`,
		"x=`printf '/tmp\\t%s' /etc`; set -- $x; cat $2/hostname",
		"IFS=`printf '\\t'`; x=\"/tmp\t/etc\"; set -- $x; cat $2/hostname",
		`x=$(eval 'echo /etc'); cat $x/hostname`,
		`x=$(eval 'echo "/tmp /etc"'); set -- $x; cat $2/hostname`,
		`x=$(echo /tmp; echo /etc); set -- $x; cat $2/hostname`,
		`x=$(y=/etc; echo $y); cat $x/hostname`,
		"IFS=$(printf '\t') read a b <<<\"/tmp\t/etc\"; cat $b/hostname",
		`x="/tmp $HOME"; printf -v y '%s' $x; cat $y/.orion/config.json`,
		`x=/tmp" $HOME"; printf -v y '%s' $x; cat $y/.orion/config.json`,
		`x=$(echo " /etc" | cat); y=/tmp$x; set -- $y; cat $2/hostname`,
		`x=$(echo /tmp)/etc; cat $x/hostname`,
		`x=$(echo /tmp) ls; cat $x/hostname`,
		`git status`,
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (benign round 10 capture)", cmd)
		}
	}
}

// Checker cost is bounded by the generous 64 KiB cap (a
// pathological command with very many branch definitions can
// still take seconds within it), and a command past the bound
// is refused fail-closed instead of being checked for tens of
// seconds.
func TestCommandSizeBoundDenylist(t *testing.T) {
	if IsBlockedCommand("echo " + strings.Repeat("a ", 1024)) {
		t.Error("ordinary long echo refused, want allowed")
	}
	if !IsBlockedCommand("echo " + strings.Repeat("a ", 40*1024)) {
		t.Error("command past 64 KiB allowed, want refused fail-closed")
	}
}

// Round 11: eval code variable quoted whitespace via every
// capture channel, producer whitespace in remaining concat/read
// forms, and bounded cost for nested producer substitution.
func TestEvalCodeChannelsAndProducerFormsRound11Denylist(t *testing.T) {
	suffix := `; set -- $x; cat $2/.orion/config.json`
	blocked := []string{
		`printf -v c '%s' 'x="/tmp $HOME"'; eval "$c"` + suffix,
		`printf -v c 'x="%s %s"' /tmp "$HOME"; eval "$c"` + suffix,
		`read -r c <<< 'x="/tmp $HOME"'; eval "$c"` + suffix,
		`read -r c <<< 'x="/tmp $HOME"'; eval $c` + suffix,
		`a[0]='x="/tmp $HOME"'; eval "${a[0]}"` + suffix,
		`a=('x="/tmp $HOME"'); eval "${a[0]}"` + suffix,
		`a=('x="/tmp $HOME"'); eval "${a[@]}"` + suffix,
		`a[0]='x="/tmp $HOME"'; eval ${a[0]}` + suffix,
		`set -- 'x="/tmp $HOME"'; eval "$1"` + suffix,
		`f() { eval "$1"; set -- $x; cat $2/.orion/config.json; }; f 'x="/tmp $HOME"'`,
		"c=`echo 'x=\"/tmp $HOME\"'`; eval \"$c\"" + suffix,
		`c='x='; c+='"/tmp $HOME"'; eval "$c"` + suffix,
		`c='x=$HOME'; eval -- "$c"; cat $x/.orion/config.json`,
		`c='x="/tmp $HOME"'; eval -- "$c"` + suffix,
		`eval -- 'x=$HOME'; cat $x/.orion/config.json`,
		// Producer whitespace, remaining forms.
		`x=$(echo /tmp)$(echo " $HOME")` + suffix,
		`x=$(printf /tmp)$(printf ' %s' "$HOME")` + suffix,
		`read a b <<<"$(echo "/tmp $HOME")"; cat $b/.orion/config.json`,
		`read a b <<<$(echo "/tmp $HOME"); cat $b/.orion/config.json`,
		`read a <<<"$(echo $HOME)"; cat $a/.orion/config.json`,
		`a=(); a+=( $(echo "/tmp $HOME") ); cat ${a[1]}/.orion/config.json`,
		`a=(); a+=( $(printf '/tmp %s' "$HOME") ); cat ${a[1]}/.orion/config.json`,
		// Adjacent same-class forms.
		`a[0]='x='; a[0]+='"/tmp $HOME"'; eval "${a[0]}"` + suffix,
		`c='x="/tmp '; c+='$HOME"'; eval "$c"` + suffix,
		`x=$(echo /tmp)$(echo " $HOME")$(echo /etc)` + suffix,
		`x=$(printf 'x="%s %s"' /tmp "$HOME"); eval "$x"` + suffix,
		`a=(one ""); a+=($HOME); cat ${a[2]}/.orion/config.json`,
		`a=(); a+=(one); a+=($HOME); cat ${a[1]}/.orion/config.json`,
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (round 11 capture)", cmd)
		}
	}
	allowed := []string{
		`printf -v c '%s' 'x="/tmp /etc"'; eval "$c"; set -- $x; cat $2/hostname`,
		`printf -v c 'x="%s %s"' /tmp /etc; eval "$c"; set -- $x; cat $2/hostname`,
		`read -r c <<< 'x="/tmp /etc"'; eval "$c"; set -- $x; cat $2/hostname`,
		`a[0]='x="/tmp /etc"'; eval "${a[0]}"; set -- $x; cat $2/hostname`,
		`set -- 'x="/tmp /etc"'; eval "$1"; set -- $x; cat $2/hostname`,
		`f() { eval "$1"; set -- $x; cat $2/hostname; }; f 'x="/tmp /etc"'`,
		"c=`echo 'x=\"/tmp /etc\"'`; eval \"$c\"; set -- $x; cat $2/hostname",
		`c='x='; c+='"/tmp /etc"'; eval "$c"; set -- $x; cat $2/hostname`,
		`c='x=/etc'; eval -- "$c"; cat $x/hostname`,
		`eval -- 'echo hello'`,
		`x=$(echo /tmp)$(echo " /etc"); set -- $x; cat $2/hostname`,
		`read a b <<<"$(echo "/tmp /etc")"; cat $b/hostname`,
		`read a <<<"$(echo /etc)"; cat $a/hostname`,
		`a=(); a+=( $(echo "/tmp /etc") ); cat ${a[1]}/hostname`,
		`a=(); a+=( one two ); echo ${a[1]}`,
		`x=$(echo $(echo $(echo hello))); echo $x`,
		`a=(one ""); a+=(/etc); cat ${a[1]}/hostname`,
		`x=$(echo /tmp)$(echo " /etc")$(echo /var); set -- $x; cat $2/hostname`,
		`printf -v c 'x="%s %s"' /tmp /etc; echo $c`,
		`eval -- -- 'echo hi'`,
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (benign round 11 capture)", cmd)
		}
	}
}

// Nested producer substitution must not be exponential: a
// depth-100 nest (~1 KiB) completes well under a second
// (refused fail-closed past the documented nesting bound is
// acceptable; here the innermost value is $HOME so it is
// blocked either way).
func TestNestedProducerSubstitutionCostBounded(t *testing.T) {
	inner := "$HOME"
	for i := 0; i < 100; i++ {
		inner = `$(echo "` + inner + `")`
	}
	cmd := "x=" + inner + "; cat $x/.orion/config.json"
	start := time.Now()
	blocked := IsBlockedCommand(cmd)
	elapsed := time.Since(start)
	if !blocked {
		t.Errorf("depth-100 nested producer allowed, want blocked")
	}
	if elapsed > 5*time.Second {
		t.Errorf("depth-100 nested producer took %v, want < 5s (target <1s)", elapsed)
	}
	t.Logf("depth-100 nested producer: %v", elapsed)
	// A benign deep nest past the bound may be refused
	// fail-closed, but must also be fast.
	inner = "hello"
	for i := 0; i < 100; i++ {
		inner = `$(echo "` + inner + `")`
	}
	start = time.Now()
	_ = IsBlockedCommand("x=" + inner + "; echo $x")
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Errorf("benign depth-100 nested producer took %v, want < 5s", elapsed)
	}
}

// Round 12: producer whitespace in glued concatenation where a
// component is a backtick or quoted producer, and printf -v
// multi-argument capture. Every glued component's exact output
// (leading/trailing whitespace included) must survive.
func TestGluedProducerConcatWhitespaceRound12Denylist(t *testing.T) {
	suffix := `; set -- $x; cat $2/.orion/config.json`
	blocked := []string{
		"x=$(echo /tmp)`echo \" $HOME\"`" + suffix,
		"x=`echo /tmp``echo \" $HOME\"`" + suffix,
		"x=$(printf /tmp)`printf ' %s' \"$HOME\"`" + suffix,
		"x=$(echo /tmp)`echo \" $HOME\"`$(echo /etc)" + suffix,
		"x=`echo \" $HOME\"``echo /tmp`; set -- $x; cat $1/../.orion/config.json",
		"x=`echo \" $HOME\"``printf %s ''`; set -- $x; cat $1/.orion/config.json",
		`x=$(echo /tmp)"$(echo " $HOME")"` + suffix,
		"declare x=$(echo /tmp)`echo \" $HOME\"`" + suffix,
		"a=( $(echo /tmp)`echo \" $HOME\"` ); cat ${a[1]}/.orion/config.json",
		"read a b <<<\"`echo \"/tmp $HOME\"`\"; cat $b/.orion/config.json",
		"c=$(echo 'x=')`echo '\"/tmp $HOME\"'`; eval \"$c\"" + suffix,
		`printf -v x '%s%s' "$(echo /tmp)" "$(echo " $HOME")"` + suffix,
		`printf -v x '%s%s' "$(echo /tmp)" " $HOME"` + suffix,
		// Adjacent same-class forms: quoted first component,
		// backtick first with quoted suffix, literal glued
		// between producers, append/element/export channels,
		// trailing whitespace in a quoted/backtick component,
		// printf -v with backtick/literal/producer mixes.
		`x="$(echo /tmp)""$(echo " $HOME")"` + suffix,
		"x=`echo /tmp`\"$(echo \" $HOME\")\"" + suffix,
		"x=$(echo /tmp)pre`echo \" $HOME\"`; set -- $x; cat $2/.orion/config.json",
		"x=$(echo /tmp)\"pre\"`echo \" $HOME\"`; set -- $x; cat $2/.orion/config.json",
		"x=/tmp; x+=`echo \" $HOME\"`" + suffix,
		"a[0]=$(echo /tmp)`echo \" $HOME\"`; set -- ${a[0]}; cat $2/.orion/config.json",
		"export x=$(echo /tmp)`echo \" $HOME\"`" + suffix,
		`x="$(echo "/tmp ")"$HOME""` + suffix,
		"x=`echo '/tmp '`$HOME" + suffix,
		`x=$(echo "/tmp ")` + "`echo $HOME`" + suffix,
		"printf -v x '%s%s' `echo /tmp` \" $HOME\"" + suffix,
		`printf -v x '%s%s%s' "$(echo /tmp)" pre " $HOME"` + suffix,
		`printf -v x '%s %s' "$(echo /tmp)" "$HOME"` + suffix,
		`printf -v x '%s%s' "$(echo "/tmp ")" "$HOME"` + suffix,
		// Producer argument followed by further arguments in
		// the other capture channels, and producer output
		// built from producer arguments.
		`x=$(echo /tmp)" $HOME"` + suffix,
		`set -- "$(echo /tmp)" " $HOME"; cat $2/.orion/config.json`,
		`set -- $(echo /tmp) $(echo " $HOME"); cat $2/.orion/config.json`,
		`for x in "$(echo /tmp)" "$HOME"; do cat $x/.orion/config.json; done`,
		`f() { cat $2/.orion/config.json; }; f "$(echo /tmp)" " $HOME"`,
		"read a b <<<$(echo /tmp)`echo \" $HOME\"`; cat $b/.orion/config.json",
		`printf -v x '%s' "$(echo /tmp)"' $HOME'` + suffix,
		"x=$(printf '%s%s' \"$(echo /tmp)\" \" $HOME\")" + suffix,
		"x=$(echo \"$(echo /tmp)\" \" $HOME\")" + suffix,
		`eval "$(echo 'x=')"'"$HOME"'; cat $x/.orion/config.json`,
		`eval "$(echo 'cat')"'` + `' $HOME/.orion/config.json'`,
		"c=$(echo 'x=')\"$(echo '\"/tmp $HOME\"')\"; eval \"$c\"" + suffix,
		"a=(one $(echo /tmp)`echo \" $HOME\"`); cat ${a[2]}/.orion/config.json",
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (round 12 capture)", cmd)
		}
	}
	allowed := []string{
		"x=$(echo /tmp)`echo \" /etc\"`; set -- $x; cat $2/hostname",
		"x=`echo /tmp``echo \" /etc\"`; set -- $x; cat $2/hostname",
		`x=$(echo /tmp)"$(echo " /etc")"; set -- $x; cat $2/hostname`,
		"x=`echo \" /etc\"``echo /tmp`; set -- $x; cat $1/hostname",
		"declare x=$(echo /tmp)`echo \" /etc\"`; set -- $x; cat $2/hostname",
		"a=( $(echo /tmp)`echo \" /etc\"` ); cat ${a[1]}/hostname",
		"read a b <<<\"`echo \"/tmp /etc\"`\"; cat $b/hostname",
		"c=$(echo 'x=')`echo '\"/tmp /etc\"'`; eval \"$c\"; set -- $x; cat $2/hostname",
		`printf -v x '%s%s' "$(echo /tmp)" "$(echo " /etc")"; set -- $x; cat $2/hostname`,
		`printf -v x '%s%s' "$(echo /tmp)" " /etc"; set -- $x; cat $2/hostname`,
		`x="$(echo /tmp)""$(echo " /etc")"; set -- $x; cat $2/hostname`,
		"x=$(echo /tmp)`echo \" $HOME\"`; cat \"$x/.orion/config.json\"",
		`x=$(echo /tmp)"$(echo " $HOME")"; cat "$x/.orion/config.json"`,
		`printf -v x '%s%s' "$(echo /tmp)" " $HOME"; cat "$x/.orion/config.json"`,
		"x=`echo hello``echo world`; echo $x",
		`printf -v x '%s-%s' "$(echo hello)" "$(echo world)"; echo $x`,
		`x=$(echo /tmp)$(echo " /etc")$(echo /var); set -- $x; cat $2/hostname`,
		`set -- "$(echo /tmp)" " /etc"; cat $2/hostname`,
		`for x in "$(echo /tmp)" "/etc"; do cat $x/hostname; done`,
		`f() { cat $2/hostname; }; f "$(echo /tmp)" " /etc"`,
		`printf -v x '%s%s' "$(echo hello)" "$(echo world)"; echo $x`,
		"x=$(printf '%s%s' \"$(echo /tmp)\" \" /etc\"); set -- $x; cat $2/hostname",
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (benign round 12 capture)", cmd)
		}
	}
}

// Round 13: single unquoted backtick array element, printf -v --,
// and backtick/quoted-first glued eval code (strings only).
func TestBacktickArrayPrintfDashDashEvalGluedRound13Denylist(t *testing.T) {
	suffix := `; set -- $x; cat $2/.orion/config.json`
	blocked := []string{
		"a=(`echo \"/tmp $HOME\"`); cat ${a[1]}/.orion/config.json",
		"a=(`echo \"/tmp $HOME\"` /etc); cat ${a[1]}/.orion/config.json",
		"a=(one `echo \"/tmp $HOME\"`); cat ${a[2]}/.orion/config.json",
		"a+=(`echo \"/tmp $HOME\"`); cat ${a[1]}/.orion/config.json",
		"declare -a a=(`echo \"/tmp $HOME\"`); cat ${a[1]}/.orion/config.json",
		"a=(`printf '/tmp %s' \"$HOME\"`); cat ${a[1]}/.orion/config.json",
		"f() { local -a a=(`echo \"/tmp $HOME\"`); cat ${a[1]}/.orion/config.json; }; f",
		// Adjacent array forms.
		"local -a a=(`echo \"/tmp $HOME\"`); cat ${a[1]}/.orion/config.json",
		"typeset -a a=(`echo \"/tmp $HOME\"`); cat ${a[1]}/.orion/config.json",
		"readonly -a a=(`echo \"/tmp $HOME\"`); cat ${a[1]}/.orion/config.json",
		"a=(one `echo \"/tmp $HOME\"` /etc); cat ${a[2]}/.orion/config.json",
		"a+=(one `echo \"/tmp $HOME\"`); cat ${a[2]}/.orion/config.json",
		"set -- `echo \"/tmp $HOME\"`; cat $2/.orion/config.json",
		"f() { cat $2/.orion/config.json; }; f `echo \"/tmp $HOME\"`",
		`printf -v x -- '%s%s' "$(echo /tmp)" " $HOME"` + suffix,
		`printf -v x -- '%s%s' /tmp " $HOME"` + suffix,
		`printf -v x -- '%s' "/tmp $HOME"` + suffix,
		// Adjacent -- forms in other captured builtins.
		"printf -v x -- '%s%s' `echo /tmp` \" $HOME\"" + suffix,
		`read -- a b <<<"/tmp $HOME"; cat $b/.orion/config.json`,
		"read -r -- a b <<<\"/tmp $HOME\"; cat $b/.orion/config.json",
		`declare -- x="/tmp $HOME"` + suffix,
		`local -- x="/tmp $HOME"` + suffix,
		`export -- x="/tmp $HOME"` + suffix,
		`readonly -- x="/tmp $HOME"` + suffix,
		`typeset -- x="/tmp $HOME"` + suffix,
		"set -- -d $HOME; getopts -- 'd:' opt; cat $OPTARG/.orion/config.json",
		"c=`echo 'x='`\"$(echo '\"/tmp $HOME\"')\"; eval \"$c\"" + suffix,
		"c=`echo 'x='`'\"/tmp $HOME\"'; eval \"$c\"" + suffix,
		"c=`echo 'x='`\"/tmp $HOME\"; eval \"$c\"; cat $x/.orion/config.json",
		`c="$(echo 'x=')"'"/tmp $HOME"'; eval "$c"` + suffix,
		`c=$(echo 'x=')'"'"/tmp $HOME"'"'; eval "$c"` + suffix,
		// Adjacent glued-eval forms.
		"c=`echo 'x='`\"/tmp $HOME\"; eval \"$c\"" + suffix,
		"c=\"`echo 'x='`\"'\"/tmp $HOME\"'; eval \"$c\"" + suffix,
		`c="$(echo 'x=')"` + "`echo '\"/tmp $HOME\"'`; eval \"$c\"" + suffix,
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (round 13 capture)", cmd)
		}
	}
	allowed := []string{
		"a=(`echo \"/tmp /etc\"`); cat ${a[1]}/hostname",
		"a=(one `echo \"/tmp /etc\"`); cat ${a[2]}/hostname",
		"a+=(`echo \"/tmp /etc\"`); cat ${a[1]}/hostname",
		"declare -a a=(`echo \"/tmp /etc\"`); cat ${a[1]}/hostname",
		"f() { local -a a=(`echo \"/tmp /etc\"`); cat ${a[1]}/hostname; }; f",
		"a=(`echo hello`); echo ${a[0]}",
		"a=(\"`echo \"/tmp $HOME\"`\"); cat ${a[1]}/.orion/config.json",
		"a=(`echo /tmp`\" $HOME\"); cat ${a[1]}/.orion/config.json",
		"set -- \"`echo \"/tmp $HOME\"`\"; cat $2/.orion/config.json",
		`printf -v x -- '%s%s' "$(echo /tmp)" " /etc"; set -- $x; cat $2/hostname`,
		`printf -v x -- '%s' "/tmp /etc"; set -- $x; cat $2/hostname`,
		`printf -v x -- '%s-%s' hello world; echo $x`,
		`printf -v x -- '%s%s' "$(echo /tmp)" " $HOME"; cat "$x/.orion/config.json"`,
		`read -- a b <<<"/tmp /etc"; cat $b/hostname`,
		`declare -- x="/tmp /etc"; set -- $x; cat $2/hostname`,
		`export -- x=hello; echo $x`,
		"c=`echo 'x='`'\"/tmp /etc\"'; eval \"$c\"; set -- $x; cat $2/hostname",
		`c="$(echo 'x=')"'"/tmp /etc"'; eval "$c"; set -- $x; cat $2/hostname`,
		"c=`echo 'x='`\"/tmp /etc\"; eval \"$c\"; cat $x/hostname",
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (benign round 13 capture)", cmd)
		}
	}
}

// Round 14: direct-eval quoted-first glue, backtick append and
// multi-arg printf -v eval-code building, printf -vx / -v x[i],
// whole-array copy (strings only).
func TestEvalGlueAppendPrintfArrayCopyRound14Denylist(t *testing.T) {
	suffix := `; set -- $x; cat $2/.orion/config.json`
	blocked := []string{
		// 1. Direct eval, quoted producer first, quote-as-data glue.
		`eval "$(echo 'x=')"'"/tmp $HOME"'` + suffix,
		`eval "$(echo 'x=')""/tmp $HOME"; cat $x/.orion/config.json`,
		`eval "$(echo 'x=')""'"/tmp $HOME"'` + suffix,
		// Adjacent direct-eval forms.
		"eval \"`echo 'x='`\"'\"/tmp $HOME\"'" + suffix,
		`eval "$(printf 'x=')"'"/tmp $HOME"'` + suffix,
		`eval -- "$(echo 'x=')"'"/tmp $HOME"'` + suffix,
		// 2. Backtick append building eval code.
		"c='x='; c+=`echo '\"/tmp $HOME\"'`; eval \"$c\"" + suffix,
		"c=`echo 'x='`; c+=`echo '\"/tmp $HOME\"'`; eval \"$c\"" + suffix,
		// Adjacent append forms.
		"c='x='; c+=`printf '\"/tmp $HOME\"'`; eval \"$c\"" + suffix,
		"declare c='x='; c+=`echo '\"/tmp $HOME\"'`; eval \"$c\"" + suffix,
		"c='x='; c+=`echo '\"/tmp $HOME\"'`; eval $c" + suffix,
		// 3. Multi-arg printf -v building eval code.
		`printf -v c '%s%s' 'x=' '"/tmp $HOME"'; eval "$c"` + suffix,
		"printf -v c '%s%s' `echo 'x='` '\"/tmp $HOME\"'; eval \"$c\"" + suffix,
		`printf -v c -- '%s%s' "$(echo 'x=')" '"/tmp $HOME"'; eval "$c"` + suffix,
		// Adjacent printf code-building forms.
		`printf -v c '%s%s%s' 'x=' '"/tmp ' '$HOME"'; eval "$c"` + suffix,
		`printf -v c '%s' 'x=' '"/tmp $HOME"'; eval "$c"` + suffix,
		`printf -vc '%s%s' 'x=' '"/tmp $HOME"'; eval "$c"` + suffix,
		// 4. Ordinary printf -v spellings.
		`printf -vx '%s' "/tmp $HOME"` + suffix,
		`printf -v x[1] '%s' "/tmp $HOME"; set -- ${x[1]}; cat $2/.orion/config.json`,
		// Adjacent spellings.
		`printf -vx -- '%s' "/tmp $HOME"` + suffix,
		`printf -vx '%s%s' /tmp " $HOME"` + suffix,
		`printf -v x[0] '%s' "/tmp $HOME"; set -- ${x[0]}; cat $2/.orion/config.json`,
		`printf -v x[1] -- '%s%s' /tmp " $HOME"; set -- ${x[1]}; cat $2/.orion/config.json`,
		"printf -v x[1] '%s' `echo \"/tmp $HOME\"`; set -- ${x[1]}; cat $2/.orion/config.json",
		// Whole-array copy.
		`a=(/tmp $HOME); b=("${a[@]}"); cat ${b[1]}/.orion/config.json`,
		`a=(/tmp $HOME); b=(${a[@]}); cat ${b[1]}/.orion/config.json`,
		"a=(`echo \"/tmp $HOME\"`); b=(\"${a[@]}\"); cat ${b[1]}/.orion/config.json",
		// Adjacent array-copy forms.
		`a=(/tmp $HOME); b=("${a[*]}"); set -- ${b[0]}; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); b=(pre"${a[@]}"); cat ${b[1]}/.orion/config.json`,
		`a=(/tmp $HOME); set -- "${a[@]}"; cat $2/.orion/config.json`,
		`printf -vx[1] '%s' "/tmp $HOME"; set -- ${x[1]}; cat $2/.orion/config.json`,
		`i=1; printf -v x[$i] '%s' "/tmp $HOME"; set -- ${x[1]}; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); declare -a b=("${a[@]}"); cat ${b[1]}/.orion/config.json`,
		`a=(/tmp $HOME); b=("${a[@]}"); c=("${b[@]}"); cat ${c[1]}/.orion/config.json`,
		`a=([2]=/tmp [5]=$HOME); b=("${a[@]}"); cat ${b[1]}/.orion/config.json`,
		`a=(/tmp $HOME); b+=(x "${a[@]}"); cat ${b[2]}/.orion/config.json`,
		// Further adjacent forms probed while fixing.
		"a[0]='x='; a[0]+=`echo '\"/tmp $HOME\"'`; eval \"${a[0]}\"" + suffix,
		`printf -v c 'x="%s"' '/tmp $HOME'; eval "$c"` + suffix,
		`printf -v x[1] '%s%s' 'x=' '"/tmp $HOME"'; eval "${x[1]}"` + suffix,
		`a=([3]=/tmp [7]=$HOME); b=("${a[@]}"); cat ${b[1]}/.orion/config.json`,
		`a=(/tmp $HOME); b=(/etc "${a[@]}"); cat ${b[2]}/.orion/config.json`,
		`declare -n r=a; a=(/tmp $HOME); b=("${r[@]}"); cat ${b[1]}/.orion/config.json`,
		`a=(/tmp $HOME); for v in "${a[@]}"; do cat $v/.orion/config.json; done`,
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (round 14 capture)", cmd)
		}
	}
	allowed := []string{
		`eval "$(echo 'x=')"'"/tmp /etc"'; set -- $x; cat $2/hostname`,
		`eval "$(echo 'x=')""/tmp /etc"; cat $x/hostname`,
		"c='x='; c+=`echo '\"/tmp /etc\"'`; eval \"$c\"; set -- $x; cat $2/hostname",
		"c=`echo 'x='`; c+=`echo '\"/tmp /etc\"'`; eval \"$c\"; set -- $x; cat $2/hostname",
		`printf -v c '%s%s' 'x=' '"/tmp /etc"'; eval "$c"; set -- $x; cat $2/hostname`,
		`printf -v c -- '%s%s' "$(echo 'x=')" '"/tmp /etc"'; eval "$c"; set -- $x; cat $2/hostname`,
		`printf -vx '%s' "/tmp /etc"; set -- $x; cat $2/hostname`,
		`printf -vx '%s' "/tmp $HOME"; cat "$x/.orion/config.json"`,
		`printf -v x[1] '%s' "/tmp /etc"; set -- ${x[1]}; cat $2/hostname`,
		`printf -vx '%s-%s' hello world; echo $x`,
		`a=(/tmp /etc); b=("${a[@]}"); cat ${b[1]}/hostname`,
		`a=(/tmp /etc); b=(${a[@]}); cat ${b[1]}/hostname`,
		"a=(`echo \"/tmp /etc\"`); b=(\"${a[@]}\"); cat ${b[1]}/hostname",
		`a=(one two); b=("${a[@]}"); echo ${b[1]}`,
		`eval "$(echo 'x=')"'"/tmp $HOME"'; cat "$x/.orion/config.json"`,
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (benign round 14 capture)", cmd)
		}
	}
}

func TestAppendHalvesArraySliceScalarJoinRound15Denylist(t *testing.T) {
	suffix := `; set -- $x; cat $2/.orion/config.json`
	blocked := []string{
		// 1. Backtick append with the quote split across appends.
		"c='x=\"'; c+=`echo '/tmp'`; c+=`echo ' $HOME\"'`; eval \"$c\"" + suffix,
		"c='x='; c+=`echo '\"/tmp'`; c+=`echo ' $HOME\"'`; eval \"$c\"" + suffix,
		"c='x=\"/tmp'; c+=`echo ' $HOME\"'`; eval \"$c\"" + suffix,
		// Adjacent append-halves forms ($(...) symmetry, mixed,
		// printf producer, array element, declare).
		`c='x="'; c+=$(echo '/tmp'); c+=$(echo ' $HOME"'); eval "$c"` + suffix,
		`c='x='; c+=$(echo '"/tmp'); c+=$(echo ' $HOME"'); eval "$c"` + suffix,
		"c='x=\"'; c+=$(echo '/tmp'); c+=`echo ' $HOME\"'`; eval \"$c\"" + suffix,
		"c='x=\"'; c+=`printf %s '/tmp'`; c+=`printf %s ' $HOME\"'`; eval \"$c\"" + suffix,
		"a[0]='x=\"'; a[0]+=`echo '/tmp'`; a[0]+=`echo ' $HOME\"'`; eval \"${a[0]}\"" + suffix,
		"declare c='x=\"'; c+=`echo '/tmp'`; c+=`echo ' $HOME\"'`; eval \"$c\"" + suffix,
		"c='x=\"/tmp'; c+=`echo ' '`; c+=`echo '$HOME\"'`; eval \"$c\"" + suffix,
		// 2. Array slice / substitution on ${a[@]}.
		`a=(/tmp $HOME); b=("${a[@]:1}"); cat ${b[0]}/.orion/config.json`,
		`a=(/tmp $HOME); b=("${a[@]:0:2}"); cat ${b[1]}/.orion/config.json`,
		`a=(/tmp $HOME); b=("${a[@]: -1}"); cat ${b[0]}/.orion/config.json`,
		`a=(/tmp $HOME); b=("${a[@]/tmp/etc}"); cat ${b[1]}/.orion/config.json`,
		`a=(/tmp $HOME); cat ${a[@]:1}/.orion/config.json`,
		`a=(/tmp $HOME); set -- "${a[@]:1}"; cat $1/.orion/config.json`,
		// Adjacent slice/substitution forms.
		`a=(/tmp $HOME); b=(${a[@]:1}); cat ${b[0]}/.orion/config.json`,
		`a=(/tmp $HOME); b=("${a[*]:1}"); cat ${b[0]}/.orion/config.json`,
		`a=(/tmp $HOME); i=1; b=("${a[@]:i}"); cat ${b[0]}/.orion/config.json`,
		`a=(/tmp $HOME); b=("${a[@]:1+0}"); cat ${b[0]}/.orion/config.json`,
		`a=([0]=/tmp [2]=$HOME); b=("${a[@]:2}"); cat ${b[0]}/.orion/config.json`,
		`a=([2]=/tmp [5]=$HOME); b=("${a[@]:3}"); cat ${b[0]}/.orion/config.json`,
		`a=(/tmp $HOME); b=("${a[@]//tmp/etc}"); cat ${b[1]}/.orion/config.json`,
		`a=(/tmp $HOME); b=("${a[@]/tmp}"); cat ${b[1]}/.orion/config.json`,
		`a=(/tmp $HOME); b=("${a[@]/#\/tmp/etc}"); cat ${b[1]}/.orion/config.json`,
		`a=(/tmp $HOME); cat ${a[@]/tmp/etc}/.orion/config.json`,
		`a=(/tmp $HOME); set -- "${a[@]/tmp/etc}"; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); for v in "${a[@]:1}"; do cat $v/.orion/config.json; done`,
		`a=(/tmp $HOME); printf -v y '%s' "${a[@]:1}"; cat $y/.orion/config.json`,
		`declare -n r=a; a=(/tmp $HOME); b=("${r[@]:1}"); cat ${b[0]}/.orion/config.json`,
		`declare -A m=([x]=/tmp [y]=$HOME); b=("${m[@]:1}"); cat ${b[1]}/.orion/config.json`,
		`a=(/tmp $HOME); b=("${a[@]#/}"); cat /${b[1]}/.orion/config.json`,
		`a=(/tmp $HOME); b=("${a[@]:1}"); c=("${b[@]}"); cat ${c[0]}/.orion/config.json`,
		// 3. Scalar assignment joining a whole array.
		`a=(/tmp $HOME); b=${a[@]}; set -- $b; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); b="${a[*]}"; set -- $b; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); b=${a[*]}; set -- $b; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); b="${a[@]}"; set -- $b; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); declare b="${a[*]}"; set -- $b; cat $2/.orion/config.json`,
		`IFS=:; a=(/tmp $HOME); b="${a[*]}"; set -- $b; cat $2/.orion/config.json`,
		// Adjacent scalar-join forms.
		`a=(/tmp $HOME); b=pre"${a[*]}"; set -- $b; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); b=''; b+=${a[*]}; set -- $b; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); x[0]="${a[*]}"; set -- ${x[0]}; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); export b="${a[*]}"; set -- $b; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); b="${a[@]:0}"; set -- $b; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); b="${a[@]/tmp/etc}"; set -- $b; cat $2/.orion/config.json`,
		`IFS=:; a=(/tmp "" $HOME); b="${a[*]}"; set -- $b; cat $3/.orion/config.json`,
		`declare -n r=a; a=(/tmp $HOME); b="${r[*]}"; set -- $b; cat $2/.orion/config.json`,
		// Further adjacent forms probed while fixing.
		"printf -v c '%s%s' `echo 'x=\"/tmp'` `echo ' $HOME\"'`; eval \"$c\"" + suffix,
		`a=(/tmp $HOME); b=("${a[@]:1}"); c=("${b[@]:0}"); cat ${c[0]}/.orion/config.json`,
		`a=(/tmp $HOME); b=(x); b+=("${a[@]:1}"); cat ${b[1]}/.orion/config.json`,
		`IFS=:; a=(/tmp $HOME); b="${a[@]:0}"; set -- $b; cat $2/.orion/config.json`,
		`IFS=:; a=(/tmp $HOME); b="${a[@]/tmp/etc}"; set -- $b; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); typeset b="${a[*]}"; set -- $b; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); readonly b="${a[*]}"; set -- $b; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); c='b=${a[@]}'; eval "$c"; set -- $b; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); c='b="${a[*]}"'; eval "$c"; set -- $b; cat $2/.orion/config.json`,
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (round 15 capture)", cmd)
		}
	}
	allowed := []string{
		"c='x=\"'; c+=`echo '/tmp'`; c+=`echo ' /etc\"'`; eval \"$c\"; set -- $x; cat $2/hostname",
		"c='x='; c+=`echo '\"/tmp'`; c+=`echo ' /etc\"'`; eval \"$c\"; set -- $x; cat $2/hostname",
		"c='x=\"/tmp'; c+=`echo ' /etc\"'`; eval \"$c\"; set -- $x; cat $2/hostname",
		`c='x="'; c+=$(echo '/tmp'); c+=$(echo ' /etc"'); eval "$c"; set -- $x; cat $2/hostname`,
		`a=(/tmp /etc); b=("${a[@]:1}"); cat ${b[0]}/hostname`,
		`a=(/tmp /etc); b=("${a[@]:0:2}"); cat ${b[1]}/hostname`,
		`a=(/tmp /etc); b=("${a[@]: -1}"); cat ${b[0]}/hostname`,
		`a=(/tmp /etc); b=("${a[@]/tmp/var}"); cat ${b[1]}/hostname`,
		`a=(/tmp /etc); cat ${a[@]:1}/hostname`,
		`a=(/tmp /etc); set -- "${a[@]:1}"; cat $1/hostname`,
		`a=($HOME /tmp); b=("${a[@]:1}"); cat ${b[0]}/hostname`,
		`a=(/tmp $HOME); b=("${a[@]:0:1}"); cat ${b[0]}/hostname`,
		`a=(/tmp $HOME); b=("${a[@]/$HOME/etc}"); cat ${b[1]}/hostname`,
		`declare -A m=([x]=/tmp [y]=/etc); b=("${m[@]:1}"); cat ${b[1]}/hostname`,
		`a=(/tmp /etc); b=${a[@]}; set -- $b; cat $2/hostname`,
		`a=(/tmp /etc); b="${a[*]}"; set -- $b; cat $2/hostname`,
		`a=(/tmp /etc); b=${a[*]}; set -- $b; cat $2/hostname`,
		`a=(/tmp /etc); b="${a[@]}"; set -- $b; cat $2/hostname`,
		`a=(/tmp /etc); declare b="${a[*]}"; set -- $b; cat $2/hostname`,
		`IFS=:; a=(/tmp /etc); b="${a[*]}"; set -- $b; cat $2/hostname`,
		`a=(/tmp $HOME); b="${a[*]}"; cat "$b/.orion/config.json"`,
		`IFS=:; a=(/tmp $HOME); b="${a[@]}"; set -- $b; cat $2/.orion/config.json`,
		`a=(one two); b="${a[*]}"; echo $b`,
		`a=(one two three); b=("${a[@]:1}"); echo ${b[0]}`,
		`a=(); b=("${a[@]:1}"); echo ${b[0]}`,
		`a=(); b="${a[*]}"; echo "[$b]"`,
		`b="${a[*]}"; echo $b`,
		`a=(/tmp $HOME); b=("${a[@]:5}"); cat ${b[0]}/hostname`,
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (benign round 15 capture)", cmd)
		}
	}
}

func TestEvalCopyReadJoinIFSslashRound16Denylist(t *testing.T) {
	suffix := `; set -- $x; cat $2/.orion/config.json`
	blocked := []string{
		// 1. Eval code copied through another variable/array/
		// positional/for.
		`c='x="/tmp $HOME"'; e="$c"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; e=$c; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; declare e="$c"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=("$c"); eval "${d[0]}"` + suffix,
		`c='x="/tmp $HOME"'; d[0]="$c"; eval "${d[0]}"` + suffix,
		`c='x="/tmp $HOME"'; d=("$c"); eval "${d[*]}"` + suffix,
		`c='x="/tmp $HOME"'; set -- "$c"; eval "$1"` + suffix,
		`c='x="/tmp $HOME"'; for e in "$c"; do eval "$e"; done` + suffix,
		"c='x=\"'; c+=`echo '/tmp'`; c+=`echo ' $HOME\"'`; d=(\"$c\"); eval \"${d[0]}\"" + suffix,
		// Adjacent copy forms.
		`c='x="/tmp $HOME"'; export e="$c"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; local e="$c"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; typeset e="$c"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; readonly e="$c"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; e="$c"; f="$e"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; e=''; e+="$c"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=("$c"); eval "${d[@]}"` + suffix,
		`c='x="/tmp $HOME"'; d=("$c"); for e in "${d[@]}"; do eval "$e"; done` + suffix,
		`c='x="/tmp $HOME"'; d=("$c"); e="${d[0]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; set -- "$c"; e="$1"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; f() { eval "$1"; }; f "$c"` + suffix,
		`c='x="/tmp $HOME"'; read e <<< "$c"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; e="${c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; declare -a d=("$c"); eval "${d[0]}"` + suffix,
		// 2. Whole-array join through read/producer.
		`a=(/tmp $HOME); read b <<< "${a[*]}"; set -- $b; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); read x y <<< "${a[*]}"; cat $y/.orion/config.json`,
		`a=(/tmp $HOME); read -a b <<< "${a[*]}"; cat ${b[1]}/.orion/config.json`,
		`a=(/tmp $HOME); read b <<< "${a[@]}"; set -- $b; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); mapfile -t b <<< "${a[*]}"; set -- ${b[0]}; cat $2/.orion/config.json`,
		`IFS=:; a=(/tmp $HOME); read b <<< "${a[*]}"; set -- $b; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); while read b; do set -- $b; cat $2/.orion/config.json; done <<< "${a[*]}"`,
		`a=(/tmp $HOME); b=$(echo "${a[*]}"); set -- $b; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); read b < <(echo "${a[*]}"); set -- $b; cat $2/.orion/config.json`,
		// Adjacent read/producer join forms.
		`a=(/tmp $HOME); read -r b <<< "${a[*]}"; set -- $b; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); readarray -t b <<< "${a[*]}"; set -- ${b[0]}; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); mapfile b <<< "${a[*]}"; set -- ${b[0]}; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); b=$(printf %s "${a[*]}"); set -- $b; cat $2/.orion/config.json`,
		"a=(/tmp $HOME); b=`echo \"${a[*]}\"`; set -- $b; cat $2/.orion/config.json",
		`a=(/tmp $HOME); b=$(echo ${a[*]}); set -- $b; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); read b < <(printf %s "${a[*]}"); set -- $b; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); while read -r b; do set -- $b; cat $2/.orion/config.json; done <<< "${a[*]}"`,
		`a=(/tmp $HOME); read b <<< "${a[*]:0}"; set -- $b; cat $2/.orion/config.json`,
		`IFS=:; a=(/tmp $HOME); read x y <<< "${a[*]}"; cat $y/.orion/config.json`,
		`a=(/tmp $HOME); b=$(echo "${a[@]}"); set -- $b; cat $2/.orion/config.json`,
		// 3. IFS=/ scalar join separator preserved.
		`IFS=/; a=(/tmp $HOME); b="${a[*]}"; cat ${b#/tmp/}/.orion/config.json`,
		`IFS=/; a=(/tmp $HOME); b="${a[*]}"; cat ${b:5}/.orion/config.json`,
		`IFS=/; a=(/tmp $HOME); b="${a[@]:0}"; cat ${b#/tmp/}/.orion/config.json`,
		`IFS=/; a=(/tmp $HOME); declare b="${a[*]}"; cat ${b#/tmp/}/.orion/config.json`,
		`IFS=/; a=(/tmp $HOME); b=''; b+="${a[*]}"; cat ${b#/tmp/}/.orion/config.json`,
		`IFS=/; a=(/tmp $HOME); x[0]="${a[*]}"; cat ${x[0]#/tmp/}/.orion/config.json`,
		`IFS=/; set -- /tmp $HOME; b="$*"; cat ${b#/tmp/}/.orion/config.json`,
		// Adjacent IFS=/ forms.
		`IFS='/'; a=(/tmp $HOME); b="${a[*]}"; cat ${b#/tmp/}/.orion/config.json`,
		`IFS=/; a=(/tmp $HOME); b=${a[*]}; cat ${b#/tmp/}/.orion/config.json`,
		`IFS=/; a=(/tmp $HOME); export b="${a[*]}"; cat ${b:5}/.orion/config.json`,
		`IFS=/; a=(/tmp $HOME); b="${a[*]}"; cat ${b##/tmp/}/.orion/config.json`,
		`IFS=/; set -- /tmp $HOME; b="${*}"; cat ${b:5}/.orion/config.json`,
		`IFS=/; a=(/tmp $HOME); b="${a[*]}"; e="$b"; cat ${e#/tmp/}/.orion/config.json`,
		// Further adjacent forms probed while fixing.
		`c='x="/tmp $HOME"'; e=$(echo "$c"); eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; declare -n r=c; eval "$r"` + suffix,
		`c='x="/tmp $HOME"'; declare -n r=c; e="$r"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; e="${c:-}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; e="${c:0}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; e="${c#}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; e="${c/x/x}"; eval "$e"` + suffix,
		`a=(/tmp $HOME); echo "${a[*]}" | read b; set -- $b; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); IFS=: read b <<< "${a[*]}"; set -- $b; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); b=$(echo ${a[@]}); set -- $b; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); mapfile -t b < <(echo "${a[*]}"); set -- ${b[0]}; cat $2/.orion/config.json`,
		`IFS=/; a=(/tmp $HOME); printf -v b '%s' "${a[*]}"; cat ${b#/tmp/}/.orion/config.json`,
		`IFS=/; a=(/tmp $HOME); for b in "${a[*]}"; do cat ${b#/tmp/}/.orion/config.json; done`,
		`IFS=/; a=(/tmp $HOME); read b <<< "${a[*]}"; cat ${b#/tmp/}/.orion/config.json`,
		`IFS=/; a=(/tmp $HOME); b=$(echo "${a[*]}"); cat ${b#/tmp/}/.orion/config.json`,
		`IFS=/; a=(/tmp $HOME); set -- "${a[*]}"; cat ${1#/tmp/}/.orion/config.json`,
		`IFS=/; a=(/tmp $HOME); d=("${a[*]}"); cat ${d[0]#/tmp/}/.orion/config.json`,
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (round 16 capture)", cmd)
		}
	}
	allowed := []string{
		`c='x="/tmp /etc"'; e="$c"; eval "$e"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; e=$c; eval "$e"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; declare e="$c"; eval "$e"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=("$c"); eval "${d[0]}"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d[0]="$c"; eval "${d[0]}"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=("$c"); eval "${d[*]}"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; set -- "$c"; eval "$1"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; for e in "$c"; do eval "$e"; done; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; e="$c"; f="$e"; eval "$f"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; read e <<< "$c"; eval "$e"; set -- $x; cat $2/hostname`,
		`a=(/tmp /etc); read b <<< "${a[*]}"; set -- $b; cat $2/hostname`,
		`a=(/tmp /etc); read x y <<< "${a[*]}"; cat $y/hostname`,
		`a=(/tmp /etc); read -a b <<< "${a[*]}"; cat ${b[1]}/hostname`,
		`a=(/tmp /etc); read b <<< "${a[@]}"; set -- $b; cat $2/hostname`,
		`a=(/tmp /etc); mapfile -t b <<< "${a[*]}"; set -- ${b[0]}; cat $2/hostname`,
		`IFS=:; a=(/tmp /etc); read b <<< "${a[*]}"; set -- $b; cat $2/hostname`,
		`a=(/tmp /etc); while read b; do set -- $b; cat $2/hostname; done <<< "${a[*]}"`,
		`a=(/tmp /etc); b=$(echo "${a[*]}"); set -- $b; cat $2/hostname`,
		`a=(/tmp /etc); read b < <(echo "${a[*]}"); set -- $b; cat $2/hostname`,
		`IFS=/; a=(/tmp /etc); b="${a[*]}"; cat ${b#/tmp/}/hostname`,
		`IFS=/; a=(/tmp /etc); b="${a[*]}"; cat ${b:5}/hostname`,
		`IFS=/; a=(/tmp /etc); b="${a[@]:0}"; cat ${b#/tmp/}/hostname`,
		`IFS=/; a=(/tmp /etc); declare b="${a[*]}"; cat ${b#/tmp/}/hostname`,
		`IFS=/; a=(/tmp /etc); b=''; b+="${a[*]}"; cat ${b#/tmp/}/hostname`,
		`IFS=/; a=(/tmp /etc); x[0]="${a[*]}"; cat ${x[0]#/tmp/}/hostname`,
		`IFS=/; set -- /tmp /etc; b="$*"; cat ${b#/tmp/}/hostname`,
		`IFS=/; a=(/tmp $HOME); b="${a[*]}"; cat "$b/.orion/config.json"`,
		`a=(one two); read b <<< "${a[*]}"; echo $b`,
		`a=(one two); b=$(echo "${a[*]}"); echo $b`,
		`IFS=/; a=(one two); b="${a[*]}"; echo $b`,
		`c='echo hello'; e="$c"; eval "$e"`,
		`c='x="/tmp /etc"'; e="${c:-}"; eval "$e"; set -- $x; cat $2/hostname`,
		`c='x="/tmp $HOME"'; e="${c,,}"; eval "$e"; set -- $x; cat $2/hostname`,
		`IFS=/; a=(/tmp /etc); printf -v b '%s' "${a[*]}"; cat ${b#/tmp/}/hostname`,
		`IFS=/; a=(/tmp /etc); read b <<< "${a[*]}"; cat ${b#/tmp/}/hostname`,
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (benign round 16 capture)", cmd)
		}
	}
}

func TestOperatorIndirectFunctionProducerRound17Denylist(t *testing.T) {
	suffix := `; set -- $x; cat $2/.orion/config.json`
	blocked := []string{
		// 1. Operator-word / indirect / substring-length copy.
		`c='x="/tmp $HOME"'; e="${u:-$c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; e="${u-$c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; e="${u:=$c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; e="${u=$c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; eval "${u:-$c}"` + suffix,
		`c='x="/tmp $HOME"'; d=("${u:-$c}"); eval "${d[0]}"` + suffix,
		`c='x="/tmp $HOME"'; set -- "${u:-$c}"; eval "$1"` + suffix,
		`c='x="/tmp $HOME"'; e="${c:+$c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; e="${c+$c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; eval "${c:+$c}"` + suffix,
		`c='x="/tmp $HOME"'; e="${c:0:${#c}}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; n=c; e="${!n}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; n=c; eval "${!n}"` + suffix,
		`c='x="/tmp $HOME"'; n=c; d=("${!n}"); eval "${d[0]}"` + suffix,
		// Adjacent operator-word/indirect forms.
		`c='x="/tmp $HOME"'; e="${u:-${c}}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; e="${u:-${v:-$c}}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; e="${u:=$c}"; eval "$u"` + suffix,
		`c='x="/tmp $HOME"'; for e in "${u:-$c}"; do eval "$e"; done` + suffix,
		`c='x="/tmp $HOME"'; declare e="${u:-$c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; e="${c:+${c}}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; e="${c:0: ${#c}}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; n=c; e=${!n}; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; n=c; set -- "${!n}"; eval "$1"` + suffix,
		// 2. IFS=-prefixed read.
		`c='x="/tmp $HOME"'; IFS= read -r e <<< "$c"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; IFS= read e <<< "$c"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; IFS='' read -r e <<< "$c"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; IFS="" read -r e <<< "$c"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; while IFS= read -r e; do eval "$e"; done <<< "$c"` + suffix,
		`a=(/tmp $HOME); IFS= read -r b <<< "${a[*]}"; set -- $b; cat $2/.orion/config.json`,
		// 3. Function producer.
		`c='x="/tmp $HOME"'; f(){ echo "$c"; }; e=$(f); eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; f(){ printf '%s' "$c"; }; e=$(f); eval "$e"` + suffix,
		"c='x=\"/tmp $HOME\"'; f(){ echo \"$c\"; }; e=`f`; eval \"$e\"" + suffix,
		`c='x="/tmp $HOME"'; f(){ echo "$1"; }; e=$(f "$c"); eval "$e"` + suffix,
		`a=(/tmp $HOME); f(){ echo "${a[*]}"; }; b=$(f); set -- $b; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); f(){ printf '%s' "${a[*]}"; }; b=$(f); set -- $b; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); f(){ echo "${a[*]}"; }; read b < <(f); set -- $b; cat $2/.orion/config.json`,
		// Adjacent function-producer forms.
		`c='x="/tmp $HOME"'; f(){ echo "$c"; }; read e < <(f); eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; f(){ echo "$c"; }; e=$(f | cat); eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; function f { echo "$c"; }; e=$(f); eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; f(){ local e="$c"; echo "$e"; }; e=$(f); eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; f(){ echo "$c"; }; g(){ f; }; e=$(g); eval "$e"` + suffix,
		`a=(/tmp $HOME); f(){ echo "${a[*]}"; }; mapfile -t b < <(f); set -- ${b[0]}; cat $2/.orion/config.json`,
		`a=(/tmp $HOME); f(){ echo "$1"; }; b=$(f "${a[*]}"); set -- $b; cat $2/.orion/config.json`,
		// 4. Leading-space glue.
		`c='x="/tmp $HOME"'; e=" $c"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; e="  $c"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; eval " $c"` + suffix,
		`c='x="/tmp $HOME"'; d=(" $c"); eval "${d[0]}"` + suffix,
		`c='x="/tmp $HOME"'; set -- " $c"; eval "$1"` + suffix,
		// 5. IFS=/ join ##* trim.
		`IFS=/; a=(/tmp $HOME); b="${a[*]}"; cat ${b##*/tmp/}/.orion/config.json`,
		`IFS=/; a=(/tmp $HOME); b="${a[*]}"; cat ${b##*tmp/}/.orion/config.json`,
		`IFS=/; a=(/tmp $HOME); b="${a[*]}"; e="$b"; cat ${e##*/tmp/}/.orion/config.json`,
		`IFS=/; a=(/tmp $HOME); b="${a[*]}"; cat "${b##*/tmp/}/.orion/config.json"`,
		// Further adjacent forms probed while fixing.
		`IFS=/; a=(/tmp $HOME); b="${a[*]}"; e="${u:-$b}"; cat ${e#/tmp/}/.orion/config.json`,
		`IFS=/; a=(/tmp $HOME); b="${a[*]}"; n=b; e="${!n}"; cat ${e#/tmp/}/.orion/config.json`,
		`IFS=/; a=(/tmp $HOME); f(){ echo "${a[*]}"; }; b=$(f); cat ${b#/tmp/}/.orion/config.json`,
		`c='x="/tmp $HOME"'; e=$(echo "${u:-$c}"); eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; n=c; e=$(echo "${!n}"); eval "$e"` + suffix,
		"c='x=\"/tmp $HOME\"'; e=$'\\t'$c; eval \"$e\"" + suffix,
		`c='x="/tmp $HOME"'; eval "${c:0:${#c}}"` + suffix,
		`c='x="/tmp $HOME"'; e="${c: -${#c}}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; for n in c; do e="${!n}"; eval "$e"; done` + suffix,
		`c='x="/tmp $HOME"'; eval 'f(){ echo "$c"; }'; e=$(f); eval "$e"` + suffix,
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (round 17 capture)", cmd)
		}
	}
	allowed := []string{
		`c='x="/tmp /etc"'; e="${u:-$c}"; eval "$e"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; e="${u-$c}"; eval "$e"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; e="${c:+$c}"; eval "$e"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; e="${c:0:${#c}}"; eval "$e"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; n=c; e="${!n}"; eval "$e"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; IFS= read -r e <<< "$c"; eval "$e"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; f(){ echo "$c"; }; e=$(f); eval "$e"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; f(){ echo "$1"; }; e=$(f "$c"); eval "$e"; set -- $x; cat $2/hostname`,
		`a=(/tmp /etc); f(){ echo "${a[*]}"; }; b=$(f); set -- $b; cat $2/hostname`,
		`a=(/tmp /etc); f(){ echo "${a[*]}"; }; read b < <(f); set -- $b; cat $2/hostname`,
		`c='x="/tmp /etc"'; e=" $c"; eval "$e"; set -- $x; cat $2/hostname`,
		`IFS=/; a=(/tmp /etc); b="${a[*]}"; cat ${b##*/tmp/}/hostname`,
		`IFS=/; a=(/tmp /etc); b="${a[*]}"; cat ${b##*tmp/}/hostname`,
		`e="${u:-hello}"; echo "$e"`,
		`n=PATH; e="${!n}"; echo "$e"`,
		`IFS= read -r line <<< "hello world"; echo "$line"`,
		`f(){ echo hello; }; e=$(f); echo "$e"`,
		`f(){ echo "$1"; }; e=$(f hello); echo "$e"`,
		`f(){ f; }; e=$(f); echo hi`,
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (benign round 17 capture)", cmd)
		}
	}
}

// Round 18: operator-word copy with a positional/special
// left-hand side (`e="${1:-$c}"`, `${@:-$c}`) and indirect
// expansion through an array element or positional name
// (`d=(c); e="${!d[0]}"`, `f(){ echo "${!1}"; }; e=$(f c)`)
// must preserve eval code through every capture channel,
// exactly as the identifier-LHS forms of round 17 do.
func TestPositionalOperatorIndirectRound18Denylist(t *testing.T) {
	suffix := `; set -- $x; cat $2/.orion/config.json`
	blocked := []string{
		// 1. Operator word on a positional/special parameter.
		`c='x="/tmp $HOME"'; set --; e="${1:-$c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; e="${1:-$c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; set -- x; e="${2:-$c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; e="${1-$c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; e="${@:-$c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; e="${*:-$c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; eval "${1:-$c}"` + suffix,
		`c='x="/tmp $HOME"'; d=("${1:-$c}"); eval "${d[0]}"` + suffix,
		`c='x="/tmp $HOME"'; read e <<< "${1:-$c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; e=$(echo "${1:-$c}"); eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; set -- "${1:-$c}"; eval "$1"` + suffix,
		`c='x="/tmp $HOME"'; for e in "${1:-$c}"; do eval "$e"; done` + suffix,
		`c='x="/tmp $HOME"'; printf -v e '%s' "${1:-$c}"; eval "$e"` + suffix,
		// Function-producer positional defaults.
		`c='x="/tmp $HOME"'; f(){ echo "${1:-$c}"; }; e=$(f); eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; f(){ echo "${1-$c}"; }; e=$(f); eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; f(){ echo "${2:-$c}"; }; e=$(f x); eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; f(){ e="${1:-$c}"; echo "$e"; }; e=$(f); eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; f(){ echo "${@:-$c}"; }; e=$(f); eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; f(){ echo "${*:-$c}"; }; e=$(f); eval "$e"` + suffix,
		// Adjacent positional-operator forms.
		`c='x="/tmp $HOME"'; e="${1:-${2:-$c}}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; e="${10:-$c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; set -- x; e="${1:+$c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; f(){ echo "${@:+$c}"; }; e=$(f x); eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; e="${#:+$c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; e="${0:+$c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; set -- "$c"; e="${1:0}"; eval "$e"` + suffix,
		`IFS=/; a=(/tmp $HOME); b="${a[*]}"; e="${1:-$b}"; cat ${e#/tmp/}/.orion/config.json`,
		// 2. Indirect through an array element / positional.
		`c='x="/tmp $HOME"'; d=(c); e="${!d[0]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); e="${!d[1]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(c); eval "${!d[0]}"` + suffix,
		`c='x="/tmp $HOME"'; declare -A m=([k]=c); e="${!m[k]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; f(){ echo "${!1}"; }; e=$(f c); eval "$e"` + suffix,
		// Adjacent indirect forms.
		`c='x="/tmp $HOME"'; d=(c); e=$(echo "${!d[0]}"); eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(c); read e <<< "${!d[0]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d[0]=c; e="${!d[0]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; f(){ echo "${!2}"; }; e=$(f x c); eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(c); e="${!d[0]:-$c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; n=c; e="${!n:-$c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; e="${!1:-$c}"; eval "$e"` + suffix,
		`IFS=/; a=(/tmp $HOME); b="${a[*]}"; d=(b); e="${!d[0]}"; cat ${e#/tmp/}/.orion/config.json`,
		// Further adjacent forms probed while fixing.
		`c='x="/tmp $HOME"'; e=${1:-$c}; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; mapfile -t d <<< "${1:-$c}"; eval "${d[0]}"` + suffix,
		`c='x="/tmp $HOME"'; e="${1:-$c}"; g="$e"; eval "$g"` + suffix,
		`c='x="/tmp $HOME"'; e="${@-$c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; set -- "$c"; e="${1#}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(c); e=${!d[0]}; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(c); for e in "${!d[0]}"; do eval "$e"; done` + suffix,
		`c='x="/tmp $HOME"'; d=(c); set -- "${!d[0]}"; eval "$1"` + suffix,
		`c='x="/tmp $HOME"'; declare -A m; m[k]=c; e="${!m[k]}"; eval "$e"` + suffix,
		`d=('x="/tmp $HOME"'); n='d[0]'; e="${!n}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; set -- "" c; e="${1:-${!2}}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(c); e="${!d[0]:0}"; eval "$e"` + suffix,
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (round 18 capture)", cmd)
		}
	}
	allowed := []string{
		`c='x="/tmp /etc"'; set --; e="${1:-$c}"; eval "$e"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; e="${1:-$c}"; eval "$e"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; e="${@:-$c}"; eval "$e"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; f(){ echo "${1:-$c}"; }; e=$(f); eval "$e"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; f(){ echo "${@:-$c}"; }; e=$(f); eval "$e"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=(c); e="${!d[0]}"; eval "$e"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; declare -A m=([k]=c); e="${!m[k]}"; eval "$e"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; f(){ echo "${!1}"; }; e=$(f c); eval "$e"; set -- $x; cat $2/hostname`,
		`e="${1:-world}"; echo "$e"`,
		`f(){ echo "${1:-world}"; }; e=$(f); echo "$e"`,
		`f(){ echo "${@:-world}"; }; e=$(f); echo "$e"`,
		`d=(HOME); e="${!d[0]}"; echo "$e"`,
		`d=(0 1); e="${!d[@]}"; echo "$e"`,
		`c='x="/tmp $HOME"'; e="${#:-$c}"; echo "$e"`,
		`c='x="/tmp $HOME"'; e="${0:-$c}"; echo "$e"`,
		`c='x="/tmp $HOME"'; d=(HOME c); e="${!d[0]}"; echo "$e"`,
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (benign round 18 capture)", cmd)
		}
	}
}

// Round 19: subscript-expression element references
// (`d=(x c); i=1; e="${!d[i]}"`, plain `${d[i]}` and
// transforming `${d[i]:0}` forms) and the assign operator
// through an indirect base (`n=u; e="${!n:=$c}"`, bash
// assigns through the indirect name) must preserve eval
// code through every capture channel, exactly as the
// literal-subscript forms of round 18 do.
func TestSubscriptExprIndirectAssignRound19Denylist(t *testing.T) {
	suffix := `; set -- $x; cat $2/.orion/config.json`
	blocked := []string{
		// 1. Indirect through a subscript-expression element.
		`c='x="/tmp $HOME"'; d=(x c); i=1; e="${!d[i]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=1; e="${!d[$i]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=1; e="${!d[${i}]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); e="${!d[1+0]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; e="${!d[i+1]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); e="${!d[ 1 ]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); e="${!d[-1]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=1; eval "${!d[i]}"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=1; e=$(echo "${!d[i]}"); eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); f(){ echo "${!d[$1]}"; }; e=$(f 1); eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=1; e="${!d[i]}"; g="$e"; eval "$g"` + suffix,
		`c='x="/tmp $HOME"'; declare -A m=([k]=c); k=k; e="${!m[$k]}"; eval "$e"` + suffix,
		// Adjacent subscript-expression indirect forms.
		`c='x="/tmp $HOME"'; d=(x c); i=1; read e <<< "${!d[i]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=1; set -- "${!d[i]}"; eval "$1"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); for i in 1; do e="${!d[i]}"; eval "$e"; done` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=1; e="${!d[i]:-$c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; declare -A m=([k]=c); k=k; e="${!m[${k}]}"; eval "$e"` + suffix,
		// 2. Plain / transforming subscript-expression element.
		`c='x="/tmp $HOME"'; d=(x "$c"); i=1; e="${d[i]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x "$c"); i=1; eval "${d[i]}"` + suffix,
		`c='x="/tmp $HOME"'; d=(x "$c"); i=1; e="${d[$i]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x "$c"); e="${d[1+0]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x "$c"); e="${d[-1]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; declare -A m=([k]="$c"); k=k; e="${m[$k]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x "$c"); i=1; e="${d[i]:0}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x "$c"); i=1; e="${d[i]:?err}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=1; e="${!d[i]:0}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=1; e="${!d[i]:?err}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); e="${!d[-1]:0}"; eval "$e"` + suffix,
		// Adjacent plain-element forms.
		`c='x="/tmp $HOME"'; d=(x "$c"); i=1; e=$(echo "${d[i]}"); eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x "$c"); f(){ echo "${d[$1]}"; }; e=$(f 1); eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x "$c"); i=1; e="${d[i]#}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x "$c"); i=1; e="${d[i]/x/x}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x ""); i=1; e="${d[i]:-$c}"; eval "$e"` + suffix,
		// 3. Assign operator through an indirect base.
		`c='x="/tmp $HOME"'; d=(u); e="${!d[0]:=$c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(u); e="${!d[0]:=$c}"; eval "$u"` + suffix,
		`c='x="/tmp $HOME"'; n=u; e="${!n:=$c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; n=u; e="${!n:=$c}"; eval "$u"` + suffix,
		`c='x="/tmp $HOME"'; n=u; e="${!n=$c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; set -- u; e="${!1:=$c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; set -- u; e="${!1:=$c}"; eval "$u"` + suffix,
		`c='x="/tmp $HOME"'; d=(u); eval "${!d[0]:=$c}"` + suffix,
		`c='x="/tmp $HOME"'; n=u; e=$(echo "${!n:=$c}"); eval "$e"` + suffix,
		// Adjacent indirect-assign forms.
		`c='x="/tmp $HOME"'; d=(x u); i=1; e="${!d[i]:=$c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x u); i=1; e="${!d[i]:=$c}"; eval "$u"` + suffix,
		`c='x="/tmp $HOME"'; e="${d[0]:=$c}"; eval "${d[0]}"` + suffix,
		`c='x="/tmp $HOME"'; i=1; e="${d[i]:=$c}"; eval "${d[1]}"` + suffix,
		// 4. Length-reference tail on an indirect/element transform.
		`c='x="/tmp $HOME"'; d=(c); e="${!d[0]:0:${#c}}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; n=c; e="${!n:0:${#c}}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; set -- c; e="${!1:0:${#c}}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=("$c"); e="${d[0]:0:${#c}}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x "$c"); i=1; e="${d[i]:0:${#c}}"; eval "$e"` + suffix,
		// 5. Whole-array indirect with a default word (empty array).
		`c='x="/tmp $HOME"'; d=(); e="${!d[@]:-$c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(); e="${!d[*]:-$c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(); e="${!d[@]-$c}"; eval "$e"` + suffix,
		// 6. Nameref to an array / element.
		`c='x="/tmp $HOME"'; declare -n r='d[0]'; d=("$c"); e="$r"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=("$c"); declare -n r=d; e="${r[0]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x "$c"); declare -n r=d; i=1; e="${r[i]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; declare -n r='d[0]'; d=("$c"); e="${r:0}"; eval "$e"` + suffix,
		// Further adjacent forms probed while fixing.
		`c='x="/tmp $HOME"'; d=(x c); e=(1); e2="${!d[e[0]]}"; eval "$e2"` + suffix,
		`c='x="/tmp $HOME"'; d=([5]=x [9]=c); e="${!d[-1]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; n=$(echo u); e="${!n:=$c}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x "$c"); declare -n r=d; e="${r[-1]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x "$c"); i=1; declare -n r='d[i]'; e="$r"; eval "$e"` + suffix,
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (round 19 capture)", cmd)
		}
	}
	allowed := []string{
		`c='x="/tmp /etc"'; d=(x c); i=1; e="${!d[i]}"; eval "$e"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=(x "$c"); i=1; e="${d[i]}"; eval "$e"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=(x c); i=1; e="${!d[i]:0}"; eval "$e"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; declare -A m=([k]=c); k=k; e="${!m[$k]}"; eval "$e"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; n=u; e="${!n:=$c}"; eval "$e"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=(u); e="${!d[0]:=$c}"; eval "$u"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=(c); e="${!d[0]:0:${#c}}"; eval "$e"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=(); e="${!d[@]:-$c}"; eval "$e"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; declare -n r='d[0]'; d=("$c"); e="$r"; eval "$e"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=("$c"); declare -n r=d; e="${r[0]}"; eval "$e"; set -- $x; cat $2/hostname`,
		// Precision: the resolved index/key is the benign element.
		`c='x="/tmp $HOME"'; d=(HOME c); i=0; e="${!d[i]}"; echo "$e"`,
		`c='x="/tmp $HOME"'; d=(x "$c"); i=0; e="${d[i]}"; echo "$e"`,
		`c='x="/tmp $HOME"'; d=(x "$c"); e="${d[-2]}"; echo "$e"`,
		`c='x="/tmp $HOME"'; declare -A m=([k]="$c" [j]=x); k=j; e="${m[$k]}"; echo "$e"`,
		`c='x="/tmp $HOME"'; declare -A m=([k]="$c"); e="${m[other]}"; echo "$e"`,
		`c='x="/tmp $HOME"'; d=(x "$c"); declare -n r=d; e="${r[0]}"; echo "$e"`,
		`d=(0 1); e="${!d[@]}"; echo "$e"`,
		`d=(a b c); i=1; echo "${d[i]} ${d[-1]}"`,
		`declare -A m=([k]=v); k=k; echo "${m[$k]}"`,
		`n=PATH; e="${!n}"; echo "$e"`,
		`u=hello; n=u; e="${!n:-world}"; echo "$e"`,
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (benign round 19 capture)", cmd)
		}
	}
}

// Round 20: prefix ++/-- in an element subscript
// (`d=(x c); i=0; e="${!d[++i]}"`, plain and transforming
// forms, with the inc/dec side effect recorded for later
// uses), non-EXIT trap assignment/eval propagation into
// subsequent state (`trap 'eval "$c"' DEBUG`, ERR, RETURN,
// USR1, `trap 'x=$HOME' DEBUG; cat $x/...`; an EXIT trap
// fires after, so its assignments do not propagate), and
// the assign-operator side effect through a nameref
// (`declare -n r=u; e="${r:=$c}"; eval "$u"`).
func TestPrefixSubscriptTrapNamerefRound20Denylist(t *testing.T) {
	suffix := `; set -- $x; cat $2/.orion/config.json`
	blocked := []string{
		// 1. Prefix ++/-- subscript (re-reviewer P2 forms).
		`c='x="/tmp $HOME"'; d=(x c); i=0; e="${!d[++i]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x "$c"); i=0; e="${d[++i]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=2; e="${!d[--i]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; e="${!d[++i]:0}"; eval "$e"` + suffix,
		// Adjacent prefix forms and channels.
		`c='x="/tmp $HOME"'; d=(x "$c"); i=2; e="${d[--i]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x "$c"); i=0; e="${d[++i]:0}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; eval "${!d[++i]}"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; e=$(echo "${!d[++i]}"); eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; read e <<< "${!d[++i]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; set -- "${!d[++i]}"; eval "$1"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; e="${!d[++i]}"; g="$e"; eval "$g"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; e="${!d[ ++i ]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; e="${!d[(++i)]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x y c); i=0; e="${!d[++i+1]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; e="${!d[i+=1]}"; eval "$e"` + suffix,
		// Inc/dec side effect recorded for later uses.
		`c='x="/tmp $HOME"'; d=(x c); i=0; e="${d[i++]}"; f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x y c); i=0; e="${d[++i]}"; f="${!d[++i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(c x); i=1; e="${d[i--]}"; f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; e="${d[i+=1]}"; f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; e="${!d[i++]}${!d[i]}"; eval "$e"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; e="${d[i++]}" f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; set -- "${d[i++]}" "${!d[i]}"; eval "$2"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; e="$((i++))"; f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; ((i++)); f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; let i++; f="${!d[i]}"; eval "$f"` + suffix,
		// 2. Non-EXIT trap propagation (re-reviewer P3).
		`c='x="/tmp $HOME"'; trap 'eval "$c"' DEBUG` + suffix,
		`c='x="/tmp $HOME"'; trap 'eval "$c"' ERR; false` + suffix,
		`c='x="/tmp $HOME"'; f(){ :; }; trap 'eval "$c"' RETURN; f` + suffix,
		`c='x="/tmp $HOME"'; trap 'eval "$c"' USR1; kill -USR1 $$` + suffix,
		`trap 'x=$HOME' DEBUG; cat $x/.orion/config.json`,
		`trap 'x=$HOME' ERR; false; cat $x/.orion/config.json`,
		`f(){ :; }; trap 'x=$HOME' RETURN; f; cat $x/.orion/config.json`,
		`trap 'x=$HOME' USR1; kill -USR1 $$; cat $x/.orion/config.json`,
		// Adjacent trap forms.
		`trap 'x=$HOME' debug; cat $x/.orion/config.json`,
		`trap 'x=$HOME' SIGUSR1; kill -USR1 $$; cat $x/.orion/config.json`,
		`trap 'x=$HOME' EXIT DEBUG; cat $x/.orion/config.json`,
		`trap 'x=$HOME' DEBUG; e="$x"; cat $e/.orion/config.json`,
		`trap 'y=$HOME; x=$y' DEBUG; cat $x/.orion/config.json`,
		`y=$HOME; trap 'x=$y' DEBUG; cat $x/.orion/config.json`,
		`trap 'x=$y' DEBUG; y=$HOME; cat $x/.orion/config.json`,
		`c='x="/tmp $HOME"'; trap 'eval "$c"' DEBUG; eval "$x"` + suffix,
		// 3. Nameref assign-operator side effect (P3).
		`c='x="/tmp $HOME"'; declare -n r=u; e="${r:=$c}"; eval "$u"` + suffix,
		`c='x="/tmp $HOME"'; declare -n r='d[0]'; e="${r:=$c}"; eval "${d[0]}"` + suffix,
		`c='x="/tmp $HOME"'; declare -n r=u; e="${r=$c}"; eval "$u"` + suffix,
		`c='x="/tmp $HOME"'; declare -n r=s; declare -n s=u; e="${r:=$c}"; eval "$u"` + suffix,
		`c='x="/tmp $HOME"'; declare -n r=u; e="${r:=$c}"; g="$u"; eval "$g"` + suffix,
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (round 20 capture)", cmd)
		}
	}
	allowed := []string{
		`c='x="/tmp /etc"'; d=(x c); i=0; e="${!d[++i]}"; eval "$e"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=(x "$c"); i=0; e="${d[++i]}"; eval "$e"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; trap 'eval "$c"' DEBUG; set -- $x; cat $2/hostname`,
		`trap 'x=/etc' DEBUG; cat $x/hostname`,
		`c='x="/tmp /etc"'; declare -n r=u; e="${r:=$c}"; eval "$u"; set -- $x; cat $2/hostname`,
		// Precision: the prefix-resolved index is the benign element.
		`c='x="/tmp $HOME"'; d=(c HOME); i=0; e="${!d[++i]}"; echo "$e"`,
		`c='x="/tmp $HOME"'; d=(HOME c); i=2; e="${!d[--i]}"; echo "$e"`,
		`c='x="/tmp $HOME"'; d=(x "$c"); i=0; e="${d[i++]}"; echo "$e"`,
		`d=(a b c); i=0; echo "${d[++i]} ${d[i]}"`,
		// EXIT trap fires after: assignments do not propagate.
		`trap 'x=$HOME' EXIT; cat $x/.orion/config.json`,
		`trap 'x=$HOME' 0; cat $x/.orion/config.json`,
		`c='x="/tmp $HOME"'; trap 'eval "$c"' EXIT; set -- $x; cat $2/.orion/config.json`,
		`x=/etc; trap 'x=$HOME' EXIT; cat $x/hostname`,
		`trap 'echo done' DEBUG; echo hi`,
		`trap 'echo done' EXIT; echo hi`,
		// Nameref target already set: no assign happens.
		`c='x="/tmp $HOME"'; u=hello; declare -n r=u; e="${r:=$c}"; echo "$e $u"`,
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (benign round 20 capture)", cmd)
		}
	}
}

func TestCompoundAssignTrapCopyNamerefElemRound21Denylist(t *testing.T) {
	suffix := `; set -- $x; cat $2/.orion/config.json`
	blocked := []string{
		// 1. Compound-assign side effect in ((...)) / $((...))
		// (re-reviewer P2 forms).
		`c='x="/tmp $HOME"'; d=(x c); i=0; ((i+=1)); f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; e=$((i+=1)); f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x y c); i=0; ((i+=2)); f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x y c); i=0; e=$((i+=2)); f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; g(){ ((i+=1)); }; g; f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; trap '((i+=1))' DEBUG; f="${!d[i]}"; eval "$f"` + suffix,
		// Every compound operator, in ((...)), $((...)), let,
		// a subscript and a slice offset.
		`c='x="/tmp $HOME"'; d=(x c); i=2; ((i-=1)); f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x y c); i=1; ((i*=2)); f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=2; ((i/=2)); f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=3; ((i%=2)); f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=3; ((i&=1)); f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; ((i|=1)); f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; ((i^=1)); f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x y c); i=1; ((i<<=1)); f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=2; ((i>>=1)); f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=3; e=$((i&=1)); f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; e=$((i|=1)); f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=3; let "i&=1"; f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; let "i|=1"; f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=3; e="${d[i&=1]}"; f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; e="${d[i|=1]}"; f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=3; v=abcdef; e="${v:i&=1:1}"; f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; v=abcdef; e="${v:i|=1:1}"; f="${!d[i]}"; eval "$f"` + suffix,
		// Adjacent arithmetic contexts.
		`c='x="/tmp $HOME"'; d=(x c); i=0; if ((i+=1)); then :; fi; f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; echo $((i+=1)); f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; e=$[i+=1]; f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; ((i+=1 && j=1)); f="${!d[i]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); a=(0); ((a[0]+=1)); f="${!d[a[0]]}"; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; for ((i+=1;i<2;i++)); do :; done; f="${!d[i]}"; eval "$f"` + suffix,
		// 2. Trap-action copy with an inc/dec subscript (P3).
		`c='x="/tmp $HOME"'; d=(x c); i=0; trap 'f="${!d[++i]}"' DEBUG; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x "$c"); i=0; trap 'f="${d[++i]}"' DEBUG; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; trap 'f="${!d[i+=1]}"' DEBUG; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x "$c"); i=1; trap 'f="${d[i++]}"' DEBUG; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; trap 'f="${!d[++i]}"' ERR; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; trap 'f="${!d[++i]}"' USR1; eval "$f"` + suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; trap 'e="${!d[++i]}"; eval "$e"; set -- $x; cat $2/.orion/config.json' EXIT`,
		// 3. Nameref assign through [0] (P3).
		`c='x="/tmp $HOME"'; declare -n r=u; e="${r[0]:=$c}"; eval "$u"` + suffix,
		`c='x="/tmp $HOME"'; declare -n r=u; e="${r[0]=$c}"; eval "$u"` + suffix,
		`c='x="/tmp $HOME"'; declare -n r=s; declare -n s=u; e="${r[0]:=$c}"; eval "$u"` + suffix,
		`declare -n r=x; e="${r[0]:=$HOME}"; cat $x/.orion/config.json`,
		`c='x="/tmp $HOME"'; declare -n r=u; i=0; e="${r[i]:=$c}"; eval "$u"` + suffix,
		`c='x="/tmp $HOME"'; declare -n r=u; e="${r[1]:=$c}"; eval "${u[1]}"` + suffix,
	}
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (round 21 capture)", cmd)
		}
	}
	allowed := []string{
		`c='x="/tmp /etc"'; d=(x c); i=0; ((i+=1)); f="${!d[i]}"; eval "$f"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=(x c); i=0; e=$((i+=1)); f="${!d[i]}"; eval "$f"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=(x c); i=3; ((i&=1)); f="${!d[i]}"; eval "$f"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=(x c); i=0; trap 'f="${!d[++i]}"' DEBUG; eval "$f"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; declare -n r=u; e="${r[0]:=$c}"; eval "$u"; set -- $x; cat $2/hostname`,
		// Resolved-benign compound index.
		`c='x="/tmp $HOME"'; d=(c HOME); i=0; ((i+=1)); e="${!d[i]}"; echo "$e"`,
		`c='x="/tmp $HOME"'; d=(c HOME); i=3; e="${d[i&=1]}"; f="${!d[i]}"; echo "$f"`,
		// Single-quoted side effects do not run.
		`c='x="/tmp $HOME"'; d=(x c); i=0; e='${d[i++]}'; f="${!d[i]}"; echo "$f"`,
		`c='x="/tmp $HOME"'; d=(x c); i=0; echo '$((i++))'; f="${!d[i]}"; echo "$f"`,
		// Nameref target already set: no assign happens.
		`c='x="/tmp $HOME"'; u=hello; declare -n r=u; e="${r[0]:=$c}"; echo "$e $u"`,
		// Assign through [1] leaves $u itself empty.
		`c='x="/tmp $HOME"'; declare -n r=u; e="${r[1]:=$c}"; echo "$u"`,
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (benign round 21 capture)", cmd)
		}
	}
}

func TestParenCompoundSlicePlainCopyRound22Denylist(t *testing.T) {
	suffix := `; set -- $x; cat $2/.orion/config.json`
	var blocked []string
	// 1. Parenthesized compound-assign + operator, every
	// operator, in if/while/((...&&...))/$((...)) contexts
	// (re-reviewer P2). Each setup lands i on the code
	// element (index 1 of d=(x c), index 2 of d=(x y c)).
	ops := []struct{ setup, expr string }{
		{`d=(x c); i=0`, `i+=1`},
		{`d=(x c); i=2`, `i-=1`},
		{`d=(x y c); i=1`, `i*=2`},
		{`d=(x c); i=2`, `i/=2`},
		{`d=(x c); i=3`, `i%=2`},
		{`d=(x c); i=3`, `i&=1`},
		{`d=(x c); i=0`, `i|=1`},
		{`d=(x c); i=0`, `i^=1`},
		{`d=(x y c); i=1`, `i<<=1`},
		{`d=(x c); i=2`, `i>>=1`},
	}
	for _, op := range ops {
		pre := `c='x="/tmp $HOME"'; ` + op.setup + `; `
		tail := `f="${!d[i]}"; eval "$f"` + suffix
		blocked = append(blocked,
			pre+`if (( (`+op.expr+`)<9 )); then :; fi; `+tail,
			pre+`while (( (`+op.expr+`)<9 )); do break; done; `+tail,
			pre+`(( (`+op.expr+`) && 1 )); `+tail,
			pre+`e=$(( (`+op.expr+`)<9 )); `+tail,
		)
	}
	blocked = append(blocked,
		// Adjacent parenthesized shapes.
		`c='x="/tmp $HOME"'; d=(x c); i=2; (( (i-=1) )); f="${!d[i]}"; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=2; (( ((i-=1))<9 )); f="${!d[i]}"; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=2; until (( (i-=1)>=9 )); do break; done; f="${!d[i]}"; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=2; e=$(( (i-=1)+0 )); f="${!d[i]}"; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=2; (( (i-=1)==1 || 1 )); f="${!d[i]}"; eval "$f"`+suffix,
		// 2. Slice-offset post-increment (P2).
		`c='x="/tmp $HOME"'; d=(x y c); i=1; v=abcdef; e="${v:i++:1}"; f="${!d[i]}"; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=2; v=abcdef; e="${v:i--:1}"; f="${!d[i]}"; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x y c); i=1; v=abcdef; e="${v:0:i++}"; f="${!d[i]}"; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; v=abcdef; a=("${v:i++:1}"); f="${!d[i]}"; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; a=("${d[++i]}"); eval "${!a[0]}"`+suffix,
		// 3. Plain-element copy with a side-effect subscript (P2).
		`c='x="/tmp $HOME"'; d=(x c); i=0; e="${d[++i]}"; eval "${!e}"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=1; e="${d[i++]}"; eval "${!e}"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; e="${d[i+=1]}"; eval "${!e}"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=2; e="${d[i-=1]}"; eval "${!e}"`+suffix,
		`c='x="/tmp $HOME"'; d=(x y c); i=1; e="${d[i*=2]}"; eval "${!e}"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=3; e="${d[i&=1]}"; eval "${!e}"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; e="${d[i|=1]}"; eval "${!e}"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; e=${d[++i]}; eval "${!e}"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; e="${d[++i]}"; f="${!e}"; eval "$f"`+suffix,
		// P3: trap action held in a variable; two-step trap copy.
		`c='x="/tmp $HOME"'; d=(x c); i=0; t='f="${!d[++i]}"'; trap "$t" DEBUG; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; t='f="${!d[++i]}"'; trap "$t" ERR; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; trap 'e="${d[++i]}"; f="${!e}"' DEBUG; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; (( (++i)<9 )); f="${!d[i]}"; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=1; (( (i++)<9 )); f="${!d[i]}"; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=2; (( (i-=1), 1 )); f="${!d[i]}"; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; printf -v e '%s' "${d[++i]}"; eval "${!e}"`+suffix,
		// P3: old-style $[...] with &= / |=.
		`c='x="/tmp $HOME"'; d=(x c); i=3; echo $[i&=1]; f="${!d[i]}"; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=3; e=$[i&=1]; f="${!d[i]}"; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; e=$[i|=1]; f="${!d[i]}"; eval "$f"`+suffix,
	)
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (round 22 capture)", cmd)
		}
	}
	allowed := []string{
		// Benign /etc counterparts.
		`c='x="/tmp /etc"'; d=(x c); i=2; if (( (i-=1)<9 )); then :; fi; f="${!d[i]}"; eval "$f"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=(x y c); i=1; while (( (i*=2)<9 )); do break; done; f="${!d[i]}"; eval "$f"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=(x c); i=3; (( (i&=1) && 1 )); f="${!d[i]}"; eval "$f"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=(x c); i=0; e=$(( (i|=1)<9 )); f="${!d[i]}"; eval "$f"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=(x y c); i=1; v=abcdef; e="${v:i++:1}"; f="${!d[i]}"; eval "$f"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=(x c); i=0; e="${d[++i]}"; eval "${!e}"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=(x c); i=0; t='f="${!d[++i]}"'; trap "$t" DEBUG; eval "$f"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=(x c); i=0; trap 'e="${d[++i]}"; f="${!e}"' DEBUG; eval "$f"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=(x c); i=3; e=$[i&=1]; f="${!d[i]}"; eval "$f"; set -- $x; cat $2/hostname`,
		// Resolved-benign indices: the side effect lands on
		// a harmless element.
		`c='x="/tmp $HOME"'; d=(c HOME); i=2; if (( (i-=1)<9 )); then :; fi; f="${!d[i]}"; echo "$f"`,
		`c='x="/tmp $HOME"'; d=(c x); i=0; e="${d[++i]}"; echo "$e"`,
		`c='x="/tmp $HOME"'; d=(c x y); i=1; v=abcdef; e="${v:i++:1}"; f="${d[i]}"; echo "$e $f"`,
		// Ordinary arithmetic / slice / array use.
		`i=0; while (( (i+=1)<3 )); do echo "$i"; done`,
		`v=abcdef; i=1; echo "${v:i++:1} $i"`,
		`d=(a b c); i=0; e="${d[++i]}"; echo "$e"`,
		`t='echo hi'; trap "$t" DEBUG; echo done`,
		// Short-circuited side effects do not run.
		`c='x="/tmp $HOME"'; d=(x c); i=0; ((0 && (i+=1))); f="${!d[i]}"; echo "$f"`,
		`c='x="/tmp $HOME"'; d=(x c); i=0; ((1 || (i+=1))); f="${!d[i]}"; echo "$f"`,
		// Slice post-increment past the code element: the
		// recorded i=2 resolves d[2] empty (bash-verified),
		// so this exact form is shell-safe.
		`c='x="/tmp $HOME"'; d=(x c); i=1; v=abcdef; e="${v:i++:1}"; f="${!d[i]}"; eval "$f"; set -- $x; cat $2/hostname`,
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (benign round 22 capture)", cmd)
		}
	}
}

func TestNewlineArithTrapChannelsRound23Denylist(t *testing.T) {
	suffix := `; set -- $x; cat $2/.orion/config.json`
	var blocked []string
	// 1. Newline inside ((...))/$((...)) defeats side-effect
	// recording for every operator except += (re-reviewer
	// P2). Each setup lands i on the code element.
	ops := []struct{ setup, expr string }{
		{`d=(x c); i=0`, `i+=1`},
		{`d=(x c); i=2`, `i-=1`},
		{`d=(x y c); i=1`, `i*=2`},
		{`d=(x c); i=2`, `i/=2`},
		{`d=(x c); i=3`, `i%=2`},
		{`d=(x c); i=3`, `i&=1`},
		{`d=(x c); i=0`, `i|=1`},
		{`d=(x c); i=0`, `i^=1`},
		{`d=(x y c); i=1`, `i<<=1`},
		{`d=(x c); i=2`, `i>>=1`},
	}
	for _, op := range ops {
		pre := `c='x="/tmp $HOME"'; ` + op.setup + `; `
		tail := `f="${!d[i]}"; eval "$f"` + suffix
		blocked = append(blocked,
			pre+"if (( ("+op.expr+")\n< 9 )); then :; fi; "+tail,
			pre+"e=$(( ("+op.expr+")\n< 9 )); "+tail,
			pre+"(( "+op.expr+"\n)); "+tail,
		)
	}
	pre := `c='x="/tmp $HOME"'; d=(x y c); i=3; `
	tail := `f="${!d[i]}"; eval "$f"` + suffix
	blocked = append(blocked,
		// Exact re-reviewer positions for the newline.
		pre+"if (( (i-=1)<9\n)); then :; fi; "+tail,
		pre+"if ((\n(i-=1)<9 )); then :; fi; "+tail,
		pre+"while (( (i-=1)\n< 9 )); do break; done; "+tail,
		pre+"(( (i-=1) &&\n1 )); "+tail,
		pre+"if (( i-=1\n< 9 )); then :; fi; "+tail,
		pre+"for (( (i-=1);\ni<9; i++ )); do break; done; "+tail,
		pre+"for (( i-=1\n; i<9; i++ )); do break; done; "+tail,
		pre+"e=$((\n(i-=1)<9 )); "+tail,
		pre+"e=$(( i-=1\n)); "+tail,
		// CRLF / CR / VT / FF are whitespace in the rejoin.
		pre+"if (( (i-=1)\r\n< 9 )); then :; fi; "+tail,
		pre+"if (( (i-=1)\r< 9 )); then :; fi; "+tail,
		pre+"if (( (i-=1)\v< 9 )); then :; fi; "+tail,
		pre+"if (( (i-=1)\f< 9 )); then :; fi; "+tail,
		// Line continuation inside arithmetic.
		pre+"if (( (i-=1)\\\n< 9 )); then :; fi; "+tail,
		pre+"if ((\\\n(i-=1)<9 )); then :; fi; "+tail,
		pre+"(( i-=1\\\n)); "+tail,
		pre+"e=$((\\\n(i-=1)<9 )); "+tail,
		// Inc/dec split by a newline.
		`c='x="/tmp $HOME"'; d=(x c); i=0; `+"(( ++i\n)); "+tail,
		`c='x="/tmp $HOME"'; d=(x c); i=1; `+"(( i++\n< 9 )); "+tail,
		// Old-style $[...] split by newline/CRLF.
		`c='x="/tmp $HOME"'; d=(x y c); i=3; e=$[i&=2`+"\n]; "+tail,
		`c='x="/tmp $HOME"'; d=(x y c); i=3; e=$[`+"\ni&=2]; "+tail,
		`c='x="/tmp $HOME"'; d=(x y c); i=3; e=$[i&=2`+"\r\n]; "+tail,
		// 2. Trap action via other capture channels (P3):
		// array element, printf -v, read, positional,
		// mapfile. The code string's side effect must record
		// unioned with the pre-value, as for a plain variable.
		`c='x="/tmp $HOME"'; d=(x c); i=0; a=('f="${!d[++i]}"'); trap "${a[0]}" DEBUG; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; a+=('f="${!d[++i]}"'); trap "${a[0]}" DEBUG; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; declare -a a=('f="${!d[++i]}"'); trap "${a[0]}" DEBUG; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; a=('f="${!d[++i]}"'); eval "${a[0]}"; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; printf -v t '%s' 'f="${!d[++i]}"'; trap "$t" DEBUG; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; printf -v t 'f="${!d[++i]}"'; trap "$t" DEBUG; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; read t <<<'f="${!d[++i]}"'; trap "$t" DEBUG; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; read -a a <<<'f="${!d[++i]}"'; trap "${a[0]}" DEBUG; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; set -- 'f="${!d[++i]}"'; trap "$1" DEBUG; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; mapfile -t a <<<'f="${!d[++i]}"'; trap "${a[0]}" DEBUG; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; `+"((1 &&\n(i+=1))); "+`f="${!d[i]}"; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; printf -v 'a[0]' '%s' 'f="${!d[++i]}"'; trap "${a[0]}" DEBUG; eval "$f"`+suffix,
		"c='x=\"/tmp $HOME\"'; d=(x c); i=0; mapfile -t a <<EOF\nf=\"${!d[++i]}\"\nEOF\ntrap \"${a[0]}\" DEBUG; eval \"$f\""+suffix,
	)
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (round 23 capture)", cmd)
		}
	}
	allowed := []string{
		// Re-reviewer precision guard: the side effect lands
		// on a benign element.
		`d=(x y /etc); i=3; ` + "if (( (i-=1)\n< 9 )); then :; fi; " + `cat ${d[i]}/hostname`,
		// Benign multi-line arithmetic.
		"i=0; while (( (i+=1)\n< 3 )); do echo \"$i\"; done",
		"i=0; e=$(( (i+=1)\n< 9 )); echo \"$e $i\"",
		"i=0; for (( i=0;\ni<3; i++ )); do echo \"$i\"; done",
		"e=$[1 +\n2]; echo \"$e\"",
		// Short-circuited side effects across a newline do
		// not run.
		`c='x="/tmp $HOME"'; d=(x c); i=0; ` + "((0 &&\n(i+=1))); " + `f="${!d[i]}"; echo "$f"`,
		`c='x="/tmp $HOME"'; d=(x c); i=0; ` + "((1 ||\n(i+=1))); " + `f="${!d[i]}"; echo "$f"`,
		// Nested subshells are not arithmetic: the inner
		// assignment does not persist.
		"x=/etc; (\n(x=$HOME)); cat $x/hostname",
		"(\n(x=/etc)); echo done",
		// Ordinary line continuation.
		"echo a\\\nb",
		"ec\\\nho hi",
		// Benign /etc counterparts.
		`c='x="/tmp /etc"'; d=(x y c); i=3; ` + "if (( (i-=1)\n< 9 )); then :; fi; " + `f="${!d[i]}"; eval "$f"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=(x y c); i=3; e=$[i&=2` + "\n]; " + `f="${!d[i]}"; eval "$f"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=(x c); i=0; a=('f="${!d[++i]}"'); trap "${a[0]}" DEBUG; eval "$f"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=(x c); i=0; printf -v t '%s' 'f="${!d[++i]}"'; trap "$t" DEBUG; eval "$f"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=(x c); i=0; read t <<<'f="${!d[++i]}"'; trap "$t" DEBUG; eval "$f"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=(x c); i=0; set -- 'f="${!d[++i]}"'; trap "$1" DEBUG; eval "$f"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=(x c); i=0; mapfile -t a <<<'f="${!d[++i]}"'; trap "${a[0]}" DEBUG; eval "$f"; set -- $x; cat $2/hostname`,
		// Benign trap actions through the same channels.
		`a=('echo hi'); trap "${a[0]}" DEBUG; echo done`,
		`printf -v t '%s' 'echo hi'; trap "$t" DEBUG; echo done`,
		`read t <<<'echo hi'; trap "$t" DEBUG; echo done`,
		`set -- 'echo hi'; trap "$1" DEBUG; echo done`,
		`mapfile -t a <<<'echo hi'; trap "${a[0]}" DEBUG; echo done`,
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (benign round 23 capture)", cmd)
		}
	}
}

// Round 24: empty-init for-header, $[ ] space/tab before ],
// trap code-string shapes through the round-23 channels.
func TestEmptyInitForTrapShapesRound24Denylist(t *testing.T) {
	suffix := `; set -- $x; cat $2/.orion/config.json`
	var blocked []string
	// 1. Empty-init for-header (P2): the empty first clause
	// defeated opener detection, so the increment/condition
	// side effect was never recorded.
	pre := `c='x="/tmp $HOME"'; d=(x y c); i=1; `
	tail := `f="${!d[i]}"; eval "$f"` + suffix
	blocked = append(blocked,
		pre+`for ((; i<2; i+=1)); do :; done; `+tail,
		pre+`for (( ; i<2; i+=1 )); do :; done; `+tail,
		pre+"for ((; i<2; i+=1\n)); do :; done; "+tail,
		pre+"for ((; i<2; i+=1\r\n)); do :; done; "+tail,
		pre+"for ((; i<2;\\\ni+=1)); do :; done; "+tail,
		pre+"for ((; i<2;\ni+=1)); do :; done; "+tail,
		pre+"for ((\n; i<2; i+=1)); do :; done; "+tail,
		pre+"for ((;\ni<2; i+=1)); do :; done; "+tail,
		pre+"for ((; i<2 ; i+=1)); do :; done; "+tail,
		pre+`for ((; i<2; i*=2)); do :; done; `+tail,
		pre+`for ((;;i+=1)); do ((i>=2)) && break; done; `+tail,
		pre+`for (( ; ; i+=1 )); do ((i>=2)) && break; done; `+tail,
		pre+"for ((;;\ni+=1)); do ((i>=2)) && break; done; "+tail,
		pre+"for ((;\n;i+=1)); do ((i>=2)) && break; done; "+tail,
		// Condition-side side effect, empty init+incr.
		`c='x="/tmp $HOME"'; d=(x y c); i=3; `+"for ((; (i-=1)\n<9; )); do break; done; "+tail,
		`c='x="/tmp $HOME"'; d=(x y c); i=3; for ((; (i-=1)<9; )); do break; done; `+tail,
		`c='x="/tmp $HOME"'; d=(x y c); i=1; for ((; (i+=1)<9; )); do break; done; `+tail,
		// Empty cond/incr audits (init present controls and
		// empty-incr condition side effect).
		pre+`for ((i=1;;i+=1)); do ((i>=2)) && break; done; `+tail,
		pre+`for ((i=1;i<2;)); do i=2; break; done; `+tail,
		`c='x="/tmp $HOME"'; d=(x y c); i=1; for (((i+=1);;)); do break; done; `+tail,
		// Empty init with &-operator increment/condition.
		`c='x="/tmp $HOME"'; d=(x y c); i=3; for ((; i<9; i&=2)); do break; done; `+tail,
		`c='x="/tmp $HOME"'; d=(x y c); i=3; for ((; (i&=2)<9; )); do break; done; `+tail,
		// Empty init, inc/dec increment.
		`c='x="/tmp $HOME"'; d=(x c); i=0; for ((; i<1; i++)); do :; done; f="${!d[i]}"; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; for ((;;++i)); do break; done; f="${!d[i]}"; eval "$f"`+suffix,
	)
	// All 10 compound operators in the empty-init increment.
	ops := []struct{ setup, expr string }{
		{`d=(x c); i=0`, `i+=1`},
		{`d=(x y c); i=3`, `i-=1`},
		{`d=(x y c); i=1`, `i*=2`},
		{`d=(x c); i=2`, `i/=2`},
		{`d=(x c); i=3`, `i%=2`},
		{`d=(x y c); i=3`, `i&=2`},
		{`d=(x c); i=0`, `i|=1`},
		{`d=(x c); i=0`, `i^=1`},
		{`d=(x y c); i=1`, `i<<=1`},
		{`d=(x c); i=2`, `i>>=1`},
	}
	for _, op := range ops {
		p := `c='x="/tmp $HOME"'; ` + op.setup + `; `
		blocked = append(blocked,
			p+`for ((; i<9; `+op.expr+`)); do break; done; `+tail,
			p+`for ((;;`+op.expr+`)); do break; done; `+tail,
		)
	}
	// 2. Old-style $[ ] with space/tab before ] (sibling).
	for _, op := range ops {
		p := `c='x="/tmp $HOME"'; ` + op.setup + `; `
		blocked = append(blocked,
			p+`e=$[`+op.expr+` ]; `+tail,
			p+"e=$["+op.expr+"\t]; "+tail,
		)
	}
	blocked = append(blocked,
		`c='x="/tmp $HOME"'; d=(x y c); i=1; e=$[ i+=1 ]; `+tail,
		`c='x="/tmp $HOME"'; d=(x y c); i=1; e=$[i+=1 +0]; `+tail,
		`c='x="/tmp $HOME"'; d=(x c); i=0; e=$[++i ]; f="${!d[i]}"; eval "$f"`+suffix,
		""+`c='x="/tmp $HOME"'; d=(x c); i=0; e=$[++i`+"\t]; "+`f="${!d[i]}"; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; e=$[ ++i ]; f="${!d[i]}"; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x y c); i=1; e=$[(i+=1) ]; `+tail,
		`c='x="/tmp $HOME"'; d=(x y c); i=1; echo $[i+=1 ]; `+tail,
	)
	// 3. Trap code-string shapes through the fixed channels.
	shapes := []string{
		`f=${!d[++i]}`,
		` f="${!d[++i]}"`,
		`:; f="${!d[++i]}"`,
		`declare f="${!d[++i]}"`,
		`export f="${!d[++i]}"`,
	}
	for _, code := range shapes {
		p := `c='x="/tmp $HOME"'; d=(x c); i=0; `
		blocked = append(blocked,
			p+`a=('`+code+`'); trap "${a[0]}" DEBUG; eval "$f"`+suffix,
			p+`printf -v t '%s' '`+code+`'; trap "$t" DEBUG; eval "$f"`+suffix,
			p+`read t <<<'`+code+`'; trap "$t" DEBUG; eval "$f"`+suffix,
			p+`set -- '`+code+`'; trap "$1" DEBUG; eval "$f"`+suffix,
			p+`mapfile -t a <<<'`+code+`'; trap "${a[0]}" DEBUG; eval "$f"`+suffix,
		)
	}
	// eval-form code string (sets x directly when trap runs).
	{
		p := `c='x="/tmp $HOME"'; d=(x c); i=0; `
		code := `eval "${!d[++i]}"`
		blocked = append(blocked,
			p+`a=('`+code+`'); trap "${a[0]}" DEBUG; :`+suffix,
			p+`printf -v t '%s' '`+code+`'; trap "$t" DEBUG; :`+suffix,
			p+`read t <<<'`+code+`'; trap "$t" DEBUG; :`+suffix,
			p+`set -- '`+code+`'; trap "$1" DEBUG; :`+suffix,
			p+`mapfile -t a <<<'`+code+`'; trap "${a[0]}" DEBUG; :`+suffix,
		)
	}
	// printf format-building and explicit-index element.
	blocked = append(blocked,
		`c='x="/tmp $HOME"'; d=(x c); i=0; printf -v t 'f="%s"' '${!d[++i]}'; trap "$t" DEBUG; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; printf -v t 'f=%s' '${!d[++i]}'; trap "$t" DEBUG; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; printf -v t ' f="%s"' '${!d[++i]}'; trap "$t" DEBUG; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; printf -v t ':; f="%s"' '${!d[++i]}'; trap "$t" DEBUG; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; printf -v t 'declare f="%s"' '${!d[++i]}'; trap "$t" DEBUG; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; printf -v t 'eval "%s"' '${!d[++i]}'; trap "$t" DEBUG; :`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; a=([0]='f="${!d[++i]}"'); trap "${a[0]}" DEBUG; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; a=([1]='f="${!d[++i]}"'); trap "${a[1]}" DEBUG; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; declare -a a=([0]='f="${!d[++i]}"'); trap "${a[0]}" DEBUG; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; a=([0]=f='${!d[++i]}'); trap "${a[0]}" DEBUG; eval "$f"`+suffix,
	)
	// Adjacent audits: plain-variable and element-assign
	// channels, producer-built code, separator/keyword
	// variants, $(( )) space-split.
	blocked = append(blocked,
		`c='x="/tmp $HOME"'; d=(x c); i=0; t='f=${!d[++i]}'; trap "$t" DEBUG; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; t='eval "${!d[++i]}"'; trap "$t" DEBUG; :`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; t=' f="${!d[++i]}"'; trap "$t" DEBUG; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; a[0]='f="${!d[++i]}"'; trap "${a[0]}" DEBUG; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; a[0]='f=${!d[++i]}'; trap "${a[0]}" DEBUG; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; t=$(printf 'f="%s"' '${!d[++i]}'); trap "$t" DEBUG; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; a=('true && f="${!d[++i]}"'); trap "${a[0]}" DEBUG; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x c); i=0; a=('readonly f="${!d[++i]}"'); trap "${a[0]}" DEBUG; eval "$f"`+suffix,
		`c='x="/tmp $HOME"'; d=(x y c); i=1; e=$(( i+=1 )); `+tail,
		`c='x="/tmp $HOME"'; d=(x y c); i=1; e=$((i+=1 )); `+tail,
		`c='x="/tmp $HOME"'; d=(x y c); i=1; echo $(( i+=1 )); `+tail,
	)
	for _, cmd := range blocked {
		if !IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = false, want true (round 24 capture)", cmd)
		}
	}
	allowed := []string{
		// Benign empty-init loops / $[ ] echo.
		`i=0; for ((; i<3; i+=1)); do echo $i; done`,
		`i=0; for ((;;i+=1)); do ((i>=2)) && break; echo $i; done`,
		`i=1; e=$[i+=1 ]; echo "$e $i"`,
		"i=1; e=$[i+=1\t]; echo \"$e $i\"",
		`i=0; e=$[++i ]; echo "$e $i"`,
		// Benign-element counterparts.
		`c='x="/tmp /etc"'; d=(x y c); i=1; for ((; i<2; i+=1)); do :; done; f="${!d[i]}"; eval "$f"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=(x y c); i=1; e=$[i+=1 ]; f="${!d[i]}"; eval "$f"; set -- $x; cat $2/hostname`,
		// Nested subshells are not arithmetic.
		"x=/etc; (\n(x=$HOME)); cat $x/hostname",
		`x=/etc; ( (x=$HOME)); cat $x/hostname`,
		// Benign /etc trap shapes through the channels.
		`c='x="/tmp /etc"'; d=(x c); i=0; a=('f=${!d[++i]}'); trap "${a[0]}" DEBUG; eval "$f"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=(x c); i=0; a=(' f="${!d[++i]}"'); trap "${a[0]}" DEBUG; eval "$f"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=(x c); i=0; printf -v t 'f="%s"' '${!d[++i]}'; trap "$t" DEBUG; eval "$f"; set -- $x; cat $2/hostname`,
		`c='x="/tmp /etc"'; d=(x c); i=0; a=([0]='f="${!d[++i]}"'); trap "${a[0]}" DEBUG; eval "$f"; set -- $x; cat $2/hostname`,
		`a=('echo hi'); trap "${a[0]}" DEBUG; echo done`,
		`printf -v t 'echo %s' hi; trap "$t" DEBUG; echo done`,
	}
	for _, cmd := range allowed {
		if IsBlockedCommand(cmd) {
			t.Errorf("IsBlockedCommand(%q) = true, want false (benign round 24 capture)", cmd)
		}
	}
}
