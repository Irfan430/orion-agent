// docs_truth_test.go — docs-truth slice A pins (items 1, 4–15;
// item 16's seccomp pin lives in internal/sandbox, items 2–3 are
// slice B, item 17 is fenced). Root cause: hand-copied counts and
// lists in prose drifted from code because nothing failed when
// code moved. Each pin derives the expected truth from a code
// seam — never from the doc it pins — and asserts the doc states
// it, so the next drift fails the suite instead of misleading a
// reader. Written red-first against the pre-fix docs.
package orion_test

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/config"
	"github.com/irfan/orion/internal/cost"
	"github.com/irfan/orion/internal/messaging"
	"github.com/irfan/orion/internal/permissions"
	"github.com/irfan/orion/internal/tools"
)

// --- Slice A pins ---

// docsTruthNorm collapses whitespace runs so a claim split across
// lines ("only the 15 / core tools") is matched as one phrase.
func docsTruthNorm(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func docsTruthDoc(t *testing.T, rel string) string {
	t.Helper()
	return readDoc(t, installTestRepoRoot(t), rel)
}

func docsTruthWant(t *testing.T, doc, text, needle string) {
	t.Helper()
	if !strings.Contains(docsTruthNorm(text), needle) {
		t.Errorf("%s does not state %q", doc, needle)
	}
}

func docsTruthForbid(t *testing.T, doc, text, needle string) {
	t.Helper()
	if strings.Contains(docsTruthNorm(text), needle) {
		t.Errorf("%s still states stale %q", doc, needle)
	}
}

// Item 1 (D1 banner, no exclusion numeral — the numeral enters in
// slice B, pinned, so A cannot go stale when B lands).
func TestDocsTruthGatingNoteBanner(t *testing.T) {
	note := docsTruthDoc(t, filepath.Join("docs", "subagent-gating-note.md"))
	lines := strings.Split(note, "\n")
	if len(lines) > 10 {
		lines = lines[:10]
	}
	head := strings.Join(lines, "\n")
	docsTruthWant(t, "docs/subagent-gating-note.md head", head, "SUPERSEDED")
	docsTruthWant(t, "docs/subagent-gating-note.md head", head, "deny-by-default child gate")
	docsTruthWant(t, "docs/subagent-gating-note.md head", head, "historical")
	docsTruthForbid(t, "docs/subagent-gating-note.md head", head, "children run ungated")
	if regexp.MustCompile(`(?i)\d+\s+(named\s+)?(registry\s+)?exclusions`).MatchString(head) {
		t.Errorf("gating-note banner carries an exclusion numeral; slice A must not (slice B adds it pinned)")
	}
}

// Item 4 (D3: title drops the rc version; counts-pin owns currency).
func TestDocsTruthArchitectureTitle(t *testing.T) {
	arch := docsTruthDoc(t, "ARCHITECTURE.md")
	first := strings.SplitN(arch, "\n", 2)[0]
	if first != "# Orion Architecture" {
		t.Errorf("ARCHITECTURE.md title = %q, want %q (no hand-copied rc version)", first, "# Orion Architecture")
	}
}

// Item 5: core-tool count derived via tools.IsCoreTool over
// permissions.KnownTools().
func TestDocsTruthCoreToolCount(t *testing.T) {
	core := 0
	for _, name := range permissions.KnownTools() {
		if tools.IsCoreTool(name) {
			core++
		}
	}
	if core == 0 {
		t.Fatal("derived core-tool count is 0; seam broken")
	}
	arch := docsTruthDoc(t, "ARCHITECTURE.md")
	docsTruthWant(t, "ARCHITECTURE.md", arch, fmt.Sprintf("%d core tools", core))
	docsTruthForbid(t, "ARCHITECTURE.md", arch, "15 core")
}

// Item 6: both price-version surfaces state cost.TableVersion and
// no other v<date> version.
func TestDocsTruthPriceVersion(t *testing.T) {
	version := regexp.MustCompile(`v20\d\d-\d\d-\d\d`)
	for _, rel := range []string{"ARCHITECTURE.md", "SECURITY.md"} {
		doc := docsTruthDoc(t, rel)
		docsTruthWant(t, rel, doc, "v"+cost.TableVersion)
		for _, found := range version.FindAllString(doc, -1) {
			if found != "v"+cost.TableVersion {
				t.Errorf("%s states price-table version %s, want v%s (cost.TableVersion)", rel, found, cost.TableVersion)
			}
		}
	}
	arch := docsTruthDoc(t, "ARCHITECTURE.md")
	docsTruthWant(t, "ARCHITECTURE.md", arch, "effective "+cost.TableEffective)
}

// Item 7: hooks path matches internal/hooks (<DataDir>/hooks/<Event>/).
func TestDocsTruthHooksPath(t *testing.T) {
	arch := docsTruthDoc(t, "ARCHITECTURE.md")
	docsTruthWant(t, "ARCHITECTURE.md", arch, "<DataDir>/hooks/<Event>/")
	docsTruthForbid(t, "ARCHITECTURE.md", arch, "~/.orion/hooks")
}

// Item 8: menu count and the quick-start name list derived from
// the exported registry with a zero env (handlers never invoked).
func TestDocsTruthMenuCountAndList(t *testing.T) {
	r := messaging.DefaultRegistry(&messaging.CommandEnv{})
	names := make([]string, 0, len(r.BotCommands()))
	for _, c := range r.BotCommands() {
		names = append(names, "/"+c.Name)
	}
	sort.Strings(names)
	found := false
	for _, n := range names {
		if n == "/location" {
			found = true
		}
	}
	if !found {
		t.Fatalf("derived BotCommands %v lacks /location; fixture or registry broken", names)
	}
	for _, rel := range []string{"README.md", filepath.Join("docs", "reference.md"), filepath.Join("docs", "quick-start.md")} {
		doc := docsTruthDoc(t, rel)
		docsTruthWant(t, rel, doc, fmt.Sprintf("%d-command", len(names)))
		docsTruthForbid(t, rel, doc, "22-command")
	}
	quick := docsTruthDoc(t, filepath.Join("docs", "quick-start.md"))
	docsTruthWant(t, "docs/quick-start.md", quick, fmt.Sprintf("offers %d commands", len(names)))
	docsTruthForbid(t, "docs/quick-start.md", quick, "25 commands")
	// The parenthesised list after the count must name exactly the
	// derived set — no missing, extra, or duplicated entry.
	norm := docsTruthNorm(quick)
	start := strings.Index(norm, fmt.Sprintf("offers %d commands (", len(names)))
	if start < 0 {
		t.Fatalf("docs/quick-start.md: menu list not found after the count")
	}
	rest := norm[start:]
	end := strings.Index(rest, ");")
	if end < 0 {
		t.Fatalf("docs/quick-start.md: menu list has no closing \");\"")
	}
	listed := regexp.MustCompile("`(/[a-z0-9_]+)`").FindAllStringSubmatch(rest[:end], -1)
	got := make([]string, 0, len(listed))
	for _, m := range listed {
		got = append(got, m[1])
	}
	sort.Strings(got)
	if strings.Join(got, " ") != strings.Join(names, " ") {
		t.Errorf("docs/quick-start.md menu list = %v, want derived BotCommands %v", got, names)
	}
}

// Item 9 (D8: example equals the derived default; examples get copied).
func TestDocsTruthMaxStepsExample(t *testing.T) {
	doc := docsTruthDoc(t, filepath.Join("docs", "configuration.md"))
	matches := regexp.MustCompile(`"max_steps":\s*(\d+)`).FindAllStringSubmatch(doc, -1)
	if len(matches) == 0 {
		t.Fatal("docs/configuration.md: no max_steps example found")
	}
	for _, m := range matches {
		got, err := strconv.Atoi(m[1])
		if err != nil {
			t.Fatalf("docs/configuration.md max_steps example %q: %v", m[1], err)
		}
		if want := config.Default().MaxSteps; got != want {
			t.Errorf("docs/configuration.md example max_steps = %d, want default %d (config.Default().MaxSteps)", got, want)
		}
	}
}

// Item 10: model-visible budgets derived via tools.CapForTool;
// internal bounds are cited literals (defaultFetchMaxBytes
// internal/tools/web.go:60 = 32 KiB, maxShellOutput
// internal/tools/shell.go:50 = 64 KiB, maxFileRead
// internal/tools/files.go:56 = 1 MiB) because those constants are
// unexported — a change there is a deliberate pin update.
// docs/reference.md's global-ceiling statement is correct and is
// deliberately not pinned here.
func TestDocsTruthSizeCaps(t *testing.T) {
	kib := func(name string) int { return tools.CapForTool(name, 0) / 1024 }
	doc := docsTruthDoc(t, filepath.Join("docs", "configuration.md"))
	for _, name := range []string{"web_fetch", "file_read", "shell_exec"} {
		docsTruthWant(t, "docs/configuration.md", doc, fmt.Sprintf("`%s` %d KiB", name, kib(name)))
	}
	docsTruthWant(t, "docs/configuration.md", doc, "`shell_exec` 64 KiB")
	docsTruthWant(t, "docs/configuration.md", doc, "`file_read` 1 MiB")
	docsTruthForbid(t, "docs/configuration.md", doc, "`web_fetch` 256 KiB")

	caps := docsTruthDoc(t, filepath.Join("internal", "tools", "caps.go"))
	docsTruthForbid(t, "internal/tools/caps.go", caps, "web_fetch 256 KiB")
	docsTruthWant(t, "internal/tools/caps.go", caps, fmt.Sprintf("web_fetch %d KiB", kib("web_fetch")))
	docsTruthForbid(t, "internal/tools/caps.go", caps, "is the default web_fetch already used")
	docsTruthWant(t, "internal/tools/caps.go", caps, "was the default web_fetch")
}

// Item 11 (D4: macOS removed from the platform badge; no macOS
// support claim is made or decided here).
func TestDocsTruthPlatformBadge(t *testing.T) {
	readme := docsTruthDoc(t, "README.md")
	docsTruthForbid(t, "README.md", readme, "macOS")
	docsTruthWant(t, "README.md", readme, `alt="Linux"`)
}

// Item 12 (D5: historical labels verbatim, counts derived).
func TestDocsTruthTokenDocLabels(t *testing.T) {
	core := 0
	for _, name := range permissions.KnownTools() {
		if tools.IsCoreTool(name) {
			core++
		}
	}
	classified := len(permissions.KnownTools())
	for rel, date := range map[string]string{
		filepath.Join("docs", "prompt-cache-discipline.md"):    "2026-12-12",
		filepath.Join("docs", "token-deferral-measurement.md"): "2026-12-11",
	} {
		doc := docsTruthDoc(t, rel)
		lines := strings.Split(doc, "\n")
		if len(lines) > 15 {
			lines = lines[:15]
		}
		head := strings.Join(lines, "\n")
		docsTruthWant(t, rel+" head", head, "Historical measurement ("+date+")")
		docsTruthWant(t, rel+" head", head, "NOT current")
		docsTruthWant(t, rel+" head", head, fmt.Sprintf("Core tools are now %d", core))
		docsTruthWant(t, rel+" head", head, fmt.Sprintf("classified tools %d", classified))
	}
}

// Item 13: quick-start footer wording matches FormatFooter
// (tokens + cache hit only).
func TestDocsTruthFooterWording(t *testing.T) {
	quick := docsTruthDoc(t, filepath.Join("docs", "quick-start.md"))
	docsTruthWant(t, "docs/quick-start.md", quick, "footer shows only tokens + cache hit")
	docsTruthForbid(t, "docs/quick-start.md", quick, "footer (model")
	docsTruthForbid(t, "docs/quick-start.md", quick, "footer names the model")
	docsTruthForbid(t, "docs/quick-start.md", quick, "hide that segment")
}

// Item 14: the SSRF refusal sentence states the
// trusted_egress_cidrs exception next to the claim.
func TestDocsTruthSSRFException(t *testing.T) {
	sec := docsTruthNorm(docsTruthDoc(t, "SECURITY.md"))
	idx := strings.Index(sec, "`web_fetch` refuses non-public targets")
	if idx < 0 {
		t.Fatal("SECURITY.md: SSRF refusal sentence not found")
	}
	window := sec[idx:]
	if len(window) > 600 {
		window = window[:600]
	}
	if !strings.Contains(window, "trusted_egress_cidrs") {
		t.Errorf("SECURITY.md SSRF paragraph omits the trusted_egress_cidrs exception: %.200s", window)
	}
	if !strings.Contains(window, "redirect") {
		t.Errorf("SECURITY.md SSRF paragraph lost the redirect re-check claim: %.200s", window)
	}
}

// Item 15 (D10: README gains the section every pointer names).
// Both wording forms are matched; the \\? is load-bearing because
// raw Go/sh source carries \" escapes.
func TestDocsTruthSandboxHeading(t *testing.T) {
	pointer := regexp.MustCompile(`(?i)see (\\?"Sandbox \(shell_exec\)\\?" in README\.md|README\.md \\?"Sandbox \(shell_exec\)\\?")`)
	total := 0
	for _, rel := range []string{
		filepath.Join("internal", "config", "config.go"),
		filepath.Join("cmd", "oriond", "main.go"),
		"install.sh",
		filepath.Join("internal", "mcp", "sandbox.go"),
		filepath.Join("internal", "tools", "shell.go"),
	} {
		total += len(pointer.FindAllString(docsTruthDoc(t, rel), -1))
	}
	if total == 0 {
		t.Fatal("no item-15 pointers found; pattern or pointer files changed — update the pin, do not drop it")
	}
	t.Logf("item-15 pointers found: %d", total)
	readme := docsTruthDoc(t, "README.md")
	if !regexp.MustCompile(`(?m)^## Sandbox \(shell_exec\)$`).MatchString(readme) {
		t.Errorf("README.md lacks the exact heading %q that %d pointers name", "## Sandbox (shell_exec)", total)
	}
	docsTruthWant(t, "README.md", readme, "SECURITY.md")
	docsTruthWant(t, "README.md", readme, "docs/security.md")
}
