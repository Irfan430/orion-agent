package model

// M-G4 cooldown-expiry drill: for every class, the bench lasts
// exactly the class cooldown — selection skips the provider one
// second before expiry and picks it again one second after.
// (Agent-level benching per class is drilled in internal/core;
// this pins the clock arithmetic per class with a fake clock.)

import (
	"testing"
	"time"
)

func TestFailoverDrillCooldownExpiryPerClass(t *testing.T) {
	classes := []FailoverClass{
		FailoverAuth, FailoverBilling, FailoverRateLimit,
		FailoverTransient, FailoverModelNotFound,
	}
	for _, class := range classes {
		t.Run(class.String(), func(t *testing.T) {
			now := time.Date(2026, 12, 12, 17, 0, 0, 0, time.UTC)
			c := NewFailoverChain([]string{"primary", "fallback"}, fakeChainProvider)
			c.now = func() time.Time { return now }
			c.MarkFailed("primary", class)
			if until, ok := c.CooledUntil("primary"); !ok || !until.Equal(now.Add(class.Cooldown())) {
				t.Fatalf("CooledUntil = %v,%v, want %v,true", until, ok, now.Add(class.Cooldown()))
			}
			now = now.Add(class.Cooldown() - time.Second)
			if !c.IsCooled("primary") {
				t.Errorf("not cooled 1s before %v cooldown expiry", class)
			}
			if next, ok := c.FirstAvailable(nil); !ok || next != "fallback" {
				t.Errorf("FirstAvailable while cooled = %q,%v, want fallback,true", next, ok)
			}
			now = now.Add(2 * time.Second)
			if c.IsCooled("primary") {
				t.Errorf("still cooled 1s after %v cooldown expiry", class)
			}
			if next, ok := c.FirstAvailable(nil); !ok || next != "primary" {
				t.Errorf("FirstAvailable after expiry = %q,%v, want primary,true (recovered primary picked up next turn)", next, ok)
			}
		})
	}
	// None never benches, at any clock time.
	c := NewFailoverChain([]string{"primary"}, fakeChainProvider)
	c.MarkFailed("primary", FailoverNone)
	if c.IsCooled("primary") {
		t.Error("FailoverNone benched the provider, want no bench")
	}
	if _, ok := c.CooledUntil("primary"); ok {
		t.Error("FailoverNone set a CooledUntil, want none")
	}
}
