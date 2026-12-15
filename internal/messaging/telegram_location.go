package messaging

// Telegram location consent adapter (owner order 2026-12-15).
// The shared core is internal/origin; this file is the Telegram
// surface over it:
//
//   - SendLocationRequest sends the native request-location reply
//     keyboard (the /location command and the model's ask both
//     lead here). Tapping it is Telegram's own consent sheet;
//     declining costs nothing — the text names the manual
//     alternative (/location <place>) and the model still answers
//     from a place name.
//   - A location/venue message from an allowlisted sender is
//     stored per (chat, sender) with DefaultTTL expiry and acked
//     with the
//     keyboard removed. No turn runs, coordinates appear in no
//     ack, log line or history — the next turn carries the origin
//     in ctx plus origin.TurnNote (coordinate-free), and the
//     location tools spend it only on an explicit
//     origin:"shared" / from:"shared" call the owner approves.
//   - No silent collection, no background tracking: the only
//     location Orion ever holds is one the owner just shared, in
//     memory, until it expires or /location clear drops it.

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/irfan/orion/internal/origin"
)

// Surface names for origin store keys and the turn-context
// surface marker. A Discord channel id and a Telegram chat id are
// both int64s; the surface prefix keeps their origins apart.
const (
	SurfaceTelegram  = origin.SurfaceTelegram
	SurfaceDiscord   = origin.SurfaceDiscord
	SurfaceCLI       = origin.SurfaceCLI
	SurfaceControlUI = origin.SurfaceControlUI
)

// surfaceKey is the turn-context slot naming which surface a turn
// arrived on, so shared command handlers (/location) store under
// the right origin key even though oriond serves one TurnFunc to
// Telegram and Discord alike.
type surfaceKey struct{}

// WithSurface returns ctx marked with the originating surface.
func WithSurface(ctx context.Context, surface string) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, surfaceKey{}, surface)
}

// SurfaceFromContext reads the surface marker; "" when unmarked
// (hand-built dispatch in tests, where the registry's Telegram
// default applies).
func SurfaceFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	s, _ := ctx.Value(surfaceKey{}).(string)
	return s
}

// originKeyFor builds the store key for one surface chat+sender.
// Consent is sender-scoped, not chat-scoped: in a group chat one
// member's share must never ride another member's turn, be
// reported by their /location status, or be dropped by their
// /location clear. For Discord, chatID is the (channel, user)
// session id and senderID the synthetic sender id — still one
// key per person.
func originKeyFor(surface string, chatID, senderID int64) string {
	return origin.Key(surface, strconv.FormatInt(chatID, 10)+":"+strconv.FormatInt(senderID, 10))
}

// WithOriginStore installs the shared consented-origin store.
// The daemon passes the App's store so Telegram shares, the
// control UI's geolocation grant and /location manual entries all
// land in one place with surface-scoped keys. Without it the
// gateway keeps its own store (shares still work; nothing else
// can see them).
func WithOriginStore(store *origin.Store) GatewayOption {
	return func(g *TelegramGateway) {
		if store != nil {
			g.origins = store
		}
	}
}

// OriginStore returns the gateway's consented-origin store,
// creating the gateway-local default on first use.
func (g *TelegramGateway) OriginStore() *origin.Store {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.origins == nil {
		g.origins = origin.NewStore(nil)
	}
	return g.origins
}

// LocationRequestText is the message carrying the share button:
// what it is for, how long it is kept, and the decline path.
const LocationRequestText = "📍 কাছের জায়গা (মসজিদ, ATM, খাবার) খুঁজতে আপনার লোকেশন শেয়ার করুন — নিচের বাটনে ট্যাপ করলেই হবে।\n" +
	"Share your location to find nearby places. It is kept in memory for 30 minutes, used only for the nearby/route searches you ask for, and never tracked in the background. " +
	"না চাইলে এলাকার নাম লিখুন (যেমন /location Kaki Bukit) — সেভাবেও উত্তর দেব। /location clear দিলে মুছে যাবে।"

// LocationShareButtonText labels the request-location button.
const LocationShareButtonText = "📍 লোকেশন শেয়ার করুন / Share location"

// SendLocationRequest sends the native request-location reply
// keyboard to chatID. The keyboard is one-time: Telegram hides it
// after the tap, and the ack removes it explicitly.
func (g *TelegramGateway) SendLocationRequest(ctx context.Context, chatID int64) error {
	markup := ReplyKeyboardMarkup{
		Keyboard:        [][]KeyboardButton{{{Text: LocationShareButtonText, RequestLocation: true}}},
		ResizeKeyboard:  true,
		OneTimeKeyboard: true,
	}
	_, err := g.sendMessageWithReplyMarkup(ctx, chatID, LocationRequestText, markup)
	return err
}

// locationSharedAck confirms a stored share without echoing
// coordinates: what is kept, for how long, how to clear it, and
// the natural next question.
func locationSharedAck(label string) string {
	where := ""
	if label = origin.SanitizeLabel(label); label != "" {
		where = " (" + label + ")"
	}
	return fmt.Sprintf("📍 লোকেশন পেয়েছি%s — ৩০ মিনিট মনে রাখব, শুধু আপনার জিজ্ঞেস করা কাছের জায়গা/রুট খুঁজতে ব্যবহার করব। "+
		"এবার জিজ্ঞেস করুন, যেমন \"কাছে মসজিদ কোথায়?\" মুছতে /location clear।", where)
}

// sendMessageWithReplyMarkup sends one plain-text message with a
// reply-keyboard markup (request-location keyboard or its
// removal) and returns the message id.
func (g *TelegramGateway) sendMessageWithReplyMarkup(ctx context.Context, chatID int64, text string, markup any) (int64, error) {
	result, err := g.call(ctx, "sendMessage", nil, struct {
		ChatID      int64  `json:"chat_id"`
		Text        string `json:"text"`
		ReplyMarkup any    `json:"reply_markup"`
	}{ChatID: chatID, Text: text, ReplyMarkup: markup})
	if err != nil {
		return 0, err
	}
	var msg sendMessageResult
	if err := json.Unmarshal(result, &msg); err != nil {
		return 0, fmt.Errorf("messaging: telegram sendMessage: decode result: %w", err)
	}
	return msg.MessageID, nil
}

// storeLocationShare records a location/venue message as the
// chat's consented origin and acks it. Invalid coordinates get an
// honest refusal and store nothing. Called by PollStream under
// the per-chat lock, after allowlist/sender checks — a stranger's
// location is dropped before it can be stored.
func (g *TelegramGateway) storeLocationShare(ctx context.Context, upd Update) {
	chatID := upd.Message.Chat.ID
	senderID := upd.SenderID()
	if senderID == 0 {
		// No identifiable sender, no consent to scope to: never
		// store a location the whole chat could spend.
		g.logf("telegram poll: location share in chat %d refused (no sender)", chatID)
		return
	}
	var o origin.Origin
	switch {
	case upd.Message.Location != nil:
		o = origin.Origin{
			Lat: upd.Message.Location.Latitude, Lon: upd.Message.Location.Longitude,
			HasCoords: true, Source: origin.SourceTelegramShare,
		}
	case upd.Message.Venue != nil:
		o = origin.Origin{
			Lat: upd.Message.Venue.Location.Latitude, Lon: upd.Message.Venue.Location.Longitude,
			HasCoords: true, Label: upd.Message.Venue.Title, Source: origin.SourceTelegramShare,
		}
	default:
		return
	}
	if err := g.OriginStore().Put(originKeyFor(SurfaceTelegram, chatID, senderID), o, 0); err != nil {
		g.logf("telegram poll: location share from chat %d refused (invalid coordinates)", chatID)
		g.sendFinalReply(ctx, chatID, "location refusal",
			"📍 এই লোকেশনটা পড়তে পারলাম না — আবার শেয়ার করুন, অথবা এলাকার নাম লিখুন (যেমন /location Kaki Bukit)।")
		return
	}
	// Chat id only — coordinates never enter a log line.
	g.logf("telegram poll: location shared by chat %d stored for %s", chatID, origin.DefaultTTL)
	if _, err := g.sendMessageWithReplyMarkup(ctx, chatID, locationSharedAck(o.Label),
		ReplyKeyboardRemove{RemoveKeyboard: true}); err != nil {
		g.logf("telegram poll: location ack to chat %d failed: %v", chatID, err)
	}
}

// injectOrigin puts the sender's live consented origin (if any)
// into the turn context and prepends the coordinate-free turn
// note to non-command text, so the model knows origin:"shared"
// is available this turn. Commands keep their exact text (the
// dispatcher parses it); they still get the ctx origin. The
// lookup is sender-scoped: another group member's share never
// rides this turn, and an unknown sender gets nothing. When the
// sender has no origin of their own, a control-UI grant is the
// fallback ONLY for the owner's own Telegram turn (ownerID != 0
// and senderID == ownerID) — it is the owner's location, so it
// never falls back to Discord or to another sender. The
// sender's own share always wins over the grant.
func injectOrigin(ctx context.Context, store *origin.Store, surface string, chatID, senderID, ownerID int64, text string) (context.Context, string) {
	if store == nil || senderID == 0 {
		return ctx, text
	}
	o, ok := store.Get(originKeyFor(surface, chatID, senderID))
	if !ok && surface == SurfaceTelegram && ownerID != 0 && senderID == ownerID {
		o, ok = store.Get(origin.ControlUIOwnerKey())
	}
	if !ok {
		return ctx, text
	}
	ctx = origin.WithOrigin(ctx, o)
	if _, _, _, isCmd := parseCommandToken(text); !isCmd {
		text = origin.TurnNote(o) + "\n" + text
	}
	return ctx, text
}

// locationHandler implements /location:
//
//	/location            native share request (Telegram keyboard);
//	                     on other surfaces, manual-entry guidance
//	/location <place>    manual place/coords consent (no sharing)
//	/location status     what is held and for how long (no coords)
//	/location clear      forget it now
//
// The store key follows the surface the command arrived on
// (SurfaceFromContext; unmarked dispatch is the Telegram
// registry's home surface).
func locationHandler(ctx context.Context, env *CommandEnv, args string) (string, error) {
	if env.Origins == nil {
		return "📍 Location sharing is unavailable in this entrypoint (not wired). Tell me an area name instead and I'll search around that.", nil
	}
	surface := SurfaceFromContext(ctx)
	if surface == "" {
		surface = SurfaceTelegram
	}
	senderID, hasSender := SenderIDFromContext(ctx)
	if !hasSender || senderID == 0 {
		// Production dispatch always carries the sender. The one
		// safe fallback is a Telegram private chat, where chat id
		// IS the sender id; a group/Discord dispatch without a
		// sender cannot be scoped, so it is refused rather than
		// keyed to the whole chat.
		if surface == SurfaceTelegram && env.ChatID > 0 {
			senderID = env.ChatID
		} else {
			return "📍 Location needs an identifiable sender — share it from your own account, or name a place in your question instead.", nil
		}
	}
	key := originKeyFor(surface, env.ChatID, senderID)
	// The control-UI grant is the owner's location: only the
	// owner's own Telegram dispatch may see or clear it.
	ownerGrant := surface == SurfaceTelegram && env.OwnerID != 0 && senderID == env.OwnerID
	args = strings.TrimSpace(args)
	switch strings.ToLower(args) {
	case "":
		if surface == SurfaceTelegram && env.RequestLocation != nil {
			if err := env.RequestLocation(ctx, env.ChatID); err != nil {
				return fmt.Sprintf("❌ Could not send the location request: %v\nYou can still type /location <place> (e.g. /location Kaki Bukit).", err), nil
			}
			return "", nil // the keyboard message is the reply
		}
		if surface == SurfaceDiscord {
			// No native share on Discord, and a Telegram share is
			// sender-scoped to Telegram — it does not carry here.
			return "📍 এলাকার নাম লিখুন: /location <place> (যেমন /location Kaki Bukit Singapore)। " +
				"Discord has no location share, and a Telegram share does not carry over. Kept 30 minutes, memory only, for nearby searches you ask for.", nil
		}
		return "📍 এলাকার নাম লিখুন: /location <place> (যেমন /location Kaki Bukit Singapore), অথবা Telegram-এর attachment মেনু থেকে লোকেশন শেয়ার করুন। " +
			"Kept 30 minutes, memory only, for nearby searches you ask for.", nil
	case "clear", "off", "forget":
		cleared := env.Origins.Clear(key)
		if ownerGrant {
			// Cover the control-UI grant too: clearing only the
			// chat share while the grant kept injecting would
			// make "forgotten now" a lie.
			cleared = env.Origins.Clear(origin.ControlUIOwnerKey()) || cleared
		}
		if cleared {
			return "📍 Location cleared — forgotten now. Nearby searches will ask again.", nil
		}
		return "📍 No location was held for you — nothing to clear.", nil
	case "status":
		o, ok := env.Origins.Get(key)
		grant, grantOK := origin.Origin{}, false
		if ownerGrant {
			grant, grantOK = env.Origins.Get(origin.ControlUIOwnerKey())
		}
		switch {
		case ok && grantOK:
			return fmt.Sprintf("📍 Holding %s for nearby searches, expiring %s (plus a control-UI location grant expiring %s). /location clear forgets both now.",
				o.Describe(), o.ExpiresAt.Format("15:04"), grant.ExpiresAt.Format("15:04")), nil
		case ok:
			return fmt.Sprintf("📍 Holding %s for nearby searches, expiring %s. /location clear forgets it now.",
				o.Describe(), o.ExpiresAt.Format("15:04")), nil
		case grantOK:
			return fmt.Sprintf("📍 Holding %s from the control UI for nearby searches, expiring %s. /location clear forgets it now.",
				grant.Describe(), grant.ExpiresAt.Format("15:04")), nil
		default:
			return "📍 No location shared for you. /location shares one (30 minutes), or /location <place> sets an area name.", nil
		}
	default:
		o, err := origin.ParseManual(args)
		if err != nil {
			return fmt.Sprintf("❌ %v\nUsage: /location <place name or lat,lon>, /location status, /location clear.", err), nil
		}
		if err := env.Origins.Put(key, o, 0); err != nil {
			return fmt.Sprintf("❌ %v", err), nil
		}
		return fmt.Sprintf("📍 ঠিক আছে — %s ধরে কাছের জায়গা খুঁজব (৩০ মিনিট)। এবার জিজ্ঞেস করুন, যেমন \"কাছে মসজিদ কোথায়?\" মুছতে /location clear।",
			o.Describe()), nil
	}
}
