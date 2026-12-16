package tools

// Bare standard-folder launch (CLI proof case "Downloads
// verified"): the model may pass target="Downloads" with
// kind=auto. That must resolve to ~/Downloads and verify via
// the folder handler, not wander the app chain burning steps.
// Innocent: a bare app name with no same-named home directory
// still resolves as an app.

import (
	"os"
	"strings"
	"testing"
)

func TestLaunchBareDownloadsFolderVerifies(t *testing.T) {
	lt := folderTool()
	baseGetenv := lt.getenv
	lt.getenv = func(k string) string {
		if k == "HOME" {
			return "/home/owner"
		}
		return baseGetenv(k)
	}
	lt.stat = func(p string) (os.FileInfo, error) {
		if p == "/home/owner/Downloads" {
			return fakeDirInfo{}, nil
		}
		return nil, os.ErrNotExist
	}
	var gotCmd string
	var gotArgs []string
	lt.start = func(cmd string, args []string, _ []string) (int, error) {
		gotCmd, gotArgs = cmd, append([]string{}, args...)
		return 65001, nil
	}
	lt.procScan = appears(65002, "/usr/bin/nautilus --new-window /home/owner/Downloads")
	msg := launchExec(t, lt, "Downloads", "auto")
	if gotCmd != "/usr/bin/nautilus" || strings.Join(gotArgs, " ") != "--new-window /home/owner/Downloads" {
		t.Fatalf("started %q %q, want nautilus handler with /home/owner/Downloads", gotCmd, gotArgs)
	}
	wantContains(t, msg, "launched", "verification: process", "nautilus")
}

func TestLaunchBareAppNameStillApp(t *testing.T) {
	lt := folderTool()
	baseGetenv := lt.getenv
	lt.getenv = func(k string) string {
		if k == "HOME" {
			return "/home/owner"
		}
		return baseGetenv(k)
	}
	lt.stat = func(string) (os.FileInfo, error) { return nil, os.ErrNotExist }
	if got := lt.detectKind("firefox"); got != "app" {
		t.Fatalf("detectKind(firefox) = %q, want app (no ~/firefox directory)", got)
	}
	if got := lt.detectKind("NoSuchFolderXYZ"); got != "app" {
		t.Fatalf("detectKind(NoSuchFolderXYZ) = %q, want app", got)
	}
	// Traversal-shaped bare names never resolve into home.
	if got := lt.detectKind(".."); got == "file" {
		t.Fatalf("detectKind(..) = file, want not-file")
	}
}
