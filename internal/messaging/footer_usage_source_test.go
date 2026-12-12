// M-F10 (P3-11): the footer marks estimated token counts as
// estimated; provider-reported counts render exactly as before.
package messaging

import (
	"strings"
	"testing"
	"time"

	"github.com/irfan/orion/internal/core"
	"github.com/irfan/orion/internal/model"
)

func TestFooterMarksEstimatedUsage(t *testing.T) {
	stats := &core.TurnStats{Model: "m", Tokens: 100, Steps: 1, Duration: time.Second,
		UsageSource: model.UsageSourceEstimated}
	if got := FormatFooter(stats); !strings.Contains(got, "100 tokens (est.)") {
		t.Errorf("footer = %q, want estimated marker", got)
	}
	stats.UsageSource = model.UsageSourceProvider
	if got := FormatFooter(stats); strings.Contains(got, "est.") {
		t.Errorf("footer = %q, provider-reported must not be marked estimated", got)
	}
	stats.UsageSource = ""
	if got := FormatFooter(stats); strings.Contains(got, "est.") {
		t.Errorf("footer = %q, unknown source renders as before", got)
	}
}

// P2-3: a multi-model turn's footer lists every serving model,
// not just the last step's.
func TestFooterListsServingModels(t *testing.T) {
	stats := &core.TurnStats{Model: "vendor/model-b", Tokens: 330, Steps: 2, Duration: time.Second,
		ServingModels: []string{"vendor/model-a", "vendor/model-b"}}
	got := FormatFooter(stats)
	if !strings.Contains(got, "vendor/model-a") || !strings.Contains(got, "vendor/model-b") {
		t.Errorf("footer = %q, want both serving models listed", got)
	}
	stats.ServingModels = []string{"vendor/model-b"}
	if got := FormatFooter(stats); strings.Count(got, "vendor/model-b") != 1 {
		t.Errorf("single-model footer = %q, want the model named once", got)
	}
}
