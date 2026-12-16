package tools

// Egress slice 4 (contract r61 D5): the filesystem identity
// resolver. The gate (permissions) must not grow FS/cwd knowledge,
// so the tools layer — which owns sandbox config — resolves each
// detected script form to its bound identity at gate time (card
// shows path/hash/verdict, approval binds them) and the shell
// exec seam re-resolves and compares before spawn. Approve-X-
// run-Y, blind approval of an unresolvable script, and script-
// carried blocked/metadata payloads are refused, never carded.
// This is friction + disclosure, labelled heuristic, not
// containment: unbound forms (module, remote code, stdin,
// make includes, go package) are labelled as such on the card.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/irfan/orion/internal/accessmode"
	"github.com/irfan/orion/internal/permissions"
	"github.com/irfan/orion/internal/sandbox"
	"github.com/irfan/orion/internal/security"
)

// maxScriptScanBytes caps the text scan (D5): over it the form is
// identity-only fresh approval labelled `oversize unscanned`,
// hash still bound. Hashing itself is streamed, uncapped.
const maxScriptScanBytes = 1 << 20

type scriptResolver struct {
	cfg  sandbox.Config
	mode accessmode.Mode
}

// NewEgressIdentityResolver builds the gate identity resolver for
// the given sandbox posture. Wired in app.newPermissionGate so
// every entrypoint (Telegram, CLI --yes) binds the same identity.
func NewEgressIdentityResolver(cfg sandbox.Config, mode accessmode.Mode) permissions.IdentityResolver {
	r := scriptResolver{cfg: cfg, mode: mode}
	return func(tool, argsJSON string, forms []security.EgressForm) (permissions.EgressIdentity, error) {
		cmd := ""
		var raw map[string]json.RawMessage
		if err := json.Unmarshal([]byte(argsJSON), &raw); err == nil {
			_ = json.Unmarshal(raw["command"], &cmd)
		}
		return r.resolve(tool, cmd, forms)
	}
}

func refusal(source, format string, args ...any) error {
	return &permissions.IdentityRefusal{Source: source, Msg: fmt.Sprintf(format, args...)}
}

// resolve maps detected forms + the command's script forms to the
// bound identity. A refusal error denies with no card.
func (r scriptResolver) resolve(tool, cmd string, forms []security.EgressForm) (permissions.EgressIdentity, error) {
	scriptForms := security.ScriptForms(cmd)
	var scripts []permissions.BoundScript
	for _, f := range scriptForms {
		entries, err := r.resolveForm(f)
		if err != nil {
			return permissions.EgressIdentity{}, err
		}
		scripts = append(scripts, entries...)
	}
	dests := permissions.DestinationEntries(forms)
	var entries []string
	entries = append(entries, dests...)
	for _, s := range scripts {
		entries = append(entries, renderBoundScript(s))
	}
	if len(entries) == 0 {
		// Detected but formless (unparseable args): name the
		// uncertainty, never a guessed destination (slice 2).
		entries = append(entries, "unparseable shell call (destination unknown)")
	}
	line := "shell network: "
	if len(dests) == 0 && len(scripts) > 0 {
		line = "shell script: "
	}
	if extra := len(entries) - 8; extra > 0 {
		line += fmt.Sprintf("+%d more; ", extra)
		entries = entries[:8]
	}
	line += strings.Join(entries, ", ")
	return permissions.EgressIdentity{
		State:   permissions.EgressIdentityBound,
		Tool:    tool,
		Line:    line,
		Forms:   forms,
		Scripts: scripts,
	}, nil
}

// renderBoundScript renders one identity entry: hash and verdict
// before path display (D6 amend2), so elision can only cut
// display, never the identity.
func renderBoundScript(s permissions.BoundScript) string {
	if !s.Bound {
		if s.Path != "" {
			return fmt.Sprintf("%s %s %s", s.Label, s.Verdict, permissions.PathDisplay(s.Path))
		}
		return fmt.Sprintf("%s %s", s.Label, s.Verdict)
	}
	out := fmt.Sprintf("%s sha256:%s %s", s.Label, s.Hash[:16], s.Verdict)
	if strings.Contains(s.Verdict, "unscanned") {
		out += fmt.Sprintf(" %dB", s.Size)
	}
	if s.Path != "" {
		out += " " + permissions.PathDisplay(s.Path)
	}
	return out
}

// baseDir is the resolution base matching the FS view the shell
// will use: sandboxed commands run in /work (host <root>/work);
// unsandboxed inherit the process cwd (shell.go sets no Dir).
func (r scriptResolver) baseDir() (string, error) {
	if r.cfg.Enabled {
		root := r.cfg.Resolve("").Root
		if root == "" {
			return "", refusal("identity-unresolved", "script identity unresolvable: sandbox root unknown; cannot approve blind")
		}
		return filepath.Join(root, "work"), nil
	}
	wd, err := os.Getwd()
	if err != nil {
		return "", refusal("identity-unresolved", "script identity unresolvable: working directory unknown; cannot approve blind")
	}
	return wd, nil
}

// resolvePath maps one operand under one possible cwd to a host
// path. Sandboxed absolute paths outside /work have no host
// mapping the resolver can name: refuse (contract D5 table).
func (r scriptResolver) resolvePath(base, cwd, operand string) (string, error) {
	if operand == "" || strings.ContainsAny(operand, "$`*?[") {
		return "", refusal("identity-unresolved", "script identity unresolvable: operand is not a literal path; cannot approve blind")
	}
	if operand == "~" || strings.HasPrefix(operand, "~/") {
		if r.cfg.Enabled {
			operand = "/work" + strings.TrimPrefix(operand, "~")
		} else if home, err := os.UserHomeDir(); err == nil && home != "" {
			operand = filepath.Join(home, strings.TrimPrefix(operand, "~/"))
		} else {
			return "", refusal("identity-unresolved", "script identity unresolvable: home directory unknown; cannot approve blind")
		}
	}
	if filepath.IsAbs(operand) {
		if r.cfg.Enabled {
			if operand == "/work" || strings.HasPrefix(operand, "/work/") {
				return filepath.Join(base, strings.TrimPrefix(operand, "/work")), nil
			}
			return "", refusal("identity-unresolved", "script identity unresolvable: sandboxed path outside /work cannot be named; cannot approve blind")
		}
		return filepath.Clean(operand), nil
	}
	if cwd == "?" {
		return "", refusal("identity-unresolved", "script identity unresolvable: working directory unknown; cannot approve blind")
	}
	dir := base
	if cwd != "" {
		if filepath.IsAbs(cwd) {
			if r.cfg.Enabled {
				if cwd == "/work" || strings.HasPrefix(cwd, "/work/") {
					dir = filepath.Join(base, strings.TrimPrefix(cwd, "/work"))
				} else {
					return "", refusal("identity-unresolved", "script identity unresolvable: sandboxed cwd outside /work cannot be named; cannot approve blind")
				}
			} else {
				dir = cwd
			}
		} else {
			dir = filepath.Join(base, cwd)
		}
	}
	return filepath.Join(dir, operand), nil
}

// bindFile hashes (streamed) and scans one resolved file.
func (r scriptResolver) bindFile(label, hostPath, kind string, unscanned bool) (permissions.BoundScript, error) {
	canon, err := filepath.EvalSymlinks(hostPath)
	if err != nil {
		return permissions.BoundScript{}, refusal("identity-unresolved", "script identity unresolvable: %s file cannot be resolved; cannot approve blind", label)
	}
	f, err := os.Open(canon)
	if err != nil {
		return permissions.BoundScript{}, refusal("identity-unresolved", "script identity unresolvable: %s file cannot be read; cannot approve blind", label)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return permissions.BoundScript{}, refusal("identity-unresolved", "script identity unresolvable: %s operand is not a regular file; cannot approve blind", label)
	}
	h := sha256.New()
	var scanBuf []byte
	buf := make([]byte, 64*1024)
	var size int64
	for {
		n, rerr := f.Read(buf)
		if n > 0 {
			size += int64(n)
			h.Write(buf[:n])
			if len(scanBuf) < maxScriptScanBytes {
				take := maxScriptScanBytes - len(scanBuf)
				if take > n {
					take = n
				}
				scanBuf = append(scanBuf, buf[:take]...)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return permissions.BoundScript{}, refusal("identity-unresolved", "script identity unresolvable: %s file cannot be read; cannot approve blind", label)
		}
	}
	entry := permissions.BoundScript{
		Label: label,
		Path:  canon,
		Hash:  hex.EncodeToString(h.Sum(nil)),
		Size:  size,
		Bound: true,
	}
	switch {
	case unscanned:
		entry.Verdict = "unscanned binary"
	case size > maxScriptScanBytes:
		entry.Verdict = "oversize unscanned"
	default:
		verdict, err := r.scanVerdict(label, string(scanBuf), kind)
		if err != nil {
			return permissions.BoundScript{}, err
		}
		entry.Verdict = verdict
	}
	return entry, nil
}

// scanVerdict applies the D5 scan: blocked payload and metadata
// literal refuse (script-scan); egress/loopback disclose.
func (r scriptResolver) scanVerdict(label, code, kind string) (string, error) {
	scan := security.ScanScriptBytes(code, kind, r.mode)
	if scan.Blocked {
		return "", refusal("script-scan", "script scan refused a blocked payload in %s; cannot be approved", label)
	}
	if scan.Metadata {
		return "", refusal("script-scan", "script scan refused a metadata destination in %s; cannot be approved", label)
	}
	switch {
	case scan.Egress && scan.Loopback:
		return "egress markers, loopback literal", nil
	case scan.Egress:
		return "egress markers", nil
	case scan.Loopback:
		return "loopback literal", nil
	default:
		return "clean scan", nil
	}
}

func (r scriptResolver) bindCode(label, code, kind string) (permissions.BoundScript, error) {
	verdict, err := r.scanVerdict(label, code, kind)
	if err != nil {
		return permissions.BoundScript{}, err
	}
	sum := sha256.Sum256([]byte(code))
	return permissions.BoundScript{
		Label: label, Hash: hex.EncodeToString(sum[:]),
		Size: int64(len(code)), Verdict: verdict, Bound: true,
	}, nil
}

// bindOperand binds one file operand under every possible cwd:
// the identity is the whole set, so whichever file the shell
// actually opens was on the card and hash-checked at exec.
func (r scriptResolver) bindOperand(label string, f security.ScriptForm, operand, kind string, unscanned bool) ([]permissions.BoundScript, error) {
	base, err := r.baseDir()
	if err != nil {
		return nil, err
	}
	var out []permissions.BoundScript
	seen := map[string]bool{}
	for _, cwd := range f.Cwds {
		hostPath, err := r.resolvePath(base, cwd, operand)
		if err != nil {
			return nil, err
		}
		entry, err := r.bindFile(label, hostPath, kind, unscanned)
		if err != nil {
			return nil, err
		}
		if seen[entry.Path] {
			continue
		}
		seen[entry.Path] = true
		out = append(out, entry)
	}
	return out, nil
}

func (r scriptResolver) resolveForm(f security.ScriptForm) ([]permissions.BoundScript, error) {
	switch f.Form {
	case security.ScriptFormStdinNetwork:
		return nil, refusal("script-scan", "script code from a network producer cannot be approved: bytes are unknowable at approval time")
	case security.ScriptFormModule:
		verdict := "unbound — resolved via sys.path"
		if f.Operand == "pip" || strings.HasPrefix(f.Operand, "pip.") {
			verdict += " (package install)"
		}
		return []permissions.BoundScript{{Label: f.Binary + " -m " + f.Operand, Verdict: verdict}}, nil
	case security.ScriptFormRemote:
		return []permissions.BoundScript{{Label: f.Binary + " run", Path: f.Operand, Verdict: "remote code unbound"}}, nil
	case security.ScriptFormStdinUnbound:
		return []permissions.BoundScript{{Label: f.Binary + " stdin", Verdict: "stdin unbound"}}, nil
	case security.ScriptFormInline:
		entry, err := r.bindCode("inline "+f.Binary, f.Code, f.Kind)
		return []permissions.BoundScript{entry}, err
	case security.ScriptFormHeredoc:
		entry, err := r.bindCode("heredoc "+f.Binary, f.Code, f.Kind)
		return []permissions.BoundScript{entry}, err
	case security.ScriptFormHerestring:
		entry, err := r.bindCode("herestring "+f.Binary, f.Code, f.Kind)
		return []permissions.BoundScript{entry}, err
	case security.ScriptFormJar:
		return r.bindOperand("java -jar", f, f.Operand, "", true)
	case security.ScriptFormDirect:
		if !strings.Contains(f.Operand, "/") {
			// Bare name: the shell searches PATH, not cwd. Bind
			// the PATH-resolved file or refuse — binding a
			// same-named cwd file would claim a false identity.
			path, err := lookPathFile(f.Operand)
			if err != nil {
				return nil, err
			}
			entry, err := r.bindFile(f.Binary, path, f.Kind, f.Kind == "")
			return []permissions.BoundScript{entry}, err
		}
		return r.bindOperand(f.Binary, f, f.Operand, f.Kind, f.Kind == "")
	case security.ScriptFormStdinFile:
		return r.bindOperand(f.Binary+" stdin", f, f.Operand, f.Kind, false)
	case security.ScriptFormFile:
		label := f.Binary + " script"
		if f.Binary == "source" || f.Binary == "." {
			label = "source"
		}
		return r.bindOperand(label, f, f.Operand, f.Kind, false)
	case security.ScriptFormMake:
		return r.resolveMake(f)
	case security.ScriptFormGoRun:
		var out []permissions.BoundScript
		for _, file := range f.Files {
			entries, err := r.bindOperand("go run", f, file, "go", false)
			if err != nil {
				return nil, err
			}
			out = append(out, entries...)
		}
		mod, err := r.bindGoMod(f)
		if err != nil {
			return nil, err
		}
		return append(out, mod...), nil
	case security.ScriptFormGoPackage:
		for _, cwd := range f.Cwds {
			if cwd == "?" && !filepath.IsAbs(f.Operand) {
				return nil, refusal("identity-unresolved", "script identity unresolvable: working directory unknown; cannot approve blind")
			}
		}
		out := []permissions.BoundScript{{Label: "go run " + f.Operand, Verdict: "package unbound"}}
		mod, err := r.bindGoMod(f)
		if err != nil {
			return nil, err
		}
		return append(out, mod...), nil
	}
	return nil, refusal("identity-unresolved", "script identity unresolvable: unknown script form; cannot approve blind")
}

func (r scriptResolver) resolveMake(f security.ScriptForm) ([]permissions.BoundScript, error) {
	label := "make"
	if f.Target != "" {
		label = "make " + f.Target
	}
	base, err := r.baseDir()
	if err != nil {
		return nil, err
	}
	var out []permissions.BoundScript
	seen := map[string]bool{}
	for _, cwd := range f.Cwds {
		dir := cwd
		if f.Dir != "" {
			if filepath.IsAbs(f.Dir) || dir == "" || dir == "?" {
				dir = f.Dir
				if cwd == "?" && !filepath.IsAbs(f.Dir) {
					dir = "?"
				}
			} else {
				dir = filepath.Join(dir, f.Dir)
			}
		}
		makefile := f.Operand
		if makefile == "" {
			for _, name := range []string{"GNUmakefile", "makefile", "Makefile"} {
				hostPath, err := r.resolvePath(base, dir, name)
				if err != nil {
					return nil, err
				}
				if _, err := os.Stat(hostPath); err == nil {
					makefile = name
					break
				}
			}
			if makefile == "" {
				return nil, refusal("identity-unresolved", "script identity unresolvable: no Makefile found for make; cannot approve blind")
			}
		}
		hostPath, err := r.resolvePath(base, dir, makefile)
		if err != nil {
			return nil, err
		}
		entry, err := r.bindFile(label, hostPath, "make", false)
		if err != nil {
			return nil, err
		}
		entry.Verdict += ", includes unbound"
		if seen[entry.Path] {
			continue
		}
		seen[entry.Path] = true
		out = append(out, entry)
	}
	return out, nil
}

// bindGoMod binds go.mod when present in a possible cwd (D5
// table); absence is not a refusal.
func (r scriptResolver) bindGoMod(f security.ScriptForm) ([]permissions.BoundScript, error) {
	base, err := r.baseDir()
	if err != nil {
		return nil, err
	}
	var out []permissions.BoundScript
	seen := map[string]bool{}
	for _, cwd := range f.Cwds {
		hostPath, err := r.resolvePath(base, cwd, "go.mod")
		if err != nil {
			continue // unknown cwd already refused by the file leg
		}
		if _, err := os.Stat(hostPath); err != nil {
			continue
		}
		entry, err := r.bindFile("go.mod", hostPath, "go", false)
		if err != nil {
			return nil, err
		}
		if seen[entry.Path] {
			continue
		}
		seen[entry.Path] = true
		out = append(out, entry)
	}
	return out, nil
}

// verifyScriptIdentity is the exec seam (D5): re-detect,
// re-resolve, re-scan, and compare against the bound identity in
// ctx. Blocked/metadata/network-stdin refuse even with absent
// identity (denylist class). Absent identity with a clean or
// unresolvable script still runs until slice 5 lands the
// absent-identity deny + child-contained marker (stated residual).
// Returns the bound-hash result line ("" when nothing bound).
func (t *shellExecTool) verifyScriptIdentity(ctx context.Context, cmdStr string) (string, error) {
	scriptForms := security.ScriptForms(cmdStr)
	if len(scriptForms) == 0 {
		return "", nil
	}
	bound, hasBound := permissions.EgressIdentityFrom(ctx)
	r := scriptResolver{cfg: t.sandboxCfg, mode: t.mode}
	id, err := r.resolve("shell_exec", cmdStr, security.DetectEgress(cmdStr).Forms)
	if err != nil {
		var refusalErr *permissions.IdentityRefusal
		if ok := asIdentityRefusal(err, &refusalErr); ok && refusalErr.Source == "script-scan" {
			return "", &ToolError{Tool: t.Name(), Kind: "denied", Err: fmt.Errorf("%s", refusalErr.Msg)}
		}
		if hasBound && bound.State == permissions.EgressIdentityBound {
			return "", &ToolError{Tool: t.Name(), Kind: "denied", Err: fmt.Errorf("script identity changed since approval; re-request approval")}
		}
		return "", nil // absent identity: slice 5 closes this
	}
	if !hasBound || bound.State != permissions.EgressIdentityBound {
		return "", nil // absent/child-contained: scan above already refused blocked forms
	}
	sum := sha256.Sum256([]byte(cmdStr))
	if bound.CommandHash != "" && bound.CommandHash != hex.EncodeToString(sum[:]) {
		return "", &ToolError{Tool: t.Name(), Kind: "denied", Err: fmt.Errorf("script identity does not match this command; re-request approval")}
	}
	if !sameBoundScripts(bound.Scripts, id.Scripts) {
		return "", &ToolError{Tool: t.Name(), Kind: "denied", Err: fmt.Errorf("script identity changed since approval; re-request approval")}
	}
	var parts []string
	for _, s := range id.Scripts {
		if s.Bound {
			parts = append(parts, fmt.Sprintf("%s sha256:%s", s.Label, s.Hash[:16]))
		}
	}
	if len(parts) == 0 {
		return "", nil
	}
	return "script identity: " + strings.Join(parts, ", "), nil
}

func asIdentityRefusal(err error, out **permissions.IdentityRefusal) bool {
	for err != nil {
		if r, ok := err.(*permissions.IdentityRefusal); ok {
			*out = r
			return true
		}
		u, ok := err.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}

// sameBoundScripts compares the whole bound set (label, path,
// hash, bound-ness). Verdict is derived from the bytes, so the
// hash already covers it.
func sameBoundScripts(a, b []permissions.BoundScript) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Label != b[i].Label || a[i].Path != b[i].Path ||
			a[i].Hash != b[i].Hash || a[i].Bound != b[i].Bound {
			return false
		}
	}
	return true
}

// lookPathFile resolves a bare command name through PATH the way
// /bin/sh will, returning the first executable regular file.
func lookPathFile(name string) (string, error) {
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir == "" {
			dir = "."
		}
		candidate := filepath.Join(dir, name)
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() && info.Mode()&0o111 != 0 {
			return candidate, nil
		}
	}
	return "", refusal("identity-unresolved", "script identity unresolvable: bare script name not found on PATH; cannot approve blind")
}
