package security

// Egress slice 5 (r202) S1 seeds: launch argv detector segment +
// token-wise denylist parity (contract r61 D7b/D7c/D7d). Strings
// only; no live command ever runs.

import "testing"

// D7d parity seeds, probe-derived at 94fea49: the launch argv
// verdict must equal the shell verdict for the same token segment.
func TestEgressS5IsBlockedArgvParity(t *testing.T) {
	blocked := [][]string{
		{"bash", "script.sh"},
		{"bash", "-c", "echo hi"},
		{"/bin/bash", "script.sh"},
		{"sh", "script.sh"},
		{"ssh", "localhost"},
		{"ssh", "example.com"},
		{"nc", "127.0.0.1", "80"},
		{"nc", "-l", "8080"},
		{"/usr/bin/nc", "example.com", "80"},
		{"rm", "-rf", "/"},
		{"rm", "-rf", "build"},
		{"chmod", "777", "file"},
		{"chmod", "7777", "file"},
		{"chmod", "644", "/etc/shadow"},
		{"chmod", "u+s", "/bin/bash"},
		{"env", "FOO=bar", "bash", "script.sh"},
		{"timeout", "5", "ssh", "host"},
		{"find", ".", "-exec", "rm", "{}", ";"},
	}
	for _, seg := range blocked {
		if !IsBlockedArgv(seg) {
			t.Errorf("IsBlockedArgv(%q) = false, want blocked (denylist parity)", seg)
		}
	}
	allowed := [][]string{
		{"rm", "file.txt"},
		{"./rm", "file.txt"},
		{"chmod", "+x", "script.sh"},
		{"chmod", "755", "script.sh"},
		{"chmod", "-R", "755", "dir"},
		{"ls"},
		{"curl", "https://example.com/"},
		{"python3", "script.py"},
		{"xargs", "rm"},
		// Token-vs-join innocent pair: shell grammar inside one
		// argv element is inert data; joining would false-block.
		{"echo", "a; rm -rf /"},
		{"echo", "$(rm file)"},
		{"echo", "x > /etc/passwd"},
		{"echo", ">", "/etc/passwd"},
		{"chmod", "'777'", "file"},
		{"rm", "-rf /"},
		{"firefox"},
		{"firefox", "https://example.com/"},
	}
	for _, seg := range allowed {
		if IsBlockedArgv(seg) {
			t.Errorf("IsBlockedArgv(%q) = true, want allowed by denylist", seg)
		}
	}
	if IsBlockedArgv(nil) {
		t.Error("IsBlockedArgv(nil) = true, want false (no segment)")
	}
}

// D7c detector segment: D2 absolute + D3 forms from argv tokens.
func TestEgressS5DetectEgressArgv(t *testing.T) {
	if v := DetectEgressArgv([]string{"curl", "http://169.254.169.254/"}); !v.Absolute || v.Category != "metadata" {
		t.Errorf("curl metadata argv verdict = %+v, want absolute metadata", v)
	}
	if v := DetectEgressArgv([]string{"firefox", "http://127.0.0.1:8080/"}); !v.Absolute || v.Category != "loopback" {
		t.Errorf("firefox loopback argv verdict = %+v, want absolute loopback", v)
	}
	if v := DetectEgressArgv([]string{"curl", "https://example.com/"}); v.Absolute || len(v.Forms) == 0 {
		t.Errorf("curl public argv verdict = %+v, want fresh forms, not absolute", v)
	}
	if v := DetectEgressArgv([]string{"curl"}); len(v.Forms) == 0 {
		t.Errorf("bare curl argv verdict = %+v, want network form (fresh)", v)
	}
	if v := DetectEgressArgv([]string{"python3", "script.py"}); len(v.Forms) == 0 {
		t.Errorf("python3 script argv verdict = %+v, want script form", v)
	}
	if v := DetectEgressArgv([]string{"ls", "-la"}); v.Absolute || len(v.Forms) != 0 {
		t.Errorf("ls argv verdict = %+v, want innocent", v)
	}
	if v := DetectEgressArgv([]string{"echo", "a; rm -rf /"}); v.Absolute || len(v.Forms) != 0 {
		t.Errorf("echo argv verdict = %+v, want innocent (inert argv data)", v)
	}
	// Script identity extraction from argv (D5 launch row).
	forms := ScriptFormsArgv([]string{"python3", "script.py"})
	if len(forms) != 1 || forms[0].Form != ScriptFormFile || forms[0].Operand != "script.py" {
		t.Errorf("ScriptFormsArgv(python3 script.py) = %+v, want one file form", forms)
	}
	if forms := ScriptFormsArgv([]string{"ls"}); len(forms) != 0 {
		t.Errorf("ScriptFormsArgv(ls) = %+v, want none", forms)
	}
}

// D7b shell-open forms in shell commands.
func TestEgressS5ShellOpenForms(t *testing.T) {
	for _, cmd := range []string{
		"xdg-open https://example.com/",
		"gio open https://example.com/",
		"firefox https://example.com/",
		"chromium https://example.com/",
	} {
		v := DetectEgress(cmd)
		found := false
		for _, f := range v.Forms {
			if f.Kind == EgressFormNetworkBinary {
				found = true
			}
		}
		if !found {
			t.Errorf("DetectEgress(%q) forms = %+v, want shell-open network form", cmd, v.Forms)
		}
		if v.Absolute {
			t.Errorf("DetectEgress(%q) absolute, want fresh only", cmd)
		}
	}
	if v := DetectEgress("xdg-open http://127.0.0.1/"); !v.Absolute || v.Category != "loopback" {
		t.Errorf("xdg-open loopback verdict = %+v, want absolute loopback", v)
	}
	// Bare browser open is an app launch, not an egress form.
	if v := DetectEgress("firefox"); len(v.Forms) != 0 {
		t.Errorf("DetectEgress(firefox) forms = %+v, want innocent", v.Forms)
	}
}
