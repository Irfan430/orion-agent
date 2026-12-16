package tools

// Per-chat isolation S2 (F-03): the existing Firefox session is
// bound to one chat at a time by an owner lease (5 min idle,
// ISO-D2). Chat B must be refused while chat A holds the lease,
// with no owner identity in the refusal; the same chat's
// navigate→snapshot→click sequence stays innocent.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"

	"github.com/irfan/orion/internal/permissions"
)

func leaseChatCtx(chatID int64) context.Context {
	return permissions.WithApprovalContext(context.Background(), chatID, chatID)
}

func leaseSnapshot(t *testing.T, tool *browserTool, ctx context.Context) error {
	t.Helper()
	_, err := tool.Execute(ctx, json.RawMessage(`{"action":"snapshot"}`))
	return err
}

func wantLeaseRefusal(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("session action succeeded, want lease refusal")
	}
	var te *ToolError
	if !errors.As(err, &te) || te.Kind != "denied" {
		t.Fatalf("err = %v, want ToolError kind denied (terminal in auto ladder)", err)
	}
	if !strings.Contains(err.Error(), "in use by another chat") {
		t.Fatalf("err = %v, want lease refusal naming another chat", err)
	}
}

func TestBrowserSessionLeaseRefusesOtherChat(t *testing.T) {
	f := newFakeBiDi(t)
	tool := sessionTool(f.port(t))
	const owner = int64(987654321)
	const other = int64(111222333)

	if err := leaseSnapshot(t, tool, leaseChatCtx(owner)); err != nil {
		t.Fatalf("owner snapshot: %v", err)
	}
	if f.connCount() != 1 {
		t.Fatalf("conns = %d, want 1", f.connCount())
	}

	err := leaseSnapshot(t, tool, leaseChatCtx(other))
	wantLeaseRefusal(t, err)
	// No probing oracle: no owner chatID, no origin/URL of the
	// page the owner is on, no exact countdown (no digits at all
	// in the pinned refusal substance).
	for _, banned := range []string{fmt.Sprint(owner), "example.com", "https://", "http://"} {
		if strings.Contains(err.Error(), banned) {
			t.Errorf("lease refusal leaks %q: %v", banned, err)
		}
	}
	for _, r := range err.Error() {
		if unicode.IsDigit(r) {
			t.Errorf("lease refusal carries a digit (countdown?): %v", err)
			break
		}
	}
	if f.connCount() != 1 {
		t.Fatalf("refused chat dialled BiDi: conns = %d, want 1", f.connCount())
	}

	// Innocent: the owner continues.
	if err := leaseSnapshot(t, tool, leaseChatCtx(owner)); err != nil {
		t.Fatalf("owner continue snapshot: %v", err)
	}
	if f.connCount() != 2 {
		t.Fatalf("conns = %d, want 2", f.connCount())
	}
}

func TestBrowserSessionLeaseSameChatSequence(t *testing.T) {
	f := newFakeBiDi(t)
	tool := sessionTool(f.port(t))
	ctx := leaseChatCtx(424242)

	out, err := tool.Execute(ctx, json.RawMessage(`{"action":"navigate","url":"https://example.com/","wait_ms":0}`))
	if err != nil {
		t.Fatalf("navigate: %v", err)
	}
	if !strings.Contains(out, "example.com") {
		t.Fatalf("navigate out = %q", out)
	}
	if err := leaseSnapshot(t, tool, ctx); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	f.evalReply = `{"ok":true,"tag":"button","text":"Save changes","selector":"#save"}`
	out, err = tool.Execute(ctx, json.RawMessage(`{"action":"click","selector":"#save","expect_origin":"https://example.com","wait_ms":0}`))
	if err != nil {
		t.Fatalf("click: %v", err)
	}
	if !strings.Contains(out, "Save changes") {
		t.Fatalf("click out = %q", out)
	}
}

func TestBrowserSessionLeaseBucketZeroBinds(t *testing.T) {
	f := newFakeBiDi(t)
	tool := sessionTool(f.port(t))

	// Bucket 0 (no approval context: CLI/test paths) binds like
	// any chat — it is an owner, not a bypass.
	if err := leaseSnapshot(t, tool, context.Background()); err != nil {
		t.Fatalf("bucket-0 snapshot: %v", err)
	}
	wantLeaseRefusal(t, leaseSnapshot(t, tool, leaseChatCtx(555000111)))
	// All bucket-0 callers share the one lease.
	if err := leaseSnapshot(t, tool, context.Background()); err != nil {
		t.Fatalf("second bucket-0 snapshot: %v", err)
	}
}

func TestBrowserSessionLeaseDiscordIDBinds(t *testing.T) {
	f := newFakeBiDi(t)
	tool := sessionTool(f.port(t))
	owner := permissions.DiscordSessionID("chan-1", "user-1")
	otherDiscord := permissions.DiscordSessionID("chan-1", "user-2")

	if err := leaseSnapshot(t, tool, leaseChatCtx(owner)); err != nil {
		t.Fatalf("discord owner snapshot: %v", err)
	}
	err := leaseSnapshot(t, tool, leaseChatCtx(otherDiscord))
	wantLeaseRefusal(t, err)
	if strings.Contains(err.Error(), fmt.Sprint(owner)) {
		t.Errorf("lease refusal leaks discord owner id: %v", err)
	}
	wantLeaseRefusal(t, leaseSnapshot(t, tool, leaseChatCtx(777000111)))
	if err := leaseSnapshot(t, tool, leaseChatCtx(owner)); err != nil {
		t.Fatalf("discord owner continue: %v", err)
	}
}

func TestBrowserSessionLeaseAutoRefusalTerminal(t *testing.T) {
	f := newFakeBiDi(t)
	// Headless off so auto falls to the session leg; session on.
	tool, err := newBrowserTool(BrowserDeps{
		Enabled: false, Binary: "sh",
		SessionEnabled: true, BiDiPort: f.port(t),
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	launched := false
	tool.launchURL = func(ctx context.Context, rawURL string) (string, error) {
		launched = true
		return "launched", nil
	}
	const owner = int64(987654321)
	if err := leaseSnapshot(t, tool, leaseChatCtx(owner)); err != nil {
		t.Fatalf("owner snapshot: %v", err)
	}

	_, err = tool.ExecuteResult(leaseChatCtx(111222333),
		json.RawMessage(`{"action":"auto","url":"https://example.com/page"}`))
	wantLeaseRefusal(t, err)
	if launched {
		t.Error("auto fell through to the real-browser launch after a lease refusal")
	}
	if f.connCount() != 1 {
		t.Fatalf("conns = %d, want 1 (refused auto must not dial)", f.connCount())
	}

	// Innocent: the owner's auto reaches the session leg.
	res, err := tool.ExecuteResult(leaseChatCtx(owner),
		json.RawMessage(`{"action":"auto","url":"https://example.com/page"}`))
	if err != nil {
		t.Fatalf("owner auto: %v", err)
	}
	if !strings.Contains(res.Text, "Firefox session worked") {
		t.Fatalf("owner auto result = %q", res.Text)
	}
	if launched {
		t.Error("owner auto launched a real browser window unnecessarily")
	}
}

// Acquisition order (§4.2): SessionEnabled → port validation →
// navigate guard → lease → dial. Actions refused before the
// lease step bind nothing.
func TestBrowserSessionLeaseGuardDeniedBindsNothing(t *testing.T) {
	f := newFakeBiDi(t)
	tool := sessionTool(f.port(t))
	const a = int64(100000001)
	const b = int64(100000002)

	_, err := tool.Execute(leaseChatCtx(a),
		json.RawMessage(`{"action":"navigate","url":"https://127.0.0.1:6060/debug/pprof/"}`))
	if err == nil {
		t.Fatal("guard-denied navigate succeeded")
	}
	if strings.Contains(err.Error(), "in use by another chat") {
		t.Fatalf("guard denial reported as lease refusal: %v", err)
	}
	if f.connCount() != 0 {
		t.Fatalf("conns = %d, want 0", f.connCount())
	}
	// B admitted immediately after: A bound no lease.
	if err := leaseSnapshot(t, tool, leaseChatCtx(b)); err != nil {
		t.Fatalf("chat B after guard-denied navigate: %v", err)
	}
	// Now B holds it; A's guard-denied navigate still gets the
	// guard denial (its own URL judged), not the lease refusal.
	_, err = tool.Execute(leaseChatCtx(a),
		json.RawMessage(`{"action":"navigate","url":"https://127.0.0.1:6060/debug/pprof/"}`))
	if err == nil || strings.Contains(err.Error(), "in use by another chat") {
		t.Fatalf("non-owner guard-denied navigate err = %v, want guard denial", err)
	}
	// And A's innocent snapshot is lease-refused: B is owner.
	wantLeaseRefusal(t, leaseSnapshot(t, tool, leaseChatCtx(a)))
}

func TestBrowserSessionLeaseBadPortBindsNothing(t *testing.T) {
	f := newFakeBiDi(t)
	tool := sessionTool(70000)
	const a = int64(100000001)
	const b = int64(100000002)

	if err := leaseSnapshot(t, tool, leaseChatCtx(a)); err == nil ||
		!strings.Contains(err.Error(), "out of range") {
		t.Fatalf("bad-port snapshot err = %v, want port refusal", err)
	}
	// Config fixed: B admitted immediately — A bound no lease.
	tool.deps.BiDiPort = f.port(t)
	if err := leaseSnapshot(t, tool, leaseChatCtx(b)); err != nil {
		t.Fatalf("chat B after bad-port refusal: %v", err)
	}
	wantLeaseRefusal(t, leaseSnapshot(t, tool, leaseChatCtx(a)))
}

func TestBrowserSessionLeaseDisabledBindsNothing(t *testing.T) {
	f := newFakeBiDi(t)
	tool, err := newBrowserTool(BrowserDeps{
		Enabled: true, Binary: "sh", BiDiPort: f.port(t),
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	const a = int64(100000001)
	const b = int64(100000002)

	if err := leaseSnapshot(t, tool, leaseChatCtx(a)); err == nil {
		t.Fatal("session-disabled snapshot succeeded")
	}
	tool.deps.SessionEnabled = true
	if err := leaseSnapshot(t, tool, leaseChatCtx(b)); err != nil {
		t.Fatalf("chat B after session-disabled refusal: %v", err)
	}
	wantLeaseRefusal(t, leaseSnapshot(t, tool, leaseChatCtx(a)))
}

func TestBrowserSessionLeaseNonOwnerNavigateRefusedBeforeDial(t *testing.T) {
	f := newFakeBiDi(t)
	tool := sessionTool(f.port(t))
	const a = int64(100000001)
	const b = int64(100000002)

	if err := leaseSnapshot(t, tool, leaseChatCtx(a)); err != nil {
		t.Fatalf("owner snapshot: %v", err)
	}
	// Guard-passing navigate from a non-owner: lease refusal,
	// before any dial, tab never navigated.
	_, err := tool.Execute(leaseChatCtx(b),
		json.RawMessage(`{"action":"navigate","url":"https://example.com/","wait_ms":0}`))
	wantLeaseRefusal(t, err)
	if f.connCount() != 1 {
		t.Fatalf("conns = %d, want 1 (refusal before dial)", f.connCount())
	}
	if strings.Contains(f.joined(), "browsingContext.navigate") {
		t.Fatalf("non-owner navigate reached the tab: calls=%q", f.joined())
	}
}

func TestBrowserSessionLeaseConcurrentDistinctChatsOneAdmitted(t *testing.T) {
	f := newFakeBiDi(t)
	tool := sessionTool(f.port(t))
	const chats = 8
	errs := make(chan error, chats)
	var wg sync.WaitGroup
	for i := 0; i < chats; i++ {
		wg.Add(1)
		go func(chatID int64) {
			defer wg.Done()
			_, err := tool.Execute(leaseChatCtx(chatID), json.RawMessage(`{"action":"snapshot"}`))
			errs <- err
		}(int64(200000000 + i))
	}
	wg.Wait()
	close(errs)
	admitted, refused := 0, 0
	for err := range errs {
		if err == nil {
			admitted++
			continue
		}
		wantLeaseRefusal(t, err)
		refused++
	}
	if admitted != 1 || refused != chats-1 {
		t.Fatalf("admitted=%d refused=%d, want 1/%d", admitted, refused, chats-1)
	}
	if f.connCount() != 1 {
		t.Fatalf("conns = %d, want 1", f.connCount())
	}
}

// Idle expiry + refresh (injected clock, never slept): held
// while idle < 5m, expired at idle >= 5m; an admitted owner
// action refreshes, a refused non-owner attempt does not.
func TestBrowserSessionLeaseIdleExpiryAndRefresh(t *testing.T) {
	f := newFakeBiDi(t)
	tool := sessionTool(f.port(t))
	now := time.Date(2026, 12, 17, 6, 0, 0, 0, time.UTC)
	tool.now = func() time.Time { return now }
	const a = int64(100000001)
	const b = int64(100000002)

	if err := leaseSnapshot(t, tool, leaseChatCtx(a)); err != nil {
		t.Fatalf("owner snapshot: %v", err)
	}
	now = now.Add(4 * time.Minute)
	wantLeaseRefusal(t, leaseSnapshot(t, tool, leaseChatCtx(b)))
	// 5m idle since A's admission: expired, B admitted. The
	// refusal at 4m did not refresh A's lease.
	now = now.Add(time.Minute)
	if err := leaseSnapshot(t, tool, leaseChatCtx(b)); err != nil {
		t.Fatalf("chat B after 5m idle: %v", err)
	}
	// B refreshes at +4m; A still refused 4m59s after that
	// refresh (8m59s after B first took the lease).
	now = now.Add(4 * time.Minute)
	if err := leaseSnapshot(t, tool, leaseChatCtx(b)); err != nil {
		t.Fatalf("owner B refresh snapshot: %v", err)
	}
	now = now.Add(4*time.Minute + 59*time.Second)
	wantLeaseRefusal(t, leaseSnapshot(t, tool, leaseChatCtx(a)))
	// Exactly 5m since B's last admitted action: expired.
	now = now.Add(time.Second)
	if err := leaseSnapshot(t, tool, leaseChatCtx(a)); err != nil {
		t.Fatalf("chat A after refreshed lease expires: %v", err)
	}
	wantLeaseRefusal(t, leaseSnapshot(t, tool, leaseChatCtx(b)))
}
