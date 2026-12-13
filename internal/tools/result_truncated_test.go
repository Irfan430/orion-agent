package tools

// ToolResult.Truncated is the typed cap-hit signal for turn-log
// instrumentation (cap_hits): set by the registry when its
// model-visible cap actually cut a success result, never sniffed
// from result text (a file can legitimately contain the truncation
// notice wording).

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestExecuteResultTruncatedFlag(t *testing.T) {
	reg := NewRegistry()
	reg.SetMaxResultBytes(4096)
	if err := reg.Register(hugeTool{payload: strings.Repeat("q", 100000)}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	res, err := reg.ExecuteResult(context.Background(), "calculator", json.RawMessage("{}"))
	if err != nil {
		t.Fatalf("ExecuteResult: %v", err)
	}
	if !res.Truncated {
		t.Errorf("over-cap result Truncated = false, want true (len %d)", len(res.Text))
	}

	reg2 := NewRegistry()
	reg2.SetMaxResultBytes(4096)
	// Notice wording inside content under the cap is not a cap hit.
	if err := reg2.Register(hugeTool{payload: "[truncated: omitted 5 bytes]"}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	res, err = reg2.ExecuteResult(context.Background(), "calculator", json.RawMessage("{}"))
	if err != nil {
		t.Fatalf("ExecuteResult: %v", err)
	}
	if res.Truncated {
		t.Errorf("under-cap result with notice wording Truncated = true, want false")
	}
}

func TestExecuteResultTruncatedFlagExternalTool(t *testing.T) {
	// External-content tools (file_read etc.) are delimiter-wrapped
	// within the cap; the flag must reflect the inner cut, not the
	// wrapper overhead.
	reg := NewRegistry()
	reg.SetMaxResultBytes(4096)
	if err := reg.Register(&externalStubTool{payload: strings.Repeat("f", 100000)}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	res, err := reg.ExecuteResult(context.Background(), "file_read", json.RawMessage("{}"))
	if err != nil {
		t.Fatalf("ExecuteResult: %v", err)
	}
	if !res.Truncated {
		t.Errorf("over-cap external result Truncated = false, want true (len %d)", len(res.Text))
	}
	if len(res.Text) > 4096 {
		t.Errorf("wrapped result %d bytes exceeds cap 4096", len(res.Text))
	}
}
