package tools

import (
	"strings"
	"testing"
)

// F-24 (security seams plan e6f9c34f): a credential carried in a
// URL query/fragment parameter under an innocuous variable name
// must not reach a child process. Every value below is fake.
func TestF24ScrubEnvDropsURLQueryCredentials(t *testing.T) {
	dropped := map[string]string{
		"SERVICE_URL":  "https://api.example.com/v1?api_key=f24fakevalue01",
		"ENDPOINT":     "https://api.example.com/v1?page=2&access_token=f24fakevalue02",
		"CALLBACK_URL": "https://app.example.com/cb#access_token=f24fakevalue03&state=xyz",
		"MAP_URL":      "https://maps.example.com/embed?key=f24fakevalue04",
		"SIGNED_URL":   "https://cdn.example.com/file?sig=f24fakevalue05&expires=1893456000",
		"HOOK_URL":     "https://hooks.example.com/x?client_secret=f24fakevalue06",
		"NOTE_URL":     "see https://api.example.com/?API-KEY=f24fakevalue07 for docs",
	}
	for name, value := range dropped {
		t.Setenv(name, value)
	}
	kept := map[string]string{
		"SEARCH_URL":  "https://example.com/search?q=hello&page=2",
		"PROFILE_URL": "https://example.com/u?monkey=banana&author=irfan&keyboard=us",
		"SIGNAL_URL":  "https://example.com/s?signal=strong&tokenize=yes",
		"PLAIN_URL":   "https://user@example.com/path",
		"DOCS_URL":    "https://example.com/docs?section=auth&topic=token",
	}
	for name, value := range kept {
		t.Setenv(name, value)
	}
	joined := strings.Join(scrubEnv(), "\n")
	for name := range dropped {
		if strings.Contains(joined, name+"=") {
			t.Errorf("scrubEnv kept query-credential variable %s", name)
		}
	}
	if strings.Contains(joined, "f24fakevalue") {
		t.Errorf("scrubEnv leaked a query credential value")
	}
	for name, value := range kept {
		if !strings.Contains(joined, name+"="+value) {
			t.Errorf("scrubEnv dropped innocent %s=%s", name, value)
		}
	}
}
