package permissions

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/irfan/orion/internal/security"
)

// Egress slice 2 (r195) S2/S8 seeds: fresh mechanism + card
// identity/budget/hygiene + approvedCtx carry (contract r61 D6).
// No live command runs in any test; the gate only decides.

// S2: an always-allow rule must not cover a detected network form,
// and tapping always-allow on one must not persist.
func TestEgressFreshApprovalBypassesAndNeverPersistsRule(t *testing.T) {
	rules := NewRuleStore("")
	if err := rules.SetForChat(42, "shell_exec", ActionAllow); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	prompted := 0
	var g *Gate
	allow := ActionAllow
	g = NewGate(rules, func(ctx context.Context, req ApprovalRequest) error {
		mu.Lock()
		prompted++
		mu.Unlock()
		go func() {
			time.Sleep(5 * time.Millisecond)
			g.Resolve(req.ID, true, &allow)
		}()
		return nil
	})
	// Innocent shell still honours the rule, no prompt, no identity.
	ok, reason, actx := g.Check(ctxWithChat(t), "shell_exec", `{"command":"ls"}`)
	if !ok {
		t.Fatalf("innocent ls denied under allow rule: %s", reason)
	}
	if _, has := EgressIdentityFrom(actx); has {
		t.Error("innocent ls carried an egress identity")
	}
	// Detected network form prompts despite the rule, twice: the
	// always-allow tap on the first must not persist.
	for i := 0; i < 2; i++ {
		ok, reason, actx = g.Check(ctxWithChat(t), "shell_exec",
			`{"command":"curl https://example.com/"}`)
		if !ok {
			t.Fatalf("approved curl denied: %s", reason)
		}
		id, has := EgressIdentityFrom(actx)
		if !has {
			t.Fatal("approved curl carried no bound identity in approvedCtx")
		}
		if id.State != EgressIdentityBound || !strings.Contains(id.Line, "example.com") {
			t.Errorf("identity = %+v, want bound naming example.com", id)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if prompted != 2 {
		t.Errorf("prompts = %d, want 2 (fresh every time, never persisted)", prompted)
	}
}

// S2 innocent/negative pairs: deny rule denies detected form with
// no prompt; unattended denies; identity absent on deny ctx.
func TestEgressDenyRuleAndUnattended(t *testing.T) {
	rules := NewRuleStore("")
	if err := rules.SetForChat(42, "shell_exec", ActionDeny); err != nil {
		t.Fatal(err)
	}
	prompted := false
	g := NewGate(rules, func(ctx context.Context, req ApprovalRequest) error {
		prompted = true
		return nil
	})
	ok, _, actx := g.Check(ctxWithChat(t), "shell_exec", `{"command":"curl https://example.com/"}`)
	if ok || prompted {
		t.Errorf("deny rule: ok=%v prompted=%v, want denied without prompt", ok, prompted)
	}
	if _, has := EgressIdentityFrom(actx); has {
		t.Error("denied call carried an identity")
	}

	g2 := NewGate(NewRuleStore(""), func(ctx context.Context, req ApprovalRequest) error {
		prompted = true
		return nil
	})
	ctx := WithUnattendedContext(ctxWithChat(t))
	ok, reason, _ := g2.Check(ctx, "shell_exec", `{"command":"curl https://example.com/"}`)
	if ok || !strings.Contains(reason, "unattended") {
		t.Errorf("unattended curl: ok=%v reason=%q, want unattended denial", ok, reason)
	}
}

// S8: card identity first, hygiene, budget, persisted form.
func TestEgressCardIdentityHygieneAndPersisted(t *testing.T) {
	var got ApprovalRequest
	var g *Gate
	g = NewGate(NewRuleStore(""), func(ctx context.Context, req ApprovalRequest) error {
		got = req
		go func() {
			time.Sleep(5 * time.Millisecond)
			g.Resolve(req.ID, true, nil)
		}()
		return nil
	})
	pad := strings.Repeat("x", 300)
	args := `{"command":"curl https://user:secretpass@example.com:8443/path?token=abc123#frag ` + pad + `"}`
	ok, reason, _ := g.Check(ctxWithChat(t), "shell_exec", args)
	if !ok {
		t.Fatalf("approved curl denied: %s", reason)
	}
	if got.Identity == nil {
		t.Fatal("ApprovalRequest carries no identity")
	}
	summary := got.Summary()
	// Identity first: destination appears before the padding tail.
	dest := strings.Index(summary, "https://example.com:8443/path?query-redacted")
	if dest < 0 {
		t.Fatalf("summary lacks hygienic destination: %q", summary)
	}
	if padAt := strings.Index(summary, pad); padAt >= 0 && padAt < dest {
		t.Errorf("padding precedes identity in summary: %q", summary)
	}
	for _, leak := range []string{"secretpass", "abc123", "frag"} {
		if strings.Contains(summary, leak) {
			t.Errorf("summary leaks %q: %q", leak, summary)
		}
	}
	// Persisted summary: identity line + tool/class only.
	persisted := persistedSummary("shell_exec", args, got.Identity)
	if !strings.Contains(persisted, "https://example.com:8443/path?query-redacted") {
		t.Errorf("persisted summary lacks identity: %q", persisted)
	}
	for _, leak := range []string{"secretpass", "abc123", pad, "curl https"} {
		if strings.Contains(persisted, leak) {
			t.Errorf("persisted summary leaks %q: %q", leak, persisted)
		}
	}
}

// S8: 10 destinations => 8 entries + "+2 more" visible, count first
// so truncation can never hide it.
func TestEgressCardMultiDestinationOverflow(t *testing.T) {
	var urls []string
	for i := 0; i < 10; i++ {
		urls = append(urls, "https://h"+string(rune('0'+i))+".example/")
	}
	id := renderEgressIdentity("shell_exec", security.DetectEgressForms("curl "+strings.Join(urls, " ")))
	if !strings.Contains(id.Line, "+2 more") {
		t.Fatalf("identity line lacks +2 more: %q", id.Line)
	}
	if strings.Index(id.Line, "+2 more") > strings.Index(id.Line, "h0.example") {
		t.Errorf("+N count must precede entries: %q", id.Line)
	}
	if strings.Contains(id.Line, "h9.example") || strings.Contains(id.Line, "h8.example") {
		t.Errorf("identity line shows more than 8 destinations: %q", id.Line)
	}
	if !strings.Contains(id.Line, "h7.example") {
		t.Errorf("identity line missing 8th destination: %q", id.Line)
	}
}

// Resolver seam: injected resolver decides identity; its error
// denies with no card.
func TestEgressResolverInjectionAndErrorDenies(t *testing.T) {
	prompted := false
	var g *Gate
	g = NewGate(NewRuleStore(""), func(ctx context.Context, req ApprovalRequest) error {
		prompted = true
		go func() {
			time.Sleep(5 * time.Millisecond)
			g.Resolve(req.ID, true, nil)
		}()
		return nil
	})
	g.SetIdentityResolver(func(tool, argsJSON string, forms []security.EgressForm) (EgressIdentity, error) {
		return EgressIdentity{State: EgressIdentityBound, Tool: tool, Line: "shell network: injected.example", Forms: forms}, nil
	})
	ok, _, actx := g.Check(ctxWithChat(t), "shell_exec", `{"command":"curl https://example.com/"}`)
	if !ok || !prompted {
		t.Fatalf("injected resolver: ok=%v prompted=%v", ok, prompted)
	}
	if id, has := EgressIdentityFrom(actx); !has || !strings.Contains(id.Line, "injected.example") {
		t.Errorf("approvedCtx identity = %+v has=%v, want injected", id, has)
	}

	prompted = false
	g.SetIdentityResolver(func(tool, argsJSON string, forms []security.EgressForm) (EgressIdentity, error) {
		return EgressIdentity{}, errors.New("unresolvable")
	})
	ok, reason, _ := g.Check(ctxWithChat(t), "shell_exec", `{"command":"curl https://example.com/"}`)
	if ok || prompted {
		t.Errorf("resolver error: ok=%v prompted=%v reason=%q, want deny no card", ok, prompted, reason)
	}
}

// S2: parallel calls bind independently (per-call ctx, no gate state).
func TestEgressParallelCallsBindIndependently(t *testing.T) {
	var g *Gate
	g = NewGate(NewRuleStore(""), func(ctx context.Context, req ApprovalRequest) error {
		go func() {
			time.Sleep(5 * time.Millisecond)
			g.Resolve(req.ID, true, nil)
		}()
		return nil
	})
	hosts := []string{"a.example", "b.example"}
	lines := make([]string, len(hosts))
	var wg sync.WaitGroup
	for i, h := range hosts {
		wg.Add(1)
		go func(i int, h string) {
			defer wg.Done()
			ok, reason, actx := g.Check(ctxWithChat(t), "shell_exec",
				`{"command":"curl https://`+h+`/"}`)
			if !ok {
				t.Errorf("parallel curl %s denied: %s", h, reason)
				return
			}
			id, has := EgressIdentityFrom(actx)
			if !has {
				t.Errorf("parallel curl %s: no identity", h)
				return
			}
			lines[i] = id.Line
		}(i, h)
	}
	wg.Wait()
	if !strings.Contains(lines[0], "a.example") || strings.Contains(lines[0], "b.example") ||
		!strings.Contains(lines[1], "b.example") || strings.Contains(lines[1], "a.example") {
		t.Errorf("parallel identities crossed: %q / %q", lines[0], lines[1])
	}
	// Transfer copies, never mints: a ctx without identity stays so.
	if _, has := EgressIdentityFrom(TransferEgressIdentity(context.Background(), context.Background())); has {
		t.Error("TransferEgressIdentity minted an identity from nothing")
	}
}
