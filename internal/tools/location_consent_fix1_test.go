package tools

// Consent fix round 1 (P1-1/P2-3): provider transport errors must
// never carry the shared coordinates (url.Error embeds the full
// request URL, query included) into the tool result the model,
// history and journal see; and shared-origin results must not be
// retained in the process cache past clear/expiry — they are not
// cached at all.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLocationProviderTransportErrorStripsCoordinates(t *testing.T) {
	// A provider that is down: connection refused produces a
	// *url.Error whose text embeds lat/lon query parameters.
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	deadURL := dead.URL
	dead.Close()
	allowPrivateFetchHosts = true
	t.Cleanup(func() { allowPrivateFetchHosts = false })
	p := &osmProvider{
		nominatimBase: deadURL + "/nominatim",
		overpassBases: []string{deadURL + "/overpass"},
		osrmBase:      deadURL + "/osrm",
		limiters: map[string]*minIntervalLimiter{
			"nominatim": newMinIntervalLimiter(time.Millisecond),
			"overpass":  newMinIntervalLimiter(time.Millisecond),
			"osrm":      newMinIntervalLimiter(time.Millisecond),
		},
	}
	svc := &locationService{provider: p, cache: newLocationCache()}
	nearby := &placeNearbyTool{svc: svc}
	_, err := nearby.Execute(sharedOriginCtx(), json.RawMessage(`{"category":"mosque","origin":"shared","radius_m":3000}`))
	if err == nil {
		t.Fatal("nearby against a dead provider succeeded")
	}
	for _, leak := range []string{"1.335", "103.909", "viewbox", "around", deadURL} {
		if strings.Contains(err.Error(), leak) {
			t.Errorf("transport error leaks %q: %v", leak, err)
		}
	}
	// Reverse geocode puts lat/lon directly in the query string.
	rev := &reverseGeocodeTool{svc: svc}
	_, err = rev.Execute(context.Background(), json.RawMessage(`{"lat":1.335,"lon":103.909}`))
	if err == nil {
		t.Fatal("reverse against a dead provider succeeded")
	}
	for _, leak := range []string{"1.335", "103.909", "lat=", "lon="} {
		if strings.Contains(err.Error(), leak) {
			t.Errorf("reverse transport error leaks %q: %v", leak, err)
		}
	}
	// Route puts both endpoints in the URL path.
	route := &routeTool{svc: svc}
	_, err = route.Execute(sharedOriginCtx(), json.RawMessage(`{"from":"shared","to":"1.32951,103.90123"}`))
	if err == nil {
		t.Fatal("route against a dead provider succeeded")
	}
	for _, leak := range []string{"1.335", "103.909", "1.32951", "103.90123"} {
		if strings.Contains(err.Error(), leak) {
			t.Errorf("route transport error leaks %q: %v", leak, err)
		}
	}
}

func TestSharedOriginResultsNotCached(t *testing.T) {
	f := newLocationFixtureServer(t)
	svc := testLocationService(t, f)
	nearby := &placeNearbyTool{svc: svc}
	for i := 0; i < 2; i++ {
		if _, err := nearby.Execute(sharedOriginCtx(), json.RawMessage(`{"category":"mosque","origin":"shared","radius_m":3000}`)); err != nil {
			t.Fatalf("shared nearby %d: %v", i, err)
		}
	}
	if got := f.count(); got != 2 {
		t.Errorf("shared nearby reached provider %d times, want 2 (shared results must not be cached past consent)", got)
	}
	// Explicit coordinates keep the provider-policy cache.
	before := f.count()
	for i := 0; i < 2; i++ {
		if _, err := execLocation(t, nearby, `{"category":"mosque","lat":1.335,"lon":103.909,"radius_m":3000}`); err != nil {
			t.Fatalf("explicit nearby %d: %v", i, err)
		}
	}
	if got := f.count() - before; got != 1 {
		t.Errorf("explicit nearby reached provider %d times, want 1 (cache still applies)", got)
	}
	// Shared route endpoints likewise bypass the cache.
	route := &routeTool{svc: svc}
	before = f.count()
	for i := 0; i < 2; i++ {
		if _, err := route.Execute(sharedOriginCtx(), json.RawMessage(`{"from":"shared","to":"CDC Ubi Singapore"}`)); err != nil {
			t.Fatalf("shared route %d: %v", i, err)
		}
	}
	// Each shared route = geocode(to, cached) + OSRM; only the OSRM
	// leg must repeat, so at least 2 new requests, and the second
	// route must not be served wholly from cache.
	if got := f.count() - before; got < 2 {
		t.Errorf("shared route made %d provider requests for 2 calls, want the route leg uncached", got)
	}
}
