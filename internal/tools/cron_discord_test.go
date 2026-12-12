package tools

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/permissions"
)

// M-E1: cron_schedule from a Discord session is refused at
// schedule time — scheduled replies deliver on Telegram, which
// cannot address a synthetic Discord session id, so storing the
// job would fire it into the void.
func TestCronScheduleRefusedFromDiscord(t *testing.T) {
	tool := &cronScheduleTool{store: NewPlanningStore(t.TempDir())}
	ctx := permissions.WithApprovalContext(context.Background(),
		permissions.DiscordSessionID("444444444444444444", "222222222222222222"),
		permissions.DiscordSenderID("222222222222222222"))
	args, _ := json.Marshal(map[string]string{
		"expression": "0 9 * * *",
		"prompt":     "morning summary",
	})
	_, err := tool.Execute(ctx, args)
	if err == nil {
		t.Fatal("cron_schedule from Discord succeeded, want refusal")
	}
	if !strings.Contains(err.Error(), "Discord") {
		t.Errorf("refusal does not name Discord: %v", err)
	}
}
