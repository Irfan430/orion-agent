package messaging

import (
	"context"
	"testing"
)

// M-J5: in a group, Telegram addresses a command to one bot as
// /name@BotUsername. A command addressed to ANOTHER bot must not
// run here (before this, Parse stripped any @suffix, so
// /model@OtherBot switched Orion's model and /restart@OtherBot
// hit the owner gate). It is handled silently — no reply, and no
// agent turn either.
func TestDispatchIgnoresCommandForOtherBot(t *testing.T) {
	ran := 0
	r := NewRegistry()
	r.Register(Command{Name: "model", Description: "x", Handler: func(ctx context.Context, env *CommandEnv, args string) (string, error) {
		ran++
		return "switched " + args, nil
	}})
	r.SetBotUsername("Fnff_bot")
	env := &CommandEnv{}

	reply, handled, err := r.Dispatch(context.Background(), env, "/model@OtherBot deepseek")
	if err != nil || !handled || reply != "" || ran != 0 {
		t.Errorf("other-bot dispatch = (%q, %v, %v) ran=%d, want silent handled, handler not run", reply, handled, err, ran)
	}
	// Addressed to us (any case), and unaddressed, both run.
	for _, text := range []string{"/model@Fnff_bot deepseek", "/model@fnff_BOT deepseek", "/model deepseek"} {
		reply, handled, err = r.Dispatch(context.Background(), env, text)
		if err != nil || !handled || reply != "switched deepseek" {
			t.Errorf("dispatch %q = (%q, %v, %v), want switched deepseek", text, reply, handled, err)
		}
	}
	if ran != 3 {
		t.Errorf("handler ran %d times, want 3", ran)
	}
	// Unknown command for another bot is also silent (no
	// "unknown command" spam in a shared group).
	reply, handled, err = r.Dispatch(context.Background(), env, "/nosuch@OtherBot")
	if err != nil || !handled || reply != "" {
		t.Errorf("unknown other-bot dispatch = (%q, %v, %v), want silent handled", reply, handled, err)
	}
	// Non-command text is untouched.
	if _, handled, _ := r.Dispatch(context.Background(), env, "hello @OtherBot"); handled {
		t.Error("plain text reported handled")
	}
}

// Without a known bot username (CLI, hand-built registries) the
// @suffix keeps the old strip-and-run behaviour: there is no
// other bot to protect.
func TestDispatchNoBotUsernameKeepsOldBehaviour(t *testing.T) {
	r := NewRegistry()
	r.Register(Command{Name: "help", Description: "x", Handler: func(ctx context.Context, env *CommandEnv, args string) (string, error) {
		return "helped", nil
	}})
	reply, handled, err := r.Dispatch(context.Background(), &CommandEnv{}, "/help@AnyBot")
	if err != nil || !handled || reply != "helped" {
		t.Errorf("dispatch = (%q, %v, %v), want helped", reply, handled, err)
	}
}

// ParseForBot is the seam the daemon's /restart owner pre-check
// uses: it must agree with Dispatch about who a command is for.
func TestParseForBot(t *testing.T) {
	cases := []struct {
		text, bot, wantName string
		wantOK              bool
	}{
		{"/restart@Fnff_bot", "Fnff_bot", "restart", true},
		{"/restart@OtherBot", "Fnff_bot", "", false},
		{"/restart", "Fnff_bot", "restart", true},
		{"/restart@OtherBot", "", "restart", true},
		{"hello", "Fnff_bot", "", false},
	}
	for _, tc := range cases {
		name, _, ok := ParseForBot(tc.text, tc.bot)
		if ok != tc.wantOK || name != tc.wantName {
			t.Errorf("ParseForBot(%q, %q) = (%q, %v), want (%q, %v)", tc.text, tc.bot, name, ok, tc.wantName, tc.wantOK)
		}
	}
}

// Command style (M-J5): a mistyped command suggests the nearest
// real one instead of a dead-end "unknown".
func TestDispatchUnknownCommandSuggestsNearest(t *testing.T) {
	r := NewRegistry()
	for _, name := range []string{"model", "budget", "help", "status"} {
		r.Register(Command{Name: name, Description: "x", Handler: func(ctx context.Context, env *CommandEnv, args string) (string, error) {
			return name, nil
		}})
	}
	reply, handled, err := r.Dispatch(context.Background(), &CommandEnv{}, "/modle")
	if err != nil || !handled {
		t.Fatalf("dispatch = (%q, %v, %v)", reply, handled, err)
	}
	if want := "Unknown command /modle. Did you mean /model? Send /help for the command list."; reply != want {
		t.Errorf("reply = %q, want %q", reply, want)
	}
	// Nothing near: no suggestion invented.
	reply, _, _ = r.Dispatch(context.Background(), &CommandEnv{}, "/zzzzzz")
	if want := "Unknown command /zzzzzz. Send /help for the command list."; reply != want {
		t.Errorf("reply = %q, want %q", reply, want)
	}
}
