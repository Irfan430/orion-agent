package app

// M-C9d (P2-8d): code_exec execs an interpreter (sandboxed, but
// still code execution), so it is a parent-turn tool only —
// excluded from the child registry exactly like browser,
// text_to_speech and image_generate. A subagent must never run
// code unseen.

import "testing"

func TestChildRegistryExcludesCodeExec(t *testing.T) {
	childReg, err := newChildRegistry(testSubagentConfig(5), nil)
	if err != nil {
		t.Fatalf("newChildRegistry: %v", err)
	}
	if _, ok := childReg.Get("code_exec"); ok {
		t.Fatal("child registry has code_exec, want it excluded (a subagent must never run code unseen)")
	}
}
