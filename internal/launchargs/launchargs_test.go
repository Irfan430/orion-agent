package launchargs

import (
	"strings"
	"testing"
)

func TestParseValid(t *testing.T) {
	a, err := Parse([]byte(`{"target":" firefox ","kind":" APP ","args":["--new-window","x"],"wait_ms":300}`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if a.Target != "firefox" || a.Kind != "app" || len(a.Args) != 2 || a.Args[0] != "--new-window" || a.WaitMs != 300 {
		t.Fatalf("parse = %+v", a)
	}
	a, err = Parse([]byte(`{"target":"firefox"}`))
	if err != nil || a.Kind != "auto" || a.WaitMs != 0 {
		t.Fatalf("defaults: %+v err=%v", a, err)
	}
}

func TestParseRefusesBadInput(t *testing.T) {
	for _, raw := range []string{
		``, `[]`, `"x"`, `null`,
		`{"target":""}`,
		`{"target":"x","Target":"y"}`,
		`{"target":"x","target":"y"}`,
		`{"target":"x","unknown":1}`,
		`{"target":"x","kind":"banana"}`,
		`{"target":"x","args":"nope"}`,
		`{"target":"x","args":["a",1]}`,
		`{"target":"x","args":null}`,
		`{"target":"x","wait_ms":-1}`,
		`{"target":"x","wait_ms":99999}`,
		`{"target":"x","wait_ms":1.5}`,
		`{"target":"x","wait_ms":null}`,
		`{"target":"x"} {"target":"y"}`,
		`{"target":"javascript:alert(1)","kind":"url"}`,
		`{"target":"ftp://example.com/x","kind":"url"}`,
		`{"target":"https://","kind":"url"}`,
		`{"target":"a\u0001b"}`,
	} {
		if _, err := Parse([]byte(raw)); err == nil {
			t.Errorf("Parse(%s): want error", raw)
		}
	}
	// url kind accepts http/https; http for launch-url (browser auto allows both)
	if _, err := Parse([]byte(`{"target":"http://example.com/","kind":"url"}`)); err != nil {
		t.Errorf("Parse(http url): %v", err)
	}
	if _, err := Parse([]byte(`{"target":"x","args":["` + strings.Repeat("a", MaxArgBytes+1) + `"]}`)); err == nil {
		t.Error("over-long arg accepted")
	}
}
