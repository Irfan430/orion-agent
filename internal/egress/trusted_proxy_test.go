package egress

// F-23: trusted_proxies declaration parsing. Loopback/private
// entries are listable (a local egress proxy is the common
// case) but only explicitly; /0 and junk that would trust every
// proxy or smuggle a URL are rejected.

import (
	"net"
	"testing"
)

func TestParseTrustedProxiesValid(t *testing.T) {
	for _, entry := range []string{
		"127.0.0.1",
		"127.0.0.1:3128",
		"10.0.0.5:8080",
		"proxy.corp.example",
		"proxy.corp.example:3128",
		"127.0.0.0/8",
		"10.0.0.0/8",
		"::1",
		"[::1]:3128",
		"fd00::/8",
		" 127.0.0.1:3128 ",
	} {
		if _, err := ParseTrustedProxies([]string{entry}); err != nil {
			t.Errorf("ParseTrustedProxies(%q): %v, want allowed", entry, err)
		}
	}
	if got, err := ParseTrustedProxies(nil); err != nil || len(got) != 0 {
		t.Errorf("ParseTrustedProxies(nil) = %v, %v; want empty, nil (strict default)", got, err)
	}
}

func TestParseTrustedProxiesRejected(t *testing.T) {
	for _, entry := range []string{
		"",
		"  ",
		"0.0.0.0/0", // trusts every proxy: guard disablement
		"::/0",
		"*",
		"*.example.com",
		"http://127.0.0.1:3128", // URL, not a declaration entry
		"user:pass@127.0.0.1",   // userinfo smuggling
		"127.0.0.1:0",           // bad port
		"127.0.0.1:99999",       // bad port
		"127.0.0.1:notaport",    // bad port
		"127.0.0.1:3128/path",   // path junk
		"proxy example.com",     // whitespace inside
		"10.0.0.0/8:3128",       // CIDR takes no port
		"10.0.0.0/33",           // bad CIDR
		"-bad-host.example",     // label starts with hyphen
		"bad..example",          // empty label
	} {
		if _, err := ParseTrustedProxies([]string{entry}); err == nil {
			t.Errorf("ParseTrustedProxies(%q): expected error, got nil", entry)
		}
	}
	// One bad entry among good ones still fails.
	if _, err := ParseTrustedProxies([]string{"127.0.0.1:3128", "0.0.0.0/0"}); err == nil {
		t.Error("ParseTrustedProxies with one /0 entry: expected error, got nil")
	}
}

func TestTrustedProxyMatching(t *testing.T) {
	proxies, err := ParseTrustedProxies([]string{"Proxy.Corp.Example:3128", "10.0.0.0/8", "127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	// Hostname match is case-insensitive and port-bound when the
	// entry names a port.
	if !proxies[0].MatchesHost("proxy.corp.example", "3128") {
		t.Error("hostname+port entry should match same host+port")
	}
	if proxies[0].MatchesHost("proxy.corp.example", "8080") {
		t.Error("hostname+port entry must not match a different port")
	}
	if proxies[0].MatchesHost("other.example", "3128") {
		t.Error("hostname entry must not match a different host")
	}
	// CIDR entry contains IPs (any port), never matches by name.
	if !proxies[1].ContainsIP(net.ParseIP("10.1.2.3"), "3128") {
		t.Error("CIDR entry should contain 10.1.2.3")
	}
	if proxies[1].ContainsIP(net.ParseIP("192.168.1.1"), "3128") {
		t.Error("CIDR entry must not contain 192.168.1.1")
	}
	if proxies[1].MatchesHost("10.1.2.3", "3128") {
		t.Error("CIDR entry must not match by host string (IP containment only)")
	}
	// Bare IP entry: any port, matches that IP only.
	if !proxies[2].MatchesHost("127.0.0.1", "9999") {
		t.Error("bare IP entry should match its IP on any port")
	}
	if !proxies[2].ContainsIP(net.ParseIP("127.0.0.1"), "9999") {
		t.Error("bare IP entry should contain its IP")
	}
	if proxies[2].ContainsIP(net.ParseIP("127.0.0.2"), "9999") {
		t.Error("bare IP entry must not contain a different IP")
	}
}
