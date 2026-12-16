package tools

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// Egress slice 3 (r197): D2 absolute re-check at the shell exec
// seam, under the gate — a nil-gate/direct Execute still refuses
// a metadata/loopback destination before spawn. The innocent
// pair runs echo only.
func TestShellExecEgressAbsoluteSeam(t *testing.T) {
	tool := &shellExecTool{}
	for _, cmd := range []string{
		"curl http://169.254.169.254/",
		"curl 127.0.0.1:8791",
	} {
		args, _ := json.Marshal(map[string]string{"command": cmd})
		out, err := tool.Execute(context.Background(), args)
		if err == nil {
			t.Errorf("Execute(%q) = %q, nil error; want absolute denial", cmd, out)
			continue
		}
		if !strings.Contains(err.Error(), "absolute") {
			t.Errorf("Execute(%q) error = %v, want absolute-refusal denial", cmd, err)
		}
	}
	args, _ := json.Marshal(map[string]string{"command": "echo 127.0.0.1"})
	out, err := tool.Execute(context.Background(), args)
	if err != nil || !strings.Contains(out, "127.0.0.1") {
		t.Errorf("innocent echo = %q, %v; want output with literal", out, err)
	}
}
