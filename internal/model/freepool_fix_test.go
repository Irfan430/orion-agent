// M-H4 fix round 1 (review FAIL): tolerant catalog decode,
// never-paid failover suppression, duplicate/top_provider
// exclusion, exact decimal zero, catalog credential rotation,
// auth health isolation, per-call request budget.
package model

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// P1: live catalog shapes (pricing.overrides array,
// pricing.discount number) must not kill the whole catalog
// decode; a non-string pricing value disqualifies only its own
// model, other free models stay in the pool.
func TestFreePoolCatalogTolerantPricingShapes(t *testing.T) {
	body := catalogJSON(
		freeModel("a/good:free"),
		`{"id":"a/override-tier:free","context_length":131072,"pricing":{"prompt":"0","completion":"0","overrides":[{"min_prompt_tokens":100000,"prompt":"0.000001"}]},"supported_parameters":["tools"]}`,
		`{"id":"a/discounted:free","context_length":131072,"pricing":{"prompt":"0","completion":"0","discount":0.5},"supported_parameters":["tools"]}`,
		`{"id":"a/string-pricing:free","context_length":131072,"pricing":"free","supported_parameters":["tools"]}`,
		`{"id":"a/number-pricing:free","context_length":131072,"pricing":{"prompt":0,"completion":0},"supported_parameters":["tools"]}`,
	)
	models, err := parseFreePoolCatalog([]byte(body))
	if err != nil {
		t.Fatalf("parseFreePoolCatalog: %v (one odd model must not kill the catalog)", err)
	}
	if len(models) != 1 || models[0].ID != "a/good:free" {
		t.Errorf("pool = %+v, want only a/good:free (non-string pricing disqualifies its model)", models)
	}
}

// P2: a duplicated catalog id is ambiguous (listed free AND
// paid) and must be excluded entirely, in either order.
func TestFreePoolCatalogDuplicateIDExcluded(t *testing.T) {
	paid := `{"id":"a/dup:free","context_length":131072,"pricing":{"prompt":"0.000001","completion":"0.000002"},"supported_parameters":["tools"]}`
	for _, body := range []string{
		catalogJSON(freeModel("a/dup:free"), paid, freeModel("a/good:free")),
		catalogJSON(paid, freeModel("a/dup:free"), freeModel("a/good:free")),
		catalogJSON(freeModel("a/dup:free"), freeModel("a/dup:free"), freeModel("a/good:free")),
	} {
		models, err := parseFreePoolCatalog([]byte(body))
		if err != nil {
			t.Fatalf("parseFreePoolCatalog: %v", err)
		}
		if len(models) != 1 || models[0].ID != "a/good:free" {
			t.Errorf("pool = %+v, want only a/good:free (duplicate id excluded)", models)
		}
	}
}

// P2: top_provider.pricing nonzero excludes even when the
// top-level pricing is 0/0; provably-zero top_provider pricing
// (or none) keeps the model.
func TestFreePoolTopProviderPricingExcludes(t *testing.T) {
	body := catalogJSON(
		`{"id":"a/tp-paid:free","context_length":131072,"pricing":{"prompt":"0","completion":"0"},"supported_parameters":["tools"],"top_provider":{"context_length":131072,"pricing":{"prompt":"0.000001","completion":"0"}}}`,
		`{"id":"a/tp-discount:free","context_length":131072,"pricing":{"prompt":"0","completion":"0"},"supported_parameters":["tools"],"top_provider":{"context_length":131072,"pricing":{"discount":0.5}}}`,
		`{"id":"a/tp-free:free","context_length":131072,"pricing":{"prompt":"0","completion":"0"},"supported_parameters":["tools"],"top_provider":{"context_length":131072,"pricing":{"prompt":"0","completion":"0.0"}}}`,
		freeModel("a/good:free"),
	)
	models, err := parseFreePoolCatalog([]byte(body))
	if err != nil {
		t.Fatalf("parseFreePoolCatalog: %v", err)
	}
	got := map[string]bool{}
	for _, m := range models {
		got[m.ID] = true
	}
	if got["a/tp-paid:free"] || got["a/tp-discount:free"] {
		t.Errorf("pool = %+v, want top_provider-priced models excluded", models)
	}
	if !got["a/tp-free:free"] || !got["a/good:free"] || len(models) != 2 {
		t.Errorf("pool = %+v, want a/tp-free:free + a/good:free", models)
	}
}

// P3: priceIsZero is exact decimal-string zero — a tiny nonzero
// price that underflows float64 (1e-400) is still a price.
func TestPriceIsZeroExactDecimal(t *testing.T) {
	for _, s := range []string{"0", "0.0", "-0", "+0.00", "0e10", "0.000", " 0 ", ".0", "0."} {
		if !priceIsZero(s) {
			t.Errorf("priceIsZero(%q) = false, want true", s)
		}
	}
	for _, s := range []string{"1e-400", "1e-999", "0.0001", "-1", "-0.1", "NaN", "Inf", "+Inf", "0x0", "", ".", "abc", "1_0", "0e", "e0", "--0"} {
		if priceIsZero(s) {
			t.Errorf("priceIsZero(%q) = true, want false", s)
		}
	}
}

// P2 never-paid scope: EVERY pool-originated failure classifies
// FailoverNone, so the fallback chain can never continue the
// turn on another (paid) provider while the pool is enabled.
func TestFreePoolErrorsNeverFailOver(t *testing.T) {
	scenarios := []struct {
		name string
		fake *fakeFreePool
		fp   FreePoolConfig
		chat int // Chat calls; the last one's error is classified
	}{
		{"empty pool", &fakeFreePool{catalog: catalogJSON(
			`{"id":"vendor/paid","context_length":131072,"pricing":{"prompt":"0.1","completion":"0.2"},"supported_parameters":["tools"]}`,
		)}, FreePoolConfig{}, 1},
		{"catalog 500", &fakeFreePool{catalogCode: http.StatusInternalServerError}, FreePoolConfig{}, 1},
		{"catalog 401", &fakeFreePool{catalogCode: http.StatusUnauthorized}, FreePoolConfig{}, 1},
		{"exhausted 429", &fakeFreePool{
			catalog:    catalogJSON(freeModel("a/m1:free")),
			chatStatus: map[string]int{"a/m1:free": 429},
		}, FreePoolConfig{}, 1},
		{"auth 401", &fakeFreePool{
			catalog:    catalogJSON(freeModel("a/m1:free")),
			chatStatus: map[string]int{"a/m1:free": 401},
		}, FreePoolConfig{}, 1},
		{"all cooled", &fakeFreePool{
			catalog:    catalogJSON(freeModel("a/m1:free")),
			chatStatus: map[string]int{"a/m1:free": 429},
		}, FreePoolConfig{}, 2},
	}
	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			srv := httptest.NewServer(sc.fake.handler())
			defer srv.Close()
			rp := newPoolProvider(t, srv, sc.fp)
			var err error
			for i := 0; i < sc.chat; i++ {
				_, err = rp.Chat(context.Background(), toolReq())
			}
			if err == nil {
				t.Fatal("Chat succeeded, want pool error")
			}
			if got := ClassifyProviderError(err); got != FailoverNone {
				t.Errorf("ClassifyProviderError(%v) = %v, want none (pool failures never fail over to a paid provider)", err, got)
			}
		})
	}
	// Stream path likewise.
	fake := &fakeFreePool{
		catalog:    catalogJSON(freeModel("a/m1:free")),
		chatStatus: map[string]int{"a/m1:free": 503},
	}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	rp := newPoolProvider(t, srv, FreePoolConfig{})
	_, err := rp.Stream(context.Background(), toolReq(), func(string) error { return nil })
	if err == nil {
		t.Fatal("Stream succeeded, want error")
	}
	if got := ClassifyProviderError(err); got != FailoverNone {
		t.Errorf("ClassifyProviderError(stream %v) = %v, want none", err, got)
	}
}

// P3: catalog fetch rotates credentials on 401 like chat does —
// a revoked first key must not empty the pool when a later key
// works.
func TestFreePoolCatalogRotatesCredentials(t *testing.T) {
	t.Cleanup(ClearFreePoolRegistry) // S2: direct construction, no helper
	var mu sync.Mutex
	var catalogAuth []string
	mux := http.NewServeMux()
	mux.HandleFunc("/models", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		catalogAuth = append(catalogAuth, r.Header.Get("Authorization"))
		mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer good-key" {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"error":{"message":"bad key"}}`)
			return
		}
		fmt.Fprint(w, catalogJSON(freeModel("a/good:free")))
	})
	mux.HandleFunc("/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"model":"a/good:free","choices":[{"message":{"role":"assistant","content":"hi"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	p, err := NewProvider(ProviderConfig{
		Name: "openrouter", APIKey: "revoked-key", APIKeys: []string{"good-key"},
		BaseURL: srv.URL, Model: "vendor/paid", FreePool: FreePoolConfig{Enabled: true},
	})
	if err != nil {
		t.Fatalf("NewProvider: %v", err)
	}
	resp, err := p.Chat(context.Background(), toolReq())
	if err != nil {
		t.Fatalf("Chat: %v (catalog fetch must rotate off the revoked key)", err)
	}
	if resp.ServingModel != "a/good:free" {
		t.Errorf("ServingModel = %q, want a/good:free", resp.ServingModel)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(catalogAuth) != 2 || catalogAuth[0] != "Bearer revoked-key" || catalogAuth[1] != "Bearer good-key" {
		t.Errorf("catalog auth sequence = %v, want [revoked good]", catalogAuth)
	}
}

// P3: auth failures do not pollute model health — no attempt,
// failure, cooldown or escalation is recorded against the model
// for a bad key.
func TestFreePoolAuthDoesNotPolluteHealth(t *testing.T) {
	fake := &fakeFreePool{
		catalog:    catalogJSON(freeModel("a/m1:free")),
		chatStatus: map[string]int{"a/m1:free": 401},
	}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	rp := newPoolProvider(t, srv, FreePoolConfig{})
	if _, err := rp.Chat(context.Background(), toolReq()); err == nil {
		t.Fatal("Chat succeeded, want auth error")
	}
	stats, ok := FreePoolStats(rp)
	if !ok {
		t.Fatal("FreePoolStats not ok")
	}
	for _, rec := range stats {
		if rec.Attempts != 0 || rec.Failures != 0 || !rec.CooldownUntil.IsZero() {
			t.Errorf("stat after auth failure = %+v, want no attempt/failure/cooldown recorded", rec)
		}
	}
	// Key fixed: the model serves immediately (not cooled).
	fake.mu.Lock()
	fake.chatStatus["a/m1:free"] = 0
	fake.mu.Unlock()
	if _, err := rp.Chat(context.Background(), toolReq()); err != nil {
		t.Fatalf("Chat after key fix: %v", err)
	}
}

// Attempt-bound multiplication by keys: max_attempts distinct
// models, but each attempt may rotate through every key. The
// total HTTP requests per call is hard-capped regardless of key
// count.
func TestFreePoolRequestBudgetCapsKeyMultiplication(t *testing.T) {
	t.Cleanup(ClearFreePoolRegistry) // S2: direct construction, no helper
	var mu sync.Mutex
	requests := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/models", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests++
		mu.Unlock()
		fmt.Fprint(w, catalogJSON(freeModel("a/m1:free"), freeModel("a/m2:free")))
	})
	mux.HandleFunc("/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests++
		mu.Unlock()
		w.WriteHeader(http.StatusTooManyRequests)
		fmt.Fprint(w, `{"error":{"message":"throttled"}}`)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	keys := make([]string, 40)
	for i := range keys {
		keys[i] = fmt.Sprintf("key-%d", i)
	}
	p, err := NewProvider(ProviderConfig{
		Name: "openrouter", APIKeys: keys, BaseURL: srv.URL,
		Model: "vendor/paid", FreePool: FreePoolConfig{Enabled: true, MaxAttempts: 8},
	})
	if err != nil {
		t.Fatalf("NewProvider: %v", err)
	}
	if _, err := p.Chat(context.Background(), toolReq()); err == nil {
		t.Fatal("Chat succeeded, want throttled error")
	}
	mu.Lock()
	defer mu.Unlock()
	if requests > 32 {
		t.Errorf("total requests = %d, want <= 32 hard cap (8 models x 40 keys must not multiply unbounded)", requests)
	}
}

// P3: clearing the registry empties /usage pool lines (pool
// switched off / switched away from).
func TestFreePoolRegistryClear(t *testing.T) {
	fake := &fakeFreePool{catalog: catalogJSON(freeModel("a/good:free"))}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()
	rp := newPoolProvider(t, srv, FreePoolConfig{})
	if _, err := rp.Chat(context.Background(), toolReq()); err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if lines := FreePoolUsageLines(); len(lines) == 0 {
		t.Fatal("usage lines empty after pool ran, want stats")
	}
	ClearFreePoolRegistry()
	if lines := FreePoolUsageLines(); len(lines) != 0 {
		t.Errorf("usage lines after clear = %v, want none", lines)
	}
}

// Fix round 2 P1: an INTERNAL deadline (catalog discovery
// timeout, chat/stream totalTimeout) firing while the caller
// context is still alive is a pool failure, not caller
// cancellation: it must classify FailoverNone so the fallback
// chain cannot continue the turn on a paid provider. Only a
// caller-context cancellation/deadline passes through bare.
func TestFreePoolInternalTimeoutsNeverFailOver(t *testing.T) {
	hang := func(w http.ResponseWriter, r *http.Request) {
		// Drain the body so the server notices the client
		// disconnect, and bound the block so srv.Close can
		// never hang the suite (same pattern as timeout_test).
		_, _ = io.Copy(io.Discard, r.Body)
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}
	assertPoolTimeout := func(t *testing.T, ctx context.Context, err error) {
		t.Helper()
		if err == nil {
			t.Fatal("call succeeded, want internal timeout error")
		}
		if ctx.Err() != nil {
			t.Fatalf("caller ctx done (%v); probe must keep it alive", ctx.Err())
		}
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("error = %v, want it to wrap context.DeadlineExceeded", err)
		}
		if got := ClassifyProviderError(err); got != FailoverNone {
			t.Errorf("ClassifyProviderError(%v) = %v, want none (internal pool timeout must never fail over to a paid provider)", err, got)
		}
	}

	t.Run("catalog discovery timeout", func(t *testing.T) {
		old := freePoolDiscoveryTimeout
		freePoolDiscoveryTimeout = 300 * time.Millisecond
		t.Cleanup(func() { freePoolDiscoveryTimeout = old })
		mux := http.NewServeMux()
		mux.HandleFunc("/models", hang)
		srv := httptest.NewServer(mux)
		defer srv.Close()
		rp := newPoolProvider(t, srv, FreePoolConfig{})
		ctx := context.Background()
		_, err := rp.Chat(ctx, toolReq())
		assertPoolTimeout(t, ctx, err)
		// Negative-cached discovery failure: the stored internal
		// timeout is re-served to the next call and must still
		// classify as a pool failure, not transient.
		_, err = rp.Chat(ctx, toolReq())
		assertPoolTimeout(t, ctx, err)
	})

	t.Run("chat total timeout", func(t *testing.T) {
		setTestTimeouts(t, 5*time.Second, 5*time.Second, 300*time.Millisecond)
		mux := http.NewServeMux()
		mux.HandleFunc("/models", func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, catalogJSON(freeModel("a/m1:free")))
		})
		mux.HandleFunc("/chat/completions", hang)
		srv := httptest.NewServer(mux)
		defer srv.Close()
		rp := newPoolProvider(t, srv, FreePoolConfig{})
		ctx := context.Background()
		_, err := rp.Chat(ctx, toolReq())
		assertPoolTimeout(t, ctx, err)
	})

	t.Run("stream total timeout", func(t *testing.T) {
		setTestTimeouts(t, 5*time.Second, 5*time.Second, 300*time.Millisecond)
		mux := http.NewServeMux()
		mux.HandleFunc("/models", func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, catalogJSON(freeModel("a/m1:free")))
		})
		mux.HandleFunc("/chat/completions", hang)
		srv := httptest.NewServer(mux)
		defer srv.Close()
		rp := newPoolProvider(t, srv, FreePoolConfig{})
		ctx := context.Background()
		_, err := rp.Stream(ctx, toolReq(), func(string) error { return nil })
		assertPoolTimeout(t, ctx, err)
	})

	t.Run("stream total timeout after first chunk", func(t *testing.T) {
		setTestTimeouts(t, 5*time.Second, 5*time.Second, 300*time.Millisecond)
		mux := http.NewServeMux()
		mux.HandleFunc("/models", func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, catalogJSON(freeModel("a/m1:free")))
		})
		mux.HandleFunc("/chat/completions", func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {\"model\":\"a/m1:free\",\"choices\":[{\"delta\":{\"content\":\"partial\"}}]}\n\n")
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			select {
			case <-r.Context().Done():
			case <-time.After(2 * time.Second):
			}
		})
		srv := httptest.NewServer(mux)
		defer srv.Close()
		rp := newPoolProvider(t, srv, FreePoolConfig{})
		ctx := context.Background()
		var chunks []string
		_, err := rp.Stream(ctx, toolReq(), func(c string) error {
			chunks = append(chunks, c)
			return nil
		})
		assertPoolTimeout(t, ctx, err)
		if len(chunks) != 1 || chunks[0] != "partial" {
			t.Errorf("chunks = %v, want [partial] (probe must time out mid-stream)", chunks)
		}
	})

	t.Run("caller deadline passes bare", func(t *testing.T) {
		mux := http.NewServeMux()
		mux.HandleFunc("/models", hang)
		srv := httptest.NewServer(mux)
		defer srv.Close()
		rp := newPoolProvider(t, srv, FreePoolConfig{})
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		_, err := rp.Chat(ctx, toolReq())
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("error = %v, want caller context.DeadlineExceeded", err)
		}
		var poolErr *freePoolError
		if errors.As(err, &poolErr) {
			t.Errorf("error = %v, want bare caller deadline, not a pool failure", err)
		}
	})
}

// Fix round 2 P3: duplicate-id exclusion must count a duplicate
// entry even when that entry is malformed in a typed field
// (string context_length, non-array supported_parameters, ...):
// a malformed second listing still makes the id ambiguous.
func TestFreePoolCatalogMalformedDuplicateExcluded(t *testing.T) {
	malformed := []string{
		`{"id":"a/dup:free","context_length":"131072","pricing":{"prompt":"0","completion":"0"},"supported_parameters":["tools"]}`,
		`{"id":"a/dup:free","context_length":131072,"pricing":{"prompt":"0","completion":"0"},"supported_parameters":"tools"}`,
		`{"id":"a/dup:free","context_length":131072,"pricing":{"prompt":"0","completion":"0"},"supported_parameters":["tools"],"top_provider":{"context_length":"131072"}}`,
		`{"id":"a/dup:free","context_length":131072,"pricing":{"prompt":"0","completion":"0"},"supported_parameters":["tools"],"architecture":{"input_modalities":"image"}}`,
	}
	for _, bad := range malformed {
		for _, body := range []string{
			catalogJSON(freeModel("a/dup:free"), bad, freeModel("a/good:free")),
			catalogJSON(bad, freeModel("a/dup:free"), freeModel("a/good:free")),
		} {
			models, err := parseFreePoolCatalog([]byte(body))
			if err != nil {
				t.Fatalf("parseFreePoolCatalog: %v", err)
			}
			if len(models) != 1 || models[0].ID != "a/good:free" {
				t.Errorf("pool = %+v, want only a/good:free (malformed duplicate still excludes the id); body %s", models, body)
			}
		}
	}
}

// Test/CI S2 (census entry 6, proof P-a seeded collision): pool
// tests must not inherit each other's registry state. One server
// (identical BaseURL, the port-reuse collision shape), two
// subtests through the helper: the first cools the only model,
// the second must still attempt it with fresh state. Before S2
// both subtests shared key+URL, so the second saw all-cooled and
// made zero attempts.
func TestFreePoolTestIsolationSeededCollision(t *testing.T) {
	fake := &fakeFreePool{
		catalog:    catalogJSON(freeModel("a/m1:free")),
		chatStatus: map[string]int{"a/m1:free": 429},
	}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()

	t.Run("first cools the model", func(t *testing.T) {
		rp := newPoolProvider(t, srv, FreePoolConfig{CooldownSeconds: 300})
		if _, err := rp.Chat(context.Background(), toolReq()); err == nil {
			t.Fatal("first Chat succeeded, want 429 error")
		}
		if _, chats := fake.calls(); len(chats) != 1 {
			t.Fatalf("attempts = %v, want exactly 1", chats)
		}
	})
	t.Run("second starts fresh", func(t *testing.T) {
		rp := newPoolProvider(t, srv, FreePoolConfig{CooldownSeconds: 300})
		if _, err := rp.Chat(context.Background(), toolReq()); err == nil {
			t.Fatal("second Chat succeeded, want 429 error")
		}
		if _, chats := fake.calls(); len(chats) != 2 {
			t.Errorf("attempts = %v, want 2 total (second test inherited cooldown state)", chats)
		}
	})
}
