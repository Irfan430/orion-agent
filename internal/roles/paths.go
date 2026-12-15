// Scope path policy (S6a conditions 1, 2 and 4): ONE canonicalisation
// used by the role loader, the spawn subset check and the child gate,
// so every comparison is segment-aware and symlink-safe.
package roles

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Canonical resolves a path the one way every scope comparison uses:
//
//  1. filepath.Abs — a relative path resolves against base (the child's
//     cwd at spawn; "" means the process cwd);
//  2. filepath.Clean;
//  3. symlink-safe (condition 1): filepath.EvalSymlinks of the path if
//     it exists, else of its nearest existing ancestor with the
//     non-existing tail re-joined — so a symlink inside a scope that
//     points outside it resolves to the outside target and is denied by
//     the segment-aware prefix check.
func Canonical(p, base string) (string, error) {
	if strings.TrimSpace(p) == "" {
		return "", errors.New("empty path")
	}
	if !filepath.IsAbs(p) {
		if base != "" {
			p = filepath.Join(base, p)
		}
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	abs = filepath.Clean(abs)
	resolved, err := resolveExistingPrefix(abs)
	if err != nil {
		return "", err
	}
	return filepath.Clean(resolved), nil
}

// resolveExistingPrefix EvalSymlinks the longest existing prefix of an
// absolute cleaned path and re-joins the rest.
func resolveExistingPrefix(abs string) (string, error) {
	if r, err := filepath.EvalSymlinks(abs); err == nil {
		return r, nil
	}
	// Walk up until an ancestor exists.
	cur := abs
	var tail []string
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			// reached the root: nothing resolvable above it
			return abs, nil
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
		if _, err := os.Lstat(cur); err == nil {
			if r, err := filepath.EvalSymlinks(cur); err == nil {
				parts := append([]string{r}, reverseStrings(tail)...)
				return filepath.Join(parts...), nil
			}
			return abs, nil
		}
	}
}

func reverseStrings(in []string) []string {
	out := make([]string, len(in))
	for i := range in {
		out[i] = in[len(in)-1-i]
	}
	return out
}

// CanonicalScopes canonicalises every entry against base ("" for
// absolute role-file scopes) and rejects the empty/relative ones.
func CanonicalScopes(scopes []string, base string) ([]string, error) {
	out := make([]string, 0, len(scopes))
	seen := map[string]bool{}
	for _, s := range scopes {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if !filepath.IsAbs(s) {
			return nil, fmt.Errorf("write scope %q is not absolute (a policy path is never expanded or relative)", s)
		}
		c, err := Canonical(s, base)
		if err != nil {
			return nil, fmt.Errorf("write scope %q: %w", s, err)
		}
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out, nil
}

// InsideScope reports whether target is inside scope (or equals it),
// segment-aware: "/tmp/work2" is NOT inside "/tmp/work". Both values
// must already be canonical (Canonical / CanonicalScopes).
func InsideScope(target, scope string) bool {
	if target == "" || scope == "" {
		return false
	}
	if target == scope {
		return true
	}
	if scope == string(filepath.Separator) {
		return strings.HasPrefix(target, scope) && len(target) > 1
	}
	return strings.HasPrefix(target, scope+string(filepath.Separator))
}

// scopesOverlapDataDir reports whether a canonical write scope could
// reach the canonical data dir: the scope is inside it, or the scope is
// an ancestor of it (condition 2).
func scopesOverlapDataDir(scope, dataDir string) bool {
	return InsideScope(scope, dataDir) || InsideScope(dataDir, scope)
}

// Subset checks that every canonical scope in inner lies inside some
// scope of outer (condition 4: the spawn scope may only narrow the
// role's scopes, never widen). It returns an error naming the first
// offending entry.
func Subset(inner, outer []string) error {
	for _, in := range inner {
		ok := false
		for _, out := range outer {
			if InsideScope(in, out) {
				ok = true
				break
			}
		}
		if !ok {
			return fmt.Errorf("scope %q is not inside any allowed scope %v (a spawn may only narrow a role's write scopes)", in, outer)
		}
	}
	return nil
}
