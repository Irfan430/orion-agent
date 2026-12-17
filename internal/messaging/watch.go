package messaging

// Proactive watchers (M-J3): the /watch command.
//
// Owner-only, default OFF, Telegram-native: nothing proactive
// exists until the owner enables a preset here, and the model
// has no tool that can enable one (cron_enable refuses watcher
// jobs too). Presets ride the cron scheduler as unattended turns
// — gate/sandbox/approval are never bypassed (see
// internal/tools/watcher.go for the fetch seam and no-spam
// rules). The daemon wires WatcherList/Enable/Disable in
// cmd/oriond; nil means this entrypoint cannot run watchers and
// the command says so instead of pretending.

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/irfan/orion/internal/permissions"
	"github.com/irfan/orion/internal/tools"
)

const watchUsage = "Usage:\n" +
	"/watch list — show watcher presets (all off until you enable one)\n" +
	"/watch morning on [HH:MM] [tz=Asia/Singapore] [location] [quiet=23:00-07:00|off] [budget=8000]\n" +
	"/watch news on <topic> [every=6h] [tz=...] [quiet=...] [budget=20000]\n" +
	"/watch price on <item> [below=200] [every=6h] [tz=...] [quiet=...] [budget=20000]\n" +
	"/watch <morning|news|price> off — stop that watcher\n" +
	"Times are UTC unless tz= is set. News/price aim to message only on change (best-effort dedupe — a reworded repeat may occasionally slip through); quiet hours (default 23:00-07:00) never message."

// watchHandler implements /watch (owner-only).
func watchHandler(ctx context.Context, env *CommandEnv, args string) (string, error) {
	if permissions.IsDiscordSessionID(env.ChatID) {
		return "👀 Watchers are unavailable on Discord (Telegram-only — proactive messages are delivered on Telegram).", nil
	}
	if !env.isOwner(ctx) {
		return "⛔ /watch is owner-only. Only the owner can enable or disable proactive watcher messages.", nil
	}
	if env.WatcherList == nil || env.WatcherEnable == nil || env.WatcherDisable == nil {
		return "👀 Watchers are unavailable in this entrypoint (not wired — use oriond). Nothing is enabled.", nil
	}
	fields := strings.Fields(args)
	if len(fields) > 0 && strings.EqualFold(fields[0], "list") && len(fields) > 1 {
		return "❌ /watch list takes no extra arguments.\n\n" + watchUsage, nil
	}
	if len(fields) == 0 || strings.EqualFold(fields[0], "list") {
		jobs, err := env.WatcherList(env.ChatID)
		if err != nil {
			return fmt.Sprintf("❌ Could not list watchers: %v", err), nil
		}
		return renderWatchList(jobs, env.budgetLocation()) + watchGroupWarning(env.ChatID), nil
	}
	preset := strings.ToLower(fields[0])
	switch preset {
	case tools.WatcherMorning, tools.WatcherNews, tools.WatcherPrice:
	default:
		return watchUsage, nil
	}
	if len(fields) < 2 {
		return watchUsage, nil
	}
	switch strings.ToLower(fields[1]) {
	case "off":
		if len(fields) > 2 {
			return "❌ /watch " + preset + " off takes no extra arguments — nothing was turned off.\n\n" + watchUsage, nil
		}
		removed, err := env.WatcherDisable(ctx, env.ChatID, preset)
		if err != nil {
			return fmt.Sprintf("❌ Could not turn off the %s watcher: %v", preset, err), nil
		}
		if !removed {
			return fmt.Sprintf("👀 %s watcher is already off — nothing was running.", preset), nil
		}
		return fmt.Sprintf("👀 %s watcher off — no more proactive %s messages. Turn it back on with /watch %s on.", preset, preset, preset), nil
	case "on":
		spec, err := parseWatchSpec(preset, fields[2:])
		if err != nil {
			return "❌ " + err.Error() + "\n\n" + watchUsage, nil
		}
		senderID, _ := SenderIDFromContext(ctx)
		if senderID == 0 {
			senderID = env.ChatID
		}
		job, err := env.WatcherEnable(ctx, env.ChatID, senderID, spec)
		if err != nil {
			return fmt.Sprintf("❌ Could not enable the %s watcher: %v", preset, err), nil
		}
		return renderWatchEnabled(job) + watchGroupWarning(env.ChatID), nil
	default:
		return watchUsage, nil
	}
}

// watchGroupWarning: a watcher enabled in a group chat posts
// proactively where everyone in the group can see it.
func watchGroupWarning(chatID int64) string {
	if chatID < 0 {
		return "\n⚠️ This is a group chat — everyone in the group will see the watcher's proactive messages."
	}
	return ""
}

// parseWatchSpec parses the tokens after "/watch <preset> on":
// key=value options anywhere, remaining tokens are the topic
// (morning: the location), plus an optional HH:MM for morning.
func parseWatchSpec(preset string, tokens []string) (tools.WatcherSpec, error) {
	spec := tools.WatcherSpec{Preset: preset}
	var topic []string
	seenOpt := map[string]bool{}
	for _, tok := range tokens {
		if k, v, ok := strings.Cut(tok, "="); ok {
			key := strings.ToLower(k)
			if key == "timezone" {
				key = "tz"
			}
			if seenOpt[key] {
				return spec, fmt.Errorf("option %s= given twice", key)
			}
			seenOpt[key] = true
			if v == "" {
				return spec, fmt.Errorf("option %s= needs a value", key)
			}
			switch key {
			case "tz", "timezone":
				spec.Timezone = v
			case "every":
				if preset == tools.WatcherMorning {
					return spec, fmt.Errorf("every= does not apply to /watch morning (it runs once daily; give a HH:MM time)")
				}
				n, err := strconv.Atoi(strings.TrimSuffix(strings.ToLower(v), "h"))
				if err != nil || n <= 0 {
					return spec, fmt.Errorf("every=%s is not a number of hours (want every=1h, 3h, 6h, 12h, or 24h)", v)
				}
				spec.EveryHours = n
			case "quiet":
				if strings.EqualFold(v, "off") {
					spec.QuietOff = true
					break
				}
				start, end, ok := strings.Cut(v, "-")
				if !ok {
					return spec, fmt.Errorf("quiet=%s is not HH:MM-HH:MM or off", v)
				}
				spec.QuietStart, spec.QuietEnd = start, end
			case "budget":
				n, err := strconv.Atoi(v)
				if err != nil || n <= 0 {
					return spec, fmt.Errorf("budget=%s is not a positive token count", v)
				}
				spec.MaxTokensPerDay = n
			case "below":
				if preset != tools.WatcherPrice {
					return spec, fmt.Errorf("below= only applies to /watch price")
				}
				spec.Threshold = v
			case "location":
				if preset != tools.WatcherMorning {
					return spec, fmt.Errorf("location= only applies to /watch morning (news/price take the topic as plain words)")
				}
				topic = append(topic, strings.ReplaceAll(v, "_", " "))
			default:
				return spec, fmt.Errorf("unknown option %q (want tz=, every=, quiet=, budget=, below=, location=)", k+"=")
			}
			continue
		}
		if preset == tools.WatcherMorning && strings.Contains(tok, ":") {
			// A clock-shaped token must be a real time, never
			// silently swallowed as the location.
			h, m, ok := parseWatchClock(tok)
			if !ok {
				return spec, fmt.Errorf("%q is not a valid HH:MM time", tok)
			}
			if spec.HasTime {
				return spec, fmt.Errorf("morning time given twice")
			}
			spec.Hour, spec.Minute, spec.HasTime = h, m, true
			continue
		}
		topic = append(topic, tok)
	}
	spec.Topic = strings.Join(topic, " ")
	if preset != tools.WatcherMorning && spec.Topic == "" {
		return spec, fmt.Errorf("/watch %s on needs a topic", preset)
	}
	return spec, nil
}

func parseWatchClock(tok string) (int, int, bool) {
	h, m, ok := strings.Cut(tok, ":")
	if !ok || len(m) != 2 {
		return 0, 0, false
	}
	hour, errH := strconv.Atoi(h)
	minute, errM := strconv.Atoi(m)
	if errH != nil || errM != nil || hour < 0 || hour > 23 || minute < 0 || minute > 59 {
		return 0, 0, false
	}
	return hour, minute, true
}

func watchZone(job tools.CronJob) string {
	if job.Timezone != "" {
		return job.Timezone
	}
	return "UTC"
}

func renderWatchEnabled(job tools.CronJob) string {
	w := job.Watcher
	var b strings.Builder
	fmt.Fprintf(&b, "👀 %s watcher on", w.Preset)
	if w.Topic != "" {
		fmt.Fprintf(&b, " — %s", w.Topic)
	}
	if w.Threshold != "" {
		fmt.Fprintf(&b, " (alert at or below %s)", w.Threshold)
	}
	fmt.Fprintf(&b, "\nSchedule: %s (%s), next run %s", job.Expression, watchZone(job), job.NextRun)
	if job.Timezone == "" {
		b.WriteString("\n⚠️ No tz= set, so times are UTC — add tz=Asia/Singapore (your zone) if that is not what you meant: /watch " + w.Preset + " on ... tz=Asia/Singapore")
	}
	if w.QuietStart != "" {
		fmt.Fprintf(&b, "\nQuiet hours: %s-%s (%s) — no messages then", w.QuietStart, w.QuietEnd, watchZone(job))
	} else {
		b.WriteString("\nQuiet hours: off")
	}
	fmt.Fprintf(&b, "\nToken budget: %s/day for this watcher (allowance pre-checked before each run; each run\u2019s spend is measured after it finishes, so one run can take the day over — later runs then pause until tomorrow)", formatThousands(w.MaxTokensPerDay))
	if w.Preset == tools.WatcherMorning {
		b.WriteString("\nIt sends one briefing per scheduled day.")
	} else {
		b.WriteString("\nIt aims to message only when something changed (best-effort dedupe — a reworded repeat may occasionally slip through).")
	}
	fmt.Fprintf(&b, "\nStop anytime: /watch %s off", w.Preset)
	return b.String()
}

// renderWatchList renders the watcher list; loc is the budget
// location the "tokens today" day is judged in (F-08, nil means
// UTC) so it agrees with the watcher allowance day.
func renderWatchList(jobs []tools.CronJob, loc *time.Location) string {
	if loc == nil {
		loc = time.UTC
	}
	byPreset := map[string]tools.CronJob{}
	for _, j := range jobs {
		if j.Watcher != nil {
			byPreset[j.Watcher.Preset] = j
		}
	}
	var b strings.Builder
	b.WriteString("👀 Proactive watchers (owner opt-in; off unless you enabled one):")
	for _, preset := range []string{tools.WatcherMorning, tools.WatcherNews, tools.WatcherPrice} {
		job, ok := byPreset[preset]
		if !ok {
			fmt.Fprintf(&b, "\n• %s: off", preset)
			continue
		}
		w := job.Watcher
		state := "on"
		if job.Disabled {
			state = "DISABLED after repeated failures — re-enable with /watch " + preset + " on"
		}
		fmt.Fprintf(&b, "\n• %s: %s", preset, state)
		if w.Topic != "" {
			fmt.Fprintf(&b, " — %s", w.Topic)
		}
		if w.Threshold != "" {
			fmt.Fprintf(&b, " (below %s)", w.Threshold)
		}
		fmt.Fprintf(&b, "\n  schedule %s (%s), next %s", job.Expression, watchZone(job), job.NextRun)
		if w.QuietStart != "" {
			fmt.Fprintf(&b, ", quiet %s-%s", w.QuietStart, w.QuietEnd)
		}
		usedToday := 0
		if w.TokensDay == time.Now().In(loc).Format("2006-01-02") {
			usedToday = w.TokensUsedToday
		}
		fmt.Fprintf(&b, "\n  tokens today %s/%s (measured after each run)", formatThousands(usedToday), formatThousands(w.MaxTokensPerDay))
		if w.LastRunTokens > 0 {
			fmt.Fprintf(&b, ", last run %s", formatThousands(w.LastRunTokens))
		}
		if w.OverBudgetRuns > 0 {
			fmt.Fprintf(&b, ", %d run(s) over the per-run expectation", w.OverBudgetRuns)
		}
		if job.LastResult != "" {
			fmt.Fprintf(&b, "\n  last: %s", job.LastResult)
		}
	}
	b.WriteString("\n\n" + watchUsage)
	return b.String()
}
