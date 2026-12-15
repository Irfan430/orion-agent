package tools

// Fix round 1 regression tests (review FAIL @ f23435d): fallback
// category honesty, truncation notes, route sanity, provider
// over-return, cache order/TTL hygiene, redirect scheme pin,
// MRT retry note, resolved centre name.

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// fallbackService builds a nearby service whose Overpass is down
// (502) and whose Nominatim answers bodyOverride, so the fallback
// path is exercised deterministically.
func fallbackService(t *testing.T, nominatimBody string) *locationService {
	t.Helper()
	down := newLocationFixtureServer(t)
	down.mu.Lock()
	down.status = http.StatusBadGateway
	down.mu.Unlock()
	up := newLocationFixtureServer(t)
	up.mu.Lock()
	up.bodyOverride = nominatimBody
	up.overridePrefix = "/nominatim/"
	up.mu.Unlock()
	svc := testLocationService(t, up)
	svc.provider.(*osmProvider).overpassBases = []string{down.srv.URL + "/overpass"}
	return svc
}

// P2-1 probe: a Nominatim term search for "mosque" can return
// Mosque Street (class highway) and a church (place_of_worship,
// religion christian). Neither may be rendered as a mosque.
func TestPlaceNearbyFallbackFiltersNonCategory(t *testing.T) {
	body := `[
	 {"name":"Mosque Street","display_name":"Mosque Street, Singapore","lat":"1.3355","lon":"103.9095","class":"highway","type":"residential"},
	 {"name":"Test Church","display_name":"Test Church, Singapore","lat":"1.3360","lon":"103.9100","class":"amenity","type":"place_of_worship","extratags":{"religion":"christian"}},
	 {"name":"Masjid Real","display_name":"Masjid Real, Singapore","lat":"1.3365","lon":"103.9105","class":"amenity","type":"place_of_worship","extratags":{"religion":"muslim"}}
	]`
	tool := &placeNearbyTool{svc: fallbackService(t, body)}
	out, err := execLocation(t, tool, `{"category":"mosque","lat":1.335,"lon":103.909,"radius_m":3000}`)
	if err != nil {
		t.Fatalf("place_nearby fallback filter: %v", err)
	}
	if strings.Contains(out, "Mosque Street") {
		t.Errorf("fallback rendered a highway as a mosque:\n%s", out)
	}
	if strings.Contains(out, "Test Church") {
		t.Errorf("fallback rendered a church as a mosque:\n%s", out)
	}
	if !strings.Contains(out, "Masjid Real") {
		t.Errorf("fallback dropped the verified mosque:\n%s", out)
	}
}

// P2-1: when the fallback candidate list hits its limit, the
// answer must say it may be incomplete instead of overclaiming
// nearest-first completeness.
func TestPlaceNearbyFallbackTruncationNote(t *testing.T) {
	var b strings.Builder
	b.WriteString("[")
	for i := 0; i < 20; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"name":"Masjid %d","display_name":"Masjid %d, Singapore","lat":"1.336","lon":"103.910","class":"amenity","type":"place_of_worship","extratags":{"religion":"muslim"}}`, i, i)
	}
	b.WriteString("]")
	tool := &placeNearbyTool{svc: fallbackService(t, b.String())}
	out, err := execLocation(t, tool, `{"category":"mosque","lat":1.335,"lon":103.909,"radius_m":3000}`)
	if err != nil {
		t.Fatalf("place_nearby fallback truncation: %v", err)
	}
	if !strings.Contains(out, "incomplete") {
		t.Errorf("fallback at candidate limit does not note incompleteness:\n%s", out)
	}
}

// P2-1 same class: Overpass "out center tags 100" truncation must
// be noted when the cap is hit.
func TestPlaceNearbyOverpassTruncationNote(t *testing.T) {
	f := newLocationFixtureServer(t)
	var b strings.Builder
	b.WriteString(`{"elements":[`)
	for i := 0; i < 100; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"type":"node","id":%d,"lat":1.336,"lon":103.910,"tags":{"name":"Masjid %d","amenity":"place_of_worship","religion":"muslim"}}`, i, i)
	}
	b.WriteString(`]}`)
	f.mu.Lock()
	f.bodyOverride = b.String()
	f.overridePrefix = "/overpass/"
	f.mu.Unlock()
	tool := &placeNearbyTool{svc: testLocationService(t, f)}
	out, err := execLocation(t, tool, `{"category":"mosque","lat":1.335,"lon":103.909,"radius_m":3000}`)
	if err != nil {
		t.Fatalf("place_nearby overpass truncation: %v", err)
	}
	if !strings.Contains(out, "incomplete") {
		t.Errorf("Overpass at 100-element cap does not note incompleteness:\n%s", out)
	}
}

// P3: absurd route distance/duration from the provider is a
// malformed answer, never rendered as fact.
func TestRouteAbsurdValuesRejected(t *testing.T) {
	for _, body := range []string{
		`{"code":"Ok","routes":[{"distance":-5,"duration":60,"legs":[]}]}`,
		`{"code":"Ok","routes":[{"distance":1000,"duration":-1,"legs":[]}]}`,
		`{"code":"Ok","routes":[{"distance":999999999,"duration":60,"legs":[]}]}`,
		`{"code":"Ok","routes":[{"distance":100000,"duration":1,"legs":[]}]}`,
		`{"code":"Ok","routes":[{"distance":1000,"duration":60,"legs":[{"steps":[{"name":"X","distance":-3,"maneuver":{"type":"depart"}}]}]}]}`,
	} {
		f := newLocationFixtureServer(t)
		f.mu.Lock()
		f.bodyOverride = body
		f.overridePrefix = "/osrm/"
		f.mu.Unlock()
		tool := &routeTool{svc: testLocationService(t, f)}
		if _, err := execLocation(t, tool, `{"from":"1.335,103.909","to":"1.340,103.920","mode":"walk"}`); err == nil {
			t.Errorf("route with absurd provider body %s: expected error", body)
		}
	}
}

// P3: a provider returning more than the limit is truncated to
// the limit before rendering/caching.
func TestGeocodeProviderOverReturnTruncated(t *testing.T) {
	f := newLocationFixtureServer(t)
	var b strings.Builder
	b.WriteString("[")
	for i := 0; i < 15; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `{"name":"Place %d","display_name":"Place %d, Singapore","lat":"1.33","lon":"103.90","class":"amenity","type":"cafe"}`, i, i)
	}
	b.WriteString("]")
	f.mu.Lock()
	f.bodyOverride = b.String()
	f.overridePrefix = "/nominatim/"
	f.mu.Unlock()
	tool := &geocodeTool{svc: testLocationService(t, f)}
	out, err := execLocation(t, tool, `{"address":"Place","limit":5}`)
	if err != nil {
		t.Fatalf("geocode over-return: %v", err)
	}
	if strings.Contains(out, "Place 5") || !strings.Contains(out, "5 result(s)") {
		t.Errorf("geocode rendered provider over-return beyond limit 5:\n%s", out)
	}
}

// P3: cache order slice must not accumulate stale/duplicate keys
// on expiry or re-set (eviction would otherwise misbehave).
func TestLocationCacheOrderCleanup(t *testing.T) {
	c := newLocationCache()
	now := time.Now()
	c.now = func() time.Time { return now }
	c.set("a", 1)
	c.set("b", 2)
	c.set("b", 3) // re-set: no duplicate order entry
	if len(c.order) != 2 {
		t.Fatalf("order after re-set = %v, want 2 entries", c.order)
	}
	now = now.Add(locationCacheTTL + time.Minute)
	if _, ok := c.get("a"); ok {
		t.Fatal("expired entry returned")
	}
	for _, k := range c.order {
		if k == "a" {
			t.Errorf("order still holds expired key: %v", c.order)
		}
	}
}

// P3: negative results (empty geocode) are cached briefly, not
// for the full hour — a place mapped tomorrow must not stay
// "not found" for an hour of repeat asks... and a transient
// empty answer must expire fast.
func TestLocationNegativeCacheShortTTL(t *testing.T) {
	f := newLocationFixtureServer(t)
	f.mu.Lock()
	f.bodyOverride = `[]`
	f.overridePrefix = "/nominatim/"
	f.mu.Unlock()
	svc := testLocationService(t, f)
	tool := &geocodeTool{svc: svc}
	if _, err := execLocation(t, tool, `{"address":"Nowhere XYZ"}`); err != nil {
		t.Fatalf("empty geocode: %v", err)
	}
	svc.cache.mu.Lock()
	defer svc.cache.mu.Unlock()
	for key, e := range svc.cache.m {
		if until := time.Until(e.expires); until > 10*time.Minute {
			t.Errorf("negative cache entry %q expires in %v, want <= ~5m", key, until)
		}
	}
	if len(svc.cache.m) == 0 {
		t.Error("empty geocode was not cached at all")
	}
}

// P3: redirects must keep the provider scheme (https in
// production); a scheme-changing redirect is refused even on the
// same host.
func TestLocationRedirectSchemePinned(t *testing.T) {
	f := newLocationFixtureServer(t)
	tool := &geocodeTool{svc: testLocationService(t, f)}
	_, err := execLocation(t, tool, `{"address":"REDIRECT_SCHEME"}`)
	if err == nil {
		t.Fatal("scheme-changing redirect: expected error")
	}
	if !strings.Contains(err.Error(), "scheme") {
		t.Errorf("redirect error = %v, want the scheme-pin refusal", err)
	}
}

// P3: the MRT/LRT variant retry is labelled in the result, so
// the answer never pretends the original query matched.
func TestGeocodeTransitRetryNote(t *testing.T) {
	f := newLocationFixtureServer(t)
	tool := &geocodeTool{svc: testLocationService(t, f)}
	out, err := execLocation(t, tool, `{"address":"Kaki Bukit MRT"}`)
	if err != nil {
		t.Fatalf("geocode MRT retry: %v", err)
	}
	if !strings.Contains(out, "retried") {
		t.Errorf("MRT retry result carries no retry note:\n%s", out)
	}
}

// P3: place_nearby header names the resolved centre place, not
// just bare coordinates.
func TestPlaceNearbyResolvedCentreName(t *testing.T) {
	f := newLocationFixtureServer(t)
	tool := &placeNearbyTool{svc: testLocationService(t, f)}
	out, err := execLocation(t, tool, `{"category":"mosque","near":"CDC Ubi","radius_m":3000}`)
	if err != nil {
		t.Fatalf("place_nearby near name: %v", err)
	}
	if !strings.Contains(out, "of CDC Ubi") {
		t.Errorf("nearby header does not name resolved centre:\n%s", out)
	}
}
