package messaging

// Consent fix round 1 (P1-2/P2-1): consent is sender-scoped, not
// chat-scoped — in a group, one member's share/manual entry must
// never ride another member's turn, and the control-UI grant (the
// owner's location) is fallback only for the owner's own Telegram
// turns, never Discord or another sender. /location status/clear
// cover the control-UI grant for the owner.

import (
	"context"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/origin"
)

func locationDispatch(t *testing.T, env *CommandEnv, senderID int64, surface, text string) string {
	t.Helper()
	ctx := WithSurface(WithSenderID(context.Background(), senderID), surface)
	reply, handled, err := DefaultRegistry(env).Dispatch(ctx, env, text)
	if err != nil || !handled {
		t.Fatalf("Dispatch(%q) handled=%v err=%v", text, handled, err)
	}
	return reply
}

func TestLocationConsentSenderScoped(t *testing.T) {
	store := origin.NewStore(nil)
	// Group chat -100, owner 77, other allowlisted member 88.
	env := &CommandEnv{ChatID: -100, OwnerID: 77, Origins: store}
	if reply := locationDispatch(t, env, 88, SurfaceTelegram, "/location Tampines Singapore"); !strings.Contains(reply, "Tampines") {
		t.Fatalf("member manual entry = %q", reply)
	}
	// The owner's status must not claim the member's location, and
	// the member's clear must not drop the owner's (none yet) —
	// each sender sees only their own.
	if reply := locationDispatch(t, env, 77, SurfaceTelegram, "/location status"); !strings.Contains(reply, "No location") {
		t.Errorf("owner status sees another sender's location: %q", reply)
	}
	if reply := locationDispatch(t, env, 88, SurfaceTelegram, "/location status"); !strings.Contains(reply, "Tampines") {
		t.Errorf("member status lost own location: %q", reply)
	}
	// Injection: member's turn carries it, owner's does not.
	ctx88 := WithSenderID(context.Background(), 88)
	if _, ok := origin.FromContext(mustInject(t, ctx88, store, SurfaceTelegram, -100, 88, 77)); !ok {
		t.Error("member turn did not carry own consented origin")
	}
	ctx77 := WithSenderID(context.Background(), 77)
	if _, ok := origin.FromContext(mustInject(t, ctx77, store, SurfaceTelegram, -100, 77, 77)); ok {
		t.Error("owner turn carried another sender's consented origin")
	}
}

func mustInject(t *testing.T, ctx context.Context, store *origin.Store, surface string, chatID, senderID, ownerID int64) context.Context {
	t.Helper()
	out, _ := injectOrigin(ctx, store, surface, chatID, senderID, ownerID, "কাছে মসজিদ?")
	return out
}

func TestControlUIGrantOwnerOnlyFallback(t *testing.T) {
	store := origin.NewStore(nil)
	grant := origin.Origin{Lat: 1.335, Lon: 103.909, HasCoords: true, Source: origin.SourceBrowserGeolocation}
	if err := store.Put(origin.Key(SurfaceControlUI, "owner"), grant, 0); err != nil {
		t.Fatal(err)
	}
	// Owner's own Telegram turn (private or group): fallback rides.
	for _, chatID := range []int64{77, -100} {
		ctx := WithSenderID(context.Background(), 77)
		if _, ok := origin.FromContext(mustInject(t, ctx, store, SurfaceTelegram, chatID, 77, 77)); !ok {
			t.Errorf("owner telegram turn chat %d missing control-UI fallback", chatID)
		}
	}
	// Another sender, Discord (even the owner's synthetic id), and
	// an unknown sender: never.
	ctx88 := WithSenderID(context.Background(), 88)
	if _, ok := origin.FromContext(mustInject(t, ctx88, store, SurfaceTelegram, -100, 88, 77)); ok {
		t.Error("control-UI grant leaked to another Telegram sender")
	}
	if _, ok := origin.FromContext(mustInject(t, context.Background(), store, SurfaceDiscord, -555, -999, 77)); ok {
		t.Error("control-UI grant leaked to a Discord turn")
	}
	if _, ok := origin.FromContext(mustInject(t, context.Background(), store, SurfaceTelegram, 77, 0, 77)); ok {
		t.Error("control-UI grant injected for an unknown sender")
	}
	// No owner configured: fail closed.
	ctx77 := WithSenderID(context.Background(), 77)
	if _, ok := origin.FromContext(mustInject(t, ctx77, store, SurfaceTelegram, 77, 77, 0)); ok {
		t.Error("control-UI grant injected with no owner configured")
	}
}

func TestLocationStatusClearCoverControlUIGrant(t *testing.T) {
	store := origin.NewStore(nil)
	grant := origin.Origin{Lat: 1.335, Lon: 103.909, HasCoords: true, Source: origin.SourceBrowserGeolocation}
	if err := store.Put(origin.Key(SurfaceControlUI, "owner"), grant, 0); err != nil {
		t.Fatal(err)
	}
	env := &CommandEnv{ChatID: 77, OwnerID: 77, Origins: store}
	if reply := locationDispatch(t, env, 77, SurfaceTelegram, "/location status"); strings.Contains(reply, "No location") {
		t.Errorf("owner status hides the control-UI grant: %q", reply)
	}
	// A non-owner neither sees nor clears it.
	group := &CommandEnv{ChatID: -100, OwnerID: 77, Origins: store}
	if reply := locationDispatch(t, group, 88, SurfaceTelegram, "/location status"); !strings.Contains(reply, "No location") {
		t.Errorf("non-owner status reveals control-UI grant: %q", reply)
	}
	_ = locationDispatch(t, group, 88, SurfaceTelegram, "/location clear")
	if _, ok := store.Get(origin.Key(SurfaceControlUI, "owner")); !ok {
		t.Fatal("non-owner clear dropped the control-UI grant")
	}
	if reply := locationDispatch(t, env, 77, SurfaceTelegram, "/location clear"); !strings.Contains(reply, "cleared") {
		t.Errorf("owner clear = %q", reply)
	}
	if _, ok := store.Get(origin.Key(SurfaceControlUI, "owner")); ok {
		t.Error("control-UI grant survived owner /location clear")
	}
}
