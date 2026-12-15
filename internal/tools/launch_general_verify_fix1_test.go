package tools

// Fix round 1 (review @ 030e02e): flatpak/Brave/Vivaldi/Edge
// already-running handlers got the wrong expect token, so the
// hand-off exit read as "died" and the chain multi-launched;
// a snap-scoped gtk-launch delegate pid counted as process
// evidence; and a host label alone bound unrelated new windows.

import (
	"errors"
	"strings"
	"testing"
)

// urlHandlerTool: default-browser handler with the given Exec,
// a baseline process already running, hand-off pid exits.
func urlHandlerTool(execLine, baselineCmd string) (*launchTool, *int) {
	lt := launchTestTool()
	handlerDesktop(lt, "/fx/xdg/applications", "handler",
		"[Desktop Entry]\nType=Application\nName=Handler\nExec="+execLine+"\n")
	lt.runQuery = queryReturns("xdg-settings", "handler.desktop\n")
	lt.lookPath = func(name string) (string, error) { return "/usr/bin/" + name, nil }
	starts := new(int)
	lt.start = func(string, []string, []string) (int, error) { *starts++; return 71000 + *starts, nil }
	lt.pidAlive = func(int) bool { return false }
	lt.procScan = func() []launchProc { return []launchProc{{PID: 72002, Cmd: baselineCmd}} }
	return lt, starts
}

// P1: real flatpak desktop Exec carries options before the app
// id (--branch/--arch/--command). Expect must come from
// --command/app id, never an option token: Brave already
// running is one honest unverified launch, not 8-9 starts.
func TestLaunchFlatpakBraveAlreadyRunningNoDouble(t *testing.T) {
	lt, starts := urlHandlerTool(
		"/usr/bin/flatpak run --branch=stable --arch=x86_64 --command=brave-browser --file-forwarding com.brave.Browser @@u %U @@",
		"/app/brave/brave --type=browser")
	msg := launchExec(t, lt, "https://example.com/", "url")
	if *starts != 1 {
		t.Fatalf("started %d candidates, want exactly 1 (no multi-launch): %q", *starts, msg)
	}
	wantContains(t, msg, "started", "verification: unverified", "do NOT claim it opened")
}

// P1: wrapper binaries whose real process name differs
// (brave-browser-stable→brave, vivaldi-stable→vivaldi-bin,
// microsoft-edge-stable→msedge) and flatpak ids with no
// --command (com.microsoft.Edge→msedge, com.brave.Browser→brave)
// must recognise the already-running process.
func TestLaunchWrapperBrowsersAlreadyRunningNoDouble(t *testing.T) {
	cases := []struct{ execLine, baseline string }{
		{"/usr/bin/brave-browser-stable %U", "/opt/brave.com/brave/brave"},
		{"/usr/bin/vivaldi-stable %U", "/opt/vivaldi/vivaldi-bin"},
		{"/usr/bin/microsoft-edge-stable %U", "/opt/microsoft/msedge/msedge"},
		{"/usr/bin/flatpak run --branch=stable com.microsoft.Edge %U", "/opt/microsoft/msedge/msedge"},
		{"/usr/bin/flatpak run com.brave.Browser %U", "brave"},
		{"/usr/bin/flatpak run --command vivaldi --branch=stable com.vivaldi.Vivaldi %U", "vivaldi-bin"},
	}
	for _, c := range cases {
		lt, starts := urlHandlerTool(c.execLine, c.baseline)
		msg := launchExec(t, lt, "https://example.com/", "url")
		if *starts != 1 {
			t.Errorf("Exec %q: started %d candidates, want exactly 1: %q", c.execLine, *starts, msg)
		}
		if !strings.Contains(msg, "verification: unverified") {
			t.Errorf("Exec %q: output %q, want honest unverified (already running)", c.execLine, msg)
		}
	}
}

// P2: gtk-launch is a delegate even inside a systemd scope —
// its sustained scope pid is zero process evidence. Desktop
// entry dies, gtk-launch scope pid stays alive with no app
// process: the chain must fall through to the binary.
func TestLaunchGtkLaunchSnapDelegatePidNotEvidence(t *testing.T) {
	lt := launchTestTool()
	envSnapFirefoxDesktop(lt)
	lt.lookPath = func(name string) (string, error) {
		switch name {
		case "systemd-run", "gtk-launch", "firefox":
			return "/usr/bin/" + name, nil
		}
		return "", errors.New("not found: " + name)
	}
	starts := 0
	lt.start = func(string, []string, []string) (int, error) { starts++; return 73000 + starts, nil }
	// gtk-launch scope pid (73002) and binary pid (73003) stay
	// alive; no firefox process ever appears.
	lt.pidAlive = func(pid int) bool { return pid >= 73002 }
	lt.procScan = func() []launchProc { return nil }
	msg := launchExec(t, lt, "firefox", "app")
	if starts != 3 {
		t.Fatalf("started %d candidates, want 3 (desktop died, gtk-launch delegate, binary): %q", starts, msg)
	}
	wantContains(t, msg, "via binary", "skipped:", "gtk-launch")
	if strings.Contains(msg, "via gtk-launch") {
		t.Errorf("output %q verifies via the gtk-launch delegate pid", msg)
	}
}

// P2: a host label alone must not bind an unrelated new window
// ("Example - Text Editor", substring "Examples"); URL window
// evidence needs the host label as a whole word together with
// the browser/handler name, as real browser titles carry both.
func TestLaunchHostLabelAloneDoesNotBindWindow(t *testing.T) {
	for _, title := range []string{"Example - Text Editor", "Examples of Go - Text Editor", "New Tab - Google Chrome"} {
		lt := launchTestTool()
		handlerDesktop(lt, "/fx/xdg/applications", "google-chrome",
			"[Desktop Entry]\nType=Application\nName=Google Chrome\nExec=/usr/bin/google-chrome-stable %U\n")
		lt.runQuery = queryReturns("xdg-settings", "google-chrome.desktop\n")
		lt.lookPath = func(name string) (string, error) { return "/usr/bin/" + name, nil }
		started := false
		starts := 0
		lt.start = func(string, []string, []string) (int, error) { started = true; starts++; return 74001, nil }
		lt.pidAlive = func(int) bool { return false }
		lt.procScan = func() []launchProc { return []launchProc{{PID: 74002, Cmd: "/opt/google/chrome/chrome"}} }
		lt.windowScan = func() ([]string, bool) {
			if !started {
				return []string{"Terminal"}, true
			}
			return []string{"Terminal", title}, true
		}
		msg := launchExec(t, lt, "https://example.com/", "url")
		if starts != 1 {
			t.Errorf("title %q: started %d candidates, want 1: %q", title, starts, msg)
		}
		if strings.Contains(msg, "window: verified") {
			t.Errorf("title %q: output %q falsely verifies the window", title, msg)
		}
		wantContains(t, msg, "verification: unverified", "not bound")
	}
}
