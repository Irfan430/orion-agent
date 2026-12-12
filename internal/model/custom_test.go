package model

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// M-C1 (P2-1): the generic `custom` provider is the
// OpenAI-compatible client pointed at an operator-supplied base
// URL and model, with an optional API key. Unlike the shipped
// providers it has no defaults: missing base_url or model is a
// construction error, never a silent fallback endpoint.

func TestCustomProviderRequiresBaseURLAndModel(t *testing.T) {
	if _, err := NewProvider(ProviderConfig{Name: "custom", Model: "m"}); err == nil ||
		!strings.Contains(err.Error(), "base_url") {
		t.Fatalf("custom without base_url: err = %v, want an error mentioning base_url", err)
	}
	if _, err := NewProvider(ProviderConfig{Name: "custom", BaseURL: "http://127.0.0.1:8791/v1"}); err == nil ||
		!strings.Contains(err.Error(), "model") {
		t.Fatalf("custom without model: err = %v, want an error mentioning model", err)
	}
	p, err := NewProvider(ProviderConfig{Name: "custom", BaseURL: "http://127.0.0.1:8791/v1", Model: "or-free"})
	if err != nil {
		t.Fatalf("custom without key: %v", err)
	}
	if p.Name() != "custom" {
		t.Fatalf("Name() = %q, want custom", p.Name())
	}
	if got := p.(*openAIProvider).cfg.BaseURL; got != "http://127.0.0.1:8791/v1" {
		t.Fatalf("custom BaseURL = %q, want the configured URL unchanged", got)
	}
	if got := p.(*openAIProvider).cfg.Model; got != "or-free" {
		t.Fatalf("custom Model = %q, want or-free", got)
	}
}

// Empty key means NO Authorization header at all (local endpoints
// such as the aggregator); a configured key is sent as Bearer,
// exactly like the other OpenAI-compatible providers.
func TestCustomProviderAuthHeader(t *testing.T) {
	cases := []struct {
		name    string
		apiKey  string
		wantSet bool
	}{
		{"no key sends no Authorization header", "", false},
		{"key sends Bearer", testKey, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/chat/completions" {
					t.Errorf("path = %q, want /v1/chat/completions", r.URL.Path)
				}
				_, set := r.Header["Authorization"]
				if set != tc.wantSet {
					t.Errorf("Authorization header present = %v, want %v (value %q)", set, tc.wantSet, r.Header.Get("Authorization"))
				}
				if tc.wantSet && r.Header.Get("Authorization") != "Bearer "+testKey {
					t.Errorf("Authorization = %q, want Bearer <key>", r.Header.Get("Authorization"))
				}
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Fatalf("decode request: %v", err)
				}
				if body["model"] != "or-free" {
					t.Errorf("model = %v, want or-free", body["model"])
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":3,"completion_tokens":1,"total_tokens":4}}`)
			}))
			defer srv.Close()
			p, err := NewProvider(ProviderConfig{Name: "custom", APIKey: tc.apiKey, BaseURL: srv.URL + "/v1", Model: "or-free"})
			if err != nil {
				t.Fatalf("NewProvider(custom): %v", err)
			}
			resp, err := p.Chat(context.Background(), sampleRequest())
			if err != nil {
				t.Fatalf("Chat: %v", err)
			}
			if resp.Message.Content != "ok" {
				t.Fatalf("content = %q, want ok", resp.Message.Content)
			}
		})
	}
}
