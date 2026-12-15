package origin

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestStorePutGetExpiryAndClear(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 30, 0, 0, time.UTC)
	s := NewStore(func() time.Time { return now })
	key := Key("telegram", "12345")
	if _, ok := s.Get(key); ok {
		t.Fatal("empty store returned an origin")
	}
	o := Origin{Lat: 1.32, Lon: 103.9, HasCoords: true, Source: SourceTelegramShare}
	if err := s.Put(key, o, 0); err != nil {
		t.Fatalf("Put: %v", err)
	}
	got, ok := s.Get(key)
	if !ok || got.Lat != 1.32 || got.Lon != 103.9 || got.Source != SourceTelegramShare {
		t.Fatalf("Get = %+v, %v", got, ok)
	}
	if want := now.Add(DefaultTTL); !got.ExpiresAt.Equal(want) {
		t.Errorf("ExpiresAt = %v, want %v (default TTL)", got.ExpiresAt, want)
	}
	// A different surface/chat never sees this chat's origin.
	if _, ok := s.Get(Key("telegram", "999")); ok {
		t.Error("origin leaked to another chat key")
	}
	if _, ok := s.Get(Key("cli", "12345")); ok {
		t.Error("origin leaked across surfaces with the same id")
	}
	// Expiry evicts: after the TTL the origin is gone, not stale.
	now = now.Add(DefaultTTL + time.Second)
	if _, ok := s.Get(key); ok {
		t.Error("expired origin still returned")
	}
	// Clear reports whether anything was held.
	if err := s.Put(key, o, time.Minute); err != nil {
		t.Fatalf("Put 2: %v", err)
	}
	if !s.Clear(key) {
		t.Error("Clear = false, want true")
	}
	if s.Clear(key) {
		t.Error("second Clear = true, want false")
	}
}

func TestStoreRejectsInvalidAndClampsTTL(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 30, 0, 0, time.UTC)
	s := NewStore(func() time.Time { return now })
	for name, o := range map[string]Origin{
		"lat out of range": {Lat: 91, Lon: 0, HasCoords: true, Source: SourceManualCoords},
		"lon out of range": {Lat: 0, Lon: -181, HasCoords: true, Source: SourceManualCoords},
		"nothing at all":   {Source: SourceManualPlace},
		"no source":        {Lat: 1, Lon: 2, HasCoords: true},
	} {
		if err := s.Put("k", o, 0); err == nil {
			t.Errorf("%s: Put accepted %+v", name, o)
		}
	}
	// A place-name origin (no coords) is valid manual consent.
	if err := s.Put("k", Origin{Label: "Kaki Bukit Singapore", Source: SourceManualPlace}, 24*time.Hour); err != nil {
		t.Fatalf("Put place: %v", err)
	}
	got, ok := s.Get("k")
	if !ok || got.HasCoords || got.Label != "Kaki Bukit Singapore" {
		t.Fatalf("Get place = %+v, %v", got, ok)
	}
	if want := now.Add(MaxTTL); !got.ExpiresAt.Equal(want) {
		t.Errorf("ExpiresAt = %v, want clamped %v", got.ExpiresAt, want)
	}
}

func TestContextRoundTripAndExpiry(t *testing.T) {
	now := time.Now()
	o := Origin{Lat: 1.32, Lon: 103.9, HasCoords: true, Source: SourceBrowserGeolocation,
		SharedAt: now, ExpiresAt: now.Add(time.Minute)}
	ctx := WithOrigin(context.Background(), o)
	got, ok := FromContext(ctx)
	if !ok || got.Lat != o.Lat {
		t.Fatalf("FromContext = %+v, %v", got, ok)
	}
	expired := o
	expired.ExpiresAt = now.Add(-time.Second)
	if _, ok := FromContext(WithOrigin(context.Background(), expired)); ok {
		t.Error("expired origin returned from context")
	}
	if _, ok := FromContext(context.Background()); ok {
		t.Error("bare context returned an origin")
	}
}

func TestParseManual(t *testing.T) {
	o, err := ParseManual("1.3234, 103.9012")
	if err != nil || !o.HasCoords || o.Lat != 1.3234 || o.Lon != 103.9012 || o.Source != SourceManualCoords {
		t.Errorf("coords = %+v, %v", o, err)
	}
	o, err = ParseManual("  Kaki Bukit Singapore ")
	if err != nil || o.HasCoords || o.Label != "Kaki Bukit Singapore" || o.Source != SourceManualPlace {
		t.Errorf("place = %+v, %v", o, err)
	}
	for _, bad := range []string{"", "  ", "91, 0", "1, 999", strings.Repeat("x", 201)} {
		if _, err := ParseManual(bad); err == nil {
			t.Errorf("ParseManual(%q) accepted", bad)
		}
	}
}

func TestTurnNoteCarriesNoCoordinates(t *testing.T) {
	o := Origin{Lat: 1.3234, Lon: 103.9012, HasCoords: true, Source: SourceTelegramShare,
		ExpiresAt: time.Now().Add(20 * time.Minute)}
	note := TurnNote(o)
	if strings.Contains(note, "1.3234") || strings.Contains(note, "103.9012") {
		t.Errorf("turn note leaks coordinates: %q", note)
	}
	if !strings.Contains(note, `origin:"shared"`) {
		t.Errorf("turn note does not name the tool contract: %q", note)
	}
	place := Origin{Label: "Kaki Bukit", Source: SourceManualPlace, ExpiresAt: o.ExpiresAt}
	if !strings.Contains(TurnNote(place), "Kaki Bukit") {
		t.Errorf("place turn note should name the place: %q", TurnNote(place))
	}
}
