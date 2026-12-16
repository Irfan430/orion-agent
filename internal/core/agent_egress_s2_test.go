package core

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/permissions"
	"github.com/irfan/orion/internal/tools"
)

// Egress slice 2 (r195): the tool must observe the bound identity
// in its execution ctx (contract r61 D6 Check signature rule —
// hooks/journal/tool execute with approvedCtx).
type identityStubTool struct {
	mu   sync.Mutex
	line string
	has  bool
}

func (t *identityStubTool) Name() string        { return "shell_exec" }
func (t *identityStubTool) Description() string { return "identity stub" }
func (t *identityStubTool) RiskClass() permissions.Class {
	return permissions.Classify(t.Name())
}
func (t *identityStubTool) Definition() model.ToolDefinition {
	return model.ToolDefinition{Name: t.Name(), Description: t.Description()}
}
func (t *identityStubTool) Execute(ctx context.Context, _ json.RawMessage) (string, error) {
	id, has := permissions.EgressIdentityFrom(ctx)
	t.mu.Lock()
	t.line, t.has = id.Line, has
	t.mu.Unlock()
	return "ok", nil
}

func TestToolObservesBoundEgressIdentity(t *testing.T) {
	var gate *permissions.Gate
	gate = permissions.NewGate(permissions.NewRuleStore(""), func(ctx context.Context, req permissions.ApprovalRequest) error {
		go func() {
			time.Sleep(5 * time.Millisecond)
			gate.Resolve(req.ID, true, nil)
		}()
		return nil
	})
	stub := &identityStubTool{}
	reg := tools.NewRegistry()
	if err := reg.Register(stub); err != nil {
		t.Fatal(err)
	}
	prov := &fakeProvider{
		chatFn: func(call int, _ model.ChatRequest) (*model.ChatResponse, error) {
			if call == 1 {
				return toolCallResponse("call-1", "shell_exec", `{"command":"curl https://example.com/"}`), nil
			}
			return textResponse("done"), nil
		},
	}
	a := newTestAgent(t, testConfig(5), prov, reg, newFakeStore())
	a.SetPermissionGate(gate)
	ctx := permissions.WithApprovalContext(context.Background(), 42, 42)
	out, err := a.Run(ctx, "fetch it")
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if out != "done" {
		t.Fatalf("Run = %q, want done", out)
	}
	stub.mu.Lock()
	defer stub.mu.Unlock()
	if !stub.has || !strings.Contains(stub.line, "example.com") {
		t.Errorf("tool observed identity has=%v line=%q, want bound example.com", stub.has, stub.line)
	}
	// The turn ctx itself must not gain the identity (per-call only).
	if _, has := permissions.EgressIdentityFrom(ctx); has {
		t.Error("identity leaked into the parent turn ctx")
	}
}
