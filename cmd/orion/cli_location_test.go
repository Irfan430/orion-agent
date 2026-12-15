package main

// CLI location consent: a terminal has no location sensor, so
// explicit manual entry is the native consent — --origin on
// run/chat, /location inside the REPL. Decline = name a place in
// the prompt; nothing is read silently.

import (
	"context"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/origin"
)

func TestParseOriginFlags(t *testing.T) {
	_, _, org, prompt, err := parseRunArgs([]string{"--origin", "Kaki Bukit Singapore", "কাছে", "মসজিদ?"})
	if err != nil || org != "Kaki Bukit Singapore" || strings.Join(prompt, " ") != "কাছে মসজিদ?" {
		t.Errorf("parseRunArgs --origin = org %q prompt %q err %v", org, prompt, err)
	}
	_, _, org, _, err = parseRunArgs([]string{"--origin=1.335,103.909", "hi"})
	if err != nil || org != "1.335,103.909" {
		t.Errorf("parseRunArgs --origin= = %q err %v", org, err)
	}
	if _, _, _, _, err := parseRunArgs([]string{"--origin"}); err == nil ||
		!strings.Contains(err.Error(), "--origin needs") {
		t.Errorf("parseRunArgs --origin alone err = %v", err)
	}
	yes, org, err := parseChatArgs([]string{"--yes", "--origin", "Tampines"})
	if err != nil || !yes || org != "Tampines" {
		t.Errorf("parseChatArgs = yes %v org %q err %v", yes, org, err)
	}
}

func TestCLILocationCommandAndInjection(t *testing.T) {
	store := origin.NewStore(nil)
	if reply, handled := handleCLILocation(store, "hello"); handled || reply != "" {
		t.Errorf("plain text handled as location: %q %v", reply, handled)
	}
	reply, handled := handleCLILocation(store, "/location Kaki Bukit Singapore")
	if !handled || !strings.Contains(reply, "Kaki Bukit") {
		t.Errorf("/location place = %q handled %v", reply, handled)
	}
	ctx, text := injectCLIOrigin(context.Background(), store, "কাছে মসজিদ কোথায়?")
	o, ok := origin.FromContext(ctx)
	if !ok || o.Label != "Kaki Bukit Singapore" {
		t.Errorf("injected origin = %+v ok %v", o, ok)
	}
	if !strings.Contains(text, `origin:"shared"`) {
		t.Errorf("injected text missing note: %q", text)
	}
	if reply, _ := handleCLILocation(store, "/location status"); !strings.Contains(reply, "Kaki Bukit") {
		t.Errorf("status = %q", reply)
	}
	if reply, _ := handleCLILocation(store, "/location clear"); !strings.Contains(reply, "cleared") {
		t.Errorf("clear = %q", reply)
	}
	if _, ok := origin.FromContext(mustCtx(store)); ok {
		t.Error("origin survived clear")
	}
	// Bare /location explains manual entry (no sensor to prompt).
	if reply, handled := handleCLILocation(store, "/location"); !handled ||
		!strings.Contains(reply, "/location <place>") {
		t.Errorf("bare /location = %q handled %v", reply, handled)
	}
}

func mustCtx(store *origin.Store) context.Context {
	ctx, _ := injectCLIOrigin(context.Background(), store, "x")
	return ctx
}
