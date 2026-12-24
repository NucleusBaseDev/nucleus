package http

import (
	"context"
	"fmt"
	"net"
	nethttp "net/http"
	"net/netip"
	"strings"
)

// Trusted-proxy mode. Off by default: the client address, the
// scheme and the host come from the connection, exactly as without it. When
// it is on, X-Forwarded-For, X-Forwarded-Proto and X-Forwarded-Host are
// honoured only on connections from the configured networks; headers from
// any other peer are ignored.

// TrustedProxies is the set of networks whose forwarded headers are
// honoured. The zero value and nil trust nobody.
type TrustedProxies struct {
	nets []netip.Prefix
}

// ParseTrustedProxies reads a comma-separated list of CIDRs or single IP
// addresses (NUCLEUS_TRUSTED_PROXIES, --trusted-proxies). "" is nil: off.
func ParseTrustedProxies(s string) (*TrustedProxies, error) {
	var nets []netip.Prefix
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if p, err := netip.ParsePrefix(part); err == nil {
			// An IPv4-mapped prefix (::ffff:10.0.0.0/104) matches the plain
			// IPv4 addresses clients are compared as.
			if a := p.Addr(); a.Is4In6() && p.Bits() >= 96 {
				p = netip.PrefixFrom(a.Unmap(), p.Bits()-96)
			}
			nets = append(nets, p.Masked())
			continue
		}
		a, err := netip.ParseAddr(part)
		if err != nil || a.Zone() != "" {
			return nil, fmt.Errorf("trusted proxies: %q is not an IP address or CIDR", part)
		}
		a = a.Unmap()
		nets = append(nets, netip.PrefixFrom(a, a.BitLen()))
	}
	if len(nets) == 0 {
		return nil, nil
	}
	return &TrustedProxies{nets: nets}, nil
}

// String lists the networks, for the startup log.
func (p *TrustedProxies) String() string {
	if p == nil {
		return ""
	}
	out := make([]string, len(p.nets))
	for i, n := range p.nets {
		out[i] = n.String()
	}
	return strings.Join(out, ",")
}

// plainAddr is an address as it is compared and reported: IPv4-mapped
// addresses unmapped, IPv6 zones dropped (a prefix never holds a zone).
func plainAddr(a netip.Addr) netip.Addr { return a.Unmap().WithZone("") }

func (p *TrustedProxies) trusts(a netip.Addr) bool {
	if p == nil || !a.IsValid() {
		return false
	}
	a = plainAddr(a)
	for _, n := range p.nets {
		if n.Contains(a) {
			return true
		}
	}
	return false
}

// RequestInfo is who and where a request is from, as every consumer sees
// it: the client IP (rate limiting), whether it reached us over HTTPS
// (Secure cookies, HSTS, origins) and the host it named (origin checks).
type RequestInfo struct {
	ClientIP string
	Secure   bool
	Host     string
}

type requestInfoKey struct{}

// peerInfo is the request's own connection values: the behaviour with the
// proxy mode off.
func peerInfo(r *nethttp.Request) RequestInfo {
	ip := r.RemoteAddr
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		ip = host
	}
	return RequestInfo{ClientIP: ip, Secure: r.TLS != nil, Host: r.Host}
}

// info works out the request's RequestInfo. A peer outside the trusted
// networks gives the peer's own values. Each forwarded header is judged on
// its own: a malformed one keeps the peer's value for what it carries and
// never discards the others, so a bad X-Forwarded-Proto cannot put every
// client in the proxy's rate-limit bucket.
func (p *TrustedProxies) info(r *nethttp.Request) RequestInfo {
	peer := peerInfo(r)
	if p == nil {
		return peer
	}
	addr, err := netip.ParseAddr(peer.ClientIP)
	if err != nil || !p.trusts(addr) {
		return peer
	}
	out := peer
	if xff := r.Header.Values("X-Forwarded-For"); len(xff) > 0 {
		if ip, ok := p.clientFrom(xff); ok {
			out.ClientIP = ip
		}
	}
	if v := r.Header.Values("X-Forwarded-Proto"); len(v) > 0 {
		switch strings.ToLower(lastItem(v)) {
		case "https":
			out.Secure = true
		case "http":
			// Never downgrade a connection that is itself TLS.
			out.Secure = r.TLS != nil
		}
	}
	if v := r.Header.Values("X-Forwarded-Host"); len(v) > 0 {
		if h := lastItem(v); validHost(h) {
			out.Host = h
		}
	}
	return out
}

// clientFrom walks X-Forwarded-For right to left, skipping trusted proxies:
// the first untrusted address is the client. When every hop is trusted, the
// leftmost one is. Hops are read from the right, so a malformed hop to the
// left of the client (one the client wrote itself) is never reached; a
// malformed hop reached before any untrusted one is false.
func (p *TrustedProxies) clientFrom(values []string) (string, bool) {
	var hops []string
	for _, v := range values {
		hops = append(hops, strings.Split(v, ",")...)
	}
	var last netip.Addr
	for i := len(hops) - 1; i >= 0; i-- {
		a, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			return "", false
		}
		a = plainAddr(a)
		if !p.trusts(a) {
			return a.String(), true
		}
		last = a
	}
	if !last.IsValid() {
		return "", false
	}
	return last.String(), true
}

// lastItem is the last comma-separated element of a repeated header: the
// one the nearest proxy wrote.
func lastItem(values []string) string {
	v := values[len(values)-1]
	if i := strings.LastIndexByte(v, ','); i >= 0 {
		v = v[i+1:]
	}
	return strings.TrimSpace(v)
}

// validHost accepts a Host header value: a DNS name, an IPv4 address, or a
// bracketed IPv6 address, with an optional port of 1 to 65535.
func validHost(h string) bool {
	if h == "" || len(h) > 255 {
		return false
	}
	if strings.HasPrefix(h, "[") {
		return validIPv6Host(h)
	}
	host := h
	if i := strings.IndexByte(h, ':'); i >= 0 {
		if !validPort(h[i+1:]) {
			return false
		}
		host = h[:i]
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return true
	}
	return validDNSName(host)
}

// validIPv6Host is a bracketed IPv6 address without a zone, and an optional
// port.
func validIPv6Host(h string) bool {
	end := strings.IndexByte(h, ']')
	if end < 0 {
		return false
	}
	a, err := netip.ParseAddr(h[1:end])
	if err != nil || !a.Is6() || a.Zone() != "" {
		return false
	}
	rest := h[end+1:]
	if rest == "" {
		return true
	}
	return strings.HasPrefix(rest, ":") && validPort(rest[1:])
}

// validDNSName is labels of letters, digits, "-" and "_", never empty or
// starting or ending with "-". One final dot is allowed.
func validDNSName(host string) bool {
	host = strings.TrimSuffix(host, ".")
	if host == "" {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
				return false
			}
		}
	}
	return true
}

// validPort is a decimal port from 1 to 65535.
func validPort(s string) bool {
	if s == "" || len(s) > 5 {
		return false
	}
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
		n = n*10 + int(c-'0')
	}
	return n >= 1 && n <= 65535
}

// withRequestInfo works the RequestInfo out once per request.
func withRequestInfo(p *TrustedProxies, next nethttp.Handler) nethttp.Handler {
	if p == nil {
		return next
	}
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), requestInfoKey{}, p.info(r))))
	})
}

// requestInfo is the request's RequestInfo: the forwarded values when the
// proxy mode accepted them, else the connection's own.
func requestInfo(r *nethttp.Request) RequestInfo {
	if i, ok := r.Context().Value(requestInfoKey{}).(RequestInfo); ok {
		return i
	}
	return peerInfo(r)
}

// RequestOrigin is the request's scheme security and host as requestInfo
// sees them, for the MCP adapter's Origin check.
func RequestOrigin(r *nethttp.Request) (secure bool, host string) {
	i := requestInfo(r)
	return i.Secure, i.Host
}
