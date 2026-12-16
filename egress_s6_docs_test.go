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
}
