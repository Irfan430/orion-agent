package tools

// Per-chat S5 (F-05a): ExecuteResultWithCap bounds one execute by
// the caller's cap — success and error text — without touching the
// registry default that Execute/ExecuteResult (CLI) keep.

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/permissions"
)

func TestPerChatS5ExecuteResultWithCapInterleaved(t *testing.T) {
	reg := NewRegistry()
	if err := reg.Register(hugeTool{payload: strings.Repeat("q", 100000)}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for i, capBytes := range []int{4096, 32768, 4096, 32768} {
		res, err := reg.ExecuteResultWithCap(ctx, "calculator", json.RawMessage(`{}`), capBytes)
		if err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
		if len(res.Text) > capBytes || len(res.Text) < capBytes/2 {
			t.Errorf("call %d: result %d bytes, want near cap %d", i, len(res.Text), capBytes)
		}
		if !res.Truncated {
			t.Errorf("call %d: Truncated = false, want true", i)
		}
	}
	if got := reg.MaxResultBytes(); got != DefaultMaxToolResultBytes {
		t.Errorf("registry default mutated to %d, want %d", got, DefaultMaxToolResultBytes)
	}
	// Per-tool budget scales with the per-execute cap: file_read at
	// a 1 MiB cap gets 32 KiB * 4 = 128 KiB, past the default
	// per-tool budget; at 4 KiB the global cap wins.
	reg2 := NewRegistry()
	if err := reg2.Register(&externalStubTool{payload: strings.Repeat("f", 200000)}); err != nil {
		t.Fatal(err)
	}
	res, err := reg2.ExecuteResultWithCap(ctx, "file_read", json.RawMessage(`{}`), 1024*1024)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Text) > 128*1024 || len(res.Text) < 100000 {
		t.Errorf("file_read at 1MiB cap: %d bytes, want near scaled per-tool cap 131072", len(res.Text))
	}
	res, err = reg2.ExecuteResultWithCap(ctx, "file_read", json.RawMessage(`{}`), 4096)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Text) > 4096 {
		t.Errorf("file_read at 4KiB cap: %d bytes, want <= 4096", len(res.Text))
	}
}

func TestPerChatS5ErrorTextBoundedByPerExecuteCap(t *testing.T) {
	ctx := context.Background()
	bulk := strings.Repeat("e", 100000)
	// bigCapEffective is the effective cap at capBytes=32768 after
	// per-tool budgets: glob's budget is 8 KiB, web_fetch's 32 KiB.
	cases := []struct {
		name            string
		tool            Tool
		bigCapEffective int
	}{
		{"calculator", hugeTool{errText: bulk}, 32768},                                 // plain/framework
		{"web_fetch", &sweepStubTool{name: "web_fetch", err: errors.New(bulk)}, 32768}, // external-content
		{"glob", &sweepStubTool{name: "glob", err: errors.New(bulk)}, 8192},            // external-error
		{"mcp__fake__echo", &delimitedStubTool{err: errors.New(bulk)}, 32768},          // delimited
	}
	for _, tc := range cases {
		reg := NewRegistry()
		if err := reg.Register(tc.tool); err != nil {
			t.Fatalf("%s: Register: %v", tc.name, err)
		}
		for _, leg := range []struct{ capBytes, effective int }{{4096, 4096}, {32768, tc.bigCapEffective}, {4096, 4096}} {
			capBytes := leg.capBytes
			_, err := reg.ExecuteResultWithCap(ctx, tc.name, json.RawMessage(`{}`), capBytes)
			if err == nil {
				t.Fatalf("%s cap %d: expected error", tc.name, capBytes)
			}
			if len(err.Error()) > capBytes {
				t.Errorf("%s cap %d: error text %d bytes, want <= cap", tc.name, capBytes, len(err.Error()))
			}
			if len(err.Error()) < leg.effective/2 {
				t.Errorf("%s cap %d: error text %d bytes, want near effective cap %d (bounded by caller, not registry)", tc.name, capBytes, len(err.Error()), leg.effective)
			}
		}
	}
}

func TestPerChatS5ClampLegs(t *testing.T) {
	ctx := context.Background()
	reg := NewRegistry()
	if err := reg.Register(hugeTool{payload: strings.Repeat("q", 300000)}); err != nil {
		t.Fatal(err)
	}
	// Non-positive means the 256 KiB default, never unbounded/zero.
	for _, capBytes := range []int{0, -5} {
		res, err := reg.ExecuteResultWithCap(ctx, "calculator", json.RawMessage(`{}`), capBytes)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Text) > 256*1024 || len(res.Text) < 200000 {
			t.Errorf("cap %d: result %d bytes, want near default 262144", capBytes, len(res.Text))
		}
	}
	// Past 10 MiB clamps to 10 MiB before per-tool scaling:
	// file_read 32 KiB * (10 MiB / 256 KiB) = 1,310,720.
	reg2 := NewRegistry()
	if err := reg2.Register(&externalStubTool{payload: strings.Repeat("f", 2*1024*1024)}); err != nil {
		t.Fatal(err)
	}
	res, err := reg2.ExecuteResultWithCap(ctx, "file_read", json.RawMessage(`{}`), 100*1024*1024)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Text) > 1310720 || len(res.Text) < 1000000 {
		t.Errorf("over-max cap: result %d bytes, want near clamped scaled cap 1310720", len(res.Text))
	}
	// Tiny positive cap honoured; error budget floors at 1.
	res, err = reg.ExecuteResultWithCap(ctx, "calculator", json.RawMessage(`{}`), 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Text) > 10 {
		t.Errorf("tiny cap: result %d bytes, want <= 10", len(res.Text))
	}
	reg3 := NewRegistry()
	if err := reg3.Register(hugeTool{errText: strings.Repeat("e", 100000)}); err != nil {
		t.Fatal(err)
	}
	_, err = reg3.ExecuteResultWithCap(ctx, "calculator", json.RawMessage(`{}`), 10)
	if err == nil {
		t.Fatal("expected error")
	}
	if len(err.Error()) > toolErrorPrefixReserve+1 {
		t.Errorf("tiny cap error: %d bytes, want <= prefix reserve + floor 1 (%d)", len(err.Error()), toolErrorPrefixReserve+1)
	}
}

func TestPerChatS5DefaultAndInnocentUnchanged(t *testing.T) {
	ctx := context.Background()
	reg := NewRegistry()
	if err := reg.Register(hugeTool{payload: "hello"}); err != nil {
		t.Fatal(err)
	}
	res, err := reg.ExecuteResultWithCap(ctx, "calculator", json.RawMessage(`{}`), 4096)
	if err != nil || res.Text != "hello" || res.Truncated {
		t.Errorf("small result changed: %q truncated=%v err=%v", res.Text, res.Truncated, err)
	}
	// Execute/ExecuteResult keep the registry default (CLI leg),
	// and a per-execute cap overrides it in both directions.
	reg2 := NewRegistry()
	reg2.SetMaxResultBytes(4096)
	if err := reg2.Register(hugeTool{payload: strings.Repeat("q", 100000)}); err != nil {
		t.Fatal(err)
	}
	out, err := reg2.Execute(ctx, "calculator", json.RawMessage(`{}`))
	if err != nil || len(out) > 4096 {
		t.Errorf("Execute registry-default leg: len=%d err=%v, want <= 4096", len(out), err)
	}
	res, err = reg2.ExecuteResultWithCap(ctx, "calculator", json.RawMessage(`{}`), 32768)
	if err != nil || len(res.Text) < 16384 {
		t.Errorf("per-execute cap above registry default: len=%d err=%v, want near 32768", len(res.Text), err)
	}
	reg2.SetMaxResultBytes(32768)
	res, err = reg2.ExecuteResult(ctx, "calculator", json.RawMessage(`{}`))
	if err != nil || len(res.Text) < 16384 || len(res.Text) > 32768 {
		t.Errorf("ExecuteResult registry-default leg: len=%d err=%v, want near 32768", len(res.Text), err)
	}
	res, err = reg2.ExecuteResultWithCap(ctx, "calculator", json.RawMessage(`{}`), 4096)
	if err != nil || len(res.Text) > 4096 {
		t.Errorf("per-execute cap below registry default: len=%d err=%v, want <= 4096", len(res.Text), err)
	}
}

// awareStubTool is a resultCapAware tool: its self-bound follows the
// registry-global push, never a per-execute cap (named residual).
type awareStubTool struct {
	payload string
	capSeen atomic.Int64
}

func (s *awareStubTool) Name() string        { return "calculator" }
func (s *awareStubTool) Description() string { return "aware stub" }
func (s *awareStubTool) RiskClass() permissions.Class {
	return permissions.ClassSafe
}
func (s *awareStubTool) Definition() model.ToolDefinition {
	return model.ToolDefinition{Name: "calculator", Description: s.Description(), Parameters: map[string]any{"type": "object"}}
}
func (s *awareStubTool) Execute(_ context.Context, _ json.RawMessage) (string, error) {
	return s.payload, nil
}
func (s *awareStubTool) SetResultCapBytes(configured int) { s.capSeen.Store(int64(configured)) }

func TestPerChatS5AwareToolResidualRegistryGlobal(t *testing.T) {
	reg := NewRegistry()
	stub := &awareStubTool{payload: strings.Repeat("q", 100000)}
	if err := reg.Register(stub); err != nil {
		t.Fatal(err)
	}
	reg.SetMaxResultBytes(8192)
	if got := stub.capSeen.Load(); got != 8192 {
		t.Fatalf("aware tool cap = %d, want registry push 8192", got)
	}
	res, err := reg.ExecuteResultWithCap(context.Background(), "calculator", json.RawMessage(`{}`), 4096)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Text) > 4096 {
		t.Errorf("model-visible result %d bytes, want <= per-execute cap 4096", len(res.Text))
	}
	if got := stub.capSeen.Load(); got != 8192 {
		t.Errorf("aware tool self-bound changed to %d by per-execute cap, want registry-global 8192", got)
	}
}
