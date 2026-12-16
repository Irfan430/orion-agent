package tools

// Aux vision routing: when the main model cannot see images
// (e.g. or-free), screenshot/ground still capture first — after
// the sensitive-window refusal — then route the image to a
// configured vision model and return its text description. The
// main model never receives image bytes, so none enter history.
// Denial happens only when no vision route exists at all.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/irfan/orion/internal/model"
)

// AuxVisionDeps is the resolved aux-vision route, converted from
// config by the app. Zero value = no route.
type AuxVisionDeps struct {
	Provider string
	Model    string
	Describe func(ctx context.Context, image []byte, mimeType, prompt string) (string, model.Usage, error)
	// Fallbacks are further vision routes tried in order when
	// this route errors or returns an empty description (token
	// P5: one empty-content response used to kill vision for the
	// turn and force repeated ground calls). Nil = single route,
	// the old behaviour.
	Fallbacks []AuxVisionDeps
}

func (d AuxVisionDeps) available() bool { return d.Describe != nil }

const auxVisionTimeout = 90 * time.Second

// auxDescriptionMaxChars caps the description resent on every
// later step of the turn (token P5): 3000 chars is ~750 tokens,
// down from 8000.
const auxDescriptionMaxChars = 3000

const screenshotDescribePrompt = "Describe this desktop screenshot for a text-only assistant that cannot see it. " +
	"Name the visible windows/apps, transcribe the important visible text exactly, and note the layout, " +
	"buttons, fields and anything that looks like an error, dialog or prompt. Be concrete and complete; do not guess text you cannot read."

const groundDescribePrompt = "Describe this desktop screenshot for a text-only assistant that cannot see it. " +
	"Numbered markers label interactive elements. Name the visible windows/apps, transcribe the important visible text exactly, " +
	"and for each marker number say what element it labels. Note errors, dialogs or prompts. Do not guess text you cannot read."

// mainModelBlind reports whether ctx is marked with a known
// non-vision main model. Unknown (unmarked) is not blind: the
// old behaviour (return the image) stands.
func mainModelBlind(ctx context.Context) bool {
	_, _, capable, known := VisionInfoFromContext(ctx)
	return known && !capable
}

func noVisionRouteError(ctx context.Context, tool string) error {
	provider, modelName, _, _ := VisionInfoFromContext(ctx)
	return fmt.Errorf("the current model %s/%s cannot see images and no aux vision route is configured: %s captured the screen but cannot describe it — set \"aux_vision\": {\"provider\": \"<provider>\", \"model\": \"<vision-model>\"} in config.json (or configure a vision-capable provider such as deepseek-flash), or switch to a vision-capable main model", provider, modelName, tool)
}

// describeWithAux runs the aux call under its own timeout and
// caps the description. On error or an empty description it
// falls through to aux.Fallbacks in order (token P5); usage is
// summed across every attempt and returned even on total
// failure so the caller can count the spend. The returned route
// is the one that actually described, or the last one tried on
// failure; the failure error names every route tried.
func describeWithAux(ctx context.Context, aux AuxVisionDeps, image []byte, mimeType, prompt string) (string, *model.Usage, AuxVisionDeps, error) {
	routes := append([]AuxVisionDeps{aux}, aux.Fallbacks...)
	total := model.Usage{}
	var failures []string
	for _, route := range routes {
		if route.Describe == nil {
			continue
		}
		cctx, cancel := context.WithTimeout(ctx, auxVisionTimeout)
		desc, usage, err := route.Describe(cctx, image, mimeType, prompt)
		cancel()
		total.Add(usage)
		if err == nil {
			desc = strings.TrimSpace(desc)
			if desc == "" {
				err = fmt.Errorf("returned an empty description")
			}
		}
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s/%s: %v", route.Provider, route.Model, err))
			continue
		}
		if r := []rune(desc); len(r) > auxDescriptionMaxChars {
			desc = string(r[:auxDescriptionMaxChars]) + "\n[description truncated]"
		}
		return desc, &total, route, nil
	}
	return "", &total, routes[len(routes)-1],
		fmt.Errorf("aux vision failed on every route (%s)", strings.Join(failures, "; "))
}

type rawCaptureContextKey struct{}

// withRawCapture marks ground's embedded capture: return the raw
// image to ground (which aux-describes the annotated image
// itself) instead of routing here.
func withRawCapture(ctx context.Context) context.Context {
	return context.WithValue(ctx, rawCaptureContextKey{}, true)
}

func rawCaptureFromContext(ctx context.Context) bool {
	v, _ := ctx.Value(rawCaptureContextKey{}).(bool)
	return v
}
