package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/model"
)

// Token P5/P6 slice 1 (Hermes 2140): ground snapshots resent every
// step + aux vision single-route failure forcing repeated ground.

// Primary aux route returns empty content (the live deepseek-flash
// failure); the fallback route must describe instead, usage summed,
// summary naming the route that actually served.
func TestScreenshotAuxFallbackOnEmptyPrimary(t *testing.T) {
	env := newFakeScreenshotEnv(t)
	env.tool.aux = AuxVisionDeps{
		Provider: "deepseek", Model: "deepseek-flash",
		Describe: func(ctx context.Context, img []byte, mime, prompt string) (string, model.Usage, error) {
			return "", model.Usage{TotalTokens: 50}, nil // empty content, no error
		},
		Fallbacks: []AuxVisionDeps{{
			Provider: "openrouter", Model: "free-pool",
			Describe: func(ctx context.Context, img []byte, mime, prompt string) (string, model.Usage, error) {
				return "A Kate window with notes.txt open.", model.Usage{TotalTokens: 120}, nil
			},
		}},
	}
	ctx := WithVisionInfo(context.Background(), "or-free", "or-free")
	res, err := env.tool.ExecuteResult(ctx, json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("screenshot aux fallback = %v, want nil", err)
	}
	s := parseSummary(t, res)
	if !strings.Contains(s.Description, "Kate window") {
		t.Errorf("description = %q, want fallback description", s.Description)
	}
	if s.AuxProvider != "openrouter" || s.AuxModel != "free-pool" {
		t.Errorf("aux route = %s/%s, want openrouter/free-pool (serving route)", s.AuxProvider, s.AuxModel)
	}
	if res.Usage == nil || res.Usage.TotalTokens != 170 {
		t.Errorf("usage = %+v, want 170 (50 primary + 120 fallback summed)", res.Usage)
	}
	if len(res.Images) != 0 {
		t.Errorf("aux result carries %d image(s), want 0", len(res.Images))
	}
}

// Every route fails: error names every route tried, usage summed.
func TestScreenshotAuxAllRoutesFailNamesAll(t *testing.T) {
	env := newFakeScreenshotEnv(t)
	fail := func(msg string, tok int) func(context.Context, []byte, string, string) (string, model.Usage, error) {
		return func(ctx context.Context, img []byte, mime, prompt string) (string, model.Usage, error) {
			return "", model.Usage{TotalTokens: tok}, errors.New(msg)
		}
	}
	env.tool.aux = AuxVisionDeps{
		Provider: "deepseek", Model: "deepseek-flash", Describe: fail("402 insufficient balance", 50),
		Fallbacks: []AuxVisionDeps{{Provider: "ollama", Model: "llava", Describe: fail("connection refused", 0)}},
	}
	ctx := WithVisionInfo(context.Background(), "or-free", "or-free")
	res, err := env.tool.ExecuteResult(ctx, json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("err = %v, want result carrying usage", err)
	}
	for _, want := range []string{"deepseek/deepseek-flash", "ollama/llava", "402", "connection refused"} {
		if !strings.Contains(res.Text, want) {
			t.Errorf("result text missing %q:\n%s", want, res.Text)
		}
	}
	if res.Usage == nil || res.Usage.TotalTokens != 50 {
		t.Errorf("usage = %+v, want 50 summed across attempts", res.Usage)
	}
}

// Aux description is capped at 3000 chars (was 8000): it is resent
// on every later step of the turn.
func TestAuxDescriptionCapped3000(t *testing.T) {
	env := newFakeScreenshotEnv(t)
	env.tool.aux = AuxVisionDeps{
		Provider: "deepseek", Model: "deepseek-flash",
		Describe: func(ctx context.Context, img []byte, mime, prompt string) (string, model.Usage, error) {
			return strings.Repeat("x", 9000), model.Usage{TotalTokens: 10}, nil
		},
	}
	ctx := WithVisionInfo(context.Background(), "or-free", "or-free")
	res, err := env.tool.ExecuteResult(ctx, json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	s := parseSummary(t, res)
	if len([]rune(s.Description)) > 3000+len("\n[description truncated]") {
		t.Errorf("description %d runes, want <= 3000 + truncation marker", len([]rune(s.Description)))
	}
	if !strings.Contains(s.Description, "[description truncated]") {
		t.Errorf("description missing truncation marker")
	}
}

// Dense ground tree: rendered summary JSON (no aux description)
// stays within the 4096-byte cap even at max_elements=200, with
// truncated disclosed and total_matched intact.
func TestGroundSummaryByteCap(t *testing.T) {
	resetGroundSnapshots()
	env := newFakeGroundEnv(t)
	var els []string
	for i := 0; i < 200; i++ {
		els = append(els, fmt.Sprintf(
			`{"role": "button", "name": "Element number %d with a fairly long label", "x": %d, "y": %d, "w": 120, "h": 30, "win": 0}`,
			i, (i%10)*150, (i/10)*45))
	}
	env.helper = `{"windows": [{"title": "Dense — Firefox", "app": "Firefox", "role": "frame", "focused": true, "x": 0, "y": 0, "w": 1920, "h": 1080, "nodes": 500}], "elements": [` +
		strings.Join(els, ",") + `], "focused_window": {"title": "Dense — Firefox", "app": "Firefox"}, "walked_nodes": 500}`
	res := env.call(t, `{"max_elements": 200}`)
	if len(res.Text) > groundSummaryMaxBytes {
		t.Errorf("ground summary %d bytes, want <= %d", len(res.Text), groundSummaryMaxBytes)
	}
	s := parseGroundSummary(t, res)
	if !s.Truncated {
		t.Errorf("truncated = false, want true (byte cap cut the list)")
	}
	if s.TotalMatched != 200 {
		t.Errorf("total_matched = %d, want 200", s.TotalMatched)
	}
	if len(s.Elements) == 0 || len(s.Elements) >= 200 {
		t.Errorf("listed %d elements, want a non-empty strict subset", len(s.Elements))
	}
	// Registered snapshot matches the listed elements exactly:
	// last listed id validates, first cut id does not.
	if err := ValidateGroundSnapshot(context.Background(), s.SnapshotID, s.Elements[len(s.Elements)-1].ID); err != nil {
		t.Errorf("last listed element does not validate: %v", err)
	}
	if err := ValidateGroundSnapshot(context.Background(), s.SnapshotID, len(s.Elements)+1); err == nil {
		t.Errorf("cut element %d validates, want refusal (not listed)", len(s.Elements)+1)
	}
}

// Default ground snapshot lists at most 30 elements (was 60).
func TestGroundDefaultMaxElements30(t *testing.T) {
	resetGroundSnapshots()
	env := newFakeGroundEnv(t)
	var els []string
	for i := 0; i < 80; i++ {
		els = append(els, fmt.Sprintf(
			`{"role": "button", "name": "B%d", "x": %d, "y": %d, "w": 80, "h": 30, "win": 0}`,
			i, (i%10)*150, (i/10)*45))
	}
	env.helper = `{"windows": [{"title": "Dense — Firefox", "app": "Firefox", "role": "frame", "focused": true, "x": 0, "y": 0, "w": 1920, "h": 1080, "nodes": 500}], "elements": [` +
		strings.Join(els, ",") + `], "focused_window": {"title": "Dense — Firefox", "app": "Firefox"}, "walked_nodes": 500}`
	res := env.call(t, `{}`)
	s := parseGroundSummary(t, res)
	if len(s.Elements) != 30 {
		t.Errorf("default listed %d elements, want 30", len(s.Elements))
	}
	if !s.Truncated || s.TotalMatched != 80 {
		t.Errorf("truncated=%v total_matched=%d, want true/80", s.Truncated, s.TotalMatched)
	}
}
