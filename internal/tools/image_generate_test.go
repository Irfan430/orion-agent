package tools

// M-C9a (P2-8a): image_generate behind an OpenAI-compatible
// /images/generations endpoint, config-gated OFF by default.
// Every test here uses a fake endpoint (httptest) — no paid
// provider, no live spend.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/irfan/orion/internal/permissions"
)

// 1x1 transparent PNG.
var testPNG, _ = base64.StdEncoding.DecodeString(
	"iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8Xw8AAwMCAO+ip1sAAAAASUVORK5CYII=")

func imageGenToolForTest(t *testing.T, srv *httptest.Server, keys []string) (*imageGenerateTool, string) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "generated")
	tool := newImageGenerateTool(ImageGenDeps{
		Provider:  "custom",
		BaseURL:   srv.URL + "/v1",
		Model:     "fake-image-1",
		APIKeys:   keys,
		OutputDir: out,
	})
	return tool, out
}

func okImageHandler(t *testing.T, hits *atomic.Int32, lastAuth, lastBody *atomic.Value) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.URL.Path != "/v1/images/generations" {
			t.Errorf("path = %q, want /v1/images/generations", r.URL.Path)
		}
		if r.Method != http.MethodPost {
			t.Errorf("method = %q, want POST", r.Method)
		}
		lastAuth.Store(r.Header.Get("Authorization"))
		body, _ := io.ReadAll(r.Body)
		lastBody.Store(string(body))
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"created":1,"data":[{"b64_json":%q,"revised_prompt":"a red cat, revised"}]}`,
			base64.StdEncoding.EncodeToString(testPNG))
	}
}

func TestImageGenerateGatedOffByDefault(t *testing.T) {
	tool := newImageGenerateTool(ImageGenDeps{})
	_, err := tool.Execute(context.Background(), json.RawMessage(`{"prompt":"a cat"}`))
	if err == nil {
		t.Fatal("Execute with zero deps succeeded, want not-configured error")
	}
	if !strings.Contains(err.Error(), "not configured") || !strings.Contains(err.Error(), "image_generation") {
		t.Fatalf("error = %v, want a clear not-configured message naming image_generation", err)
	}
	// The default registry carries the tool (deferred, catalogued)
	// but gated off: DefaultRegistry has no image config.
	reg, err := DefaultRegistry()
	if err != nil {
		t.Fatalf("DefaultRegistry: %v", err)
	}
	registered, ok := reg.Get("image_generate")
	if !ok {
		t.Fatal("image_generate not in DefaultRegistry")
	}
	if IsCoreTool("image_generate") {
		t.Fatal("image_generate is a core tool, want deferred")
	}
	if _, err := registered.Execute(context.Background(), json.RawMessage(`{"prompt":"a cat"}`)); err == nil ||
		!strings.Contains(err.Error(), "not configured") {
		t.Fatalf("default-registry Execute err = %v, want not-configured", err)
	}
	if got := registered.(RiskClasser).RiskClass(); got != permissions.ClassNetwork {
		t.Fatalf("RiskClass = %v, want ClassNetwork (approval-gated like web/screenshot)", got)
	}
}

func TestImageGenerateSuccessSavesFile(t *testing.T) {
	var hits atomic.Int32
	var lastAuth, lastBody atomic.Value
	srv := httptest.NewServer(okImageHandler(t, &hits, &lastAuth, &lastBody))
	defer srv.Close()
	tool, out := imageGenToolForTest(t, srv, []string{"test-key-1"})

	result, err := tool.Execute(context.Background(), json.RawMessage(`{"prompt":"a red cat","size":"1024x1024"}`))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("endpoint hits = %d, want 1", hits.Load())
	}
	if got := lastAuth.Load(); got != "Bearer test-key-1" {
		t.Fatalf("Authorization = %v, want Bearer test-key-1", got)
	}
	var req map[string]any
	if err := json.Unmarshal([]byte(lastBody.Load().(string)), &req); err != nil {
		t.Fatalf("request body not JSON: %v", err)
	}
	if req["model"] != "fake-image-1" || req["prompt"] != "a red cat" || req["n"] != float64(1) ||
		req["size"] != "1024x1024" || req["response_format"] != "b64_json" {
		t.Fatalf("request = %v, want model/prompt/n=1/size/response_format=b64_json", req)
	}
	entries, err := os.ReadDir(out)
	if err != nil {
		t.Fatalf("ReadDir output: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("output dir has %d files, want 1", len(entries))
	}
	path := filepath.Join(out, entries[0].Name())
	if !strings.HasSuffix(path, ".png") || strings.Contains(entries[0].Name(), " ") {
		t.Fatalf("saved file %q, want a space-free .png name (MEDIA path token)", path)
	}
	saved, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(saved) != string(testPNG) {
		t.Fatalf("saved bytes differ from provider bytes (%d vs %d)", len(saved), len(testPNG))
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Fatalf("saved file mode = %o, want 600", info.Mode().Perm())
	}
	if !strings.Contains(result, path) || !strings.Contains(result, "MEDIA:"+path) {
		t.Fatalf("result = %q, want the saved path and a MEDIA: line for it", result)
	}
}

func TestImageGenerateGPTImageOmitsResponseFormat(t *testing.T) {
	// gpt-image-* rejects response_format (always returns b64_json);
	// sending it would 400 a funded OpenAI config.
	var hits atomic.Int32
	var lastAuth, lastBody atomic.Value
	srv := httptest.NewServer(okImageHandler(t, &hits, &lastAuth, &lastBody))
	defer srv.Close()
	tool, _ := imageGenToolForTest(t, srv, nil)
	tool.deps.Model = "gpt-image-1"
	if _, err := tool.Execute(context.Background(), json.RawMessage(`{"prompt":"a cat"}`)); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if strings.Contains(lastBody.Load().(string), "response_format") {
		t.Fatalf("request %s carries response_format for a gpt-image model", lastBody.Load())
	}
	if got := lastAuth.Load(); got != "" {
		t.Fatalf("Authorization = %v, want none for a keyless endpoint", got)
	}
}

func TestImageGenerateKeyRotationOnAuthRejection(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		if r.Header.Get("Authorization") == "Bearer bad-key" {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"error":{"message":"invalid api key","code":"invalid_api_key"}}`)
			return
		}
		_ = n
		fmt.Fprintf(w, `{"data":[{"b64_json":%q}]}`, base64.StdEncoding.EncodeToString(testPNG))
	}))
	defer srv.Close()
	tool, _ := imageGenToolForTest(t, srv, []string{"bad-key", "good-key"})
	if _, err := tool.Execute(context.Background(), json.RawMessage(`{"prompt":"a cat"}`)); err != nil {
		t.Fatalf("Execute with rotating pool: %v", err)
	}
	if hits.Load() != 2 {
		t.Fatalf("hits = %d, want 2 (401 rotates to the next key)", hits.Load())
	}
}

func TestImageGenerateErrorMapping(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		want   []string
	}{
		{"auth", 401, `{"error":{"message":"invalid api key"}}`, []string{"401", "auth"}},
		{"billing", 402, `{"error":{"message":"insufficient balance"}}`, []string{"402", "billing"}},
		{"rate", 429, `{"error":{"message":"slow down"}}`, []string{"429", "rate"}},
		{"policy", 400, `{"error":{"message":"blocked","code":"content_policy_violation"}}`, []string{"content policy"}},
		{"server", 500, `{"error":{"message":"boom"}}`, []string{"500"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var hits atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits.Add(1)
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			defer srv.Close()
			tool, out := imageGenToolForTest(t, srv, []string{"k"})
			_, err := tool.Execute(context.Background(), json.RawMessage(`{"prompt":"a cat"}`))
			if err == nil {
				t.Fatalf("status %d: Execute succeeded, want error", tc.status)
			}
			for _, want := range tc.want {
				if !strings.Contains(strings.ToLower(err.Error()), want) {
					t.Fatalf("status %d: error %q does not contain %q", tc.status, err, want)
				}
			}
			if hits.Load() != 1 {
				t.Fatalf("status %d: hits = %d, want 1 (no ambiguous retry — a retry could double-spend)", tc.status, hits.Load())
			}
			if entries, _ := os.ReadDir(out); len(entries) != 0 {
				t.Fatalf("status %d: %d files saved on error, want 0", tc.status, len(entries))
			}
		})
	}
}

func TestImageGenerateMalformedResponses(t *testing.T) {
	cases := []struct{ name, body, want string }{
		{"not json", `<html>nope</html>`, "malformed"},
		{"empty data", `{"data":[]}`, "no image"},
		{"url only", `{"data":[{"url":"https://example.invalid/x.png"}]}`, "b64_json"},
		{"bad b64", `{"data":[{"b64_json":"!!!not-base64!!!"}]}`, "base64"},
		{"not an image", fmt.Sprintf(`{"data":[{"b64_json":%q}]}`,
			base64.StdEncoding.EncodeToString([]byte("<html>error page</html>"))), "not a recognised image"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				fmt.Fprint(w, tc.body)
			}))
			defer srv.Close()
			tool, out := imageGenToolForTest(t, srv, nil)
			_, err := tool.Execute(context.Background(), json.RawMessage(`{"prompt":"a cat"}`))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want containing %q", err, tc.want)
			}
			if entries, _ := os.ReadDir(out); len(entries) != 0 {
				t.Fatalf("%d files saved for a malformed response, want 0", len(entries))
			}
		})
	}
}

func TestImageGenerateOversizedResponseCap(t *testing.T) {
	old := imageGenMaxResponseBytes
	imageGenMaxResponseBytes = 1024
	defer func() { imageGenMaxResponseBytes = old }()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"data":[{"b64_json":%q}]}`, strings.Repeat("A", 4096))
	}))
	defer srv.Close()
	tool, _ := imageGenToolForTest(t, srv, nil)
	_, err := tool.Execute(context.Background(), json.RawMessage(`{"prompt":"a cat"}`))
	if err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("err = %v, want a too-large cap error", err)
	}
}

func TestImageGenerateArgValidation(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		fmt.Fprintf(w, `{"data":[{"b64_json":%q}]}`, base64.StdEncoding.EncodeToString(testPNG))
	}))
	defer srv.Close()
	tool, _ := imageGenToolForTest(t, srv, nil)
	for name, args := range map[string]string{
		"empty prompt":      `{"prompt":"  "}`,
		"long prompt":       `{"prompt":"` + strings.Repeat("x", maxImagePromptRunes+1) + `"}`,
		"bad size":          `{"prompt":"a cat","size":"huge"}`,
		"size too big":      `{"prompt":"a cat","size":"99999x99999"}`,
		"prompt wrong type": `{"prompt":42}`,
	} {
		if _, err := tool.Execute(context.Background(), json.RawMessage(args)); err == nil {
			t.Errorf("%s: Execute succeeded, want invalid_args", name)
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("endpoint hit %d times for invalid args, want 0 (validate before spending)", hits.Load())
	}
}

func TestImageGenerateRefusesDenylistedOutputDir(t *testing.T) {
	// MEDIA can never send from ~/.orion (denylist, F-A24-4 class):
	// generating there would strand the image. Refuse BEFORE the
	// paid request.
	home := t.TempDir()
	t.Setenv("HOME", home)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		fmt.Fprintf(w, `{"data":[{"b64_json":%q}]}`, base64.StdEncoding.EncodeToString(testPNG))
	}))
	defer srv.Close()
	tool, _ := imageGenToolForTest(t, srv, nil)
	tool.deps.OutputDir = filepath.Join(home, ".orion", "generated")
	_, err := tool.Execute(context.Background(), json.RawMessage(`{"prompt":"a cat"}`))
	if err == nil || !strings.Contains(err.Error(), "never sendable") {
		t.Fatalf("err = %v, want a denylist refusal", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("endpoint hit %d times, want 0 (refuse before spending)", hits.Load())
	}
}

func TestImageGenerateTimeout(t *testing.T) {
	old := imageGenTimeout
	imageGenTimeout = 100 * time.Millisecond
	defer func() { imageGenTimeout = old }()
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(2 * time.Second):
		case <-release:
			return
		}
		fmt.Fprintf(w, `{"data":[{"b64_json":%q}]}`, base64.StdEncoding.EncodeToString(testPNG))
	}))
	defer srv.Close()
	defer close(release) // runs before srv.Close (LIFO): unblocks the handler
	tool, _ := imageGenToolForTest(t, srv, nil)
	start := time.Now()
	_, err := tool.Execute(context.Background(), json.RawMessage(`{"prompt":"a cat"}`))
	if err == nil {
		t.Fatal("Execute succeeded against a hanging endpoint, want timeout")
	}
	if elapsed := time.Since(start); elapsed > 1500*time.Millisecond {
		t.Fatalf("Execute took %v, want it bounded by the tool timeout", elapsed)
	}
}
