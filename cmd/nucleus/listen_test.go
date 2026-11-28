package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"log/slog"
	"math/big"
	"net"
	nethttp "net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/acme"

	httpadapter "github.com/NucleusBaseDev/nucleus/internal/adapter/http"
)

func TestDomainConfig(t *testing.T) {
	t.Setenv("NUCLEUS_DOMAIN", "")
	t.Setenv("NUCLEUS_LISTEN", "")
	t.Setenv("NUCLEUS_HTTPS_LISTEN", "")
	t.Setenv("NUCLEUS_HTTP_LISTEN", "")
	c, err := parseServe([]string{"--domain", "Nucleus.Example.com."}, &bytes.Buffer{})
	if err != nil || c.domain != "nucleus.example.com" || c.httpsListen != ":443" || c.httpListen != ":80" {
		t.Fatalf("flag domain = %+v, %v", c, err)
	}
	t.Setenv("NUCLEUS_DOMAIN", "env.example.com")
	t.Setenv("NUCLEUS_HTTPS_LISTEN", "127.0.0.1:8443")
	t.Setenv("NUCLEUS_HTTP_LISTEN", "127.0.0.1:8080")
	// With a domain the plain listen address is not used, so it may be public.
	c, err = parseServe([]string{"--listen", "0.0.0.0:7070"}, &bytes.Buffer{})
	if err != nil || c.domain != "env.example.com" || c.httpsListen != "127.0.0.1:8443" || c.httpListen != "127.0.0.1:8080" {
		t.Fatalf("env domain = %+v, %v", c, err)
	}
	for _, bad := range []string{"https://x.example.com", "x.example.com:443", "localhost", "*.example.com", "a..b", "-a.example.com", "x.example.com/p"} {
		if _, err := parseServe([]string{"--domain", bad}, &bytes.Buffer{}); err == nil {
			t.Errorf("domain %q accepted", bad)
		}
	}
}

func TestPlainHTTPOnlyOnLoopback(t *testing.T) {
	t.Setenv("NUCLEUS_DOMAIN", "")
	for _, ok := range []string{"127.0.0.1:7070", "127.0.0.1:0", "localhost:7070", "[::1]:7070"} {
		if _, err := parseServe([]string{"--listen", ok}, &bytes.Buffer{}); err != nil {
			t.Errorf("listen %q refused: %v", ok, err)
		}
	}
	for _, bad := range []string{"0.0.0.0:7070", ":7070", "[::]:7070", "192.0.2.1:7070", "example.com:7070", "nonsense"} {
		_, err := parseServe([]string{"--listen", bad}, &bytes.Buffer{})
		if err == nil || !strings.Contains(err.Error(), "set a domain") {
			t.Errorf("listen %q: err %v", bad, err)
		}
	}
	// serve exits with the error before opening anything.
	dir := filepath.Join(t.TempDir(), "data")
	var out bytes.Buffer
	if code := run([]string{"serve", "--data", dir, "--listen", "0.0.0.0:0"}, &out, &out); code != 1 || !strings.Contains(out.String(), "set a domain") {
		t.Fatalf("public listen: code %d out %q", code, out.String())
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("data dir created before refusing: %v", err)
	}
}

const testDomain = "nucleus.test"

// cachedCert writes a certificate for domain into data/certs in autocert's
// cache format (key, then chain), as if an earlier run had obtained it, and
// returns a pool that trusts it.
func cachedCert(t *testing.T, dataDir, domain string) *x509.CertPool {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: domain},
		DNSNames:     []string{domain},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(365 * 24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IsCA:         true, BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	_ = pem.Encode(&buf, &pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	_ = pem.Encode(&buf, &pem.Block{Type: "CERTIFICATE", Bytes: der})
	dir := filepath.Join(dataDir, "certs")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, domain), buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	leaf, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	return pool
}

// domainRig serves the real handler in domain mode on loopback ports, with a
// cached certificate and an ACME directory that counts every call.
type domainRig struct {
	https, http string
	pool        *x509.CertPool
	acmeCalls   *atomic.Int64
	dataDir     string
}

func startDomain(t *testing.T) *domainRig {
	t.Helper()
	dataDir := t.TempDir()
	r := &domainRig{pool: cachedCert(t, dataDir, testDomain), acmeCalls: &atomic.Int64{}, dataDir: dataDir}
	acmeSrv := httptest.NewServer(nethttp.HandlerFunc(func(w nethttp.ResponseWriter, _ *nethttp.Request) {
		r.acmeCalls.Add(1)
		nethttp.Error(w, "no ACME in tests", nethttp.StatusServiceUnavailable)
	}))
	t.Cleanup(acmeSrv.Close)

	cfg := config{dataDir: dataDir, domain: testDomain, httpsListen: "127.0.0.1:0", httpListen: "127.0.0.1:0"}
	log := slog.New(slog.DiscardHandler)
	eps, m, err := domainEndpoints(cfg, httpadapter.New(httpadapter.Config{Logger: log}), log)
	if err != nil {
		t.Fatal(err)
	}
	m.Client = &acme.Client{DirectoryURL: acmeSrv.URL}
	r.https, r.http = eps[0].ln.Addr().String(), eps[1].ln.Addr().String()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- serveAll(ctx, eps, func() {}, log) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("serveAll: %v", err)
		}
	})
	return r
}

// client dials addr whatever the URL's host, and never follows redirects.
func (r *domainRig) client(addr string, tlsCfg *tls.Config) *nethttp.Client {
	return &nethttp.Client{
		Timeout: 10 * time.Second,
		Transport: &nethttp.Transport{
			DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, network, addr)
			},
			TLSClientConfig:   tlsCfg,
			ForceAttemptHTTP2: true,
		},
		CheckRedirect: func(*nethttp.Request, []*nethttp.Request) error { return nethttp.ErrUseLastResponse },
	}
}

func TestDomainServesHTTPS(t *testing.T) {
	r := startDomain(t)
	c := r.client(r.https, &tls.Config{RootCAs: r.pool, ServerName: testDomain})
	res, err := c.Get("https://" + testDomain + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != 200 || !strings.Contains(string(body), `"ok"`) {
		t.Fatalf("healthz over TLS = %d %q", res.StatusCode, body)
	}
	if res.TLS == nil || res.TLS.Version < tls.VersionTLS12 {
		t.Fatalf("TLS state = %+v", res.TLS)
	}
	if res.Header.Get("Strict-Transport-Security") != "max-age=31536000" || res.Header.Get("Content-Security-Policy") == "" {
		t.Fatalf("headers = %v", res.Header)
	}
	// Restart: the cached certificate was used, no ACME order was placed.
	if n := r.acmeCalls.Load(); n != 0 {
		t.Fatalf("ACME called %d times with a cached certificate", n)
	}

	// TLS older than 1.2 is refused.
	old := r.client(r.https, &tls.Config{RootCAs: r.pool, ServerName: testDomain, MinVersion: tls.VersionTLS10, MaxVersion: tls.VersionTLS11})
	if res, err := old.Get("https://" + testDomain + "/healthz"); err == nil {
		_ = res.Body.Close()
		t.Fatal("TLS 1.1 accepted")
	}
}

func TestDomainRefusesOtherNames(t *testing.T) {
	r := startDomain(t)
	// "" is a handshake with no SNI at all.
	for _, sni := range []string{"other.test", "www." + testDomain, ""} {
		conn, err := tls.Dial("tcp", r.https, &tls.Config{ServerName: sni, InsecureSkipVerify: true})
		if err == nil {
			_ = conn.Close()
			t.Fatalf("handshake for %s succeeded", sni)
		}
		if sni == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(r.dataDir, "certs", sni)); !os.IsNotExist(err) {
			t.Errorf("certificate cached for %s", sni)
		}
	}
	if n := r.acmeCalls.Load(); n != 0 {
		t.Fatalf("ACME called %d times for other names", n)
	}
}

func TestDomainHTTPRedirectsAndAnswersACME(t *testing.T) {
	r := startDomain(t)
	c := r.client(r.http, nil)
	// Any Host header, even another name, redirects to the configured domain.
	for _, host := range []string{testDomain, "evil.test"} {
		for _, method := range []string{"GET", "POST"} {
			req, _ := nethttp.NewRequest(method, "http://"+host+"/o/x/page/y?a=1&b=2", nil)
			res, err := c.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			_ = res.Body.Close()
			if res.StatusCode != nethttp.StatusPermanentRedirect || res.Header.Get("Location") != "https://"+testDomain+"/o/x/page/y?a=1&b=2" {
				t.Errorf("%s http://%s = %d %q", method, host, res.StatusCode, res.Header.Get("Location"))
			}
			if res.Header.Get("Strict-Transport-Security") != "" || res.Header.Get("X-Content-Type-Options") != "nosniff" {
				t.Errorf("redirect headers = %v", res.Header)
			}
		}
	}
	// ACME HTTP-01 challenges are answered by autocert, not redirected. An
	// unknown token is a 404 from the challenge handler.
	res, err := c.Get("http://" + testDomain + "/.well-known/acme-challenge/some-token")
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != nethttp.StatusNotFound {
		t.Fatalf("challenge = %d %q", res.StatusCode, res.Header.Get("Location"))
	}
	// /healthz on :80 is redirected too (no plain-HTTP content).
	res, err = c.Get("http://127.0.0.1/healthz")
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != nethttp.StatusPermanentRedirect {
		t.Fatalf("healthz over HTTP = %d", res.StatusCode)
	}
}

// A listener that dies makes serveAll return an error (so systemd restarts
// the service) and shuts the other endpoint down, without ctx being done.
func TestServeAllFailsWhenAnEndpointDies(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	h := nethttp.HandlerFunc(func(w nethttp.ResponseWriter, _ *nethttp.Request) {})
	var eps []endpoint
	for range 2 {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		eps = append(eps, endpoint{srv: newServer(h, log), ln: ln})
	}
	alive := eps[1].ln.Addr().String()
	done := make(chan error, 1)
	go func() { done <- serveAll(context.Background(), eps, func() {}, log) }()
	_ = eps[0].ln.Close()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("serveAll returned nil after a listener died")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serveAll kept running after a listener died")
	}
	if conn, err := net.DialTimeout("tcp", alive, time.Second); err == nil {
		_ = conn.Close()
		t.Fatal("the other endpoint is still listening")
	}
}
