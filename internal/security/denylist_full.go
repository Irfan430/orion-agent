package security

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// P0-5 (r215): full access = main user. In full mode the shell
// denylist no longer hard-blocks ordinary-but-dangerous commands
// (ssh, systemctl, recursive rm of a subdir, redirect into
// ~/.ssh, sh, dd to a file, ...): they lift out of the checker
// and the permission gate asks for a fresh owner tap every time
// (critical actions still ask; never always-allow). Only the
// named catastrophic exceptions below stay hard-blocked in full:
//
//  1. fork bombs / recursive spawn loops (blockedForkBombShape);
//  2. recursive rm aimed at /, /*, ~, $HOME, a system root or
//     its /* glob, the home directory itself, or
//     --no-preserve-root;
//  3. disk wipe: mkfs*, wipefs, blkdiscard, fdisk/sfdisk/
//     cfdisk/sgdisk/parted, and dd/shred/wipe/truncate/redirect/
//     tee/cp/interpreter-write aimed at a block device;
//  4. fail-closed bounds that cannot prove non-catastrophic
//     (empty, >64KiB, subst/eval/trap depth and overflow,
//     cwd-overflow relative operands, unresolvable write /
//     recursive-rm / dd targets, union-overflow command words).
//
// Default, zero and bogus modes are unchanged: every leg below
// is reached only when ctx.accessMode is explicitly full, and
// Normalize fails closed to default. The gate, not this package,
// owns the approval; a child gate never carries full mode, so
// children keep the default hard block (no approval surface).

// full reports whether ctx is full access (catastrophic-only
// denylist). Nil ctx is default.
func (c *checkCtx) full() bool {
	return c != nil && c.accessMode.Full()
}

// blockDevicePrefixes are /dev name prefixes for block devices
// whose overwrite is disk wipe. Pseudo-devices (null, zero,
// tty, pts/, shm/, ...) are deliberately absent.
var blockDevicePrefixes = []string{
	"sd", "hd", "vd", "xvd", "nvme", "mmcblk", "loop", "ram",
	"dm-", "mapper/", "disk/", "md", "nbd", "zram", "sr",
	"rdisk", "ada", "da",
}

// isBlockDevicePath reports whether p literally names a block
// device (/dev/sda, /dev/nvme0n1p2, /dev/mapper/vg-lv, ...).
func isBlockDevicePath(p string) bool {
	if !strings.HasPrefix(p, "/dev/") {
		return false
	}
	rest := strings.TrimPrefix(p, "/dev/")
	for _, prefix := range blockDevicePrefixes {
		if strings.HasPrefix(rest, prefix) {
			return true
		}
	}
	return false
}

// catastrophicDeviceAbs is the full-mode write-target predicate:
// the absolute path, or any symlink resolution of it, is a
// block device. Everything else (system paths, sensitive dirs)
// lifts to approval-gated in full, matching file_write.
func catastrophicDeviceAbs(abs string, ctx *checkCtx) bool {
	if isBlockDevicePath(abs) {
		return true
	}
	for _, resolved := range resolveSymlinksAll(abs, ctx) {
		if isBlockDevicePath(resolved) {
			return true
		}
	}
	return false
}

// isCatastrophicPathText reports whether the literal operand
// spelling names a catastrophic recursive-delete target: /,
// /*, ~, $HOME, a system root itself or its /* glob, or a
// home directory itself (/home/<user>, /home/<user>/*).
func isCatastrophicPathText(p string) bool {
	switch p {
	case "/", "/*", "~", "~/", "~/*",
		"$HOME", "${HOME}", "$HOME/", "${HOME}/",
		"$HOME/*", "${HOME}/*":
		return true
	}
	for _, root := range systemRoots {
		if p == root || p == root+"/" || p == root+"/*" {
			return true
		}
	}
	if strings.HasPrefix(p, "/home/") {
		rest := strings.TrimPrefix(p, "/home/")
		rest = strings.TrimSuffix(rest, "/*")
		rest = strings.TrimSuffix(rest, "/")
		if rest != "" && !strings.Contains(rest, "/") {
			return true
		}
	}
	return false
}

// isCatastrophicAbs is isCatastrophicPathText for a resolved
// absolute path (relative operands, cd targets, symlink hops):
// /, a system root, a home directory itself, the owner's home,
// or a /* glob of any of those.
func isCatastrophicAbs(abs string, ctx *checkCtx) bool {
	if strings.HasSuffix(abs, "/*") && isCatastrophicAbs(strings.TrimSuffix(abs, "/*"), ctx) {
		return true
	}
	clean := filepath.Clean(abs)
	if clean == "/" || isCatastrophicPathText(clean) {
		return true
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if clean == filepath.Clean(home) {
			return true
		}
	}
	for _, resolved := range resolveSymlinksAll(clean, ctx) {
		if resolved != clean && isCatastrophicAbs(resolved, nil) {
			return true
		}
	}
	return false
}

// catastrophicPathTarget reports whether a recursive-delete /
// find-delete operand is catastrophic after brace, variable,
// tilde, cwd and symlink resolution — mirroring
// destructiveTarget's expansion, with the catastrophic
// predicate. An operand the checker cannot resolve (unknown
// variable, unknown cwd, overflow) stays blocked: it cannot be
// proven non-catastrophic (named bound, exception 4).
func catastrophicPathTarget(target string, vars map[string][]string, ctx *checkCtx) bool {
	if ctx == nil {
		ctx = newCheckCtx()
	}
	if isCatastrophicPathText(target) {
		return true
	}
	if ctx.cwdOverflow && uncertainRelativeOperand(target, vars, false, false) {
		return true
	}
	variants := expandBraces(target)
	if variants == nil {
		variants = braceToGlobs(target)
		if variants == nil {
			return true
		}
	}
	for _, v := range variants {
		if isCatastrophicPathText(v) {
			return true
		}
		seen := map[string]bool{}
		for _, cwd := range ctx.cwds {
			for _, pwd := range ctx.pwdValues(vars, cwd) {
				for _, oldpwd := range ctx.oldPwdValuesFor(vars) {
					paths, unknown, failClosed := expandReadPaths(v, vars, cwd, pwd, oldpwd)
					if failClosed {
						return true
					}
					if unknown && len(paths) == 0 {
						return true // cannot prove where it lands
					}
					for _, abs := range paths {
						if seen[abs] {
							continue
						}
						seen[abs] = true
						if hasGlobMeta(abs) {
							if isCatastrophicAbs(abs, ctx) {
								return true
							}
							matches, overflow := globMatches(abs)
							if overflow {
								return true
							}
							for _, m := range matches {
								if isCatastrophicAbs(m, ctx) {
									return true
								}
							}
							continue
						}
						if isCatastrophicAbs(abs, ctx) {
							return true
						}
					}
				}
			}
		}
	}
	return false
}

// catastrophicRmArgs is the full-mode rm leg: only recursive
// rm of a catastrophic target (or --no-preserve-root) stays
// hard-blocked. Recursive rm of a subdir and plain rm of any
// file lift to approval-gated.
func catastrophicRmArgs(args []string, vars map[string][]string, ctx *checkCtx) bool {
	if !destructiveRmArgs(args) {
		return false // not recursive, no --no-preserve-root
	}
	endOfFlags := false
	for _, a := range args {
		if !endOfFlags {
			switch {
			case a == "--":
				endOfFlags = true
				continue
			case a == "--no-preserve-root":
				return true
			case strings.HasPrefix(a, "-") && len(a) > 1:
				continue // a flag, not an operand
			}
		}
		if catastrophicPathTarget(a, vars, ctx) {
			return true
		}
	}
	return false
}

// catastrophicDdArgs is the full-mode dd leg: dd lifts unless
// of= aims at a block device (or cannot be resolved —
// destructiveTarget in full is exactly device-or-unresolvable).
func catastrophicDdArgs(args []string, vars map[string][]string, ctx *checkCtx) bool {
	for _, a := range args {
		if strings.HasPrefix(a, "of=") {
			if destructiveTarget(strings.TrimPrefix(a, "of="), vars, ctx) {
				return true
			}
		}
	}
	return false
}

// catastrophicFileWipeArgs is the full-mode shred/wipe/truncate
// leg: lifts unless an operand is a block device (or
// unresolvable). Size/iteration flag values are skipped.
func catastrophicFileWipeArgs(args []string, vars map[string][]string, ctx *checkCtx) bool {
	endOfFlags := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !endOfFlags {
			switch {
			case a == "--":
				endOfFlags = true
				continue
			case a == "-s" || a == "-n" || a == "--size" || a == "--iterations":
				i++ // flag value, not an operand
				continue
			case strings.HasPrefix(a, "-") && len(a) > 1:
				continue
			}
		}
		if destructiveTarget(a, vars, ctx) {
			return true
		}
	}
	return false
}

// catastrophicShellRes are the named catastrophic patterns in
// interpreter shell-outs, backticks and script scans — the
// full-mode counterpart of interpreterDestructiveShell. The
// plain-shell path does not use these: it re-enters the token
// checker, which resolves wrappers/variables/eval.
var catastrophicShellRes = []*regexp.Regexp{
	// Fork bomb.
	regexp.MustCompile(`:\(\)\s*\{`),
	// Disk-wipe tools at a command position.
	regexp.MustCompile(interpreterCmdPos + `\b(mkfs\w*|wipefs|blkdiscard|fdisk|sfdisk|cfdisk|sgdisk|parted)\b`),
	// dd/shred/wipe/truncate aimed at a block device.
	regexp.MustCompile(interpreterCmdPos + `\b(dd|shred|wipe|truncate)\b[^;&|\n]{0,80}?/dev/(sd|hd|vd|xvd|nvme|mmcblk|loop|ram|dm-|mapper/|disk/|md|nbd|zram|sr)`),
	// Output redirection onto a block device.
	regexp.MustCompile(`>+?\s*/dev/(sd|hd|vd|xvd|nvme|mmcblk|loop|ram|dm-|mapper/|disk/|md|nbd|zram|sr)`),
	// Recursive rm of a catastrophic target, flag before target
	// and target before flag.
	regexp.MustCompile(interpreterCmdPos + `\brm\b[^;&|\n]{0,80}?(?:-[a-zA-Z]*[rR]|--recursive|--no-preserve-root)[^;&|\n]{0,80}?` + catastrophicTargetAlt),
	regexp.MustCompile(interpreterCmdPos + `\brm\b[^;&|\n]{0,80}?` + catastrophicTargetAlt + `[^;&|\n]{0,80}?(?:-[a-zA-Z]*[rR]|--recursive|--no-preserve-root)`),
	// find rooted at a catastrophic path with -delete.
	regexp.MustCompile(interpreterCmdPos + `\bfind\s+` + catastrophicTargetAlt + `[^;&|\n]{0,80}?-delete\b`),
}

// catastrophicTargetAlt matches a catastrophic recursive-delete
// target token (see isCatastrophicPathText) in shell text. The
// trailing boundary keeps ~/workspace and /tmp/build out.
const catastrophicTargetAlt = `(?:\s/(?:\s|$|[;&|)\]\"'])|/\*|\s~(?:/\*)?(?:\s|$|[;&|)\]\"'])|\s\$HOME(?:/\*)?(?:\s|$|[;&|)\]\"'])|\s\$\{HOME\}(?:/\*)?(?:\s|$|[;&|)\]\"'])|\s/(?:etc|usr|bin|sbin|var|opt|home|root|boot|dev|proc|sys|lib|lib64|run|srv)(?:/\*)?(?:\s|$|[;&|)\]\"']))`

// catastrophicShellCommand reports whether shell text spells a
// named catastrophic exception (interpreter sink/backtick and
// script-scan legs in full mode).
func catastrophicShellCommand(s string) bool {
	for _, re := range catastrophicShellRes {
		if re.MatchString(s) {
			return true
		}
	}
	return false
}

// catastrophicDiskBinaries stay hard-blocked in full by name:
// filesystem makers and partition-table tools have no
// approval-gated form in this slice (named exception 3).
var catastrophicDiskBinaries = map[string]bool{
	"wipefs": true, "blkdiscard": true,
	"fdisk": true, "sfdisk": true, "cfdisk": true,
	"sgdisk": true, "parted": true,
}

// shellBinaries are the shell interpreters refused outright in
// default mode and approval-gated in full (with -c code
// re-checked, see blockedSegment).
var shellBinaries = map[string]bool{
	"sh": true, "bash": true, "zsh": true, "dash": true,
	"fish": true, "ksh": true, "csh": true, "tcsh": true,
}

// shellDashCCode extracts the code argument of a shell -c
// invocation (`sh -c 'code'`, glued `sh -c'code'` tokenizes to
// -ccode, clusters like -xc). ok=false when there is no -c: a
// script file or interactive shell, whose contents the checker
// cannot see.
func shellDashCCode(args []string) (string, bool) {
	for i, a := range args {
		if a == "--" {
			return "", false
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 && !strings.HasPrefix(a, "--") {
			for j := 1; j < len(a); j++ {
				if a[j] == 'c' {
					if j+1 < len(a) {
						return a[j+1:], true
					}
					if i+1 < len(args) {
						return args[i+1], true
					}
					return "", true // -c with no code: runtime error, gated
				}
			}
			continue
		}
		return "", false // first non-flag: script file
	}
	return "", false
}
