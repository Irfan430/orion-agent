package messaging

// M-J3: /watch proactive watcher presets — owner-only, default
// OFF, Telegram-native. Stub env throughout; the store/scheduler
// behaviour is tested in internal/tools.

import (
	"context"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/tools"
)

type watchCmdStub struct {
	env      *CommandEnv
	jobs     []tools.CronJob
	enabled  []tools.WatcherSpec
	disabled []string
}

func newWatchCmdStub() *watchCmdStub {
	s := &watchCmdStub{}
	s.env = &CommandEnv{
		ChatID:  77,
		OwnerID: 77,
		WatcherList: func(chatID int64) ([]tools.CronJob, error) {
			return s.jobs, nil
		},
		WatcherEnable: func(ctx context.Context, chatID, senderID int64, spec tools.WatcherSpec) (tools.CronJob, error) {
			s.enabled = append(s.enabled, spec)
			job := tools.CronJob{
				ID: "cron_test", ChatID: chatID, Requester: senderID,
				Expression: "0 7 * * *", NextRun: "2026-12-14T07:00:00Z",
				Watcher: &tools.WatcherState{
					Preset: spec.Preset, Topic: spec.Topic, Threshold: spec.Threshold,
					QuietStart: "23:00", QuietEnd: "07:00",
					MaxTokensPerDay: 8000, MaxTokensPerRun: 8000,
				},
			}
			if spec.Timezone != "" {
				job.Timezone = spec.Timezone
			}
			s.jobs = []tools.CronJob{job}
			return job, nil
		},
		WatcherDisable: func(ctx context.Context, chatID int64, preset string) (bool, error) {
			s.disabled = append(s.disabled, preset)
			had := len(s.jobs) > 0
			s.jobs = nil
			return had, nil
		},
	}
	return s
}

func dispatchWatch(t *testing.T, env *CommandEnv, text string) string {
	t.Helper()
	reply, handled, err := DefaultRegistry(env).Dispatch(WithSenderID(context.Background(), env.ChatID), env, text)
	if err != nil {
		t.Fatalf("Dispatch(%q): %v", text, err)
	}
	if !handled {
		t.Fatalf("Dispatch(%q) not handled", text)
	}
	return reply
}

func TestWatchListDefaultAllOff(t *testing.T) {
	s := newWatchCmdStub()
	reply := dispatchWatch(t, s.env, "/watch list")
	for _, want := range []string{"morning", "news", "price", "off"} {
		if !strings.Contains(reply, want) {
			t.Errorf("list reply missing %q:\n%s", want, reply)
		}
	}
	if len(s.enabled) != 0 {
		t.Error("list must never enable anything")
	}
}

func TestWatchEnableMorningParsesOptions(t *testing.T) {
	s := newWatchCmdStub()
	reply := dispatchWatch(t, s.env, "/watch morning on 07:30 tz=Asia/Singapore Singapore")
	if len(s.enabled) != 1 {
		t.Fatalf("enabled = %+v", s.enabled)
	}
	spec := s.enabled[0]
	if spec.Preset != "morning" || !spec.HasTime || spec.Hour != 7 || spec.Minute != 30 ||
		spec.Timezone != "Asia/Singapore" || spec.Topic != "Singapore" {
		t.Errorf("spec = %+v", spec)
	}
	if !strings.Contains(reply, "Asia/Singapore") || !strings.Contains(reply, "/watch morning off") {
		t.Errorf("enable reply must state timezone + how to turn off:\n%s", reply)
	}
}

func TestWatchEnableNewsPriceTopicAndOptions(t *testing.T) {
	s := newWatchCmdStub()
	dispatchWatch(t, s.env, "/watch news on Bangladesh cricket every=3h quiet=22:00-06:00 budget=12000")
	spec := s.enabled[0]
	if spec.Topic != "Bangladesh cricket" || spec.EveryHours != 3 ||
		spec.QuietStart != "22:00" || spec.QuietEnd != "06:00" || spec.MaxTokensPerDay != 12000 {
		t.Errorf("news spec = %+v", spec)
	}
	dispatchWatch(t, s.env, "/watch price on OnePlus 11 display below=200")
	spec = s.enabled[1]
	if spec.Topic != "OnePlus 11 display" || spec.Threshold != "200" {
		t.Errorf("price spec = %+v", spec)
	}
}

func TestWatchOwnerOnlyAndDiscordAndUnwired(t *testing.T) {
	s := newWatchCmdStub()
	s.env.ChatID = 999 // not the owner chat, sender is not owner either
	reply := dispatchWatch(t, s.env, "/watch morning on")
	if !strings.Contains(reply, "owner-only") || len(s.enabled) != 0 {
		t.Errorf("non-owner reply = %q enabled=%v, want refusal + nothing enabled", reply, s.enabled)
	}
	// Owner sending from a group chat counts (isOwner sender rule).
	s.env.ChatID = -100
	reply, handled, err := DefaultRegistry(s.env).Dispatch(WithSenderID(context.Background(), 77), s.env, "/watch list")
	if err != nil || !handled || strings.Contains(reply, "owner-only") {
		t.Errorf("owner in group: reply=%q handled=%v err=%v", reply, handled, err)
	}
	// Unwired env (cmd/orion turn-only): honest unavailable.
	bare := &CommandEnv{ChatID: 77, OwnerID: 77}
	reply = dispatchWatch(t, bare, "/watch list")
	if !strings.Contains(reply, "unavailable") {
		t.Errorf("unwired reply = %q, want unavailable", reply)
	}
}

func TestWatchOffAndUsage(t *testing.T) {
	s := newWatchCmdStub()
	dispatchWatch(t, s.env, "/watch morning on")
	reply := dispatchWatch(t, s.env, "/watch morning off")
	if len(s.disabled) != 1 || s.disabled[0] != "morning" || !strings.Contains(reply, "off") {
		t.Errorf("off: disabled=%v reply=%q", s.disabled, reply)
	}
	for _, bad := range []string{"/watch bogus on", "/watch news on", "/watch morning sideways", "/watch news on x every=abc"} {
		reply := dispatchWatch(t, s.env, bad)
		if !strings.Contains(reply, "Usage") && !strings.Contains(reply, "❌") {
			t.Errorf("Dispatch(%q) = %q, want usage/error reply", bad, reply)
		}
	}
}
