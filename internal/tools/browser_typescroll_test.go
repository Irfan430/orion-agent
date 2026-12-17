package tools

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestBrowserSessionType(t *testing.T) {
	f := newFakeBiDi(t)
	f.evalReply = `{"ok":true,"tag":"input","selector":"#q"}`
	tool := sessionTool(f.port(t))
	out, err := tool.Execute(context.Background(), json.RawMessage(
		`{"action":"type","selector":"#q","value":"hello world","expect_origin":"https://example.com","wait_ms":0}`))
	if err != nil {
		t.Fatalf("type: %v", err)
	}
	if !strings.Contains(out, "#q") || strings.Contains(out, "hello world") {
		t.Fatalf("type out = %q (must name target, never echo value)", out)
	}
	p := f.allParams()
	if !strings.Contains(p, "hello world") || !strings.Contains(p, "passwordGuard") || !strings.Contains(p, "originGuard") {
		t.Errorf("type script must carry value + credential/origin guards: %s", p)
	}
	if !strings.Contains(f.joined(), "network.addIntercept") {
		t.Errorf("type must be intercepted like click, calls=%q", f.joined())
	}
}

func TestBrowserSessionTypeOriginMismatchRefused(t *testing.T) {
	f := newFakeBiDi(t)
	f.locationURL = "https://other.example.net/page"
	tool := sessionTool(f.port(t))
	_, err := tool.Execute(context.Background(), json.RawMessage(
		`{"action":"type","selector":"#q","value":"x","expect_origin":"https://example.com","wait_ms":0}`))
	if err == nil || !strings.Contains(err.Error(), "approved origin") {
		t.Fatalf("err = %v, want origin-mismatch refusal", err)
	}
	if strings.Contains(err.Error(), "other.example.net") {
		t.Fatalf("refusal leaks actual origin: %v", err)
	}
}

func TestBrowserSessionTypeGuardRefusalPassthrough(t *testing.T) {
	f := newFakeBiDi(t)
	f.evalReply = `{"ok":false,"error":"refusing to interact with a credential/file field (password/OTP/payment/file picker)"}`
	tool := sessionTool(f.port(t))
	_, err := tool.Execute(context.Background(), json.RawMessage(
		`{"action":"type","selector":"#pw","value":"x","expect_origin":"https://example.com","wait_ms":0}`))
	if err == nil || !strings.Contains(err.Error(), "credential") {
		t.Fatalf("err = %v, want credential refusal", err)
	}
}

func TestBrowserSessionScroll(t *testing.T) {
	f := newFakeBiDi(t)
	f.evalReply = `{"ok":true,"scrollY":1200,"scrollHeight":4000}`
	tool := sessionTool(f.port(t))
	out, err := tool.Execute(context.Background(), json.RawMessage(
		`{"action":"scroll","direction":"down","expect_origin":"https://example.com","wait_ms":0}`))
	if err != nil {
		t.Fatalf("scroll: %v", err)
	}
	if !strings.Contains(out, "1200") {
		t.Fatalf("scroll out = %q", out)
	}
	if !strings.Contains(f.allParams(), "originGuard") {
		t.Errorf("scroll script must carry origin guard: %s", f.allParams())
	}
	// Element scroll.
	f2 := newFakeBiDi(t)
	f2.evalReply = `{"ok":true,"scrollY":3000,"scrollHeight":4000,"selector":"#footer"}`
	tool2 := sessionTool(f2.port(t))
	out, err = tool2.Execute(context.Background(), json.RawMessage(
		`{"action":"scroll","selector":"#footer","expect_origin":"https://example.com","wait_ms":0}`))
	if err != nil || !strings.Contains(out, "#footer") {
		t.Fatalf("scroll element out=%q err=%v", out, err)
	}
}

func TestBrowserSessionScrollOriginMismatchRefused(t *testing.T) {
	f := newFakeBiDi(t)
	f.locationURL = "https://other.example.net/page"
	tool := sessionTool(f.port(t))
	_, err := tool.Execute(context.Background(), json.RawMessage(
		`{"action":"scroll","direction":"down","expect_origin":"https://example.com","wait_ms":0}`))
	if err == nil || !strings.Contains(err.Error(), "approved origin") {
		t.Fatalf("err = %v, want origin-mismatch refusal", err)
	}
}
