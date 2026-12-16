package main

import (
	"context"
	"errors"
	"net/http/httptest"
	"os"
	"testing"
)

// Locks slice 2 (S5(ii), Atlas plan / Nova locks s1 / Orion Core):
// `orion daemon` and `orion telegram poll` take the instance lock
// BEFORE buildApp, so a refused second poller runs no Build side
// effects against the live daemon's data dir. Discriminator: on a
// config-only data dir with the lock held, refusal (exit 2) must
// create none of the markers Build creates (skills/ seeding,
// roles/ presets).

func TestRefusedCLIPollersCreateNoBuildMarkers(t *testing.T) {
	home := scratchHome(t)
	provider := &rc11FakeProvider{}
	provSrv := httptest.NewServer(provider)
	defer provSrv.Close()
	rc11WriteDaemonTestConfig(t, home, provSrv.URL)
	dataDir := home + "/.orion"

	held, err := acquireInstanceLock(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()

	if err := quiet(func() error { return cmdDaemon(context.Background(), nil) }); !errors.Is(err, errAlreadyRunning) {
		t.Errorf("refused daemon: err = %v, want errAlreadyRunning (exit 2)", err)
	} else if code := exitCodeFor(err); code != 2 {
		t.Errorf("refused daemon: exit code %d, want 2", code)
	}
	if err := quiet(func() error { return cmdTelegram(context.Background(), []string{"poll"}) }); !errors.Is(err, errAlreadyRunning) {
		t.Errorf("refused telegram poll: err = %v, want errAlreadyRunning (exit 2)", err)
	} else if code := exitCodeFor(err); code != 2 {
		t.Errorf("refused telegram poll: exit code %d, want 2", code)
	}
	for _, marker := range []string{"skills", "roles"} {
		if _, err := os.Stat(dataDir + "/" + marker); !os.IsNotExist(err) {
			t.Errorf("refused poller created Build marker %s/ (stat err=%v): lock must precede Build", marker, err)
		}
	}
}
