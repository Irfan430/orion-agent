// M-F1 (P3-1): the actual serving model a provider reports back
// (the or-free aggregator picks a concrete free model per call) is
// captured on ChatResponse so the footer can show it, not "or-free".
package model

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestChatCapturesServingModel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"model":"google/gemma-4-31b-it:free","choices":[{"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}],"usage":{"prompt_tokens":10,"completion_tokens":2,"total_tokens":12}}`)
	}))
	defer srv.Close()
	p, err := NewProvider(ProviderConfig{Name: "or-free", BaseURL: srv.URL, Model: "or-free"})
	if err != nil {
		t.Fatalf("NewProvider(or-free): %v", err)
	}
	resp, err := p.Chat(context.Background(), sampleRequest())
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if resp.ServingModel != "google/gemma-4-31b-it:free" {
		t.Errorf("ServingModel = %q, want the model the aggregator actually ran", resp.ServingModel)
	}
}

func TestStreamCapturesServingModel(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"model\":\"nvidia/nemotron-3-nano:free\",\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\n")
		fmt.Fprint(w, "data: {\"model\":\"nvidia/nemotron-3-nano:free\",\"choices\":[],\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":2,\"total_tokens\":12}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()
	p, err := NewProvider(ProviderConfig{Name: "or-free", BaseURL: srv.URL, Model: "or-free"})
	if err != nil {
		t.Fatalf("NewProvider(or-free): %v", err)
	}
	resp, err := p.Stream(context.Background(), sampleRequest(), func(string) error { return nil })
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	if resp.ServingModel != "nvidia/nemotron-3-nano:free" {
		t.Errorf("ServingModel = %q, want the streamed model id", resp.ServingModel)
	}
}
