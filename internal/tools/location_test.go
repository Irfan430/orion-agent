package tools

// Location tool tests run entirely against recorded provider
// fixtures (testdata/location/*.json) served by a local httptest
// server: no live network in the suite. The fixture server records
// every request so tests can pin the request shape (fixed provider
// paths, identifying User-Agent, query escaping) as well as the
// rendered result.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/irfan/orion/internal/permissions"
)

type recordedRequest struct {
	method string
	path   string
	query  url.Values
	form   url.Values
	ua     string
}

type locationFixtureServer struct {
	srv *httptest.Server

	mu       sync.Mutex
	requests []recordedRequest
	// status, when non-zero, is returned for every request
	// (provider-down tests).
	status int
	// bodyOverride, when non-empty, replaces the fixture body
	// for paths with overridePrefix (empty prefix = all paths).
	bodyOverride   string
	overridePrefix string
	// delay holds each response (ctx-cancel tests).
	delay time.Duration
}

func newLocationFixtureServer(t *testing.T) *locationFixtureServer {
	t.Helper()
	f := &locationFixtureServer{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f.mu.Lock()
		f.requests = append(f.requests, recordedRequest{
			method: r.Method,
			path:   r.URL.Path,
			query:  r.URL.Query(),
			form:   r.Form,
			ua:     r.Header.Get("User-Agent"),
		})
		status, override, overridePrefix, delay := f.status, f.bodyOverride, f.overridePrefix, f.delay
		f.mu.Unlock()
		if delay > 0 {
			select {
			case <-time.After(delay):
			case <-r.Context().Done():
				return
			}
		}
		if status != 0 {
			w.WriteHeader(status)
			fmt.Fprint(w, "provider exploded")
			return
		}
		if override != "" && strings.HasPrefix(r.URL.Path, overridePrefix) {
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, override)
			return
		}
		if strings.Contains(r.URL.Query().Get("q"), "MRT") {
			// Live Nominatim behaviour: OSM station names carry
			// no "MRT" token, so the suffixed query finds nothing.
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `[]`)
			return
		}
		if r.URL.Query().Get("q") == "REDIRECT" {
			http.Redirect(w, r, "https://example.com/evil", http.StatusFound)
			return
		}
		if r.URL.Query().Get("q") == "REDIRECT_SCHEME" {
			// Same host, different scheme: must be refused by
			// the scheme pin, not followed.
			http.Redirect(w, r, "https://"+r.Host+"/nominatim/search?q=x", http.StatusFound)
			return
		}
		var fixture string
		switch {
		case strings.HasPrefix(r.URL.Path, "/nominatim/search"):
			if strings.Contains(r.URL.Query().Get("q"), "CDC") {
				fixture = "nominatim_geocode.json"
			} else {
				fixture = "nominatim_search.json"
			}
		case strings.HasPrefix(r.URL.Path, "/nominatim/reverse"):
			fixture = "nominatim_reverse.json"
		case strings.HasPrefix(r.URL.Path, "/overpass/"):
			fixture = "overpass_mosque.json"
		case strings.HasPrefix(r.URL.Path, "/osrm/"):
			fixture = "osrm_route_walk.json"
		default:
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprintf(w, "no fixture for %s", r.URL.Path)
			return
		}
		body, err := os.ReadFile(filepath.Join("testdata", "location", fixture))
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			fmt.Fprint(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *locationFixtureServer) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.requests)
}

func (f *locationFixtureServer) last(t *testing.T) recordedRequest {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.requests) == 0 {
		t.Fatal("fixture server saw no requests")
	}
	return f.requests[len(f.requests)-1]
}

// testLocationService builds a service whose OSM provider points at
// the fixture server, with a fresh cache and near-zero limiter
// intervals so the suite stays fast (the production intervals are
// pinned separately in TestLocationRateLimiterSpacing).
func testLocationService(t *testing.T, f *locationFixtureServer) *locationService {
	t.Helper()
	allowPrivateFetchHosts = true
	t.Cleanup(func() { allowPrivateFetchHosts = false })
	p := &osmProvider{
		nominatimBase: f.srv.URL + "/nominatim",
		overpassBases: []string{f.srv.URL + "/overpass"},
		osrmBase:      f.srv.URL + "/osrm",
		limiters: map[string]*minIntervalLimiter{
			"nominatim": newMinIntervalLimiter(time.Millisecond),
			"overpass":  newMinIntervalLimiter(time.Millisecond),
			"osrm":      newMinIntervalLimiter(time.Millisecond),
		},
	}
	return &locationService{provider: p, cache: newLocationCache()}
}

func execLocation(t *testing.T, tool Tool, args string) (string, error) {
	t.Helper()
	return tool.Execute(context.Background(), json.RawMessage(args))
}

func TestGeocodeToolFixture(t *testing.T) {
	f := newLocationFixtureServer(t)
	tool := &geocodeTool{svc: testLocationService(t, f)}
	out, err := execLocation(t, tool, `{"address":"CDC Ubi Singapore"}`)
	if err != nil {
		t.Fatalf("geocode: %v", err)
	}
	for _, want := range []string{"CDC Ubi", "1.32951", "103.90123", "Ubi Avenue 1", "OpenStreetMap"} {
		if !strings.Contains(out, want) {
			t.Errorf("geocode output missing %q:\n%s", want, out)
		}
	}
	req := f.last(t)
	if req.path != "/nominatim/search" {
		t.Errorf("request path = %q, want /nominatim/search", req.path)
	}
	if got := req.query.Get("q"); got != "CDC Ubi Singapore" {
		t.Errorf("q = %q, want the address verbatim", got)
	}
	if !strings.Contains(req.ua, "Orion") {
		t.Errorf("User-Agent = %q, want an identifying Orion UA (Nominatim policy)", req.ua)
	}
	if tool.RiskClass() != permissions.ClassNetwork {
		t.Errorf("geocode RiskClass = %v, want network", tool.RiskClass())
	}
	if got := permissions.Classify("geocode"); got != permissions.ClassNetwork {
		t.Errorf("gate Classify(geocode) = %v, want network", got)
	}
}

func TestGeocodeValidationAndCache(t *testing.T) {
	f := newLocationFixtureServer(t)
	tool := &geocodeTool{svc: testLocationService(t, f)}
	for _, args := range []string{
		`{}`,
		`{"address":"  "}`,
		`{"address":"` + strings.Repeat("x", 500) + `"}`,
	} {
		if _, err := execLocation(t, tool, args); err == nil {
			t.Errorf("geocode %s: expected error", args)
		} else if kind := toolErrKind(t, err); kind != "invalid_args" {
			t.Errorf("geocode %s: kind = %q, want invalid_args", args, kind)
		}
	}
	// limit over the cap clamps instead of failing, and the clamped
	// value is what reaches the provider.
	if _, err := execLocation(t, tool, `{"address":"CDC Ubi","limit":99}`); err != nil {
		t.Fatalf("geocode limit clamp: %v", err)
	}
	if got := f.last(t).query.Get("limit"); got != "10" {
		t.Errorf("provider limit = %q, want clamped 10", got)
	}
	before := f.count()
	if _, err := execLocation(t, tool, `{"address":"CDC Ubi Singapore"}`); err != nil {
		t.Fatalf("geocode first: %v", err)
	}
	if _, err := execLocation(t, tool, `{"address":"cdc ubi singapore"}`); err != nil {
		t.Fatalf("geocode cached: %v", err)
	}
	if got := f.count() - before; got != 1 {
		t.Errorf("two identical geocodes made %d provider requests, want 1 (cache)", got)
	}
}

func TestPlaceSearchToolFixture(t *testing.T) {
	f := newLocationFixtureServer(t)
	tool := &placeSearchTool{svc: testLocationService(t, f)}
	// Centre near Kaki Bukit: distances must be measured and shown.
	out, err := execLocation(t, tool, `{"query":"mosque Tampines","lat":1.335,"lon":103.909}`)
	if err != nil {
		t.Fatalf("place_search: %v", err)
	}
	for _, want := range []string{"Masjid Darul Ghufran", "Masjid Al-Ansar", "away", "place of worship"} {
		if !strings.Contains(out, want) {
			t.Errorf("place_search output missing %q:\n%s", want, out)
		}
	}
	req := f.last(t)
	if req.query.Get("viewbox") == "" {
		t.Errorf("place_search with centre sent no viewbox bias: %v", req.query)
	}
	// near as a place name resolves through geocode first.
	out, err = execLocation(t, tool, `{"query":"mosque","near":"CDC Ubi"}`)
	if err != nil {
		t.Fatalf("place_search near name: %v", err)
	}
	if !strings.Contains(out, "away") {
		t.Errorf("place_search near name output has no distances:\n%s", out)
	}
	if tool.RiskClass() != permissions.ClassNetwork {
		t.Errorf("place_search RiskClass = %v, want network", tool.RiskClass())
	}
}

func TestPlaceSearchValidation(t *testing.T) {
	f := newLocationFixtureServer(t)
	tool := &placeSearchTool{svc: testLocationService(t, f)}
	for _, args := range []string{
		`{}`,
		`{"query":"mosque","lat":1.335}`,
		`{"query":"mosque","lat":91,"lon":103.9}`,
		`{"query":"mosque","lat":1.3,"lon":-181}`,
	} {
		if _, err := execLocation(t, tool, args); err == nil {
			t.Errorf("place_search %s: expected error", args)
		} else if kind := toolErrKind(t, err); kind != "invalid_args" {
			t.Errorf("place_search %s: kind = %q, want invalid_args", args, kind)
		}
	}
	if f.count() != 0 {
		t.Errorf("invalid place_search args reached the provider %d times, want 0", f.count())
	}
}

func TestReverseGeocodeToolFixture(t *testing.T) {
	f := newLocationFixtureServer(t)
	tool := &reverseGeocodeTool{svc: testLocationService(t, f)}
	out, err := execLocation(t, tool, `{"lat":1.335,"lon":103.909}`)
	if err != nil {
		t.Fatalf("reverse_geocode: %v", err)
	}
	for _, want := range []string{"Kaki Bukit Avenue 1", "Kaki Bukit", "1.33500, 103.90900"} {
		if !strings.Contains(out, want) {
			t.Errorf("reverse_geocode output missing %q:\n%s", want, out)
		}
	}
	req := f.last(t)
	if req.path != "/nominatim/reverse" || req.query.Get("lat") != "1.335" {
		t.Errorf("reverse request = %s?%v, want /nominatim/reverse with lat", req.path, req.query)
	}
	for _, args := range []string{`{}`, `{"lat":100,"lon":0}`, `{"lat":0}`} {
		if _, err := execLocation(t, tool, args); err == nil {
			t.Errorf("reverse_geocode %s: expected error", args)
		}
	}
	if tool.RiskClass() != permissions.ClassNetwork {
		t.Errorf("reverse_geocode RiskClass = %v, want network", tool.RiskClass())
	}
}

func TestPlaceNearbyToolFixture(t *testing.T) {
	f := newLocationFixtureServer(t)
	tool := &placeNearbyTool{svc: testLocationService(t, f)}
	out, err := execLocation(t, tool, `{"category":"mosque","lat":1.335,"lon":103.909,"radius_m":3000}`)
	if err != nil {
		t.Fatalf("place_nearby: %v", err)
	}
	// Nearest first: the Kaki Bukit fixture mosque (~0.4 km) must
	// precede Bedok (~1.4 km), which precedes Tampines (~4.5 km) —
	// even though the fixture lists them out of order. The radius
	// filter drops the 4.5 km one at radius_m=3000.
	near := strings.Index(out, "Masjid Nearby Test")
	mid := strings.Index(out, "Masjid Al-Ansar")
	if near < 0 || mid < 0 || near > mid {
		t.Errorf("place_nearby not nearest-first:\n%s", out)
	}
	if strings.Contains(out, "Darul Ghufran") {
		t.Errorf("place_nearby kept a result outside radius_m:\n%s", out)
	}
	if !strings.Contains(out, "away") {
		t.Errorf("place_nearby output has no distances:\n%s", out)
	}
	req := f.last(t)
	if req.method != "POST" || !strings.HasPrefix(req.path, "/overpass/") {
		t.Errorf("nearby request = %s %s, want POST /overpass/...", req.method, req.path)
	}
	ql := req.form.Get("data")
	for _, want := range []string{"place_of_worship", "muslim", "around:3000,1.335000,103.909000"} {
		if !strings.Contains(ql, want) {
			t.Errorf("Overpass QL missing %q:\n%s", want, ql)
		}
	}
	if tool.RiskClass() != permissions.ClassNetwork {
		t.Errorf("place_nearby RiskClass = %v, want network", tool.RiskClass())
	}
}

func TestPlaceNearbyValidationAndInjection(t *testing.T) {
	f := newLocationFixtureServer(t)
	tool := &placeNearbyTool{svc: testLocationService(t, f)}
	for _, args := range []string{
		`{}`,
		`{"category":"mosque"}`, // no centre
		`{"category":"spaceship","lat":1.335,"lon":103.909}`,         // unknown category
		`{"category":"mosque\"](around:1);out;//","lat":1,"lon":2}`,  // QL injection attempt
		`{"category":"atm","lat":1.335,"lon":103.909,"radius_m":-5}`, // bad radius
	} {
		if _, err := execLocation(t, tool, args); err == nil {
			t.Errorf("place_nearby %s: expected error", args)
		} else if kind := toolErrKind(t, err); kind != "invalid_args" {
			t.Errorf("place_nearby %s: kind = %q, want invalid_args", args, kind)
		}
	}
	if f.count() != 0 {
		t.Errorf("invalid place_nearby args reached the provider %d times, want 0", f.count())
	}
	// Category aliases resolve: "ATM" and "bus stop" are the same
	// allowlisted categories as atm / bus_stop.
	for _, cat := range []string{"ATM", "bus stop", "food", "clinic"} {
		if _, err := execLocation(t, tool, `{"category":"`+cat+`","lat":1.335,"lon":103.909}`); err != nil {
			t.Errorf("place_nearby category %q: %v", cat, err)
		}
	}
}

func TestRouteToolFixture(t *testing.T) {
	f := newLocationFixtureServer(t)
	tool := &routeTool{svc: testLocationService(t, f)}
	out, err := execLocation(t, tool, `{"from":"Kaki Bukit","to":"CDC Ubi","mode":"walk"}`)
	if err != nil {
		t.Fatalf("route: %v", err)
	}
	for _, want := range []string{"1.1 km", "14 min", "walk", "Kaki Bukit Avenue 1", "Ubi Avenue 2", "OpenStreetMap"} {
		if !strings.Contains(out, want) {
			t.Errorf("route output missing %q:\n%s", want, out)
		}
	}
	// The OSRM request must hit the foot profile with lon,lat order.
	var osrmReq *recordedRequest
	f.mu.Lock()
	for i := range f.requests {
		if strings.HasPrefix(f.requests[i].path, "/osrm/") {
			osrmReq = &f.requests[i]
		}
	}
	f.mu.Unlock()
	if osrmReq == nil {
		t.Fatal("route made no OSRM request")
	}
	if !strings.Contains(osrmReq.path, "routed-foot") {
		t.Errorf("OSRM path = %q, want the routed-foot profile for walk", osrmReq.path)
	}
	if !strings.Contains(osrmReq.path, "103.901235,1.329512") {
		t.Errorf("OSRM path = %q, want destination as lon,lat", osrmReq.path)
	}
	if tool.RiskClass() != permissions.ClassNetwork {
		t.Errorf("route RiskClass = %v, want network", tool.RiskClass())
	}
}

func TestRouteValidationAndNoRoute(t *testing.T) {
	f := newLocationFixtureServer(t)
	tool := &routeTool{svc: testLocationService(t, f)}
	for _, args := range []string{
		`{}`,
		`{"from":"Kaki Bukit"}`,
		`{"from":"Kaki Bukit","to":"CDC Ubi","mode":"teleport"}`,
		`{"from":"Kaki Bukit","to":"Kaki Bukit"}`,
	} {
		if _, err := execLocation(t, tool, args); err == nil {
			t.Errorf("route %s: expected error", args)
		}
	}
	// OSRM NoRoute is an honest answer, not an error and never an
	// invented route.
	f.mu.Lock()
	f.bodyOverride = `{"code":"NoRoute","message":"Impossible route between points"}`
	f.overridePrefix = "/osrm/"
	f.mu.Unlock()
	// Fresh service: the earlier successful route is cached in the
	// first one.
	tool2 := &routeTool{svc: testLocationService(t, f)}
	out, err := execLocation(t, tool2, `{"from":"Kaki Bukit","to":"CDC Ubi","mode":"drive"}`)
	if err != nil {
		t.Fatalf("route NoRoute: %v", err)
	}
	if !strings.Contains(strings.ToLower(out), "no drive route found") {
		t.Errorf("NoRoute output does not say so:\n%s", out)
	}
}

func TestLocationProviderDownHonestFailure(t *testing.T) {
	f := newLocationFixtureServer(t)
	f.mu.Lock()
	f.status = http.StatusServiceUnavailable
	f.mu.Unlock()
	tool := &geocodeTool{svc: testLocationService(t, f)}
	out, err := execLocation(t, tool, `{"address":"CDC Ubi"}`)
	if err == nil {
		t.Fatalf("provider down: got success %q, want honest error", out)
	}
	if kind := toolErrKind(t, err); kind != "execution" {
		t.Errorf("provider down kind = %q, want execution", kind)
	}
	for _, want := range []string{"Nominatim", "503", "do not invent"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("provider down error missing %q: %v", want, err)
		}
	}
	// Malformed provider JSON is also an honest failure.
	f2 := newLocationFixtureServer(t)
	f2.mu.Lock()
	f2.bodyOverride = `this is not json`
	f2.mu.Unlock()
	tool2 := &placeNearbyTool{svc: testLocationService(t, f2)}
	if _, err := execLocation(t, tool2, `{"category":"mosque","lat":1.335,"lon":103.909}`); err == nil {
		t.Error("malformed Overpass body: expected error")
	}
	// Empty result set is reported as empty, not an error.
	f3 := newLocationFixtureServer(t)
	f3.mu.Lock()
	f3.bodyOverride = `[]`
	f3.mu.Unlock()
	tool3 := &geocodeTool{svc: testLocationService(t, f3)}
	out, err = execLocation(t, tool3, `{"address":"Nowhere XYZ"}`)
	if err != nil {
		t.Fatalf("empty geocode: %v", err)
	}
	if !strings.Contains(out, "no results") {
		t.Errorf("empty geocode output does not say so:\n%s", out)
	}
}

func TestLocationRedirectOffProviderHostRefused(t *testing.T) {
	f := newLocationFixtureServer(t)
	tool := &geocodeTool{svc: testLocationService(t, f)}
	_, err := execLocation(t, tool, `{"address":"REDIRECT"}`)
	if err == nil {
		t.Fatal("redirect off provider host: expected error")
	}
	if !strings.Contains(err.Error(), "different host") {
		t.Errorf("redirect error = %v, want the fixed-host refusal", err)
	}
}

func TestLocationContextCancel(t *testing.T) {
	f := newLocationFixtureServer(t)
	f.mu.Lock()
	f.delay = 5 * time.Second
	f.mu.Unlock()
	tool := &geocodeTool{svc: testLocationService(t, f)}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := tool.Execute(ctx, json.RawMessage(`{"address":"CDC Ubi"}`))
	if err == nil {
		t.Fatal("cancelled geocode: expected error")
	}
	if kind := toolErrKind(t, err); kind != "timeout" {
		t.Errorf("cancelled geocode kind = %q, want timeout", kind)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("cancelled geocode took %v, want prompt return", elapsed)
	}
}

func TestLocationRateLimiterSpacing(t *testing.T) {
	// Production intervals honour provider policy (Nominatim
	// 1 req/s absolute maximum).
	if got := sharedLocationLimiters["nominatim"].interval; got < time.Second {
		t.Errorf("nominatim limiter interval = %v, want >= 1s (usage policy)", got)
	}
	for _, key := range []string{"overpass", "osrm"} {
		if got := sharedLocationLimiters[key].interval; got < time.Second {
			t.Errorf("%s limiter interval = %v, want >= 1s fair use", key, got)
		}
	}
	// Concurrent waiters are spaced, not burst: 3 waits at 60ms
	// spacing take at least ~120ms wall clock.
	lim := newMinIntervalLimiter(60 * time.Millisecond)
	start := time.Now()
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = lim.wait(context.Background())
		}()
	}
	wg.Wait()
	if elapsed := time.Since(start); elapsed < 110*time.Millisecond {
		t.Errorf("3 concurrent limiter waits finished in %v, want >= ~120ms spacing", elapsed)
	}
	// A cancelled waiter returns promptly with the ctx error.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := lim.wait(ctx); err == nil {
		t.Error("cancelled limiter wait: expected error")
	}
}

func TestLocationToolsRegisteredDeferredAndCapped(t *testing.T) {
	reg, err := DefaultRegistry()
	if err != nil {
		t.Fatalf("DefaultRegistry: %v", err)
	}
	for _, name := range []string{"place_search", "place_nearby", "geocode", "reverse_geocode", "route"} {
		tool, ok := reg.Get(name)
		if !ok {
			t.Errorf("tool %q not registered", name)
			continue
		}
		if IsCoreTool(name) {
			t.Errorf("tool %q is core; location tools stay deferred to save prompt tokens", name)
		}
		if _, ok := deferredCatalogPurpose[name]; !ok {
			t.Errorf("tool %q has no deferred catalog purpose", name)
		}
		if got := CapForTool(name, DefaultMaxToolResultBytes); got != 8*1024 {
			t.Errorf("CapForTool(%q) = %d, want 8192 compact budget", name, got)
		}
		if !externalContentTools[name] {
			t.Errorf("tool %q not in externalContentTools; provider place names are untrusted data", name)
		}
		if got := permissions.Classify(name); got != permissions.ClassNetwork {
			t.Errorf("Classify(%q) = %v, want network", name, got)
		}
		def := tool.Definition()
		if def.Name != name || def.Description == "" || def.Parameters == nil {
			t.Errorf("tool %q incomplete definition: %+v", name, def)
		}
	}
	// Fixed provider hosts: the production service only ever
	// talks to the compile-time OSM bases.
	svc, err := sharedLocationService(nil, nil)
	if err != nil {
		t.Fatalf("sharedLocationService: %v", err)
	}
	osm, ok := svc.provider.(*osmProvider)
	if !ok {
		t.Fatalf("production provider = %T, want *osmProvider", svc.provider)
	}
	if osm.nominatimBase != nominatimBaseURL || osm.osrmBase != osrmBaseURL ||
		len(osm.overpassBases) != 1 || osm.overpassBases[0] != overpassBaseURL {
		t.Errorf("production bases = %q %v %q, want the fixed constants", osm.nominatimBase, osm.overpassBases, osm.osrmBase)
	}
}

func TestGeocodeTransitSuffixRetry(t *testing.T) {
	f := newLocationFixtureServer(t)
	tool := &geocodeTool{svc: testLocationService(t, f)}
	out, err := execLocation(t, tool, `{"address":"Kaki Bukit MRT"}`)
	if err != nil {
		t.Fatalf("geocode MRT retry: %v", err)
	}
	if strings.Contains(out, "no results") {
		t.Errorf("geocode with MRT suffix did not retry without it:\n%s", out)
	}
	if f.count() != 2 {
		t.Errorf("MRT retry made %d provider requests, want 2 (original + variant)", f.count())
	}
}

func TestPlaceNearbyNominatimFallback(t *testing.T) {
	// Overpass down (502, as seen live): the answer must come
	// from the bounded Nominatim fallback, labelled as such.
	down := newLocationFixtureServer(t)
	down.mu.Lock()
	down.status = http.StatusBadGateway
	down.mu.Unlock()
	up := newLocationFixtureServer(t)
	svc := testLocationService(t, up)
	svc.provider.(*osmProvider).overpassBases = []string{down.srv.URL + "/overpass"}
	tool := &placeNearbyTool{svc: svc}
	out, err := execLocation(t, tool, `{"category":"mosque","lat":1.335,"lon":103.909,"radius_m":5000}`)
	if err != nil {
		t.Fatalf("place_nearby nominatim fallback: %v", err)
	}
	if !strings.Contains(out, "Nominatim fallback") {
		t.Errorf("fallback answer is not labelled: %s", out)
	}
	if !strings.Contains(out, "Masjid Al-Ansar") {
		t.Errorf("fallback output missing fixture place: %s", out)
	}
	// The fallback query is bounded to the radius box.
	req := up.last(t)
	if req.query.Get("bounded") != "1" || req.query.Get("q") != "mosque" {
		t.Errorf("fallback request = %v, want bounded mosque search", req.query)
	}
}
