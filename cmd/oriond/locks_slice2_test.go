package main

import (
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/irfan/orion/internal/messaging"
)

// Locks slice 2 (S5(ii), Atlas plan / Nova locks s1 / Orion Core):
// the instance lock is taken BEFORE app.Build, so a refused second
// oriond runs no Build side effects against the live daemon's data
// dir. Discriminator: on a config-only data dir with the lock held,
// refusal must create none of the markers Build creates (skills/
// seeding, roles/ presets).

func TestRefusedOriondCreatesNoBuildMarkers(t *testing.T) {
	scratchHome(t)
	home := os.Getenv("HOME")
	dataDir := home + "/.orion"
	cfg := `{"default_provider":"ollama","providers":{"ollama":{"name":"ollama","base_url":"http://localhost:11434","model":"llama3.1"}},"telegram_token":"123456:AAAAAAAAAAAAAAAAAAAA","telegram_allowed_chats":[42],"data_dir":"` + dataDir + `"}`
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dataDir+"/config.json", []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	held, err := acquireInstanceLock(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()

	if code := quietRun(nil); code != exitAlreadyRunning {
		t.Errorf("refused instance: exit %d, want %d (already running)", code, exitAlreadyRunning)
	}
	for _, marker := range []string{"skills", "roles"} {
		if _, err := os.Stat(dataDir + "/" + marker); !os.IsNotExist(err) {
			t.Errorf("refused instance created Build marker %s/ (stat err=%v): lock must precede Build", marker, err)
		}
	}
}

// Innocent pair: first run with a missing data dir still starts
// (the pre-Build MkdirAll(dataDir, 0700) path), polls, and stops
// cleanly on SIGTERM.
func TestFirstRunMissingDataDirStarts(t *testing.T) {
	scratchHome(t)
	home := os.Getenv("HOME")
	dataDir := home + "/fresh/nested"
	cfg := `{"default_provider":"ollama","providers":{"ollama":{"name":"ollama","base_url":"http://localhost:11434","model":"llama3.1"}},"telegram_token":"123456:AAAAAAAAAAAAAAAAAAAA","telegram_allowed_chats":[42],"data_dir":"` + dataDir + `"}`
	if err := os.MkdirAll(home+"/.orion", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(home+"/.orion/config.json", []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := fakeBotAPI(t)
	defer srv.Close()
	messaging.SetDefaultBaseURL(srv.URL)
	defer messaging.SetDefaultBaseURL("")

	codeCh, out := startDaemon(t)
	deadline := time.Now().Add(30 * time.Second)
	for !strings.Contains(out.String(), "oriond running as @TestBot") {
		select {
		case code := <-codeCh:
			t.Fatalf("first run exited early with code %d:\n%s", code, out.String())
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("first run did not start within 30s:\n%s", out.String())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if fi, err := os.Stat(dataDir); err != nil {
		t.Errorf("data dir not created: %v", err)
	} else if fi.Mode().Perm() != 0o700 {
		t.Errorf("data dir mode = %o, want 0700", fi.Mode().Perm())
	}
	if _, err := os.Stat(dataDir + "/oriond.lock"); err != nil {
		t.Errorf("instance lock not created in fresh data dir: %v", err)
	}
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatalf("SIGTERM: %v", err)
	}
	select {
	case code := <-codeCh:
		if code != 0 {
			t.Errorf("first run: SIGTERM exit code = %d, want 0", code)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("first run: daemon did not exit within 30s of SIGTERM")
	}
}
