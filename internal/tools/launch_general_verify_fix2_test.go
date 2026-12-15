package tools

// Fix round 2 (re-review @ 4dcff84): short/generic host labels
// dropped the host requirement entirely, so a browser token
// alone bound any new browser window; delegate helpers as a
// handler/desktop Exec self-verified on their own pid; and
// flatpak value options were incomplete, so an option value
// was mistaken for the app id.

import (
	"os"
	"strings"
	"testing"
)

// urlWindowTool: Chrome handler already running, a new window
// with the given title appears after the start.
func urlWindowTool(title string) (*launchTool, *int) {
	lt := launchTestTool()
	handlerDesktop(lt, "/fx/xdg/applications", "google-chrome",
		"[Desktop Entry]\nType=Application\nName=Google Chrome\nExec=/usr/bin/google-chrome-stable %U\n")
	lt.runQuery = queryReturns("xdg-settings", "google-chrome.desktop\n")
	lt.lookPath = func(name string) (string, error) { return "/usr/bin/" + name, nil }
	started := false
	starts := new(int)
	lt.start = func(string, []string, []string) (int, error) { started = true; *starts++; return 75001, nil }
	lt.pidAlive = func(int) bool { return false }
	lt.procScan = func() []launchProc { return []launchProc{{PID: 75002, Cmd: "/opt/google/chrome/chrome"}} }
	lt.windowScan = func() ([]string, bool) {
		if !started {
			return []string{"Terminal"}, true
		}
		return []string{"Terminal", title}, true
	}
	return lt, starts
}

// P2-1: a URL launch always requires the host label in the
// title — short (bbc, x) and generic (mail, news) labels are
// still required, and a label that is part of the browser name
// (chrome.com, google.com) is not satisfied by the browser
// token alone. "New Tab - Google Chrome" binds none of them.
func TestLaunchURLHostRequiredShortGenericAndBrowserName(t *testing.T) {
	for _, raw := range []string{
		"https://www.bbc.com/news", "https://mail.com/", "https://x.com/",
		"https://news.com/", "https://chrome.com/", "https://google.com/",
	} {
		lt, starts := urlWindowTool("New Tab - Google Chrome")
		msg := launchExec(t, lt, raw, "url")
		if *starts != 1 {
			t.Errorf("%s: started %d candidates, want 1: %q", raw, *starts, msg)
		}
		if strings.Contains(msg, "window: verified") {
			t.Errorf("%s: output %q falsely verifies a New Tab window", raw, msg)
		}
		wantContains(t, msg, "verification: unverified", "not bound")
	}
}

// P2-1 positive: the real page title carrying the host label
// as its own word, beside the browser name, still binds —
// including a one-letter host and a host repeated outside the
// browser-name phrase.
func TestLaunchURLHostTitleStillBinds(t *testing.T) {
	for _, c := range []struct{ raw, title string }{
		{"https://www.bbc.com/news", "BBC News - Google Chrome"},
		{"https://x.com/", "X - Google Chrome"},
		{"https://mail.com/", "Mail - Google Chrome"},
		{"https://chrome.com/", "Chrome Web Store - Google Chrome"},
	} {
		lt, starts := urlWindowTool(c.title)
		msg := launchExec(t, lt, c.raw, "url")
		if *starts != 1 {
			t.Errorf("%s: started %d candidates, want 1: %q", c.raw, *starts, msg)
		}
		wantContains(t, msg, "launched", `window: verified "`+c.title+`"`)
	}
}

// P2-2: a delegate/helper as the default handler's Exec
// (gtk-launch, xdg-open, gio open, exo-open, x-www-browser,
// sensible-browser) is a hand-off: its sustained pid is zero
// evidence. Browser already running → one honest unverified
// launch, never a fake process verification, never a retry.
func TestLaunchDelegateHandlerExecPidNotEvidence(t *testing.T) {
	for _, execLine := range []string{
		"/usr/bin/gtk-launch org.mozilla.firefox",
		"/usr/bin/xdg-open %U",
		"/usr/bin/gio open %U",
		"/usr/bin/exo-open %U",
		"/usr/bin/x-www-browser %U",
		"/usr/bin/sensible-browser %U",
	} {
		lt, starts := urlHandlerTool(execLine, "/opt/google/chrome/chrome")
		lt.pidAlive = func(int) bool { return true } // delegate pid stays alive
		msg := launchExec(t, lt, "https://example.com/", "url")
		if *starts != 1 {
			t.Errorf("Exec %q: started %d candidates, want exactly 1: %q", execLine, *starts, msg)
		}
		if strings.Contains(msg, "verification: process") {
			t.Errorf("Exec %q: output %q fake-verifies on the delegate pid", execLine, msg)
		}
		wantContains(t, msg, "started", "verification: unverified", "do NOT claim it opened")
	}
}

// P2-2 positive: a delegate handler that hands off to a real
// new browser process verifies on that process, once.
func TestLaunchDelegateHandlerVerifiesViaNewBrowser(t *testing.T) {
	lt, starts := urlHandlerTool("/usr/bin/xdg-open %U", "/usr/bin/xdg-open https://example.com/")
	// No browser in the baseline; chrome appears after start.
	lt.procScan = appears(76002, "/opt/google/chrome/chrome https://example.com/")
	msg := launchExec(t, lt, "https://example.com/", "url")
	if *starts != 1 {
		t.Fatalf("started %d candidates, want exactly 1: %q", *starts, msg)
	}
	wantContains(t, msg, "launched", "verification: process", "chrome")
}

// P2-2: a delegate Exec in an app desktop entry likewise
// cannot verify on its own pid; the real app already running
// is one honest unverified launch.
func TestLaunchDelegateDesktopEntryPidNotEvidence(t *testing.T) {
	lt := launchTestTool()
	desktop := []byte("[Desktop Entry]\nType=Application\nName=Firefox\nExec=/usr/bin/gtk-launch org.mozilla.firefox\n")
	lt.readDir = func(dir string) ([]os.DirEntry, error) {
		if dir == "/fx/xdg/applications" {
			return []os.DirEntry{fakeDirEntry{"firefox.desktop"}}, nil
		}
		return nil, os.ErrNotExist
	}
	lt.readFile = func(path string) ([]byte, error) {
		if path == "/fx/xdg/applications/firefox.desktop" {
			return desktop, nil
		}
		return nil, os.ErrNotExist
	}
	lt.lookPath = func(name string) (string, error) { return "/usr/bin/" + name, nil }
	starts := 0
	lt.start = func(string, []string, []string) (int, error) { starts++; return 77000 + starts, nil }
	lt.pidAlive = func(int) bool { return true }
	lt.procScan = func() []launchProc { return []launchProc{{PID: 77002, Cmd: "/usr/lib/firefox/firefox"}} }
	msg := launchExec(t, lt, "firefox", "app")
	if starts != 1 {
		t.Fatalf("started %d candidates, want exactly 1: %q", starts, msg)
	}
	if strings.Contains(msg, "verification: process") {
		t.Errorf("output %q fake-verifies on the gtk-launch delegate pid", msg)
	}
	wantContains(t, msg, "started", "verification: unverified")
}

// P2-3: flatpak run value options --allow/--disallow/
// --allow-if/--persist/--unset-env/--env-fd (separate value
// form) must not have their value mistaken for the app id;
// an unknown long option without "=" makes the expect unknown
// (nil), so an already-running browser is one honest
// unverified launch — never "died" and a multi-launch chain.
func TestLaunchFlatpakValueAndUnknownOptionsNoDouble(t *testing.T) {
	for _, execLine := range []string{
		"/usr/bin/flatpak run --allow bluetooth com.brave.Browser %U",
		"/usr/bin/flatpak run --disallow devel com.brave.Browser %U",
		"/usr/bin/flatpak run --allow-if has-input-device com.brave.Browser %U",
		"/usr/bin/flatpak run --persist .brave com.brave.Browser %U",
		"/usr/bin/flatpak run --unset-env FOO com.brave.Browser %U",
		"/usr/bin/flatpak run --env-fd 3 com.brave.Browser %U",
		"/usr/bin/flatpak run --frobnicate wibble com.brave.Browser %U",
		"/usr/bin/flatpak run --user --system com.brave.Browser %U",
	} {
		lt, starts := urlHandlerTool(execLine, "/app/brave/brave --type=browser")
		msg := launchExec(t, lt, "https://example.com/", "url")
		if *starts != 1 {
			t.Errorf("Exec %q: started %d candidates, want exactly 1 (no multi-launch): %q", execLine, *starts, msg)
		}
		if !strings.Contains(msg, "verification: unverified") {
			t.Errorf("Exec %q: output %q, want honest unverified (already running)", execLine, msg)
		}
	}
}

// P3: zen/thorium/librewolf are real browsers — as a handler
// Exec and already running, one honest unverified launch.
func TestLaunchZenThoriumLibrewolfAlreadyRunningNoDouble(t *testing.T) {
	for _, c := range []struct{ execLine, baseline string }{
		{"/usr/bin/zen-browser %U", "/opt/zen/zen"},
		{"/usr/bin/thorium-browser %U", "/opt/thorium/thorium"},
		{"/usr/bin/librewolf %U", "/usr/lib/librewolf/librewolf"},
	} {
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

// P3: `env -C <dir> <prog>` and `snap run --gdbserver <app>`
// still derive the real program's expect token.
func TestLaunchEnvChdirAndSnapGdbserverExpect(t *testing.T) {
	for _, c := range []struct{ execLine, baseline string }{
		{"/usr/bin/env -C /tmp FOO=1 /usr/bin/firefox %U", "/usr/lib/firefox/firefox"},
		{"/usr/bin/env --chdir=/tmp /usr/bin/firefox %U", "/usr/lib/firefox/firefox"},
		{"/usr/bin/snap run --gdbserver firefox %U", "/snap/firefox/1234/usr/lib/firefox/firefox"},
	} {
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
