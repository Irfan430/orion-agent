// Package origin is the surface-agnostic core of Orion's
// location consent (owner order 2026-12-15): a nearby/route query
// first obtains the owner's location through the surface's native
// consent flow, uses it for that query, and keeps it only as long
// as he allowed. Surfaces are adapters over this package:
//
//   - Telegram: a request-location reply keyboard (or the
//     attachment menu) delivers a location message; the gateway
//     stores it per chat (internal/messaging).
//   - Control UI: a button calls the browser geolocation prompt;
//     only an explicit grant POSTs coordinates (internal/controlui).
//   - CLI/TUI: an explicit --origin flag or /location manual entry
//     (place name or lat,lon) — a terminal has no location sensor
//     to ask, so manual entry IS the native consent.
//   - Decline on any surface: the model asks for a place name and
//     still answers (near=<place>); nothing is collected silently
//     and there is no background tracking anywhere in this design.
//
// Ground rules, enforced here rather than promised:
//
//   - Memory only. An Origin lives in a Store (a map) and in the
//     turn context; it is never written to disk, history, the tool
//     journal or a log line. Coordinates reach exactly one place:
//     the map provider, for the query the owner asked, through the
//     location tools' explicit origin:"shared" contract.
//   - Expiry always. Every stored origin carries an ExpiresAt
//     (DefaultTTL unless the adapter passes less; never more than
//     MaxTTL). Get evicts expired entries instead of returning
//     stale consent.
//   - Surface- and sender-scoped keys. Adapters key consent by
//     surface + chat + sender, so one group member's share never
//     rides another member's turn. The one cross-surface use is
//     the control-UI grant falling back to the OWNER's own
//     Telegram turns only (never Discord, never another sender);
//     the CLI is a separate process with its own store and cannot
//     spend a daemon control-UI grant.
package origin

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Source names how consent was given. It travels with the origin
// so result headers and the turn note can say where the location
// came from without printing coordinates.
type Source string

const (
	// SourceTelegramShare: the owner tapped share-location in
	// Telegram (request-location keyboard or attachment menu).
	SourceTelegramShare Source = "telegram_share"
	// SourceBrowserGeolocation: the owner granted the browser's
	// geolocation prompt in the control UI.
	SourceBrowserGeolocation Source = "browser_geolocation"
	// SourceManualPlace: the owner typed a place/area name
	// (/location <place>, --origin <place>). No coordinates exist
	// until a tool geocodes the name for the query.
	SourceManualPlace Source = "manual_place"
	// SourceManualCoords: the owner typed lat,lon explicitly.
	SourceManualCoords Source = "manual_coords"
)

// TTL bounds for stored consent. A share is for the nearby
// question at hand and its immediate follow-ups, not a standing
// location feed: 30 minutes by default, 2 hours at the very most,
// whatever an adapter asks for.
const (
	DefaultTTL = 30 * time.Minute
	MaxTTL     = 2 * time.Hour
)

// Origin is one consented location. Either HasCoords (Lat/Lon
// valid) or Label (a place name to geocode) — a venue share sets
// both. SharedAt/ExpiresAt are stamped by Store.Put; adapters
// building an Origin for a single turn (CLI --origin) stamp them
// themselves via Stamp.
type Origin struct {
	Lat       float64
	Lon       float64
	HasCoords bool
	Label     string
	Source    Source
	SharedAt  time.Time
	ExpiresAt time.Time
}

// Valid reports whether the origin is usable: a known source and
// either in-range finite coordinates or a non-empty label.
func (o Origin) Valid() bool {
	if o.Source == "" {
		return false
	}
	if o.HasCoords {
		return !math.IsNaN(o.Lat) && !math.IsNaN(o.Lon) &&
			!math.IsInf(o.Lat, 0) && !math.IsInf(o.Lon, 0) &&
			o.Lat >= -90 && o.Lat <= 90 && o.Lon >= -180 && o.Lon <= 180
	}
	return SanitizeLabel(o.Label) != ""
}

// Expired reports whether consent has run out at now. A zero
// ExpiresAt is expired: unstamped consent is no consent.
func (o Origin) Expired(now time.Time) bool {
	return o.ExpiresAt.IsZero() || !now.Before(o.ExpiresAt)
}

// Stamp sets SharedAt/ExpiresAt from now and ttl (DefaultTTL when
// ttl <= 0, clamped to MaxTTL) and returns the stamped copy.
func (o Origin) Stamp(now time.Time, ttl time.Duration) Origin {
	if ttl <= 0 {
		ttl = DefaultTTL
	}
	if ttl > MaxTTL {
		ttl = MaxTTL
	}
	o.SharedAt = now
	o.ExpiresAt = now.Add(ttl)
	return o
}

// Describe renders the origin for humans and the model WITHOUT
// coordinates: "your shared location", or the place name the
// owner typed. Safe for history, headers and logs.
func (o Origin) Describe() string {
	if label := SanitizeLabel(o.Label); label != "" && (!o.HasCoords || o.Source == SourceTelegramShare) {
		// A typed place name, or a shared venue's title.
		return label
	}
	return "your shared location"
}

// maxLabelRunes caps a label wherever it is rendered (turn note,
// ack, status, result header).
const maxLabelRunes = 120

// SanitizeLabel makes sender-controlled label text safe to embed
// in the single-line turn note and acks: control/format
// characters and brackets are stripped (a venue title must not
// break out of "[location: ...]" or forge a second note line),
// whitespace collapses to single spaces, and the result is
// capped. Applied on Put and again in Describe, so no path —
// stored, hand-built or CLI-stamped — renders a raw label.
func SanitizeLabel(label string) string {
	cleaned := strings.Map(func(r rune) rune {
		// ASCII and fullwidth/ideographic brackets alike: a
		// "【location: ...】" label reads as a forged note even
		// though it cannot break the ASCII frame literally.
		if strings.ContainsRune("[]【】［］〔〕〈〉《》「」『』", r) ||
			unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return ' '
		}
		return r
	}, label)
	cleaned = strings.Join(strings.Fields(cleaned), " ")
	if runes := []rune(cleaned); len(runes) > maxLabelRunes {
		cleaned = strings.TrimSpace(string(runes[:maxLabelRunes]))
	}
	return cleaned
}

// Surface names for store keys. Adapters use these constants so
// a key built on one surface (the control UI grant) is the key
// another surface's fallback reads.
const (
	SurfaceTelegram  = "telegram"
	SurfaceDiscord   = "discord"
	SurfaceCLI       = "cli"
	SurfaceControlUI = "controlui"
)

// Key builds the surface-scoped store key. Adapters must use it:
// raw ids collide across surfaces (a Discord channel id and a
// Telegram chat id are both int64s).
func Key(surface, id string) string {
	return surface + ":" + id
}

// ControlUIOwnerKey is the store key of the browser-geolocation
// grant. It is the owner's location: adapters may fall back to it
// only for the owner's own turns, and the owner's /location
// status/clear cover it.
func ControlUIOwnerKey() string {
	return Key(SurfaceControlUI, "owner")
}

// Store holds consented origins in memory, keyed by Key. The
// zero value is not usable; NewStore takes the clock (nil means
// time.Now) so tests control expiry.
type Store struct {
	mu    sync.Mutex
	now   func() time.Time
	items map[string]Origin
}

// NewStore builds an empty store. Nothing is persisted: a daemon
// restart forgets every shared location, which is the point.
func NewStore(now func() time.Time) *Store {
	if now == nil {
		now = time.Now
	}
	return &Store{now: now, items: make(map[string]Origin)}
}

// Put stores o under key with ttl consent (see Stamp). An invalid
// origin is refused, never repaired into a guess.
func (s *Store) Put(key string, o Origin, ttl time.Duration) error {
	o.Label = SanitizeLabel(o.Label)
	if !o.Valid() {
		return fmt.Errorf("origin: invalid origin (source %q, coords %v)", o.Source, o.HasCoords)
	}
	o = o.Stamp(s.now(), ttl)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items[key] = o
	return nil
}

// Get returns the live origin for key. An expired entry is
// evicted and reported absent — stale consent must look exactly
// like no consent, so the model asks again instead of searching
// around where the owner was an hour ago.
func (s *Store) Get(key string) (Origin, bool) {
	if s == nil {
		return Origin{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	o, ok := s.items[key]
	if !ok {
		return Origin{}, false
	}
	if o.Expired(s.now()) {
		delete(s.items, key)
		return Origin{}, false
	}
	return o, true
}

// Clear drops any origin for key (the owner's /location clear),
// reporting whether one was held.
func (s *Store) Clear(key string) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.items[key]
	delete(s.items, key)
	return ok
}

// ctxKey is the turn-context slot for the consented origin. The
// adapter that owns the surface (gateway, CLI, UI) injects it;
// the location tools read it. It never crosses into a subagent:
// the child gate denies every location tool, so a child cannot
// spend the owner's consent even with the origin in its context.
type ctxKey struct{}

// WithOrigin returns ctx carrying o for this turn.
func WithOrigin(ctx context.Context, o Origin) context.Context {
	return context.WithValue(ctx, ctxKey{}, o)
}

// FromContext returns the turn's consented origin, if one was
// injected and has not expired mid-turn.
func FromContext(ctx context.Context) (Origin, bool) {
	if ctx == nil {
		return Origin{}, false
	}
	o, ok := ctx.Value(ctxKey{}).(Origin)
	if !ok || !o.Valid() || o.Expired(time.Now()) {
		return Origin{}, false
	}
	return o, true
}

// ErrDeclined is a Requester reporting the owner said no (closed
// the Telegram share sheet, denied the browser prompt, typed
// nothing). The flow then asks for a place name and still
// answers — a decline is a routing decision, not an error to
// surface as failure.
var ErrDeclined = errors.New("origin: location sharing declined")

// Requester is the adapter seam for surfaces that can ask
// natively and wait for the answer in-band (the control UI's
// geolocation prompt is the shape). Telegram's share arrives as a
// separate message, so its adapter is message-driven instead of
// implementing Requester; the CLI's manual entry is ParseManual.
// A new surface implements this or the message-driven equivalent
// and stores through Store — the tools never change.
type Requester interface {
	Request(ctx context.Context) (Origin, error)
}

// maxManualRunes bounds a typed place name, matching the location
// tools' text cap.
const maxManualRunes = 200

// ParseManual parses explicit manual entry: "lat, lon" becomes a
// coords origin, anything else a place-name origin. This is the
// CLI/TUI consent path and Telegram's /location <place>: typing
// it is the consent, so no further prompt is needed — and no
// sensor is read behind it.
func ParseManual(text string) (Origin, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return Origin{}, errors.New("origin: empty location (give a place name or lat,lon)")
	}
	if len([]rune(text)) > maxManualRunes {
		return Origin{}, fmt.Errorf("origin: location too long (max %d characters)", maxManualRunes)
	}
	if lat, lon, ok := parseLatLon(text); ok {
		o := Origin{Lat: lat, Lon: lon, HasCoords: true, Source: SourceManualCoords}
		if !o.Valid() {
			return Origin{}, fmt.Errorf("origin: coordinates out of range (lat -90..90, lon -180..180)")
		}
		return o, nil
	}
	// A comma pair of numbers that failed the range check is a
	// mistyped coordinate, not a place name — say so instead of
	// geocoding "91, 0" into some unrelated town.
	if looksLikeLatLon(text) {
		return Origin{}, fmt.Errorf("origin: coordinates out of range (lat -90..90, lon -180..180)")
	}
	label := SanitizeLabel(text)
	if label == "" {
		return Origin{}, errors.New("origin: empty location (give a place name or lat,lon)")
	}
	return Origin{Label: label, Source: SourceManualPlace}, nil
}

func parseLatLon(text string) (lat, lon float64, ok bool) {
	parts := strings.Split(text, ",")
	if len(parts) != 2 {
		return 0, 0, false
	}
	lat, err1 := strconv.ParseFloat(strings.TrimSpace(parts[0]), 64)
	lon, err2 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	return lat, lon, true
}

func looksLikeLatLon(text string) bool {
	_, _, ok := parseLatLon(text)
	return ok
}

// TurnNote is the one line an adapter prepends to the user text
// when a live origin rides the turn, so the model knows the
// explicit contract exists. It carries no coordinates (a typed
// place name is the owner's own words and is named), so history
// and logs stay coordinate-free; "this turn" wording keeps a
// stale note in history from claiming consent that has expired —
// the tool refuses origin:"shared" without live consent and the
// model asks again.
func TurnNote(o Origin) string {
	return fmt.Sprintf("[location: the user shared %s for this turn; for nearby/route-from-me use origin:\"shared\" (place_nearby/place_search) or from:\"shared\" (route) — never guess coordinates]",
		o.Describe())
}
