package tools

// F-23 (security seams plan + review amendment P2-1): the proxy
// path must not degrade the SSRF pin to a precheck for an
// undeclared proxy. A proxy selected for a URL is refused
// fail-closed unless the operator declared it in the separate
// trusted_proxies declaration (never trusted_egress_cidrs, whose
// semantics are fetchable target ranges). Loopback/private
// proxies are the named breakage: they work only when declared
// explicitly. No proxy selected = direct pinned path unchanged.

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/irfan/orion/internal/egress"
)

func mustTrustedProxies(t *testing.T, entries ...string) []egress.TrustedProxy {
	t.Helper()
	proxies, err := egress.ParseTrustedProxies(entries)
	if err != nil {
		t.Fatalf("ParseTrustedProxies(%v): %v", entries, err)
	}
	return proxies
}

// proxyStub is a local HTTP proxy stand-in: it answers directly
// (never dials the target) and counts hits, so tests can prove a
// refused proxy was never contacted. Local test server only.
func proxyStub(t *testing.T, body string) (*httptest.Server, *int, *sync.Mutex) {
	t.Helper()
	hits := 0
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits++
		mu.Unlock()
		fmt.Fprint(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv, &hits, &mu
}

func proxyHits(hits *int, mu *sync.Mutex) int {
	mu.Lock()
	defer mu.Unlock()
	return *hits
}

// fetchViaProxyTool builds a web_fetch tool whose target precheck
// is real (127.0.0.1/32 trusted as a TARGET range, test-only
// direct net) and whose proxy declaration is the given entries.
func fetchViaProxyTool(t *testing.T, declared ...string) *webFetchTool {
	t.Helper()
	return &webFetchTool{
		trusted:        []*net.IPNet{directTrustedNet(t, "127.0.0.1/32")},
		trustedProxies: mustTrustedProxies(t, declared...),
	}
}

func scriptedTargetResolver(t *testing.T) *scriptedResolver {
	t.Helper()
	resolver := &scriptedResolver{answers: map[string][][]net.IP{
		"proxy-target.example": {{net.ParseIP("127.0.0.1")}},
	}, calls: map[string]int{}}
	useScriptedResolver(t, resolver)
	return resolver
}

// Undeclared loopback proxy: refused fail-closed, named reason,
// proxy never hit. This is the loopback/private breakage leg:
// an operator's local proxy must be declared explicitly.
func TestFetchUndeclaredLoopbackProxyRefused(t *testing.T) {
	proxy, hits, mu := proxyStub(t, "PROXIED")
	useFetchProxy(t, proxy.URL)
	scriptedTargetResolver(t)

	tool := fetchViaProxyTool(t) // no declaration: secure default
	_, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{
		"url": "http://proxy-target.example/",
	}))
	if err == nil {
		t.Fatal("web_fetch via undeclared loopback proxy: expected refusal, got success")
	}
	if !errors.Is(err, errUntrustedProxy) {
		t.Fatalf("error %v does not wrap errUntrustedProxy", err)
	}
	if !strings.Contains(err.Error(), "trusted_proxies") {
		t.Fatalf("refusal %q does not name trusted_proxies remedy", err)
	}
	if n := proxyHits(hits, mu); n != 0 {
		t.Fatalf("undeclared proxy was hit %d times, want 0 (refuse before dial)", n)
	}
}

// Same loopback proxy, declared by exact authority: allowed.
func TestFetchDeclaredLoopbackProxyAllowed(t *testing.T) {
	proxy, hits, mu := proxyStub(t, "PROXIED")
	useFetchProxy(t, proxy.URL)
	scriptedTargetResolver(t)

	authority := strings.TrimPrefix(proxy.URL, "http://")
	tool := fetchViaProxyTool(t, authority)
	out, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{
		"url": "http://proxy-target.example/",
	}))
	if err != nil {
		t.Fatalf("web_fetch via declared loopback proxy: %v", err)
	}
	if out != "PROXIED" {
		t.Fatalf("got %q, want PROXIED", out)
	}
	if n := proxyHits(hits, mu); n != 1 {
		t.Fatalf("declared proxy hit %d times, want 1", n)
	}
}

// Declared by CIDR covering the proxy address: allowed. Declared
// CIDR not covering it: refused (declaration is not a blanket).
func TestFetchProxyDeclaredByCIDR(t *testing.T) {
	proxy, hits, mu := proxyStub(t, "PROXIED")
	useFetchProxy(t, proxy.URL)
	scriptedTargetResolver(t)

	tool := fetchViaProxyTool(t, "10.0.0.0/8") // does not cover 127.0.0.1
	if _, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{
		"url": "http://proxy-target.example/",
	})); !errors.Is(err, errUntrustedProxy) {
		t.Fatalf("proxy outside declared CIDR: err = %v, want errUntrustedProxy", err)
	}
	if n := proxyHits(hits, mu); n != 0 {
		t.Fatalf("proxy outside declared CIDR hit %d times, want 0", n)
	}

	tool = fetchViaProxyTool(t, "127.0.0.0/8")
	out, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{
		"url": "http://proxy-target.example/",
	}))
	if err != nil || out != "PROXIED" {
		t.Fatalf("proxy inside declared CIDR: out=%q err=%v, want PROXIED", out, err)
	}
}

// No proxy selected: direct pinned path innocent/unchanged even
// with no declaration at all.
func TestFetchNoProxyInnocentWithoutDeclaration(t *testing.T) {
	noFetchProxy(t)
	allowPrivateFetch(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "DIRECT")
	}))
	defer srv.Close()

	tool := &webFetchTool{}
	out, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{"url": srv.URL}))
	if err != nil || out != "DIRECT" {
		t.Fatalf("direct fetch without declaration: out=%q err=%v, want DIRECT", out, err)
	}
}

// Per-redirect proxy re-selection: Transport selects the proxy
// per request, so a redirect hop that selects an undeclared
// proxy is refused even though the first hop used none. The
// redirect target itself is a public-precheck-passing host; only
// the proxy selection changes.
func TestFetchRedirectReselectsUntrustedProxyRefused(t *testing.T) {
	proxy, hits, mu := proxyStub(t, "PROXIED")
	proxyURL, err := url.Parse(proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	old := fetchProxyFunc
	fetchProxyFunc = func(req *http.Request) (*url.URL, error) {
		if strings.Contains(req.URL.Path, "/hop2") {
			return proxyURL, nil // redirect hop selects undeclared proxy
		}
		return nil, nil // first hop direct
	}
	t.Cleanup(func() { fetchProxyFunc = old })
	allowPrivateFetch(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/hop2", http.StatusFound)
	}))
	defer srv.Close()

	tool := &webFetchTool{}
	_, err = tool.Execute(context.Background(), mustJSON(t, map[string]any{"url": srv.URL + "/hop1"}))
	if !errors.Is(err, errUntrustedProxy) {
		t.Fatalf("redirect to undeclared-proxy hop: err = %v, want errUntrustedProxy", err)
	}
	if n := proxyHits(hits, mu); n != 0 {
		t.Fatalf("undeclared proxy hit %d times on redirect, want 0", n)
	}
}

// Redirect through a DECLARED proxy keeps working: first hop
// direct, redirect hop via declared loopback proxy.
func TestFetchRedirectViaDeclaredProxyAllowed(t *testing.T) {
	proxy, hits, mu := proxyStub(t, "PROXIED-HOP2")
	proxyURL, err := url.Parse(proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	old := fetchProxyFunc
	fetchProxyFunc = func(req *http.Request) (*url.URL, error) {
		if strings.Contains(req.URL.Path, "/hop2") {
			return proxyURL, nil
		}
		return nil, nil
	}
	t.Cleanup(func() { fetchProxyFunc = old })
	allowPrivateFetch(t)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/hop2", http.StatusFound)
	}))
	defer srv.Close()

	tool := &webFetchTool{trustedProxies: mustTrustedProxies(t, strings.TrimPrefix(proxy.URL, "http://"))}
	out, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{"url": srv.URL + "/hop1"}))
	if err != nil || out != "PROXIED-HOP2" {
		t.Fatalf("redirect via declared proxy: out=%q err=%v, want PROXIED-HOP2", out, err)
	}
	if n := proxyHits(hits, mu); n != 1 {
		t.Fatalf("declared proxy hit %d times, want 1", n)
	}
}

// Hostname-declared proxy: resolved once, pinned, dialed by pin.
// A rebinding second answer for the proxy host is never asked
// for (resolver count for the proxy host stays 1 across the
// fetch, which includes the proxy selection + dial).
func TestFetchDeclaredProxyHostnamePinnedOnce(t *testing.T) {
	proxy, hits, mu := proxyStub(t, "PROXIED")
	_, proxyPort, err := net.SplitHostPort(strings.TrimPrefix(proxy.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	useFetchProxy(t, "http://egress-proxy.example:"+proxyPort)
	resolver := &scriptedResolver{answers: map[string][][]net.IP{
		"proxy-target.example": {{net.ParseIP("127.0.0.1")}},
		// First answer is the real stub; a second (rebinding)
		// answer would go elsewhere and must never be used.
		"egress-proxy.example": {{net.ParseIP("127.0.0.1")}, {net.ParseIP("127.0.0.2")}},
	}, calls: map[string]int{}}
	useScriptedResolver(t, resolver)

	tool := fetchViaProxyTool(t, "egress-proxy.example")
	out, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{
		"url": "http://proxy-target.example/",
	}))
	if err != nil || out != "PROXIED" {
		t.Fatalf("declared hostname proxy: out=%q err=%v, want PROXIED", out, err)
	}
	if n := resolver.callCount("egress-proxy.example"); n != 1 {
		t.Fatalf("proxy host resolved %d times, want exactly 1 (validated + pinned)", n)
	}
	if n := proxyHits(hits, mu); n != 1 {
		t.Fatalf("declared proxy hit %d times, want 1", n)
	}
}

// Proxy userinfo never leaks into the refusal: the named reason
// carries host:port only.
func TestFetchUntrustedProxyRefusalRedactsUserinfo(t *testing.T) {
	proxy, _, _ := proxyStub(t, "PROXIED")
	authority := strings.TrimPrefix(proxy.URL, "http://")
	useFetchProxy(t, "http://operator:secretpass@"+authority)
	scriptedTargetResolver(t)

	tool := fetchViaProxyTool(t)
	_, err := tool.Execute(context.Background(), mustJSON(t, map[string]any{
		"url": "http://proxy-target.example/",
	}))
	if !errors.Is(err, errUntrustedProxy) {
		t.Fatalf("err = %v, want errUntrustedProxy", err)
	}
	if strings.Contains(err.Error(), "secretpass") || strings.Contains(err.Error(), "operator") {
		t.Fatalf("refusal leaks proxy userinfo: %v", err)
	}
}
