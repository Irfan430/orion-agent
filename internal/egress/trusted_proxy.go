package egress

// Trusted-proxy declaration (F-23, security seams plan +
// review amendment P2-1): the SEPARATE operator declaration
// that says which proxies web_fetch/web_search/location may
// use. It is deliberately NOT trusted_egress_cidrs: those are
// fetchable TARGET ranges (listing one makes it a destination
// the model may reach), while proxy trust is the opposite
// direction (listing one lets that endpoint resolve and dial
// targets on Orion's behalf). Reusing the target list for
// proxy trust would conflate the two and could silently widen
// either side.
//
// Entries: hostname, hostname:port, IP, IP:port, [IPv6]:port,
// or CIDR (any port; a CIDR entry takes no port). Loopback and
// private entries ARE listable — a local egress proxy is the
// common case — but only by explicit declaration: with no
// declaration, a proxy selected for a URL is refused
// fail-closed (see tools fetchSession.proxyForRequest). The
// one bound that must hold is guard-disablement: /0 (trusts
// every proxy) and wildcard/URL/userinfo junk are rejected,
// so the knob can never become "trust any proxy the
// environment names".

import (
	"fmt"
	"net"
	"strconv"
	"strings"
)

// TrustedProxy is one parsed trusted_proxies entry. Exactly one
// of host (hostname or IP literal, normalised) or network
// (CIDR) is set; port is "" when the entry names no port (any
// port matches).
type TrustedProxy struct {
	host    string
	port    string
	ip      net.IP
	network *net.IPNet
}

// ParseTrustedProxies parses and bounds-checks trusted_proxies
// entries. An empty list is strict and valid (no proxy is
// trusted). Any malformed or out-of-bounds entry is an error
// naming the entry; nothing is silently skipped.
func ParseTrustedProxies(entries []string) ([]TrustedProxy, error) {
	var proxies []TrustedProxy
	for _, entry := range entries {
		p, err := parseTrustedProxy(entry)
		if err != nil {
			return nil, err
		}
		proxies = append(proxies, p)
	}
	return proxies, nil
}

func parseTrustedProxy(entry string) (TrustedProxy, error) {
	trimmed := strings.TrimSpace(entry)
	if trimmed == "" {
		return TrustedProxy{}, fmt.Errorf("trusted proxy entry must not be empty")
	}
	// URL/userinfo/wildcard smuggling: a declaration entry is a
	// bare host, authority, IP or CIDR — never a proxy URL.
	if strings.ContainsAny(trimmed, "*@?# \t") || strings.Contains(trimmed, "://") {
		return TrustedProxy{}, fmt.Errorf("invalid trusted proxy %q: want hostname, host:port, IP, or CIDR (no scheme, userinfo, wildcard, or whitespace)", trimmed)
	}
	// CIDR form (contains "/" and parses as a CIDR). A CIDR
	// entry takes no port: "10.0.0.0/8:3128" is ambiguous junk.
	if strings.Contains(trimmed, "/") {
		_, n, err := net.ParseCIDR(trimmed)
		if err != nil {
			return TrustedProxy{}, fmt.Errorf("invalid trusted proxy %q: %w", trimmed, err)
		}
		if ones, _ := n.Mask.Size(); ones == 0 {
			return TrustedProxy{}, fmt.Errorf("trusted proxy %q rejected: /0 trusts every proxy; declare the specific proxy host or range", trimmed)
		}
		return TrustedProxy{network: n}, nil
	}
	host, port := trimmed, ""
	if h, p, err := net.SplitHostPort(trimmed); err == nil {
		host, port = h, p
		if err := validateProxyPort(port); err != nil {
			return TrustedProxy{}, fmt.Errorf("invalid trusted proxy %q: %w", trimmed, err)
		}
	} else if strings.Contains(trimmed, ":") && net.ParseIP(trimmed) == nil {
		// A colon form that is neither host:port nor a bare
		// IPv6 literal is junk (e.g. "127.0.0.1:notaport" is
		// caught above by SplitHostPort succeeding; this
		// catches missing-bracket and path forms).
		return TrustedProxy{}, fmt.Errorf("invalid trusted proxy %q: want hostname, host:port, IP, or CIDR", trimmed)
	}
	host = normalizeProxyHost(host)
	if host == "" {
		return TrustedProxy{}, fmt.Errorf("invalid trusted proxy %q: empty host", trimmed)
	}
	if ip := net.ParseIP(host); ip != nil {
		return TrustedProxy{host: host, port: port, ip: ip}, nil
	}
	if err := validateProxyHostname(host); err != nil {
		return TrustedProxy{}, fmt.Errorf("invalid trusted proxy %q: %w", trimmed, err)
	}
	return TrustedProxy{host: host, port: port}, nil
}

func validateProxyPort(port string) error {
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("port %q is not a valid TCP port (1-65535)", port)
	}
	return nil
}

// normalizeProxyHost lowercases and strips IPv6 brackets and a
// trailing root dot, so declaration and selection compare in
// one canonical form.
func normalizeProxyHost(host string) string {
	h := strings.TrimSpace(host)
	h = strings.TrimPrefix(strings.TrimSuffix(h, "]"), "[")
	h = strings.TrimSuffix(h, ".")
	return strings.ToLower(h)
}

func validateProxyHostname(host string) error {
	if len(host) > 253 {
		return fmt.Errorf("hostname is too long")
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" {
			return fmt.Errorf("hostname has an empty label")
		}
		if strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return fmt.Errorf("hostname label %q starts or ends with a hyphen", label)
		}
		for _, r := range label {
			if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' && r != '_' {
				return fmt.Errorf("hostname contains invalid character %q", r)
			}
		}
	}
	return nil
}

// MatchesHost reports whether this entry declares the given
// proxy host (hostname or IP literal) on the given effective
// port. CIDR entries never match by host string — they match
// by IP containment only (ContainsIP), so a hostname that
// merely looks like an in-range address cannot claim trust
// without resolving into the range. An entry with no port
// matches any port.
func (p TrustedProxy) MatchesHost(host, port string) bool {
	if p.network != nil || p.host == "" {
		return false
	}
	if p.port != "" && p.port != port {
		return false
	}
	return p.host == normalizeProxyHost(host)
}

// ContainsIP reports whether this entry declares the given
// resolved proxy address on the given effective port: CIDR
// entries by containment, IP-literal entries by equality.
// Hostname entries never contain IPs — a declared hostname is
// trusted by name (MatchesHost) and then pinned to whatever
// it resolved to at selection time.
func (p TrustedProxy) ContainsIP(ip net.IP, port string) bool {
	if ip == nil {
		return false
	}
	if p.port != "" && p.port != port {
		return false
	}
	if p.network != nil {
		return p.network.Contains(ip)
	}
	return p.ip != nil && p.ip.Equal(ip)
}
