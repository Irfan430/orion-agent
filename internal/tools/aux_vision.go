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
}

func (d AuxVisionDeps) available() bool { return d.Describe != nil }

const auxVisionTimeout = 90 * time.Second
const auxDescriptionMaxChars = 8000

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
// caps the description. Usage is returned even on error so the
// caller can count the spend.
func describeWithAux(ctx context.Context, aux AuxVisionDeps, image []byte, mimeType, prompt string) (string, *model.Usage, error) {
	cctx, cancel := context.WithTimeout(ctx, auxVisionTimeout)
	defer cancel()
	desc, usage, err := aux.Describe(cctx, image, mimeType, prompt)
	u := usage
	if err != nil {
		return "", &u, err
	}
	desc = strings.TrimSpace(desc)
	if desc == "" {
		return "", &u, fmt.Errorf("aux vision model %s/%s returned an empty description", aux.Provider, aux.Model)
	}
	if r := []rune(desc); len(r) > auxDescriptionMaxChars {
		desc = string(r[:auxDescriptionMaxChars]) + "\n[description truncated]"
	}
	return desc, &u, nil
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
