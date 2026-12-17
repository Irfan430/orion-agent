package messaging

// MEDIA hole (Vega P1-1, round 212): MEDIA reach must equal
// file-tool reach per access mode. Default: full 14-entry tier-1
// denylist + confinement to file-tool roots (or explicit
// media_allow_dirs). Full: main user — anywhere, tier-1 enters;
// MEDIA absolute extras (/etc, /proc, /sys, /dev, credential
// basenames) stay denied in both modes.

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/accessmode"
	"github.com/irfan/orion/internal/config"
)

// tier1Files creates one file inside every tier-1 entry under home
// and returns their paths.
func tier1Files(t *testing.T, home string) []string {
	t.Helper()
	rels := []string{
		".orion/config.json",
		".ssh/authorized_keys",
		".gnupg/pubring.kbx",
		".aws/config",
		".kube/config",
		".docker/config.json",
		".azure/accessTokens.json",
		".orion-keys/key.json",
		".config/gcloud/credentials.db",
		".config/gh/hosts.yml",
		".netrc",
		".npmrc",
		".pypirc",
		".git-credentials",
	}
	out := make([]string, 0, len(rels))
	for _, rel := range rels {
		p := filepath.Join(home, filepath.FromSlash(rel))
		out = append(out, writeMediaFile(t, filepath.Dir(p), filepath.Base(p), "secret"))
	}
	return out
}

func TestValidateMediaPathTier1DeniedDefault(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, p := range tier1Files(t, home) {
		if _, _, reason := validateMediaPathMode(p, nil, 50<<20, accessmode.Default); reason != "that path is never sendable" {
			t.Errorf("default validateMediaPathMode(%s): reason=%q, want denylist refusal", p, reason)
		}
		// Zero mode is default (fail-closed), same refusal.
		if _, _, reason := validateMediaPath(p, nil, 50<<20); reason != "that path is never sendable" {
			t.Errorf("zero-mode validateMediaPath(%s): reason=%q, want denylist refusal", p, reason)
		}
	}
	// Home-scoped matching: siblings of tier-1 entries stay allowed
	// (home is under the temp root in this test).
	for _, rel := range []string{".config/other-app/settings.json", ".aws-backup/config", "workspace/.netrc", "Downloads/song.mp3"} {
		p := filepath.Join(home, filepath.FromSlash(rel))
		writeMediaFile(t, filepath.Dir(p), filepath.Base(p), "ok")
		if _, _, reason := validateMediaPathMode(p, nil, 50<<20, accessmode.Default); reason != "" {
			t.Errorf("default validateMediaPathMode(%s): reason=%q, want sendable", p, reason)
		}
	}
	// Symlink inside an allowed dir pointing at a tier-1 file:
	// resolved-path check must catch it in default mode.
	link := filepath.Join(home, "Downloads", "kube.txt")
	if err := os.Symlink(filepath.Join(home, ".kube", "config"), link); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	if _, _, reason := validateMediaPathMode(link, nil, 50<<20, accessmode.Default); reason != "that path is never sendable" {
		t.Errorf("default symlink to ~/.kube/config: reason=%q, want denylist refusal", reason)
	}
}

func TestValidateMediaPathFullModeMainUser(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	// Full mode: tier-1 enters, same as file tools. (.aws/credentials
	// style names stay blocked by the basename rule — see below.)
	for _, p := range tier1Files(t, home) {
		if strings.Contains(filepath.Base(p), "credentials") {
			continue
		}
		if resolved, _, reason := validateMediaPathMode(p, nil, 50<<20, accessmode.Full); reason != "" || resolved == "" {
			t.Errorf("full validateMediaPathMode(%s): resolved=%q reason=%q, want sendable", p, resolved, reason)
		}
	}
	// Absolute extras stay denied even in full mode.
	allow := t.TempDir()
	env := writeMediaFile(t, allow, "app.env", "SECRET=x")
	for _, p := range []string{"/etc/hostname", "/proc/self/environ", env} {
		if _, err := os.Stat(p); err != nil {
			continue
		}
		if _, _, reason := validateMediaPathMode(p, nil, 50<<20, accessmode.Full); reason != "that path is never sendable" {
			t.Errorf("full validateMediaPathMode(%s): reason=%q, want absolute denylist refusal", p, reason)
		}
	}
	// Explicit media_allow_dirs remains binding in full mode.
	outside := writeMediaFile(t, t.TempDir(), "b.csv", "x")
	if _, _, reason := validateMediaPathMode(outside, []string{allow}, 50<<20, accessmode.Full); !strings.Contains(reason, "outside the media allowlist") {
		t.Errorf("full outside explicit allowlist: reason=%q, want allowlist refusal", reason)
	}
}

func TestValidateMediaPathDefaultConfinement(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	root := t.TempDir()
	inside := writeMediaFile(t, root, "a.csv", "x")
	outside := writeMediaFile(t, t.TempDir(), "b.csv", "x")
	roots := []string{root}
	if _, _, reason := validateMediaPathRoots(inside, nil, roots, 50<<20, accessmode.Default); reason != "" {
		t.Errorf("default inside roots: reason=%q, want sendable", reason)
	}
	_, _, reason := validateMediaPathRoots(outside, nil, roots, 50<<20, accessmode.Default)
	if !strings.Contains(reason, "full access") || !strings.Contains(reason, "media_allow_dirs") {
		t.Errorf("default outside roots: reason=%q, want plain full-access/media_allow_dirs fallback", reason)
	}
	// Full mode lifts confinement (anywhere).
	if _, _, reason := validateMediaPathRoots(outside, nil, roots, 50<<20, accessmode.Full); reason != "" {
		t.Errorf("full outside roots: reason=%q, want sendable", reason)
	}
	// Explicit allowlist widens default beyond roots, exactly to
	// those dirs.
	extra := t.TempDir()
	extraFile := writeMediaFile(t, extra, "c.csv", "x")
	if _, _, reason := validateMediaPathRoots(extraFile, []string{extra}, roots, 50<<20, accessmode.Default); reason != "" {
		t.Errorf("default inside explicit allowlist: reason=%q, want sendable", reason)
	}
	if _, _, reason := validateMediaPathRoots(inside, []string{extra}, roots, 50<<20, accessmode.Default); !strings.Contains(reason, "outside the media allowlist") {
		t.Errorf("default explicit allowlist replaces roots: reason=%q, want allowlist refusal", reason)
	}
}

func TestDeliverMediaTier1DefaultRefusedFullSent(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	kube := writeMediaFile(t, filepath.Join(home, ".kube"), "config", "kube-secret")
	song := writeMediaFile(t, filepath.Join(home, "Downloads"), "Akash.mp3", "fake-audio")
	reply := "Done.\nMEDIA:" + kube + "\nMEDIA:" + song + "\n"

	// Default gateway: kube refused visibly, song sent.
	fake := &mediaFake{}
	srv := httptest.NewServer(fake)
	defer srv.Close()
	g, err := NewTelegramGateway(testToken, WithBaseURL(srv.URL),
		WithMediaDelivery(config.DefaultMediaDeliveryConfig(), accessmode.Default))
	if err != nil {
		t.Fatalf("NewTelegramGateway default: %v", err)
	}
	_, report, _ := g.deliverMedia(context.Background(), 77, reply)
	calls, _ := fake.snapshot()
	if len(calls) != 1 || calls[0].filename != "Akash.mp3" {
		t.Fatalf("default server calls = %+v, want only Akash.mp3", calls)
	}
	if !strings.Contains(report, "that path is never sendable") {
		t.Errorf("default report = %q, want tier-1 refusal", report)
	}

	// Full gateway: main user, both sent (upload fd re-check must
	// agree with validation).
	fake2 := &mediaFake{}
	srv2 := httptest.NewServer(fake2)
	defer srv2.Close()
	g2, err := NewTelegramGateway(testToken, WithBaseURL(srv2.URL),
		WithMediaDelivery(config.DefaultMediaDeliveryConfig(), accessmode.Full))
	if err != nil {
		t.Fatalf("NewTelegramGateway full: %v", err)
	}
	_, report2, _ := g2.deliverMedia(context.Background(), 77, reply)
	calls2, _ := fake2.snapshot()
	if len(calls2) != 2 {
		t.Fatalf("full server calls = %+v, want 2 (kube config + song); report=%q", calls2, report2)
	}
}
