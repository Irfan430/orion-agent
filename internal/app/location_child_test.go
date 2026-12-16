package app

// Location tools in the child registry: they stay registered like
// web_search (read-only research a child may want), and the child
// gate denies them like every ClassNetwork tool — a subagent has
// no approval surface, so the owner's coordinates/queries never
// leave the machine unseen. This pins both halves so a future
// classification or exclusion change is deliberate.

import (
	"context"
	"testing"

	"github.com/irfan/orion/internal/permissions"
)

func TestChildRegistryLocationToolsGateDenied(t *testing.T) {
	childReg, err := newChildRegistry(testSubagentConfig(5), nil)
	if err != nil {
		t.Fatalf("newChildRegistry: %v", err)
	}
	gate := permissions.NewChildGate()
	for _, name := range []string{"place_search", "place_nearby", "geocode", "reverse_geocode", "route"} {
		if _, ok := childReg.Get(name); !ok {
			t.Errorf("child registry missing %q, want it registered like web_search", name)
		}
		allowed, _, _ := gate.Check(context.Background(), name, `{}`)
		if allowed {
			t.Errorf("child gate allowed %q, want denied (ClassNetwork, no approver)", name)
		}
	}
}
