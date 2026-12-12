// M-F10 (P3-11): usage carries its source — provider-reported
// where available, CountTokens estimate only as the documented
// fallback — plus the heuristic total for reconciliation.
package model

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUsageSourceProviderReported(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"model":"m","choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1000,"completion_tokens":50,"total_tokens":1050}}`)
	}))
	defer srv.Close()
	p, err := NewProvider(ProviderConfig{Name: "or-free", BaseURL: srv.URL, Model: "or-free"})
	if err != nil {
		t.Fatalf("NewProvider: %v", err)
	}
	resp, err := p.Chat(context.Background(), sampleRequest())
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if resp.Usage.Source != UsageSourceProvider {
		t.Errorf("Source = %q, want %q", resp.Usage.Source, UsageSourceProvider)
	}
	if resp.Usage.TotalTokens != 1050 {
		t.Errorf("TotalTokens = %d, want provider-reported 1050 (never the heuristic)", resp.Usage.TotalTokens)
	}
	if resp.Usage.EstimatedTokens <= 0 || resp.Usage.EstimatedTokens == 1050 {
		t.Errorf("EstimatedTokens = %d, want the heuristic total kept for reconciliation", resp.Usage.EstimatedTokens)
	}
}

func TestUsageSourceEstimatedFallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"model":"m","choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`)
	}))
	defer srv.Close()
	p, err := NewProvider(ProviderConfig{Name: "or-free", BaseURL: srv.URL, Model: "or-free"})
	if err != nil {
		t.Fatalf("NewProvider: %v", err)
	}
	resp, err := p.Chat(context.Background(), sampleRequest())
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if resp.Usage.Source != UsageSourceEstimated {
		t.Errorf("Source = %q, want %q when the provider reports no usage", resp.Usage.Source, UsageSourceEstimated)
	}
	if resp.Usage.TotalTokens <= 0 || resp.Usage.TotalTokens != resp.Usage.EstimatedTokens {
		t.Errorf("Total/Estimated = %d/%d, want the estimate used as the fallback total",
			resp.Usage.TotalTokens, resp.Usage.EstimatedTokens)
	}
}

// Review fix round 1 (P3): `mixed` only when heuristic tokens
// actually filled a field. A provider reporting prompt+completion
// but no total estimated nothing — the total is the arithmetic
// sum — so the source is provider, never mixed/(est.).
func TestUsageSourcePromptCompletionNoTotalIsProvider(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"model":"m","choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1000,"completion_tokens":50}}`)
	}))
	defer srv.Close()
	p, err := NewProvider(ProviderConfig{Name: "or-free", BaseURL: srv.URL, Model: "or-free"})
	if err != nil {
		t.Fatalf("NewProvider: %v", err)
	}
	resp, err := p.Chat(context.Background(), sampleRequest())
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if resp.Usage.Source != UsageSourceProvider {
		t.Errorf("Source = %q, want %q (nothing was estimated)", resp.Usage.Source, UsageSourceProvider)
	}
	if resp.Usage.TotalTokens != 1050 {
		t.Errorf("TotalTokens = %d, want derived 1050", resp.Usage.TotalTokens)
	}
}

// A legitimately zero output count (total == prompt, as Anthropic
// and Ollama construct it) is a provider report, not a gap for the
// heuristic to fill: source stays provider and completion stays 0.
func TestUsageSourceZeroCompletionIsProvider(t *testing.T) {
	u := estimateUsage(sampleRequest(), Message{Role: "assistant", Content: "some answer text here"},
		Usage{PromptTokens: 500, CompletionTokens: 0, TotalTokens: 500})
	if u.Source != UsageSourceProvider {
		t.Errorf("Source = %q, want %q", u.Source, UsageSourceProvider)
	}
	if u.CompletionTokens != 0 || u.TotalTokens != 500 {
		t.Errorf("usage = %+v, want completion 0 / total 500 untouched", u)
	}
}

// Mixed remains for a real partial report the heuristic had to
// complete with >0 estimated tokens.
func TestUsageSourcePartialReportIsMixed(t *testing.T) {
	u := estimateUsage(sampleRequest(), Message{Role: "assistant", Content: "some answer text here"},
		Usage{PromptTokens: 500})
	if u.Source != UsageSourceMixed {
		t.Errorf("Source = %q, want %q (completion filled by heuristic)", u.Source, UsageSourceMixed)
	}
	if u.CompletionTokens <= 0 || u.TotalTokens != u.PromptTokens+u.CompletionTokens {
		t.Errorf("usage = %+v, want completion estimated and total derived", u)
	}
}
