package tools

// Session-env verify (round 171 slice A): a CLI run outside the
// graphical session (SSH/systemd/nohup) has no DISPLAY /
// WAYLAND_DISPLAY / DBUS_SESSION_BUS_ADDRESS / XDG_RUNTIME_DIR,
// so the launched handler and the wmctrl window scan both fail
// and the claim limit sends the model to screenshot/ground,
// which hard-fail on the same missing env — the 66996-token
// Downloads loop. Launch must recover the session env from the
// user's runtime dir, or fail fast in one terminal message.

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func fakeSessionProbe() launchSessionProbe {
	sockets := map[string]bool{
		"/run/user/1000/bus":       true,
		"/run/user/1000/wayland-0": true,
		"/tmp/.X11-unix/X0":        true,
	}
	files := map[string]bool{"/run/user/1000/xauth_abc": true}
	return launchSessionProbe{
		uid:  1000,
		home: "/home/owner",
		stat: func(p string) (os.FileMode, bool) {
			if sockets[p] {
				return os.ModeSocket, true
			}
			if files[p] {
				return 0o600, true
			}
			if p == "/run/user/1000" {
				return os.ModeDir, true
			}
			return 0, false
		},
		readDir: func(p string) []string {
			if p == "/run/user/1000" {
				return []string{"bus", "wayland-0", "xauth_abc"}
			}
			if p == "/tmp/.X11-unix" {
				return []string{"X0"}
			}
			return nil
		},
	}
}

func envMap(env []string) map[string]string {
	m := map[string]string{}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		m[k] = v
	}
	return m
}

func TestFillSessionEnvRecoversFromRuntimeDir(t *testing.T) {
	env, recovered := fillSessionEnv([]string{"HOME=/home/owner", "PATH=/usr/bin"}, fakeSessionProbe())
	m := envMap(env)
	want := map[string]string{
		"XDG_RUNTIME_DIR":          "/run/user/1000",
		"DBUS_SESSION_BUS_ADDRESS": "unix:path=/run/user/1000/bus",
		"WAYLAND_DISPLAY":          "wayland-0",
		"DISPLAY":                  ":0",
		"XAUTHORITY":               "/run/user/1000/xauth_abc",
	}
	for k, v := range want {
		if m[k] != v {
			t.Errorf("%s = %q, want %q (env %v)", k, m[k], v, env)
		}
	}
	if len(recovered) != len(want) {
		t.Errorf("recovered = %v, want %d vars", recovered, len(want))
	}
}

func TestFillSessionEnvNeverOverridesOrInvents(t *testing.T) {
	// Present vars win; absent sockets invent nothing.
	env, recovered := fillSessionEnv(
		[]string{"DISPLAY=:9", "DBUS_SESSION_BUS_ADDRESS=unix:path=/custom/bus"},
		launchSessionProbe{uid: 1000, home: "/home/owner",
			stat:    func(string) (os.FileMode, bool) { return 0, false },
			readDir: func(string) []string { return nil }})
	m := envMap(env)
	if m["DISPLAY"] != ":9" || m["DBUS_SESSION_BUS_ADDRESS"] != "unix:path=/custom/bus" {
		t.Errorf("present vars overridden: %v", env)
	}
	if _, ok := m["WAYLAND_DISPLAY"]; ok {
		t.Errorf("invented WAYLAND_DISPLAY with no socket: %v", env)
	}
	if len(recovered) != 0 {
		t.Errorf("recovered = %v, want none", recovered)
	}
}

func TestLaunchNoSessionEnvFailsFastNoVerifyLoop(t *testing.T) {
	lt := folderTool()
	lt.sessionEnv = func() launchSessionState { return launchSessionState{} }
	starts := 0
	lt.start = func(string, []string, []string) (int, error) { starts++; return 1, nil }
	args, _ := json.Marshal(map[string]any{"target": "/home/owner/Downloads", "kind": "file", "wait_ms": 250})
	_, err := lt.Execute(context.Background(), args)
	if err == nil {
		t.Fatal("launch with no graphical session env must fail fast, got success")
	}
	if starts != 0 {
		t.Errorf("started %d candidates despite no session env", starts)
	}
	for _, want := range []string{"no graphical session", "DISPLAY", "do not"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q missing %q", err, want)
		}
	}
}

func TestLaunchRecoveredSessionEnvNamedInReport(t *testing.T) {
	lt := folderTool()
	lt.sessionEnv = func() launchSessionState {
		return launchSessionState{display: true, recovered: []string{"DISPLAY", "DBUS_SESSION_BUS_ADDRESS"}}
	}
	lt.start = func(string, []string, []string) (int, error) { return 65011, nil }
	lt.procScan = appears(65012, "/usr/bin/nautilus --new-window /home/owner/Downloads")
	msg := launchExec(t, lt, "/home/owner/Downloads", "file")
	wantContains(t, msg, "launched", "session env recovered", "DISPLAY")
}
