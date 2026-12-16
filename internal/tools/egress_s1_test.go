package tools

// S5 at the tools seam (egress/script slice 1, D4): parseTrustedEgressCIDRs
// enforces the same bounds as config load (defence in depth), and a
// mapped innocent range actually trusts its v4 addresses.

import (
	"net"
	"strings"
	"testing"
)

func TestParseTrustedEgressCIDRsBounds(t *testing.T) {
	for _, bad := range []string{
		"0.0.0.0/0", "127.0.0.0/8", "127.0.0.1/32", "::/0", "::1/128",
		"169.254.0.0/16", "169.254.1.0/24", "fe80::/10", "fc00::/7",
		"fd00::/16", "0.1.0.0/16", "224.0.0.0/4",
		"::ffff:127.0.0.0/104", "::ffff:192.168.0.0/95",
	} {
		if _, err := parseTrustedEgressCIDRs([]string{bad}); err == nil {
			t.Errorf("parseTrustedEgressCIDRs(%q): expected error, got nil", bad)
		}
		if _, err := newWebFetchTool([]string{bad}); err == nil {
			t.Errorf("newWebFetchTool(%q): expected error, got nil", bad)
		}
	}
	// Error names the entry and the rule.
	_, err := parseTrustedEgressCIDRs([]string{"0.0.0.0/0"})
	if err == nil || !strings.Contains(err.Error(), "0.0.0.0/0") || !strings.Contains(err.Error(), "(a)") {
		t.Errorf("0.0.0.0/0 err = %v, want entry + rule (a) named", err)
	}
	// Mapped innocent range is functional: 192.168.1.x trusted,
	// neighbouring subnet not.
	trusted, err := parseTrustedEgressCIDRs([]string{"::ffff:192.168.1.0/120"})
	if err != nil {
		t.Fatalf("mapped innocent: %v", err)
	}
	if !isPublicIP(net.ParseIP("192.168.1.9"), trusted) {
		t.Errorf("192.168.1.9 not trusted by ::ffff:192.168.1.0/120")
	}
	if isPublicIP(net.ParseIP("192.168.2.9"), trusted) {
		t.Errorf("192.168.2.9 wrongly trusted by ::ffff:192.168.1.0/120")
	}
}

// directTrustedNet builds a trusted net bypassing the D4-bounded
// parse seam, for fetch/search plumbing tests whose only dialable
// server is loopback. Production construction (config load,
// newWebFetchTool/newWebSearchTool) rejects loopback trust; that
// rejection is asserted above. Plumbing tests must not be read as
// evidence loopback can be trusted in deployment.
func directTrustedNet(t *testing.T, cidr string) *net.IPNet {
	t.Helper()
	_, n, err := net.ParseCIDR(cidr)
	if err != nil {
		t.Fatalf("ParseCIDR(%q): %v", cidr, err)
	}
	return n
}
