package tools

// CLI Downloads verify loop, round 174 (main 6295dab still
// burned 79,063 tokens): (1) Files already running + a new
// window titled exactly "Downloads" never bound, because the
// generic folder token required a handler word in the title
// that GNOME Files never puts there; (2) when the display had
// to be recovered for launch, the unverified claim limit still
// sent the model to screenshot/ground, which read Orion's own
// unrecovered env and hard-fail — the loop the session-env fix
// was meant to close.

import (
	"strings"
	"testing"
)

func alreadyRunningFiles(lt *launchTool) {
	lt.start = func(string, []string, []string) (int, error) { return 66001, nil }
	lt.procScan = func() []launchProc {
		return []launchProc{{PID: 66002, Cmd: "/usr/bin/nautilus /home/owner"}}
	}
}

func TestLaunchFolderExactTitleBindsWhenHandlerAlreadyRunning(t *testing.T) {
	lt := folderTool()
	alreadyRunningFiles(lt)
	scans := 0
	lt.windowScan = func() ([]string, bool) {
		scans++
		if scans == 1 {
			return []string{"Home"}, true // baseline
		}
		return []string{"Home", "Downloads"}, true
	}
	msg := launchExec(t, lt, "/home/owner/Downloads", "file")
	wantContains(t, msg, "launched", `window: verified "Downloads"`, "you may say that window is open")
}

func TestLaunchFolderNonExactTitleStillDoesNotBind(t *testing.T) {
	lt := folderTool()
	alreadyRunningFiles(lt)
	scans := 0
	lt.windowScan = func() ([]string, bool) {
		scans++
		if scans == 1 {
			return []string{"Home"}, true
		}
		return []string{"Home", "Downloads - Mozilla Firefox"}, true
	}
	msg := launchExec(t, lt, "/home/owner/Downloads", "file")
	wantContains(t, msg, "verification: unverified", "not bound")
	if strings.Contains(msg, "window: verified") {
		t.Errorf("non-exact generic title must not bind: %q", msg)
	}
}

func TestLaunchRecoveredDisplayUnverifiedIsTerminal(t *testing.T) {
	lt := folderTool()
	alreadyRunningFiles(lt)
	lt.sessionEnv = func() launchSessionState {
		return launchSessionState{display: true, recovered: []string{"DISPLAY", "DBUS_SESSION_BUS_ADDRESS"}}
	}
	// windowScan default: unavailable (wmctrl absent / Wayland).
	msg := launchExec(t, lt, "/home/owner/Downloads", "file")
	wantContains(t, msg, "verification: unverified", "do NOT claim it opened",
		"do not check with screenshot", "tell the user")
	for _, banned := range []string{"check once with screenshot", "verify with screenshot or ground first"} {
		if strings.Contains(msg, banned) {
			t.Errorf("recovered-display report must not direct the model to %q: %q", banned, msg)
		}
	}
}

func TestLaunchOwnDisplayUnverifiedStillChecksOnce(t *testing.T) {
	// Innocent case: display in Orion's own env — screenshot /
	// ground can work, so the check-once direction stays.
	lt := folderTool()
	alreadyRunningFiles(lt)
	msg := launchExec(t, lt, "/home/owner/Downloads", "file")
	wantContains(t, msg, "verification: unverified", "check once with screenshot or ground first")
}
