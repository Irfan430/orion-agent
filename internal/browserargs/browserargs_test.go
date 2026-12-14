package browserargs

import (
	"strings"
	"testing"
)

func TestParseCanonical(t *testing.T) {
	a, err := Parse([]byte(`{"url":" https://example.com/ "}`))
	if err != nil || a.Action != "extract" || a.URL != "https://example.com/" ||
		a.MaxChars != DefaultMaxChars || a.WaitMs != DefaultWaitMs || a.IsSession() {
		t.Fatalf("extract = %+v, %v", a, err)
	}
	a, err = Parse([]byte(`{"action":" Click ","text":"Search","expect_origin":"https://example.com","wait_ms":0}`))
	if err != nil || a.Action != "click" || !a.IsSession() || a.WaitMs != 0 {
		t.Fatalf("click = %+v, %v", a, err)
	}
	a, err = Parse([]byte(`{"action":"snapshot"}`))
	if err != nil || a.WaitMs != 0 {
		t.Fatalf("snapshot = %+v, %v", a, err)
	}
	// Inline data markup may contain spaces/newlines.
	if _, err = Parse([]byte("{\"url\":\"data:text/html,<h1>hi there</h1>\"}")); err != nil {
		t.Fatalf("data url: %v", err)
	}
}

func TestParseRejectsMismatchClass(t *testing.T) {
	for _, raw := range []string{
		`{"action":"extract","Action":"click","selector":"#x"}`,
		`{"action":"click","selector":"#x","selector":"#y"}`,
		`{"action":"click","selector":"#x","extra":true}`,
		`{"action":"click","selector":"#x","max_chars":100}`,
		`{"action":"click","selector":123}`,
		`{"action":"snapshot","wait_ms":"0"}`,
		`{"action":"snapshot","wait_ms":-1}`,
		`{"action":"snapshot","max_chars":0}`,
		`{"action":"snapshot","engine":"firefox"}`,
		`{"action":"navigate","url":""}`,
		`{"action":"navigate","url":"http://example.com/"}`,
		`{"action":"type","selector":"#q","value":"x"}`,
		`{"action":"screenshot"}`,
		`{"action":"click","selector":"#q","value":"x"}`,
		`{"action":"snapshot","context_id":"tab-2"}`,
		`{"action":"click","selector":"` + strings.Repeat("a", MaxSelectorByte+1) + `"}`,
		`{"action":"snapshot"} {"action":"extract"}`,
		`{"action":"snapshot",}`,
		`{"action":"snapshot"`,
		"{\"action\":\"click\",\"selector\":\"#a\\u0001b\"}",
	} {
		if a, err := Parse([]byte(raw)); err == nil {
			t.Errorf("Parse(%s) = %+v, want refusal", raw, a)
		}
	}
	// Errors never echo a refused value field.
	_, err := Parse([]byte(`{"action":"click","selector":"#q","value":"hunter2secret"}`))
	if err == nil || strings.Contains(err.Error(), "hunter2secret") {
		t.Fatalf("err = %v, must refuse without echoing value", err)
	}
}
