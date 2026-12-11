// Package model — live context-window detection (P2-2).
//
// The static tables in context_window.go go stale the day a
// provider ships a model with a different window, and the local
// aggregator's virtual "or-free" window moves with its live free
// pool. So at startup the app probes {base_url}/models for
// OpenAI-compatible providers (DetectContextWindow, called from
// app.Build) and a reported window overrides the static table for
// that model. The probe result — the whole model list, not just
// the configured model — is cached per base URL for
// contextWindowCacheTTL, so a provider built later at the same
// endpoint (a /model switch, a fallback leg, a per-chat override)
// reads the cached windows with no network call, and a new free
// model is detected without a code change.
//
// Failure is never fatal and never invents a number: any probe
// error (unreachable, non-200, malformed, missing field, model
// absent) leaves the static table in charge, and the failure is
// cached for the TTL so a dead endpoint is not re-probed on every
// build. The probe is a single attempt bounded by
// contextWindowProbeTimeout — no retries — so startup is delayed
// by at most that bound when the endpoint is down, and not at
// all when it answers. NewProvider itself never probes: provider
// construction stays pure (tests build providers against default
// URLs and fake keys and must make no request), and only the
// app's startup path opts into the network call.
//
// After the TTL expires, ContextWindow keeps serving the stale
// detected value and refreshes the cache in the background
// (single-flight per base URL), so a long-running daemon picks
// up pool/catalog changes without a restart and without blocking
// a turn. A failed refresh keeps the stale windows and waits
// another TTL before retrying.
//
// Anthropic and Ollama are not probed: neither exposes a context
// window on an OpenAI-shaped /models endpoint (Anthropic's
// /v1/models carries no window field; Ollama's window lives
// behind /api/show per model). They keep the static table.
package model

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// contextWindowCacheTTL bounds how long a /models probe result
// (success or failure) is trusted before a re-probe. Ten minutes
// matches the aggregator's own pool-rebuild cadence: a shorter
// TTL would probe more often than the pool can change, a longer
// one would serve a stale pool window after it does.
const contextWindowCacheTTL = 10 * time.Minute

// contextWindowProbeTimeout bounds the single startup probe
// attempt. The aggregator is loopback and answers in
// milliseconds; a hosted endpoint that cannot answer /models in
// 3s is treated as unavailable and the static table applies. A
// var so tests can shrink it against a slow fake server.
var contextWindowProbeTimeout = 3 * time.Second

// contextWindowNow is the cache clock, a var so TTL tests can
// advance time instead of sleeping.
var contextWindowNow = time.Now

// maxDetectedContextWindow is a sanity ceiling for a reported
// window: the largest real windows are ~10M tokens, so a report
// above 100M is malformed input, not a window to budget against.
const maxDetectedContextWindow = 100_000_000

// maxModelsResponseBytes caps a /models body. OpenRouter's full
// catalog is the largest expected response (hundreds of models);
// 16 MiB leaves generous headroom while bounding memory. A body
// over the cap fails the probe and the static table applies.
const maxModelsResponseBytes = 16 << 20

// contextWindowCacheEntry is one base URL's probe result.
type contextWindowCacheEntry struct {
	// windows maps normalised model id -> detected window.
	// Nil when the last probe failed or reported no windows.
	windows map[string]int
	// fetchedAt is when the last probe (success or failure)
	// completed, on the contextWindowNow clock.
	fetchedAt time.Time
	// refreshing is true while a background refresh goroutine
	// owns this entry (single-flight).
	refreshing bool
}

var (
	contextWindowCacheMu sync.Mutex
	contextWindowCache   = map[string]*contextWindowCacheEntry{}
)

// contextWindowCacheKey normalises a base URL for cache keying:
// the same endpoint with and without a trailing slash is one
// entry.
func contextWindowCacheKey(baseURL string) string {
	return strings.TrimSuffix(strings.TrimSpace(baseURL), "/")
}

// DetectContextWindow probes p's /models endpoint (or serves the
// TTL cache) and reports the effective window for p's configured
// model: the detected window and true when the endpoint reported
// one, otherwise the static-table window and false. It never
// returns an error and never blocks longer than
// contextWindowProbeTimeout: probe failure is a fallback, not a
// startup failure. Non-OpenAI-compatible providers (Anthropic,
// Ollama) and providers with no base URL are not probed and
// report their static window.
func DetectContextWindow(ctx context.Context, p Provider) (int, bool) {
	op, ok := p.(*openAIProvider)
	if !ok || contextWindowCacheKey(op.cfg.BaseURL) == "" {
		w, _ := ContextWindow(p)
		return w, false
	}
	key := contextWindowCacheKey(op.cfg.BaseURL)
	contextWindowCacheMu.Lock()
	if entry, hit := contextWindowCache[key]; hit &&
		contextWindowNow().Sub(entry.fetchedAt) < contextWindowCacheTTL {
		w, detected := entry.windows[normaliseModel(op.cfg.Model)]
		contextWindowCacheMu.Unlock()
		if detected {
			return w, true
		}
		return op.staticContextWindow(), false
	}
	contextWindowCacheMu.Unlock()

	windows, probed := probeContextWindows(ctx, op)
	storeContextWindows(key, windows, probed)
	if probed {
		if w, detected := windows[normaliseModel(op.cfg.Model)]; detected {
			return w, true
		}
	}
	return op.staticContextWindow(), false
}

// cachedContextWindow returns the detected window for p's model
// from the probe cache, if any. It never probes synchronously:
// an expired entry triggers one background refresh and the stale
// value (if any) is served meanwhile. A base URL that was never
// probed reports no detected window — construction and
// ContextWindow stay network-free.
func (p *openAIProvider) cachedContextWindow() (int, bool) {
	key := contextWindowCacheKey(p.cfg.BaseURL)
	if key == "" {
		return 0, false
	}
	contextWindowCacheMu.Lock()
	entry, hit := contextWindowCache[key]
	if !hit {
		contextWindowCacheMu.Unlock()
		return 0, false
	}
	w, detected := entry.windows[normaliseModel(p.cfg.Model)]
	expired := contextWindowNow().Sub(entry.fetchedAt) >= contextWindowCacheTTL
	if expired && !entry.refreshing {
		entry.refreshing = true
		// Snapshot the provider fields the refresh needs; the
		// goroutine must not race a caller mutating p.
		snapshot := &openAIProvider{name: p.name, cfg: p.cfg, client: p.client, pool: p.pool}
		go refreshContextWindows(key, snapshot)
	}
	contextWindowCacheMu.Unlock()
	return w, detected
}

// refreshContextWindows re-probes one base URL in the background
// and updates its cache entry, clearing the single-flight flag.
func refreshContextWindows(key string, p *openAIProvider) {
	windows, probed := probeContextWindows(context.Background(), p)
	storeContextWindows(key, windows, probed)
}

// storeContextWindows records a probe outcome. A successful
// probe replaces the windows (even with an empty set: the
// endpoint answered and reported no windows). A failed probe
// keeps any stale windows — they were real when reported — and
// only advances fetchedAt, so the next attempt waits a TTL.
func storeContextWindows(key string, windows map[string]int, probed bool) {
	contextWindowCacheMu.Lock()
	defer contextWindowCacheMu.Unlock()
	entry, hit := contextWindowCache[key]
	if !hit {
		entry = &contextWindowCacheEntry{}
		contextWindowCache[key] = entry
	}
	if probed {
		entry.windows = windows
	}
	entry.fetchedAt = contextWindowNow()
	entry.refreshing = false
}

// modelsListEntry is one entry of an OpenAI-shaped /models
// response. Window fields are pointers so "absent" is distinct
// from zero; float64 so a server sending 262144.0 still parses.
type modelsListEntry struct {
	ID                  string   `json:"id"`
	ContextWindowTokens *float64 `json:"context_window_tokens"`
	ContextLength       *float64 `json:"context_length"`
	ContextWindow       *float64 `json:"context_window"`
	MaxModelLen         *float64 `json:"max_model_len"`
	TopProvider         *struct {
		ContextLength *float64 `json:"context_length"`
	} `json:"top_provider"`
}

// window returns the entry's reported window, or 0 when it
// reports none (or only implausible values). Precedence:
// context_window_tokens (the local aggregator's field, recorded
// from its live /v1/models 2026-12-11), then OpenRouter's
// conservative per-route top_provider.context_length, then the
// model-wide context_length, then context_window / max_model_len
// (other OpenAI-compatible servers, e.g. vLLM).
func (e modelsListEntry) window() int {
	candidates := []*float64{e.ContextWindowTokens}
	if e.TopProvider != nil {
		candidates = append(candidates, e.TopProvider.ContextLength)
	}
	candidates = append(candidates, e.ContextLength, e.ContextWindow, e.MaxModelLen)
	for _, c := range candidates {
		if c == nil {
			continue
		}
		if w := int(*c); w > 0 && w <= maxDetectedContextWindow {
			return w
		}
	}
	return 0
}

// probeContextWindows performs the single bounded GET
// {base_url}/models attempt and parses the reported windows.
// ok=false means the probe failed for any reason; the caller
// falls back to the static table. The configured API key is sent
// when present (DeepSeek's /models requires it; the aggregator
// and OpenRouter answer without), never logged.
func probeContextWindows(ctx context.Context, p *openAIProvider) (map[string]int, bool) {
	ctx, cancel := context.WithTimeout(ctx, contextWindowProbeTimeout)
	defer cancel()
	url := contextWindowCacheKey(p.cfg.BaseURL) + "/models"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, false
	}
	for k, v := range p.headers() {
		if k == "Content-Type" {
			continue // a GET with no body carries no content type
		}
		req.Header.Set(k, v)
	}
	client := p.client
	if client == nil {
		client = sharedHTTPClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, false
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxModelsResponseBytes+1))
	if err != nil || len(body) > maxModelsResponseBytes {
		return nil, false
	}
	var list struct {
		Data []modelsListEntry `json:"data"`
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, false
	}
	windows := map[string]int{}
	for _, entry := range list.Data {
		if w := entry.window(); w > 0 {
			windows[normaliseModel(entry.ID)] = w
		}
	}
	return windows, true
}
