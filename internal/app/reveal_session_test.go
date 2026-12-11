package app

import "testing"

// M-C6 (P2-6): deferred-tool reveals persist for the session.
// /new clears only the calling chat's reveals (a new session
// starts with core + catalog only); another chat's reveals are
// untouched — reveal state never leaks across chats.
func TestNewSessionForChatClearsOnlyCallerReveals(t *testing.T) {
	a := testApp(t)
	defer a.Close()
	agA, err := a.AgentForChat(111)
	if err != nil {
		t.Fatalf("AgentForChat A: %v", err)
	}
	agB, err := a.AgentForChat(222)
	if err != nil {
		t.Fatalf("AgentForChat B: %v", err)
	}
	agA.RestoreRevealedTools([]string{"cron_list"})
	agB.RestoreRevealedTools([]string{"todo_write"})

	if err := a.NewSessionForChat(111); err != nil {
		t.Fatalf("NewSessionForChat: %v", err)
	}
	if names := agA.RevealedTools(); len(names) != 0 {
		t.Errorf("chat A reveals after /new = %v, want empty (new session starts clean)", names)
	}
	if names := agB.RevealedTools(); len(names) != 1 || names[0] != "todo_write" {
		t.Errorf("chat B reveals after chat A's /new = %v, want [todo_write] untouched", names)
	}
}

// A provider switch rebuilds the chat's agent but is not a new
// session: the chat's reveals carry over to the rebuilt agent.
func TestProviderSwitchCarriesReveals(t *testing.T) {
	a := testAppOnDir(t, t.TempDir())
	defer a.Close()
	ag, err := a.AgentForChat(111)
	if err != nil {
		t.Fatalf("AgentForChat: %v", err)
	}
	ag.RestoreRevealedTools([]string{"cron_list", "todo_write"})
	if err := a.SwitchProviderForChat(111, "openai"); err != nil {
		t.Fatalf("SwitchProviderForChat: %v", err)
	}
	ag2, err := a.AgentForChat(111)
	if err != nil {
		t.Fatalf("AgentForChat after switch: %v", err)
	}
	if ag2 == ag {
		t.Fatal("provider switch must rebuild the agent (test premise)")
	}
	names := ag2.RevealedTools()
	if len(names) != 2 || names[0] != "cron_list" || names[1] != "todo_write" {
		t.Errorf("reveals after provider switch = %v, want [cron_list todo_write] carried over", names)
	}
}

// The global (CLI) session: /new clears the global agent's
// reveals so the fresh session starts clean.
func TestNewSessionClearsGlobalReveals(t *testing.T) {
	a := testApp(t)
	defer a.Close()
	a.Agent.RestoreRevealedTools([]string{"cron_list"})
	if err := a.NewSession(); err != nil {
		t.Fatalf("NewSession: %v", err)
	}
	if names := a.Agent.RevealedTools(); len(names) != 0 {
		t.Errorf("global reveals after /new = %v, want empty", names)
	}
}
