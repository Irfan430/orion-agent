package tools

import (
	"context"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/sandbox"
)

// TestEgressS6FallbackAndDisabledWordingNamesEgress (contract
// M5/M3, D10, seam S4): the establishment-fallback result warning
// and the per-run sandbox-disabled log name egress/script with
// the heuristic label, not only "without sandbox isolation".
// Tool descriptions that claim safety carry the same qualifier.
func TestEgressS6FallbackAndDisabledWordingNamesEgress(t *testing.T) {
	tool := &shellExecTool{sandboxCfg: sandbox.Config{Enabled: true, Root: "/proc/orion-sandbox-test", AllowUnsandboxedFallback: true}}
	out, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{"command": "echo fallback-hi"}))
	if err != nil {
		t.Fatalf("Execute fallback: %v", err)
	}
	for _, want := range []string{"[warning: sandbox", "egress/script", "heuristic", "not containment"} {
		if !strings.Contains(out, want) {
			t.Errorf("fallback warning does not mention %q:\n%s", want, out)
		}
	}

	buf := captureLog(t)
	off := &shellExecTool{}
	if _, err := off.Execute(context.Background(), mustJSON(t, map[string]any{"command": "echo off-hi"})); err != nil {
		t.Fatalf("Execute disabled: %v", err)
	}
	for _, want := range []string{"sandbox disabled", "egress/script", "heuristic", "not containment"} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("per-run disabled log does not mention %q: %q", want, buf.String())
		}
	}

	if d := (&shellExecTool{}).Description(); !strings.Contains(d, "fresh approval") || !strings.Contains(d, "heuristic") {
		t.Errorf("shell_exec Description lacks fresh-approval/heuristic qualifier: %q", d)
	}
	if d := (&fileWriteTool{}).Description(); !strings.Contains(d, "default access mode") {
		t.Errorf("file_write Description lacks access-mode qualifier: %q", d)
	}
}
