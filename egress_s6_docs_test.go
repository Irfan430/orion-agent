// egress_s6_docs_test.go — egress slice 6 D10 pins: the docs and
// warning surfaces must describe what slices 1–5 actually landed,
// with the heuristic label everywhere and no containment claim for
// detection. Expected literals come from the egress/script
// contract (D8/D9/D10, §3 matrix, §9 proof), never recomputed from
// the docs. Written red-first against the pre-slice-6 surfaces.
package orion_test

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestEgressS6DocsWording(t *testing.T) {
	sec := docsTruthDoc(t, "SECURITY.md")
	docsTruthWant(t, "SECURITY.md", sec, "## Egress and script execution (heuristic, not containment)")
	for _, want := range []string{
		"friction + disclosure",
		"absolute-refusal",
		"169.254.169.254",
		"metadata.google.internal",
		"fresh approval",
		"always-allow",
		"hash-bound",
		"unbound",
		"trusted_egress_cidrs",
		"(a) /0",
		"(g) multicast",
		"proxy-side resolution is trusted",
		"child shell",
		"desktop-entry",
		"operator-configured",
		"M1",
		"M12",
		"M4b",
		"public curl",
		"fails contained",
		"egress-proof.md",
	} {
		docsTruthWant(t, "SECURITY.md", sec, want)
	}
	docsTruthForbid(t, "SECURITY.md", sec, "detection is containment")
	docsTruthForbid(t, "SECURITY.md", sec, "egress is contained by detection")

	readme := docsTruthDoc(t, "README.md")
	docsTruthWant(t, "README.md", readme, "heuristic")
	docsTruthWant(t, "README.md", readme, "not containment")

	guide := docsTruthDoc(t, filepath.Join("docs", "security.md"))
	docsTruthWant(t, "docs/security.md", guide, "Egress and script execution")
	docsTruthWant(t, "docs/security.md", guide, "heuristic")
	docsTruthWant(t, "docs/security.md", guide, "not containment")

	cfg := docsTruthDoc(t, filepath.Join("docs", "configuration.md"))
	docsTruthWant(t, "docs/configuration.md", cfg, "trusted_egress_cidrs")
	docsTruthWant(t, "docs/configuration.md", cfg, "0.0.0.0/0")
	if !strings.Contains(docsTruthNorm(cfg), "rejected") {
		t.Errorf("docs/configuration.md does not state out-of-bounds trusted CIDRs are rejected")
	}

	cliGate := docsTruthDoc(t, filepath.Join("cmd", "orion", "cli_gate.go"))
	docsTruthWant(t, "cmd/orion/cli_gate.go", cliGate, "absolute-refusal")
	install := docsTruthDoc(t, "install.sh")
	docsTruthWant(t, "install.sh", install, "heuristic")
	docsTruthWant(t, "install.sh", install, "not containment")

	proof := docsTruthDoc(t, filepath.Join("docs", "egress-proof.md"))
	for _, want := range []string{
		"Record posture first",
		"suite-green does not close",
		"no rule persisted",
		"169.254.169.254",
		"hash",
		"launch",
		"trusted",
		"code_exec",
		"Cleanup",
	} {
		docsTruthWant(t, "docs/egress-proof.md", proof, want)
	}

	// Fix-forward r205 (review P2/P3): oversize files are hash-bound
	// with verdict "oversize unscanned" (bindFile Bound:true), never
	// unbound; file_write/file_edit hash claims split (resulting-file
	// vs operand hashes); every --yes help surface in main.go names
	// the absolute-refusal qualifier.
	docsTruthWant(t, "SECURITY.md", sec, "oversize file past the 1 MiB scan cap is still hash-bound")
	docsTruthWant(t, "SECURITY.md", sec, "`oversize unscanned`: the scan is skipped, the identity is bound")
	docsTruthForbid(t, "SECURITY.md", sec, "oversize unscanned files (identity-only")
	docsTruthWant(t, "SECURITY.md", sec, "`file_write` card shows the labelled content hash of the resulting file")
	docsTruthWant(t, "SECURITY.md", sec, "`file_edit` card shows old/new operand hashes, not a resulting-file hash")
	docsTruthForbid(t, "SECURITY.md", sec, "`file_write`/`file_edit` cards show the labelled content hash")

	mainGo := docsTruthDoc(t, filepath.Join("cmd", "orion", "main.go"))
	if n := strings.Count(docsTruthNorm(mainGo), "egress absolute-refusal set still applies"); n != 5 {
		t.Errorf("cmd/orion/main.go --yes help: absolute-refusal qualifier appears %d times, want 5 (usage x2, run, chat, tools exec)", n)
	}

	// Residuals r220 (s6-ff205 re-review P3x2 + secseam F-26 P3-1):
	// reference.md --yes rows (run, tools exec) carry the same
	// absolute-refusal qualifier as the CLI help; the SECURITY
	// CLI-gate paragraph names the absolute set under --yes and no
	// longer calls tools exec ungated (F-26 gate parity); audit
	// wording is scoped to execs reaching the gate (unknown-tool /
	// invalid-JSON return pre-gate, nothing executes); the owner
	// proof prepares a CLI --yes / tools exec leg.
	ref := docsTruthDoc(t, filepath.Join("docs", "reference.md"))
	if n := strings.Count(docsTruthNorm(ref), "denylist and the egress absolute-refusal set still apply"); n != 2 {
		t.Errorf("docs/reference.md --yes rows: absolute-refusal qualifier appears %d times, want 2 (run, tools exec)", n)
	}
	docsTruthForbid(t, "docs/reference.md", ref, "every exec audit-logged")
	docsTruthWant(t, "docs/reference.md", ref, "execs reaching the gate audit-logged")
	docsTruthWant(t, "SECURITY.md", sec, "the denylist, unclassified tools, unattended turns and the egress absolute-refusal set still deny")
	docsTruthForbid(t, "SECURITY.md", sec, "stays ungated")
	docsTruthWant(t, "SECURITY.md", sec, "`orion tools exec` installs the same CLI gate")
	docsTruthForbid(t, "cmd/orion/main.go", mainGo, "Every exec is audit-logged")
	docsTruthWant(t, "cmd/orion/main.go", mainGo, "Every exec that reaches the gate is audit-logged")
	docsTruthWant(t, "docs/egress-proof.md", proof, "CLI `--yes` and `tools exec`")
	docsTruthWant(t, "docs/egress-proof.md", proof, "absolute refusal still applies under `--yes`")
}
