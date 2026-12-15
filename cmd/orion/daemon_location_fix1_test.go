package main

// Consent fix round 1 (P3): `orion daemon` / `orion telegram
// poll` must offer the same native share keyboard as oriond —
// bare /location sends the request-location keyboard through the
// gateway instead of manual-entry guidance. Also pins CLI
// /location status/clear covering a control-UI grant in the
// same store (P2-1).

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/irfan/orion/internal/messaging"
	"github.com/irfan/orion/internal/origin"
)

func TestDaemonLocationRequestKeyboardParity(t *testing.T) {
	var mu sync.Mutex
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(body))
		mu.Unlock()
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":1}}`))
	}))
	defer srv.Close()
	gw, err := messaging.NewTelegramGateway("test-token", messaging.WithBaseURL(srv.URL))
	if err != nil {
		t.Fatalf("NewTelegramGateway: %v", err)
	}
	prov := &daemonScriptProvider{}
	a := daemonTestApp(t, prov)
	defer a.Close()
	a.Origins = origin.NewStore(nil)
	a.Config.TelegramAllowedChats = []int64{111}

	handler := daemonTurnHandlerWithGateway(a, gw)
	ctx := messaging.WithSenderID(context.Background(), 111)
	reply, stats, err := handler(ctx, 111, "/location", nil, nil)
	if err != nil {
		t.Fatalf("/location: %v", err)
	}
	if stats != nil || reply != "" {
		t.Errorf("/location reply=%q stats=%v, want empty reply (keyboard is the reply)", reply, stats)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(bodies) != 1 || !strings.Contains(bodies[0], `"request_location":true`) {
		t.Errorf("gateway sends = %v, want one request-location keyboard", bodies)
	}
	if prov.Calls() != 0 {
		t.Errorf("provider calls = %d, want 0 (command, not a turn)", prov.Calls())
	}
}

func TestCLILocationStatusClearCoverControlUIGrant(t *testing.T) {
	store := origin.NewStore(nil)
	grant := origin.Origin{Lat: 1.335, Lon: 103.909, HasCoords: true, Source: origin.SourceBrowserGeolocation}
	if err := store.Put(origin.ControlUIOwnerKey(), grant, 0); err != nil {
		t.Fatal(err)
	}
	if reply, _ := handleCLILocation(store, "/location status"); strings.Contains(reply, "No location") {
		t.Errorf("CLI status hides control-UI grant: %q", reply)
	}
	if reply, _ := handleCLILocation(store, "/location clear"); !strings.Contains(reply, "cleared") {
		t.Errorf("CLI clear = %q", reply)
	}
	if _, ok := store.Get(origin.ControlUIOwnerKey()); ok {
		t.Error("control-UI grant survived CLI /location clear")
	}
}
