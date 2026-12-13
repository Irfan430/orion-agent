package tools

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/model"
)

// Outcome-honesty slice 2 fix round 1 (P1): a screenshot whose
// description never reached the (text-only) main model is an
// in-band failure — ToolResult.Failed — so the turn counts a tool
// error instead of recording outcome=ok. The old "Error"-prefix
// sniff counted the aux-failure text; the typed signal must count
// the same failure the same way whether or not send_to_user staged
// a copy for the user (the user seeing the image does not mean the
// model saw the screen).
//
// Choice, documented: Failed is set exactly when the model never
// saw the screen — aux describe failed (with or without a staged
// media_tag), or no aux route exists and only the user got the
// image (vision_route "none"). A media_error alone is NOT Failed
// when the model did see the image (main route) or its description
// (aux route): staging is the partial leg, the capture the model
// asked for succeeded.

func failingAux() AuxVisionDeps {
	return AuxVisionDeps{Provider: "deepseek", Model: "deepseek-flash",
		Describe: func(ctx context.Context, img []byte, mime, prompt string) (string, model.Usage, error) {
			return "", model.Usage{TotalTokens: 50}, errors.New("402 insufficient balance")
		}}
}

func TestScreenshotAuxFailureIsTypedFailed(t *testing.T) {
	env := newFakeScreenshotEnv(t)
	env.tool.aux = failingAux()
	ctx := WithVisionInfo(context.Background(), "or-free", "or-free")
	res, err := env.tool.ExecuteResult(ctx, json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("err = %v, want in-band result carrying usage", err)
	}
	if !res.Failed {
		t.Errorf("Failed = false, want true (aux failed, model never saw the screen): %q", res.Text)
	}
	if !strings.Contains(res.Text, "402") {
		t.Errorf("text = %q, want the aux failure named", res.Text)
	}
}

func TestScreenshotAuxFailureWithMediaTagIsTypedFailed(t *testing.T) {
	env := newFakeScreenshotEnv(t)
	env.tool.aux = failingAux()
	ctx := WithVisionInfo(context.Background(), "or-free", "or-free")
	res, err := env.tool.ExecuteResult(ctx, json.RawMessage(`{"send_to_user":true}`))
	if err != nil {
		t.Fatalf("err = %v, want summary JSON", err)
	}
	s := parseSummary(t, res)
	if s.MediaTag == "" || s.DescriptionError == "" {
		t.Fatalf("summary = %+v, want media_tag staged and description_error noted", s)
	}
	if !res.Failed {
		t.Errorf("Failed = false, want true (same aux failure must not count differently because send_to_user staged a copy)")
	}
}

func TestScreenshotNoAuxRouteWithMediaTagIsTypedFailed(t *testing.T) {
	env := newFakeScreenshotEnv(t)
	// No aux configured; blind main model; user still gets the image.
	ctx := WithVisionInfo(context.Background(), "or-free", "or-free")
	res, err := env.tool.ExecuteResult(ctx, json.RawMessage(`{"send_to_user":true}`))
	if err != nil {
		t.Fatalf("err = %v, want summary JSON", err)
	}
	s := parseSummary(t, res)
	if s.VisionRoute != "none" || s.MediaTag == "" {
		t.Fatalf("summary = %+v, want vision_route none with media_tag", s)
	}
	if !res.Failed {
		t.Errorf("Failed = false, want true (model never saw the screen; only the user did)")
	}
}

// Guard: media_error alone (staging refused) with the main model
// seeing the image is a partial success, not a tool failure.
func TestScreenshotMediaErrorMainRouteNotFailed(t *testing.T) {
	env := newFakeScreenshotEnv(t)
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
	res := env.call(t, `{"send_to_user":true}`)
	s := parseSummary(t, res)
	if s.MediaError == "" || len(res.Images) != 1 {
		t.Fatalf("summary = %+v images=%d, want media_error with the capture returned", s, len(res.Images))
	}
	if res.Failed {
		t.Errorf("Failed = true, want false (model saw the image; only staging failed)")
	}
}

// Guard: aux success is not Failed.
func TestScreenshotAuxSuccessNotFailed(t *testing.T) {
	env := newFakeScreenshotEnv(t)
	calls := 0
	env.tool.aux = fakeAux(&calls)
	ctx := WithVisionInfo(context.Background(), "or-free", "or-free")
	res, err := env.tool.ExecuteResult(ctx, json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.Failed {
		t.Errorf("Failed = true, want false on aux success")
	}
}
