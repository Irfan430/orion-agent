package egress

// S5 (egress/script contract r61, D4): trusted-CIDR bounds.
// Negative seeds must be rejected naming the entry and rule (a)-(g);
// innocent seeds must load. Expected rules are literals from D4.

import (
	"net"
	"strings"
	"testing"
)

func TestParseTrustedCIDRsBounds(t *testing.T) {
	negative := []struct {
		cidr  string
		rules []string // every rule the error must name
	}{
		{"0.0.0.0/0", []string{"(a)"}},
		{"::/0", []string{"(a)"}},
		{"127.0.0.0/8", []string{"(b)"}},
		{"127.0.0.1/32", []string{"(b)"}},
		{"::1/128", []string{"(b)"}},
		{"169.254.0.0/16", []string{"(c)", "(f)"}},
		{"169.254.169.254/32", []string{"(c)", "(f)"}},
		{"169.254.1.0/24", []string{"(f)"}},
		{"100.100.100.0/24", []string{"(c)"}},
		{"100.100.100.200/32", []string{"(c)"}},
		{"fd00:ec2::254/128", []string{"(c)"}},
		{"fd00::/16", []string{"(c)"}},
		{"fc00::/7", []string{"(c)", "(d)"}},
		{"fe80::/10", []string{"(d)", "(f)"}},
		{"fe80::/16", []string{"(f)"}},
		{"0.1.0.0/16", []string{"(e)"}},
		{"0.0.0.0/32", []string{"(e)"}},
		{"::/128", []string{"(e)"}},
		{"224.0.0.0/4", []string{"(d)", "(g)"}},
		{"224.0.0.0/8", []string{"(g)"}},
		{"ff00::/8", []string{"(d)", "(g)"}},
		{"ff02::/16", []string{"(g)"}},
		{"10.0.0.0/4", []string{"(d)"}},    // broader than /8 v4
		{"fd00:abcd::/8", []string{"(d)"}}, // broader than /16 v6, no metadata inside
		// Intersection, not containment: a range merely overlapping a
		// forbidden range is rejected even if not contained by it.
		{"126.0.0.0/7", []string{"(b)", "(d)"}},
		{"::ffff:127.0.0.0/104", []string{"(b)"}}, // mapped, normalised then v4 rules
		{"::ffff:0.0.0.0/96", []string{"(a)", "(e)"}},
		{"::ffff:169.254.0.0/112", []string{"(c)", "(f)"}},
	}
	for _, tc := range negative {
		_, err := ParseTrustedCIDRs([]string{tc.cidr})
		if err == nil {
			t.Errorf("ParseTrustedCIDRs(%q): expected rejection, got nil", tc.cidr)
			continue
		}
		if !strings.Contains(err.Error(), tc.cidr) {
			t.Errorf("ParseTrustedCIDRs(%q): error %q does not name the entry", tc.cidr, err)
		}
		for _, rule := range tc.rules {
			if !strings.Contains(err.Error(), rule) {
				t.Errorf("ParseTrustedCIDRs(%q): error %q does not name rule %s", tc.cidr, err, rule)
			}
		}
	}
	// Mapped form with prefix < 96 spans non-mapped space: rejected
	// as a mapped-form error, not silently reinterpreted.
	if _, err := ParseTrustedCIDRs([]string{"::ffff:192.168.0.0/95"}); err == nil ||
		!strings.Contains(err.Error(), "mapped") {
		t.Errorf("mapped /95: err = %v, want mapped-form rejection", err)
	}
}

func TestParseTrustedCIDRsAllowed(t *testing.T) {
	for _, cidr := range []string{
		"198.18.0.0/15",
		"198.18.245.0/24",
		"192.168.1.0/24",
		"192.168.0.0/16",
		"172.16.0.0/12",
		"10.0.0.0/8",
		"203.0.113.0/24",
		"fd00:abcd::/48",
		"fd00:abcd::/32",
		"::ffff:192.168.1.0/120",
		"::ffff:10.0.0.0/104",
	} {
		nets, err := ParseTrustedCIDRs([]string{cidr})
		if err != nil {
			t.Errorf("ParseTrustedCIDRs(%q): %v, want allowed", cidr, err)
		} else if len(nets) != 1 {
			t.Errorf("ParseTrustedCIDRs(%q): %d nets, want 1", cidr, len(nets))
		}
	}
	// Empty list is strict and valid.
	if nets, err := ParseTrustedCIDRs(nil); err != nil || len(nets) != 0 {
		t.Errorf("empty: nets=%v err=%v, want none/nil", nets, err)
	}
	// Malformed / empty entries fail loud, one bad among good too.
	for _, bad := range [][]string{{""}, {"  "}, {"junk"}, {"10.0.0.1"}, {"198.18.0.0/15", "0.0.0.0/0"}} {
		if _, err := ParseTrustedCIDRs(bad); err == nil {
			t.Errorf("ParseTrustedCIDRs(%v): expected error, got nil", bad)
		}
	}
}

// Mapped normalisation is functional, not cosmetic: the normalised
// net must contain the 4-byte address isPublicIP checks.
func TestParseTrustedCIDRsMappedNormalised(t *testing.T) {
	nets, err := ParseTrustedCIDRs([]string{"::ffff:192.168.1.0/120"})
	if err != nil {
		t.Fatalf("mapped innocent: %v", err)
	}
	if got := nets[0].String(); got != "192.168.1.0/24" {
		t.Errorf("normalised net = %s, want 192.168.1.0/24", got)
	}
	if !nets[0].Contains(net.ParseIP("192.168.1.9").To4()) {
		t.Errorf("normalised net does not contain 192.168.1.9")
	}
	if nets[0].Contains(net.ParseIP("192.168.2.9").To4()) {
		t.Errorf("normalised net wrongly contains 192.168.2.9")
	}
	// Host bits are masked (canonicalised) before rules and matching.
	nets, err = ParseTrustedCIDRs([]string{"192.168.1.5/24"})
	if err != nil {
		t.Fatalf("host-bits entry: %v", err)
	}
	if got := nets[0].String(); got != "192.168.1.0/24" {
		t.Errorf("canonicalised net = %s, want 192.168.1.0/24", got)
	}
}
