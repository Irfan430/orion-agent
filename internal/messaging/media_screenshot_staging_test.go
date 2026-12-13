// M-J1 / F-A24-4 contract pin: the screenshot staging dir
// (~/Pictures/orion-screenshots) is MEDIA-sendable, while the
// screenshot home (~/.orion/screenshots) stays denylisted. The
// staging design must never be "fixed" by opening the denylist.
package messaging

import (
	"path/filepath"
	"testing"
)

func TestMediaScreenshotStagingSendableOrionHomeDenied(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	staged := writeMediaFile(t, filepath.Join(home, "Pictures", "orion-screenshots"), "screenshot-1.jpg", "jpeg")
	if resolved, _, reason := validateMediaPath(staged, nil, 50<<20); reason != "" || resolved == "" {
		t.Errorf("staged screenshot: resolved=%q reason=%q, want sendable", resolved, reason)
	}
	homeShot := writeMediaFile(t, filepath.Join(home, ".orion", "screenshots"), "screenshot-1.jpg", "jpeg")
	if _, _, reason := validateMediaPath(homeShot, nil, 50<<20); reason != "that path is never sendable" {
		t.Errorf("~/.orion screenshot: reason=%q, want denylist refusal", reason)
	}
}
