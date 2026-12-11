// Live context-window detection tests (P2-2): DetectContextWindow
// probes {base_url}/models for OpenAI-compatible providers, the
// detected window overrides the static table, and every probe
// failure falls back to the static table — never an error, never
// a guessed number.
package model

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// resetProbeCache isolates a test from the process-wide probe
// cache and restores the clock/timeout vars afterwards.
func resetProbeCache(t *testing.T) {
	t.Helper()
	contextWindowCacheMu.Lock()
	contextWindowCache = map[string]*contextWindowCacheEntry{}
	contextWindowCacheMu.Unlock()
	oldNow, oldTimeout := contextWindowNow, contextWindowProbeTimeout
	t.Cleanup(func() {
		contextWindowNow, contextWindowProbeTimeout = oldNow, oldTimeout
		contextWindowCacheMu.Lock()
		contextWindowCache = map[string]*contextWindowCacheEntry{}
		contextWindowCacheMu.Unlock()
	})
}

// modelsServer serves body at /v1/models and counts probes. Any
// other path is a 404, like a real OpenAI-compatible endpoint.
func modelsServer(t *testing.T, body string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var probes atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		probes.Add(1)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv, &probes
}

func TestDetectContextWindowOverridesStatic(t *testing.T) {
	resetProbeCache(t)
	// OpenRouter-shaped entry (context_length) for a model whose
	// static window is 128000, plus a brand-new model that is in
	// no static table: both must be detected from the probe.
	srv, probes := modelsServer(t, `{"object":"list","data":[
		{"id":"gpt-4o-mini","object":"model","context_length":400000},
		{"id":"brand-new/free-model:free","object":"model","context_window_tokens":777000}
	]}`)
	p, err := NewProvider(ProviderConfig{Name: "openai", APIKey: testKey, BaseURL: srv.URL + "/v1", Model: "gpt-4o-mini"})
	if err != nil {
		t.Fatalf("NewProvider: %v", err)
	}
	if got := p.(ContextWindowProvider).ContextWindow(); got != 128000 {
		t.Fatalf("ContextWindow before probe = %d, want static 128000", got)
	}
	w, detected := DetectContextWindow(context.Background(), p)
	if !detected || w != 400000 {
		t.Fatalf("DetectContextWindow = (%d, %v), want (400000, true)", w, detected)
	}
	if got := p.(ContextWindowProvider).ContextWindow(); got != 400000 {
		t.Fatalf("ContextWindow after probe = %d, want detected 400000", got)
	}
	// A provider built later for the new model at the same base
	// URL reads the cached probe: detected without a code change
	// and without a second probe.
	p2, err := NewProvider(ProviderConfig{Name: "custom", BaseURL: srv.URL + "/v1", Model: "brand-new/free-model:free"})
	if err != nil {
		t.Fatalf("NewProvider(custom): %v", err)
	}
	if got := p2.(ContextWindowProvider).ContextWindow(); got != 777000 {
		t.Fatalf("ContextWindow(new model) = %d, want detected 777000", got)
	}
	if n := probes.Load(); n != 1 {
		t.Fatalf("probes = %d, want 1", n)
	}
}

func TestDetectContextWindowAggregatorShape(t *testing.T) {
	resetProbeCache(t)
	// Shape recorded from the live aggregator GET /v1/models on
	// 2026-12-11: the virtual or-free entry carries
	// context_window_tokens (not context_length), pool entries
	// carry the same field plus cooling_down. The or-free value
	// here is deliberately NOT 1048576, so a pass proves the
	// window is re-read from the aggregator, not hardcoded.
	srv, _ := modelsServer(t, `{"object":"list","data":[
		{"id":"or-free","object":"model","owned_by":"orfree","context_window_tokens":2097152,"supports_tools":true,"pricing":{"input":0,"output":0}},
		{"id":"google/gemma-4-31b-it:free","object":"model","owned_by":"openrouter","context_window_tokens":262144,"supports_tools":true,"pricing":{"input":0,"output":0},"cooling_down":false}
	]}`)
	p, err := NewProvider(ProviderConfig{Name: "or-free", BaseURL: srv.URL + "/v1", Model: "or-free"})
	if err != nil {
		t.Fatalf("NewProvider(or-free): %v", err)
	}
	w, detected := DetectContextWindow(context.Background(), p)
	if !detected || w != 2097152 {
		t.Fatalf("DetectContextWindow(or-free) = (%d, %v), want (2097152, true) re-read from aggregator", w, detected)
	}
}

func TestDetectContextWindowOpenRouterTopProvider(t *testing.T) {
	resetProbeCache(t)
	// OpenRouter reports the model-wide context_length and the
	// per-route top_provider.context_length; the conservative
	// per-route figure wins (same rule the static table used).
	srv, _ := modelsServer(t, `{"data":[
		{"id":"deepseek/deepseek-chat","context_length":163840,"top_provider":{"context_length":128000}}
	]}`)
	p, err := NewProvider(ProviderConfig{Name: "openrouter", APIKey: testKey, BaseURL: srv.URL + "/v1", Model: "deepseek/deepseek-chat"})
	if err != nil {
		t.Fatalf("NewProvider: %v", err)
	}
	w, detected := DetectContextWindow(context.Background(), p)
	if !detected || w != 128000 {
		t.Fatalf("DetectContextWindow = (%d, %v), want (128000, true) top_provider figure", w, detected)
	}
}

func TestDetectContextWindowProbeFailureFallsBack(t *testing.T) {
	cases := []struct {
		name    string
		handler http.HandlerFunc
	}{
		{"http 500", func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "boom", http.StatusInternalServerError)
		}},
		{"malformed json", func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"data": [not json`)
		}},
		{"missing context field", func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"object":"list","data":[{"id":"gpt-4o-mini","object":"model"}]}`)
		}},
		{"model absent", func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"object":"list","data":[{"id":"other-model","context_length":999000}]}`)
		}},
		{"zero window", func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"object":"list","data":[{"id":"gpt-4o-mini","context_length":0}]}`)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resetProbeCache(t)
			srv := httptest.NewServer(tc.handler)
			defer srv.Close()
			p, err := NewProvider(ProviderConfig{Name: "openai", APIKey: testKey, BaseURL: srv.URL + "/v1", Model: "gpt-4o-mini"})
			if err != nil {
				t.Fatalf("NewProvider: %v", err)
			}
			w, detected := DetectContextWindow(context.Background(), p)
			if detected || w != 128000 {
				t.Fatalf("DetectContextWindow = (%d, %v), want static fallback (128000, false)", w, detected)
			}
			if got := p.(ContextWindowProvider).ContextWindow(); got != 128000 {
				t.Fatalf("ContextWindow = %d, want static 128000", got)
			}
		})
	}
	t.Run("unreachable endpoint", func(t *testing.T) {
		resetProbeCache(t)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
		url := srv.URL
		srv.Close() // nothing listens now
		p, err := NewProvider(ProviderConfig{Name: "or-free", BaseURL: url + "/v1", Model: "or-free"})
		if err != nil {
			t.Fatalf("NewProvider: %v", err)
		}
		w, detected := DetectContextWindow(context.Background(), p)
		if detected || w != orFreeVirtualModelWindow {
			t.Fatalf("DetectContextWindow = (%d, %v), want documented fallback (%d, false)", w, detected, orFreeVirtualModelWindow)
		}
	})
	t.Run("slow endpoint times out bounded", func(t *testing.T) {
		resetProbeCache(t)
		contextWindowProbeTimeout = 50 * time.Millisecond
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-r.Context().Done():
			case <-time.After(5 * time.Second):
			}
		}))
		defer srv.Close()
		p, err := NewProvider(ProviderConfig{Name: "openai", APIKey: testKey, BaseURL: srv.URL + "/v1", Model: "gpt-4o-mini"})
		if err != nil {
			t.Fatalf("NewProvider: %v", err)
		}
		start := time.Now()
		w, detected := DetectContextWindow(context.Background(), p)
		if elapsed := time.Since(start); elapsed > 2*time.Second {
			t.Fatalf("DetectContextWindow took %v, want bounded by the probe timeout", elapsed)
		}
		if detected || w != 128000 {
			t.Fatalf("DetectContextWindow = (%d, %v), want static fallback (128000, false)", w, detected)
		}
	})
}

func TestDetectContextWindowTTLCache(t *testing.T) {
	resetProbeCache(t)
	var mu sync.Mutex
	window := 400000
	var probes atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		probes.Add(1)
		mu.Lock()
		win := window
		mu.Unlock()
		fmt.Fprintf(w, `{"data":[{"id":"gpt-4o-mini","context_length":%d}]}`, win)
	}))
	defer srv.Close()
	now := time.Now()
	contextWindowNow = func() time.Time { return now }

	p, err := NewProvider(ProviderConfig{Name: "openai", APIKey: testKey, BaseURL: srv.URL + "/v1", Model: "gpt-4o-mini"})
	if err != nil {
		t.Fatalf("NewProvider: %v", err)
	}
	if w, detected := DetectContextWindow(context.Background(), p); !detected || w != 400000 {
		t.Fatalf("first Detect = (%d, %v), want (400000, true)", w, detected)
	}
	// Second build within the TTL: served from cache, no re-probe,
	// even though the endpoint now reports a different window.
	mu.Lock()
	window = 500000
	mu.Unlock()
	p2, err := NewProvider(ProviderConfig{Name: "openai", APIKey: testKey, BaseURL: srv.URL + "/v1", Model: "gpt-4o-mini"})
	if err != nil {
		t.Fatalf("NewProvider #2: %v", err)
	}
	if w, detected := DetectContextWindow(context.Background(), p2); !detected || w != 400000 {
		t.Fatalf("cached Detect = (%d, %v), want (400000, true)", w, detected)
	}
	if n := probes.Load(); n != 1 {
		t.Fatalf("probes within TTL = %d, want 1", n)
	}
	// Past the TTL the next Detect re-probes and picks up the
	// changed window.
	now = now.Add(contextWindowCacheTTL + time.Second)
	if w, detected := DetectContextWindow(context.Background(), p2); !detected || w != 500000 {
		t.Fatalf("post-TTL Detect = (%d, %v), want (500000, true)", w, detected)
	}
	if n := probes.Load(); n != 2 {
		t.Fatalf("probes after TTL = %d, want 2", n)
	}
}

func TestDetectContextWindowNonOpenAICompatibleStatic(t *testing.T) {
	resetProbeCache(t)
	// Anthropic and Ollama do not expose a window on an
	// OpenAI-shaped /models endpoint, so they are never probed:
	// static table only, and the endpoint sees no request.
	var probes atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		probes.Add(1)
		fmt.Fprint(w, `{"data":[{"id":"claude-sonnet-4-5","context_length":999000}]}`)
	}))
	defer srv.Close()
	for _, tc := range []struct {
		cfg  ProviderConfig
		want int
	}{
		{ProviderConfig{Name: "anthropic", APIKey: testKey, BaseURL: srv.URL + "/v1", Model: "claude-sonnet-4-5"}, 200000},
		{ProviderConfig{Name: "ollama", BaseURL: srv.URL, Model: "llama3.1"}, 131072},
	} {
		p, err := NewProvider(tc.cfg)
		if err != nil {
			t.Fatalf("NewProvider(%s): %v", tc.cfg.Name, err)
		}
		w, detected := DetectContextWindow(context.Background(), p)
		if detected || w != tc.want {
			t.Fatalf("DetectContextWindow(%s) = (%d, %v), want static (%d, false)", tc.cfg.Name, w, detected, tc.want)
		}
	}
	if n := probes.Load(); n != 0 {
		t.Fatalf("probes to non-OpenAI-compatible providers = %d, want 0", n)
	}
}
