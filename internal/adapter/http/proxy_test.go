package http

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseTrustedProxies(t *testing.T) {
	if p, err := ParseTrustedProxies(""); p != nil || err != nil {
		t.Fatalf("empty = %v %v", p, err)
	}
	p, err := ParseTrustedProxies(" 10.0.0.0/8, 127.0.0.1 ,::1")
	if err != nil || p.String() != "10.0.0.0/8,127.0.0.1/32,::1/128" {
		t.Fatalf("parsed = %v %v", p, err)
	}
	if _, err := ParseTrustedProxies("10.0.0.0/8,not-an-ip"); err == nil {
		t.Fatal("bad entry accepted")
	}
}

func TestRequestInfo(t *testing.T) {
	p, _ := ParseTrustedProxies("10.0.0.0/8")
	req := func(peer string, hdr map[string]string) RequestInfo {
		r := httptest.NewRequest("GET", "http://internal:7070/", nil)
		r.RemoteAddr = peer + ":4000"
		for k, v := range hdr {
			r.Header.Set(k, v)
		}
		return p.info(r)
	}
	fwd := map[string]string{
		"X-Forwarded-For":   "198.51.100.7, 203.0.113.9, 10.0.0.2",
		"X-Forwarded-Proto": "https",
		"X-Forwarded-Host":  "nucleus.example.com",
	}
	for _, tc := range []struct {
		name string
		peer string
		hdr  map[string]string
		want RequestInfo
	}{
		{"untrusted peer ignores headers", "192.0.2.1", fwd, RequestInfo{"192.0.2.1", false, "internal:7070"}},
		{"trusted peer: rightmost untrusted", "10.1.2.3", fwd, RequestInfo{"203.0.113.9", true, "nucleus.example.com"}},
		{"trusted peer, no headers", "10.1.2.3", nil, RequestInfo{"10.1.2.3", false, "internal:7070"}},
		{"every hop trusted: leftmost", "10.1.2.3", map[string]string{"X-Forwarded-For": "10.9.9.9, 10.0.0.2"}, RequestInfo{"10.9.9.9", false, "internal:7070"}},
		// Each header is judged on its own: a bad one keeps the peer's value
		// for what it carries, and the others still apply.
		{"malformed XFF keeps a valid proto", "10.1.2.3", map[string]string{"X-Forwarded-For": "evil, 10.0.0.2", "X-Forwarded-Proto": "https"}, RequestInfo{"10.1.2.3", true, "internal:7070"}},
		{"unknown proto keeps a valid XFF", "10.1.2.3", map[string]string{"X-Forwarded-For": "203.0.113.9", "X-Forwarded-Proto": "gopher"}, RequestInfo{"203.0.113.9", false, "internal:7070"}},
		{"bad host keeps a valid XFF and proto", "10.1.2.3", map[string]string{"X-Forwarded-For": "203.0.113.9", "X-Forwarded-Proto": "https", "X-Forwarded-Host": "a b/c"}, RequestInfo{"203.0.113.9", true, "internal:7070"}},
		{"malformed client-written hop left of the client", "10.1.2.3", map[string]string{"X-Forwarded-For": "evil, 203.0.113.9, 10.0.0.2"}, RequestInfo{"203.0.113.9", false, "internal:7070"}},
		{"ip:port hop reached first: peer", "10.1.2.3", map[string]string{"X-Forwarded-For": "203.0.113.9, 198.51.100.7:4000"}, RequestInfo{"10.1.2.3", false, "internal:7070"}},
		{"ip:port hop left of the client", "10.1.2.3", map[string]string{"X-Forwarded-For": "198.51.100.7:4000, 203.0.113.9"}, RequestInfo{"203.0.113.9", false, "internal:7070"}},
		{"zoned hop is a plain address", "10.1.2.3", map[string]string{"X-Forwarded-For": "fe80::1%eth0"}, RequestInfo{"fe80::1", false, "internal:7070"}},
		{"mapped hop is IPv4", "10.1.2.3", map[string]string{"X-Forwarded-For": "::ffff:203.0.113.9, ::ffff:10.0.0.2"}, RequestInfo{"203.0.113.9", false, "internal:7070"}},
		{"host with port", "10.1.2.3", map[string]string{"X-Forwarded-Host": "nucleus.example.com:8443"}, RequestInfo{"10.1.2.3", false, "nucleus.example.com:8443"}},
	} {
		if got := req(tc.peer, tc.hdr); got != tc.want {
			t.Errorf("%s: %+v, want %+v", tc.name, got, tc.want)
		}
	}
	// A trusted "http" never downgrades a connection that is itself TLS.
	r0 := httptest.NewRequest("GET", "https://internal:7070/", nil)
	r0.RemoteAddr = "10.1.2.3:4000"
	r0.Header.Set("X-Forwarded-Proto", "http")
	if got := p.info(r0); !got.Secure {
		t.Fatalf("TLS downgraded: %+v", got)
	}
	// Off: always the connection's own values.
	var off *TrustedProxies
	r := httptest.NewRequest("GET", "http://internal:7070/", nil)
	r.RemoteAddr = "10.1.2.3:4000"
	r.Header.Set("X-Forwarded-For", "203.0.113.9")
	if got := off.info(r); got != (RequestInfo{"10.1.2.3", false, "internal:7070"}) {
		t.Fatalf("off = %+v", got)
	}
}

func TestTrustedProxyZonesAndMappedPrefixes(t *testing.T) {
	p, err := ParseTrustedProxies("::ffff:10.0.0.0/104, fe80::/64")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		peer string
		want bool
	}{
		{"10.1.2.3", true}, {"::ffff:10.1.2.3", true}, {"fe80::1%eth0", true}, {"fe80::1", true},
		{"11.0.0.1", false}, {"fe81::1", false},
	} {
		r := httptest.NewRequest("GET", "http://internal:7070/", nil)
		r.RemoteAddr = "[" + tc.peer + "]:4000"
		if !strings.Contains(tc.peer, ":") {
			r.RemoteAddr = tc.peer + ":4000"
		}
		r.Header.Set("X-Forwarded-For", "203.0.113.9")
		if got := p.info(r).ClientIP == "203.0.113.9"; got != tc.want {
			t.Errorf("peer %s trusted = %v, want %v", tc.peer, got, tc.want)
		}
	}
	if _, err := ParseTrustedProxies("fe80::1%eth0"); err == nil {
		t.Error("a zoned address was accepted as a trusted proxy")
	}
}

func TestValidHost(t *testing.T) {
	for h, want := range map[string]bool{
		"nucleus.example.com": true, "nucleus.example.com:8443": true, "localhost": true, "10.0.0.1:80": true,
		"[::1]": true, "[::1]:443": true, "example.com.": true, "a_b.example": true,
		"": false, "a:b:c": false, "..": false, "a..b": false, "host:": false, "host:0": false, "host:65536": false,
		"host:99999999": false, "[::1": false, "[10.0.0.1]": false, "[::1]x": false, "-a.example": false,
		"a-.example": false, "a b": false, "a/b": false, ".": false, "[fe80::1%eth0]": false,
	} {
		if got := validHost(h); got != want {
			t.Errorf("validHost(%q) = %v, want %v", h, got, want)
		}
	}
}

// TestTrustedProxyRateLimitKeysOnTheForwardedClient: behind a trusted proxy
// every client arrives from the proxy's address, so the sign-in limiter
// must key on the forwarded client, also when another forwarded header is
// malformed. Config.TrustedProxies is wired through New.
func TestTrustedProxyRateLimitKeysOnTheForwardedClient(t *testing.T) {
	tp, _ := ParseTrustedProxies("192.0.2.0/24")
	s := newServerWith(t, rootPassword, func(c *Config) { c.TrustedProxies = tp })
	c := s.client() // 192.0.2.1: the proxy
	from := func(client string, i int) int {
		return c.cmdWith("org.SignIn", map[string]string{"username": fmt.Sprintf("user%d", i), "password": "wrong password!"},
			map[string]string{"X-Forwarded-For": client, "X-Forwarded-Proto": "gopher"}).Code
	}
	for i := range 5 {
		if code := from("203.0.113.10", i); code != 401 {
			t.Fatalf("failure %d = %d", i+1, code)
		}
	}
	if code := from("203.0.113.10", 5); code != 429 {
		t.Fatalf("6th from the same client = %d, want 429", code)
	}
	// Another client behind the same proxy is not locked out.
	if code := from("203.0.113.11", 6); code != 401 {
		t.Fatalf("another client = %d, want 401", code)
	}
}

// TestTrustedProxyConsumers: through a trusted proxy, the session cookie is
// Secure, HSTS is sent, the Origin check uses the forwarded host, and the
// rate limiter keys on the forwarded client. From an untrusted peer the
// same headers change nothing.
func TestTrustedProxyConsumers(t *testing.T) {
	s := newServer(t, rootPassword)
	tp, _ := ParseTrustedProxies("192.0.2.0/24")
	s.h = withRequestInfo(tp, s.h)
	hdr := map[string]string{
		"X-Forwarded-For":   "203.0.113.50",
		"X-Forwarded-Proto": "https",
		"X-Forwarded-Host":  "nucleus.example.com",
		"Origin":            "https://nucleus.example.com",
	}
	c := s.client()
	rec := c.cmdWith("org.SignIn", map[string]string{"username": "root", "password": rootPassword}, hdr)
	if rec.Code != 200 {
		t.Fatalf("sign in via proxy = %d %s", rec.Code, rec.Body)
	}
	if rec.Header().Get("Strict-Transport-Security") == "" {
		t.Fatal("no HSTS through an https proxy")
	}
	ck := rec.Result().Cookies()
	if len(ck) == 0 || !ck[0].Secure {
		t.Fatal("session cookie not Secure through an https proxy")
	}

	// The same headers from an untrusted peer: the forwarded origin does not
	// match the request's own host, so a public command is refused.
	u := s.client()
	u.ip = "198.51.100.1"
	rec = u.cmdWith("org.SignIn", map[string]string{"username": "root", "password": rootPassword}, hdr)
	if rec.Code != 403 || rec.Header().Get("Strict-Transport-Security") != "" {
		t.Fatalf("untrusted forwarded = %d hsts=%q", rec.Code, rec.Header().Get("Strict-Transport-Security"))
	}
}
