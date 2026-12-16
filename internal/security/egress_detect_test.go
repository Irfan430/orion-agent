package security

import "testing"

// Egress slice 2 (r195): detector STUB seeds — network binaries +
// URL literal only (contract r61 §8.2). D2 absolute set and D3 full
// grammar are slice 3; script forms are slice 4. Expected values are
// literals from the contract, never recomputed via the detector.
func TestDetectEgressFormsStub(t *testing.T) {
	cases := []struct {
		cmd  string
		want []EgressForm
	}{
		{"curl https://example.com/x", []EgressForm{
			{Kind: EgressFormNetworkBinary, Binary: "curl"},
			{Kind: EgressFormURL, URL: "https://example.com/x"},
		}},
		{"/usr/bin/curl example.com", []EgressForm{
			{Kind: EgressFormNetworkBinary, Binary: "curl"},
		}},
		// ./curl is a direct-exec script form (slice 3 D3), not
		// the network binary; the URL literal still detects.
		{"./curl https://example.com/", []EgressForm{
			{Kind: EgressFormScript, Binary: "./curl"},
			{Kind: EgressFormURL, URL: "https://example.com/"},
		}},
		{"echo curl", nil},
		{"echo https://example.com/", []EgressForm{
			{Kind: EgressFormURL, URL: "https://example.com/"},
		}},
		{"git status", nil},
		{"git -C repo diff", nil},
		{"git clone https://example.com/r.git", []EgressForm{
			{Kind: EgressFormNetworkBinary, Binary: "git"},
			{Kind: EgressFormURL, URL: "https://example.com/r.git"},
		}},
		{"git -C repo fetch", []EgressForm{
			{Kind: EgressFormNetworkBinary, Binary: "git"},
		}},
		{"openssl s_client -connect example.com:443", []EgressForm{
			{Kind: EgressFormNetworkBinary, Binary: "openssl"},
			{Kind: EgressFormHost, Host: "example.com:443"},
		}},
		{"openssl version", nil},
		{"ls -la", nil},
		{"grep -r 169.254.169.254 docs/", nil},
		{"ping -c1 example.com", []EgressForm{
			{Kind: EgressFormNetworkBinary, Binary: "ping"},
		}},
		{"ls && curl https://a.example/", []EgressForm{
			{Kind: EgressFormNetworkBinary, Binary: "curl"},
			{Kind: EgressFormURL, URL: "https://a.example/"},
		}},
		{"echo hi | wget https://a.example/f", []EgressForm{
			{Kind: EgressFormNetworkBinary, Binary: "wget"},
			{Kind: EgressFormURL, URL: "https://a.example/f"},
		}},
		{`"curl" https://example.com/`, []EgressForm{
			{Kind: EgressFormNetworkBinary, Binary: "curl"},
			{Kind: EgressFormURL, URL: "https://example.com/"},
		}},
		{"yt-dlp https://example.com/v", []EgressForm{
			{Kind: EgressFormNetworkBinary, Binary: "yt-dlp"},
			{Kind: EgressFormURL, URL: "https://example.com/v"},
		}},
	}
	for _, tc := range cases {
		got := DetectEgressForms(tc.cmd)
		if len(got) != len(tc.want) {
			t.Errorf("DetectEgressForms(%q) = %+v, want %+v", tc.cmd, got, tc.want)
			continue
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Errorf("DetectEgressForms(%q)[%d] = %+v, want %+v", tc.cmd, i, got[i], tc.want[i])
			}
		}
	}
}
