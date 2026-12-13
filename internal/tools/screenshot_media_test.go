// M-J1 / F-A24-4: screenshot MEDIA staging. The finished
// screenshot lives in ~/.orion/screenshots, which the MEDIA
// denylist refuses absolutely — the owner could never be sent
// the agent's screenshot. send_to_user:true stages the
// already-sensitive-checked image into a MEDIA-sendable dir
// (~/Pictures/orion-screenshots, 0700/0600, TTL-pruned) and
// returns the MEDIA: tag to relay. The denylist is untouched.
package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestScreenshotSendToUserStagesMediaFile(t *testing.T) {
	env := newFakeScreenshotEnv(t)
	res := env.call(t, `{"send_to_user":true}`)
	s := parseSummary(t, res)
	wantDir := filepath.Join(env.home, "Pictures", "orion-screenshots")
	if filepath.Dir(s.MediaFile) != wantDir {
		t.Fatalf("media_file = %q, want under %q", s.MediaFile, wantDir)
	}
	if strings.Contains(s.MediaFile, ".orion") {
		t.Errorf("media_file %q is under the MEDIA-denylisted .orion tree", s.MediaFile)
	}
	if s.MediaTag != "MEDIA:"+s.MediaFile {
		t.Errorf("media_tag = %q, want MEDIA:%s", s.MediaTag, s.MediaFile)
	}
	info, err := os.Stat(s.MediaFile)
	if err != nil {
		t.Fatalf("staged file: %v", err)
	}
	if info.Mode().Perm() != 0600 {
		t.Errorf("staged file mode = %o, want 0600", info.Mode().Perm())
	}
	dirInfo, err := os.Stat(wantDir)
	if err != nil {
		t.Fatalf("staging dir: %v", err)
	}
	if dirInfo.Mode().Perm() != 0700 {
		t.Errorf("staging dir mode = %o, want 0700", dirInfo.Mode().Perm())
	}
	data, err := os.ReadFile(s.MediaFile)
	if err != nil {
		t.Fatalf("read staged: %v", err)
	}
	if len(data) == 0 || len(data) != len(res.Images[0].Data) {
		t.Errorf("staged bytes = %d, want the captured image (%d)", len(data), len(res.Images[0].Data))
	}
	if len(data) > MaxImageBytes {
		t.Errorf("staged size %d over MaxImageBytes %d", len(data), MaxImageBytes)
	}
}

func TestScreenshotNoStagingByDefault(t *testing.T) {
	env := newFakeScreenshotEnv(t)
	s := parseSummary(t, env.call(t, `{}`))
	if s.MediaFile != "" || s.MediaTag != "" {
		t.Errorf("media_file/tag = %q/%q, want empty without send_to_user", s.MediaFile, s.MediaTag)
	}
	if _, err := os.Stat(filepath.Join(env.home, "Pictures", "orion-screenshots")); !os.IsNotExist(err) {
		t.Errorf("staging dir created without send_to_user (stat err = %v)", err)
	}
}

func TestScreenshotSendToUserSensitiveRefusalStagesNothing(t *testing.T) {
	env := newFakeScreenshotEnv(t)
	env.tool.windowTitles = func(ctx context.Context) ([]string, error) {
		return []string{"KeePassXC"}, nil
	}
	if _, err := env.tool.ExecuteResult(context.Background(), json.RawMessage(`{"send_to_user":true}`)); err == nil {
		t.Fatal("sensitive window with send_to_user = nil, want denial")
	}
	if _, err := os.Stat(filepath.Join(env.home, "Pictures", "orion-screenshots")); !os.IsNotExist(err) {
		t.Errorf("staging dir created on sensitive refusal (stat err = %v)", err)
	}
}

func TestScreenshotSendToUserStagingSymlinkIntoOrionRefusedCaptureKept(t *testing.T) {
	env := newFakeScreenshotEnv(t)
	// Attacker/pre-existing symlink: staging dir points into the
	// denylisted tree. Staging must refuse, never write there.
	orionDir := filepath.Join(env.home, ".orion")
	if err := os.MkdirAll(orionDir, 0700); err != nil {
		t.Fatal(err)
	}
	pics := filepath.Join(env.home, "Pictures")
	if err := os.MkdirAll(pics, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(orionDir, filepath.Join(pics, "orion-screenshots")); err != nil {
		t.Fatal(err)
	}
	// Fix round 1 (P3): a staging failure no longer discards a
	// good capture — the summary returns with media_error noted
	// and no media_tag promised.
	res := env.call(t, `{"send_to_user":true}`)
	s := parseSummary(t, res)
	if len(res.Images) != 1 {
		t.Errorf("images = %d, want the capture returned despite staging refusal", len(res.Images))
	}
	if s.MediaTag != "" || s.MediaFile != "" {
		t.Errorf("media_file/tag = %q/%q, want empty on staging refusal", s.MediaFile, s.MediaTag)
	}
	if !strings.Contains(s.MediaError, "never sendable") {
		t.Errorf("media_error = %q, want the MEDIA-denylist explanation", s.MediaError)
	}
	entries, _ := os.ReadDir(orionDir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "screenshot-") && filepath.Ext(e.Name()) != "" {
			// The normal ~/.orion/screenshots dir is fine; a
			// staged file directly in ~/.orion is not.
			t.Errorf("staged file written into ~/.orion: %s", e.Name())
		}
	}
}

func TestScreenshotStagingPrunesExpired(t *testing.T) {
	env := newFakeScreenshotEnv(t)
	dir := filepath.Join(env.home, "Pictures", "orion-screenshots")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(dir, "screenshot-old.jpg")
	fresh := filepath.Join(dir, "screenshot-fresh.jpg")
	for _, p := range []string{old, fresh} {
		if err := os.WriteFile(p, []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	oldTime := env.clock.Add(-25 * time.Hour)
	if err := os.Chtimes(old, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	env.call(t, `{"send_to_user":true}`)
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Errorf("expired staged file kept (stat err = %v), want TTL prune", err)
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Errorf("fresh staged file pruned: %v", err)
	}
}

func TestScreenshotStagingSymlinkToNonDeniedDirRefused(t *testing.T) {
	// M-J1 fix round 1 (P3): a pre-existing staging symlink to a
	// NON-denied dir used to be followed — the TTL prune could
	// then delete the user's own screenshot-* files outside the
	// staging dir. Refuse a symlinked staging dir outright; the
	// capture itself still returns, with media_error noted.
	env := newFakeScreenshotEnv(t)
	target := filepath.Join(env.home, "elsewhere")
	if err := os.MkdirAll(target, 0755); err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(target, "screenshot-mine.jpg")
	if err := os.WriteFile(victim, []byte("mine"), 0600); err != nil {
		t.Fatal(err)
	}
	oldTime := env.clock.Add(-25 * time.Hour)
	if err := os.Chtimes(victim, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	pics := filepath.Join(env.home, "Pictures")
	if err := os.MkdirAll(pics, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(pics, "orion-screenshots")); err != nil {
		t.Fatal(err)
	}
	res := env.call(t, `{"send_to_user":true}`)
	s := parseSummary(t, res)
	if len(res.Images) != 1 {
		t.Errorf("images = %d, want the capture returned despite staging refusal", len(res.Images))
	}
	if s.MediaTag != "" || s.MediaFile != "" {
		t.Errorf("media_file/tag = %q/%q, want empty on staging refusal", s.MediaFile, s.MediaTag)
	}
	if !strings.Contains(s.MediaError, "symlink") {
		t.Errorf("media_error = %q, want the symlink refusal noted", s.MediaError)
	}
	if _, err := os.Stat(victim); err != nil {
		t.Errorf("user file outside staging pruned through symlink: %v", err)
	}
	entries, _ := os.ReadDir(target)
	if len(entries) != 1 {
		t.Errorf("target dir entries = %d, want only the user's file (nothing staged)", len(entries))
	}
}

func TestScreenshotStagingExistingDirChmod0700(t *testing.T) {
	// MkdirAll does not chmod a pre-existing dir: a 0755 staging
	// dir must be tightened to 0700 before a screen copy lands.
	env := newFakeScreenshotEnv(t)
	dir := filepath.Join(env.home, "Pictures", "orion-screenshots")
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	env.call(t, `{"send_to_user":true}`)
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0700 {
		t.Errorf("pre-existing staging dir mode = %o, want 0700 after staging", info.Mode().Perm())
	}
}

func TestScreenshotMediaAllowlistExcludingStagingReportsHonestly(t *testing.T) {
	// Fix round 1 (P3): media_tag used to promise delivery even
	// when an explicit media_allow_dirs would refuse the staging
	// dir at send time. Validate sendability before returning a
	// tag: no tag, media_error naming the fix, nothing staged.
	env := newFakeScreenshotEnv(t)
	env.tool.media = MediaDeps{
		Configured: true, Enabled: true,
		AllowDirs: []string{filepath.Join(env.home, "Downloads")},
	}
	res := env.call(t, `{"send_to_user":true}`)
	s := parseSummary(t, res)
	if len(res.Images) != 1 {
		t.Errorf("images = %d, want the capture returned", len(res.Images))
	}
	if s.MediaTag != "" || s.MediaFile != "" {
		t.Errorf("media_file/tag = %q/%q, want empty when allowlist excludes staging", s.MediaFile, s.MediaTag)
	}
	if !strings.Contains(s.MediaError, "media_allow_dirs") {
		t.Errorf("media_error = %q, want it to name media_allow_dirs", s.MediaError)
	}
	if _, err := os.Stat(filepath.Join(env.home, "Pictures", "orion-screenshots")); !os.IsNotExist(err) {
		t.Errorf("staging dir created for an unsendable tag (stat err = %v)", err)
	}
}

func TestScreenshotMediaAllowlistIncludingStagingReturnsTag(t *testing.T) {
	env := newFakeScreenshotEnv(t)
	env.tool.media = MediaDeps{
		Configured: true, Enabled: true,
		AllowDirs: []string{filepath.Join(env.home, "Pictures", "orion-screenshots")},
	}
	s := parseSummary(t, env.call(t, `{"send_to_user":true}`))
	if s.MediaTag != "MEDIA:"+s.MediaFile || s.MediaFile == "" {
		t.Errorf("media_file/tag = %q/%q, want a sendable tag", s.MediaFile, s.MediaTag)
	}
	if s.MediaError != "" {
		t.Errorf("media_error = %q, want empty", s.MediaError)
	}
}

func TestScreenshotMediaDisabledReportsHonestly(t *testing.T) {
	// MEDIA delivery disabled in config: a tag would stay as
	// visible text, so none is promised.
	env := newFakeScreenshotEnv(t)
	env.tool.media = MediaDeps{Configured: true, Enabled: false}
	s := parseSummary(t, env.call(t, `{"send_to_user":true}`))
	if s.MediaTag != "" || s.MediaFile != "" {
		t.Errorf("media_file/tag = %q/%q, want empty when MEDIA is disabled", s.MediaFile, s.MediaTag)
	}
	if !strings.Contains(s.MediaError, "disabled") {
		t.Errorf("media_error = %q, want the disabled explanation", s.MediaError)
	}
}

func TestWriteFileExclusiveRefusesPrePlantedSymlink(t *testing.T) {
	// Fix round 1 (P3): os.WriteFile follows a pre-planted
	// symlink at the target name; the exclusive write must
	// refuse and leave the symlink target untouched.
	dir := t.TempDir()
	victim := filepath.Join(dir, "victim.txt")
	if err := os.WriteFile(victim, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "screenshot-planted.jpg")
	if err := os.Symlink(victim, link); err != nil {
		t.Fatal(err)
	}
	if err := writeFileExclusive(link, []byte("screen"), 0600); err == nil {
		t.Fatal("exclusive write over pre-planted symlink = nil, want refusal")
	}
	data, err := os.ReadFile(victim)
	if err != nil || string(data) != "original" {
		t.Errorf("victim = %q (%v), want untouched", data, err)
	}
	// A fresh path writes 0600; a second write to it refuses.
	fresh := filepath.Join(dir, "screenshot-fresh.jpg")
	if err := writeFileExclusive(fresh, []byte("screen"), 0600); err != nil {
		t.Fatalf("exclusive write to fresh path: %v", err)
	}
	if info, err := os.Stat(fresh); err != nil || info.Mode().Perm() != 0600 {
		t.Errorf("fresh file mode = %v (%v), want 0600", info, err)
	}
	if err := writeFileExclusive(fresh, []byte("again"), 0600); err == nil {
		t.Error("second exclusive write = nil, want refusal")
	}
}
