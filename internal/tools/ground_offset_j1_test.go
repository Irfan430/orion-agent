// M-J1 second non-zero-offset proof. Proof #1 (F2) was Y-only:
// Firefox at x=0 shifted +29. This proof is a distinct shape —
// KWin shift on BOTH axes (dx=240, dy=87) combined with a
// non-zero region origin — and asserts every coordinate the
// model/input tool consumes: absolute box, absolute centre,
// region-relative centre_norm, the reported correction, and the
// snapshot centre a click by element would target. Expected
// values are hand-computed literals, not recomputed by the code
// under test. Deterministic and headless; the live click proof
// remains PARKED (owner + laptop ON).
package tools

import (
	"context"
	"encoding/json"
	"testing"
)

func TestGroundNonZeroOffsetBothAxesWithRegion(t *testing.T) {
	resetGroundSnapshots()
	env := newFakeGroundEnv(t)
	// AT-SPI: Firefox window at (100,50) 1000x700; button at
	// (400,300) 200x40 (centre 500,320); a second button whose
	// shifted centre falls outside the region below.
	env.helper = `{"windows": [
		{"title": "Example — Mozilla Firefox", "app": "Firefox", "role": "frame", "focused": true, "x": 100, "y": 50, "w": 1000, "h": 700}],
		"elements": [
		{"role": "button", "name": "Target", "x": 400, "y": 300, "w": 200, "h": 40, "win": 0, "showing": true},
		{"role": "button", "name": "Outside", "x": 0, "y": 0, "w": 100, "h": 40, "win": 0, "showing": true}],
		"focused_window": {"title": "Example — Mozilla Firefox", "app": "Firefox"},
		"walked_nodes": 10}`
	// KWin truth: frame at (340,137) same size → shift (+240,+87).
	env.kwinOK = true
	env.kwin = `{"kwin_windows": [
		{"cls": "firefox-esr", "active": true, "minimized": false, "fg": [340, 137, 1000, 700], "cg": [340, 137, 1000, 700], "sens": ""}]}`

	res, err := env.tool.ExecuteResult(context.Background(),
		json.RawMessage(`{"region":{"x":500,"y":300,"width":800,"height":400}}`))
	if err != nil {
		t.Fatalf("ExecuteResult = %v", err)
	}
	s := parseGroundSummary(t, res)

	if s.Correction == nil || s.Correction.Status != "ok" {
		t.Fatalf("correction = %+v, want status ok", s.Correction)
	}
	if len(s.Correction.Windows) != 1 ||
		s.Correction.Windows[0].DX != 240 || s.Correction.Windows[0].DY != 87 {
		t.Errorf("correction windows = %+v, want one shift (240,87)", s.Correction.Windows)
	}
	if len(s.Elements) != 1 {
		t.Fatalf("elements = %+v, want only the in-region Target", s.Elements)
	}
	el := s.Elements[0]
	// Box: (400+240, 300+87) = (640,387), size unchanged.
	if el.Box.X != 640 || el.Box.Y != 387 || el.Box.W != 200 || el.Box.H != 40 {
		t.Errorf("box = %+v, want {640 387 200 40}", el.Box)
	}
	// Absolute centre: (640+100, 387+20) = (740,407).
	if el.Centre.X != 740 || el.Centre.Y != 407 {
		t.Errorf("centre = %+v, want (740,407)", el.Centre)
	}
	// centre_norm vs region origin (500,300) size 800x400:
	// x=(740-500)*1000/800=300, y=(407-300)*1000/400=267.
	if el.CentreNorm.X != 300 || el.CentreNorm.Y != 267 {
		t.Errorf("centre_norm = %+v, want (300,267)", el.CentreNorm)
	}
	// The snapshot centre is the coordinate an input click by
	// element targets — it must be the absolute centre, with
	// both offsets applied, never the region-relative one.
	centre, err := GroundSnapshotElementCentre(context.Background(), s.SnapshotID, el.ID)
	if err != nil {
		t.Fatalf("GroundSnapshotElementCentre = %v", err)
	}
	if centre.X != 740 || centre.Y != 407 {
		t.Errorf("snapshot centre = %+v, want (740,407)", centre)
	}
}
