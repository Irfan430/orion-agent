package messaging

import (
	"testing"
	"time"
)

// P0 #9: IsChatAllowed must fail CLOSED. An empty/missing allowlist
// (and no explicit allow-all opt-in) must refuse every chat — the
// startup CheckTelegramAllowlist guard is defense in depth, not the
// only line: any gateway built without an allowlist must not silently
// let every Telegram chat drive the agent (including shell_exec).

func TestP0IsChatAllowedEmptyAllowlistDenies(t *testing.T) {
	cases := map[string][]GatewayOption{
		"no options":          nil,
		"empty allowlist":     {WithAllowedChats()},
		"zero-only allowlist": {WithAllowedChats(0)},
	}
	for name, opts := range cases {
		g, err := NewTelegramGateway(testToken, opts...)
		if err != nil {
			t.Fatalf("%s: NewTelegramGateway: %v", name, err)
		}
		for _, chatID := range []int64{12345, -678, 0} {
			if g.IsChatAllowed(chatID) {
				t.Errorf("%s: IsChatAllowed(%d) = true, want false (fail closed)", name, chatID)
			}
		}
	}
}

func TestP0IsSenderAllowedEmptyAllowlistDenies(t *testing.T) {
	g, err := NewTelegramGateway(testToken)
	if err != nil {
		t.Fatal(err)
	}
	if g.IsSenderAllowed(&TGUser{ID: 12345}) {
		t.Error("IsSenderAllowed with no allowlist and no opt-in = true, want false (fail closed)")
	}
}

func TestP0AllowAllZeroSinceDenies(t *testing.T) {
	g, err := NewTelegramGateway(testToken, WithAllowAll(10*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	// A gateway whose allow-all window start was never recorded has
	// no window to measure: fail closed, never open forever.
	g.allowAllSince = time.Time{}
	if g.IsChatAllowed(12345) {
		t.Error("IsChatAllowed with allow-all but zero start = true, want false (fail closed)")
	}
}

// The owner is a Telegram USER (positive ID). A group chat ID
// (negative) listed first must not become the owner: owner-only
// checks compare sender IDs, so a group "owner" would silently
// leave the daemon ownerless (or worse, misattribute trust).
func TestP0OwnerIDFromAllowlistSkipsGroupIDs(t *testing.T) {
	if got := OwnerIDFromAllowlist([]int64{-100123, 77}); got != 77 {
		t.Errorf("owner = %d, want 77 (first positive/user entry, group skipped)", got)
	}
	if got := OwnerIDFromAllowlist([]int64{-100123}); got != 0 {
		t.Errorf("owner of group-only allowlist = %d, want 0 (no owner)", got)
	}
}

// Explicit telegram_owner_id wins over list position, so reordering
// the allowlist can never silently transfer ownership. Unset (0)
// falls back to the first positive entry only when the allowlist is
// explicitly configured non-empty; empty + unset = no owner.
func TestP0ResolveOwnerID(t *testing.T) {
	cases := []struct {
		explicit int64
		list     []int64
		want     int64
	}{
		{99, []int64{77, 99}, 99}, // explicit wins, not first
		{99, nil, 99},             // explicit alone is complete
		{0, []int64{77, 99}, 77},  // fallback: first entry (live compat)
		{0, []int64{-100, 77}, 77},
		{0, nil, 0},
		{0, []int64{}, 0},
		{-5, []int64{77}, 0}, // invalid explicit: fail closed, no guess
	}
	for _, c := range cases {
		if got := ResolveOwnerID(c.explicit, c.list); got != c.want {
			t.Errorf("ResolveOwnerID(%d, %v) = %d, want %d", c.explicit, c.list, got, c.want)
		}
	}
}

// Owner-only configuration: empty allowlist + explicit owner lets
// the owner in (chat and sender) and refuses everyone else.
func TestP0OwnerPassesWithEmptyAllowlist(t *testing.T) {
	g, err := NewTelegramGateway(testToken, WithOwnerID(77))
	if err != nil {
		t.Fatal(err)
	}
	if !g.IsChatAllowed(77) {
		t.Error("owner chat refused with empty allowlist")
	}
	if g.IsChatAllowed(78) || g.IsChatAllowed(-100) {
		t.Error("non-owner chat allowed with empty allowlist (fail-open)")
	}
	if !g.IsSenderAllowed(&TGUser{ID: 77}) {
		t.Error("owner sender refused with empty allowlist")
	}
	if g.IsSenderAllowed(&TGUser{ID: 78}) {
		t.Error("non-owner sender allowed with empty allowlist (fail-open)")
	}
	// Non-positive owner IDs are ignored: a group can never be owner.
	g2, err := NewTelegramGateway(testToken, WithOwnerID(-100))
	if err != nil {
		t.Fatal(err)
	}
	if g2.IsChatAllowed(-100) {
		t.Error("negative owner ID honoured, want ignored (fail closed)")
	}
}

// Owner not listed in a non-empty allowlist still passes (explicit
// owner is authoritative); listed chats pass; strangers do not.
func TestP0OwnerPassesWhenNotAllowlisted(t *testing.T) {
	g, err := NewTelegramGateway(testToken, WithAllowedChats(42, -100), WithOwnerID(77))
	if err != nil {
		t.Fatal(err)
	}
	if !g.IsChatAllowed(77) || !g.IsSenderAllowed(&TGUser{ID: 77}) {
		t.Error("explicit owner refused when not in allowlist")
	}
	if !g.IsChatAllowed(42) || !g.IsChatAllowed(-100) {
		t.Error("allowlisted chat refused")
	}
	if g.IsChatAllowed(78) || g.IsSenderAllowed(&TGUser{ID: 78}) {
		t.Error("stranger allowed alongside allowlist+owner")
	}
}

func TestP0CheckTelegramAllowlistOwnerAndZeroOnly(t *testing.T) {
	if err := CheckTelegramAllowlist(nil, 77, false); err != nil {
		t.Errorf("empty allowlist + explicit owner: %v, want nil (owner-only polling)", err)
	}
	if err := CheckTelegramAllowlist([]int64{0}, 0, false); err == nil {
		t.Error("zero-only allowlist: got nil, want refusal (0 is not a chat)")
	}
	if err := CheckTelegramAllowlist(nil, 0, false); err == nil {
		t.Error("empty allowlist, no owner, no opt-in: got nil, want refusal")
	}
	if err := CheckTelegramAllowlist(nil, -5, false); err == nil {
		t.Error("negative owner: got nil, want refusal")
	}
}
