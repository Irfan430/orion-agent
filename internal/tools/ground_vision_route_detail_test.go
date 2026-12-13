package tools

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

// TestGroundVisionRouteDetailDistinguishesCaptureFailure: a blind
// main model's tree-only ground result keeps vision_route "none"
// (backward compatible for existing parsers) but vision_route_detail
// distinguishes capture-failed-aux-unreached (a route exists; no
// image ever reached it) from no-aux-configured. Before this, both
// read as plain "none" and a capture-backend failure was misread as
// a missing aux route (night2 vision root cause).
func TestGroundVisionRouteDetailDistinguishesCaptureFailure(t *testing.T) {
	breakCapture := func(env *fakeGroundEnv) {
		env.tool.shot.execCmd = func(ctx context.Context, name string, args ...string) (string, error) {
			if name == "spectacle" && len(args) == 1 && args[0] == "--version" {
				return "spectacle 6.6.5\n", nil
			}
			if name == "spectacle" {
				return "", errors.New("spectacle: cannot open display")
			}
			t.Errorf("unexpected shot exec: %s %v", name, args)
			return "", nil
		}
	}
	run := func(t *testing.T, env *fakeGroundEnv) map[string]any {
		t.Helper()
		ctx := WithVisionSupport(WithVisionInfo(context.Background(), "or-free", "or-free"), false)
		res, err := env.tool.ExecuteResult(ctx, json.RawMessage(`{}`))
		if err != nil {
			t.Fatalf("ground = %v, want tree-only result", err)
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(res.Text), &m); err != nil {
			t.Fatalf("ground JSON %q does not parse: %v", res.Text, err)
		}
		return m
	}

	t.Run("capture failed, aux configured", func(t *testing.T) {
		resetGroundSnapshots()
		env := newFakeGroundEnv(t)
		calls := 0
		env.tool.aux = fakeAux(&calls)
		breakCapture(env)
		m := run(t, env)
		if m["vision_route"] != "none" {
			t.Errorf("vision_route = %v, want none (backward compatible)", m["vision_route"])
		}
		if m["vision_route_detail"] != "capture-failed-aux-unreached" {
			t.Errorf("vision_route_detail = %v, want capture-failed-aux-unreached", m["vision_route_detail"])
		}
		if m["aux_provider"] != "deepseek" || m["aux_model"] != "deepseek-flash" {
			t.Errorf("aux_provider/model = %v/%v, want the unreached route named", m["aux_provider"], m["aux_model"])
		}
		if calls != 0 {
			t.Errorf("aux calls = %d, want 0 (no image to describe)", calls)
		}
	})

	t.Run("capture failed, no aux", func(t *testing.T) {
		resetGroundSnapshots()
		env := newFakeGroundEnv(t)
		breakCapture(env)
		m := run(t, env)
		if m["vision_route"] != "none" || m["vision_route_detail"] != "no-aux-configured" {
			t.Errorf("route/detail = %v/%v, want none/no-aux-configured", m["vision_route"], m["vision_route_detail"])
		}
	})

	t.Run("capture ok, no aux", func(t *testing.T) {
		resetGroundSnapshots()
		env := newFakeGroundEnv(t)
		m := run(t, env)
		if m["vision_route"] != "none" || m["vision_route_detail"] != "no-aux-configured" {
			t.Errorf("route/detail = %v/%v, want none/no-aux-configured", m["vision_route"], m["vision_route_detail"])
		}
	})
}
