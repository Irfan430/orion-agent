package tools

// Consented-origin contract (owner order 2026-12-15): the model
// names origin:"shared" / from:"shared" explicitly, the surface
// adapter has injected the owner's consented origin into the turn
// context, and coordinates never appear in tool args, headers or
// history. Without live consent the tools refuse and instruct the
// ask-share-or-name-a-place flow instead of guessing a centre.

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/irfan/orion/internal/origin"
)

func sharedOriginCtx() context.Context {
	o := origin.Origin{Lat: 1.335, Lon: 103.909, HasCoords: true, Source: origin.SourceTelegramShare}
	return origin.WithOrigin(context.Background(), o.Stamp(time.Now(), 0))
}

func TestPlaceNearbySharedOrigin(t *testing.T) {
	f := newLocationFixtureServer(t)
	tool := &placeNearbyTool{svc: testLocationService(t, f)}
	out, err := tool.Execute(sharedOriginCtx(), json.RawMessage(`{"category":"mosque","origin":"shared","radius_m":3000}`))
	if err != nil {
		t.Fatalf("place_nearby origin shared: %v", err)
	}
	header := strings.SplitN(out, "\n", 2)[0]
	if !strings.Contains(header, "your shared location") {
		t.Errorf("header does not name the shared origin: %q", header)
	}
	if strings.Contains(header, "1.335") || strings.Contains(header, "103.909") {
		t.Errorf("header leaks the owner's coordinates: %q", header)
	}
	if !strings.Contains(out, "Masjid Nearby Test") {
		t.Errorf("nearby results missing:\n%s", out)
	}
	// The centre reaches the provider for this query only.
	if ql := f.last(t).form.Get("data"); !strings.Contains(ql, "around:3000,1.335000,103.909000") {
		t.Errorf("Overpass QL missing consented centre: %q", ql)
	}
}

func TestPlaceNearbySharedOriginWithoutConsent(t *testing.T) {
	f := newLocationFixtureServer(t)
	tool := &placeNearbyTool{svc: testLocationService(t, f)}
	_, err := execLocation(t, tool, `{"category":"mosque","origin":"shared"}`)
	if err == nil {
		t.Fatal("origin shared without consent accepted")
	}
	for _, want := range []string{"share", "place name"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("refusal does not instruct the consent flow (%q missing): %v", want, err)
		}
	}
	if f.count() != 0 {
		t.Errorf("refused call reached the provider %d times", f.count())
	}
	// No centre at all: same consent instruction, never a guess.
	_, err = execLocation(t, tool, `{"category":"mosque"}`)
	if err == nil || !strings.Contains(err.Error(), "share") {
		t.Errorf("centre-less nearby error = %v, want consent instruction", err)
	}
}

func TestLocationOriginArgValidation(t *testing.T) {
	f := newLocationFixtureServer(t)
	nearby := &placeNearbyTool{svc: testLocationService(t, f)}
	for _, args := range []string{
		`{"category":"mosque","origin":"shared","near":"Kaki Bukit"}`,     // conflict
		`{"category":"mosque","origin":"shared","lat":1.335,"lon":103.9}`, // conflict
		`{"category":"mosque","origin":"home"}`,                           // unknown origin kind
		`{"category":"mosque","origin":"1.335,103.909"}`,                  // coords smuggled as origin
	} {
		if _, err := nearby.Execute(sharedOriginCtx(), json.RawMessage(args)); err == nil {
			t.Errorf("place_nearby %s accepted", args)
		} else if kind := toolErrKind(t, err); kind != "invalid_args" {
			t.Errorf("place_nearby %s kind = %q, want invalid_args", args, kind)
		}
	}
	if f.count() != 0 {
		t.Errorf("invalid origin args reached the provider %d times", f.count())
	}
}

func TestPlaceSearchAndRouteSharedOrigin(t *testing.T) {
	f := newLocationFixtureServer(t)
	search := &placeSearchTool{svc: testLocationService(t, f)}
	out, err := search.Execute(sharedOriginCtx(), json.RawMessage(`{"query":"mosque Tampines","origin":"shared"}`))
	if err != nil {
		t.Fatalf("place_search origin shared: %v", err)
	}
	if header := strings.SplitN(out, "\n", 2)[0]; strings.Contains(header, "1.335") {
		t.Errorf("place_search header leaks coordinates: %q", header)
	}

	route := &routeTool{svc: testLocationService(t, f)}
	out, err = route.Execute(sharedOriginCtx(), json.RawMessage(`{"from":"shared","to":"CDC Ubi Singapore"}`))
	if err != nil {
		t.Fatalf("route from shared: %v", err)
	}
	if !strings.Contains(out, "your shared location") {
		t.Errorf("route output does not name the shared origin:\n%s", out)
	}
	if strings.Contains(strings.SplitN(out, "\n", 2)[0], "1.335") {
		t.Errorf("route header leaks coordinates:\n%s", out)
	}
	// Without consent, from:"shared" refuses with the flow.
	if _, err := execLocation(t, route, `{"from":"shared","to":"CDC Ubi Singapore"}`); err == nil ||
		!strings.Contains(err.Error(), "share") {
		t.Errorf("route from shared without consent error = %v", err)
	}
}

func TestManualPlaceOriginGeocodesLabel(t *testing.T) {
	f := newLocationFixtureServer(t)
	tool := &placeNearbyTool{svc: testLocationService(t, f)}
	o := origin.Origin{Label: "CDC Ubi Singapore", Source: origin.SourceManualPlace}
	ctx := origin.WithOrigin(context.Background(), o.Stamp(time.Now(), 0))
	out, err := tool.Execute(ctx, json.RawMessage(`{"category":"mosque","origin":"shared","radius_m":3000}`))
	if err != nil {
		t.Fatalf("place_nearby manual place origin: %v", err)
	}
	if !strings.Contains(out, "CDC Ubi") {
		t.Errorf("manual place origin not named in output:\n%s", out)
	}
}
