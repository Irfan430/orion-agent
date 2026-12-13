package config

import "testing"

// M-J5: a vendor/model id (OpenRouter's deepseek/deepseek-chat:free,
// or-free's meta/muse-ember-1.1:free) must be addressable in a
// /model route: provider is the segment before the FIRST slash and
// the model is the rest, slashes included. Before this, ResolveRoute
// rejected any model part containing "/", so the picker could only
// offer a slashed model when it was already the configured one.
func TestResolveRouteVendorModel(t *testing.T) {
	cfg := fallbackTestConfig(t)
	cases := []struct{ route, wantProvider, wantModel string }{
		{"openrouter/deepseek/deepseek-chat", "openrouter", "deepseek/deepseek-chat"},
		{"openrouter/meta/muse-ember-1.1:free", "openrouter", "meta/muse-ember-1.1:free"},
		{"OpenRouter/Google/Gemma-4-31B-IT:free", "openrouter", "Google/Gemma-4-31B-IT:free"},
		{"or-free/google/gemma-4-31b-it:free", "or-free", "google/gemma-4-31b-it:free"},
		{"deepseek/deepseek-chat", "deepseek", "deepseek-chat"},
	}
	for _, tc := range cases {
		provider, model, err := cfg.ResolveRoute(tc.route)
		if err != nil {
			t.Errorf("ResolveRoute(%q): %v", tc.route, err)
			continue
		}
		if provider != tc.wantProvider || model != tc.wantModel {
			t.Errorf("ResolveRoute(%q) = %q/%q, want %q/%q", tc.route, provider, model, tc.wantProvider, tc.wantModel)
		}
	}
	// Malformed slashed routes stay errors: empty segments are a
	// typo, not a model id.
	for _, route := range []string{"openrouter//x", "openrouter/deepseek/", "openrouter/", "/deepseek/deepseek-chat", "nosuch/deepseek/deepseek-chat"} {
		if _, _, err := cfg.ResolveRoute(route); err == nil {
			t.Errorf("ResolveRoute(%q): expected an error, got nil", route)
		}
	}
}
