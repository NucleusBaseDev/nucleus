package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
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

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/crypto/acme"

	httpadapter "github.com/NucleusBaseDev/nucleus/internal/adapter/http"
)

func TestBodyDeadlineAndStreamingResponse(t *testing.T) {
	h := bodyReadDeadline(nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		if _, err := io.ReadAll(r.Body); err != nil {
			nethttp.Error(w, "body timeout", nethttp.StatusRequestTimeout)
			return
		}
		_, _ = io.WriteString(w, "first\n")
		w.(nethttp.Flusher).Flush()
		time.Sleep(120 * time.Millisecond)
		_, _ = io.WriteString(w, "last\n")
	}), 40*time.Millisecond)
	s := httptest.NewTLSServer(h)
	defer s.Close()

	conn, err := tls.Dial("tcp", s.Listener.Addr().String(), s.Client().Transport.(*nethttp.Transport).TLSClientConfig)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	_, _ = io.WriteString(conn, "POST /mcp HTTP/1.1\r\nHost: example.test\r\nContent-Length: 10\r\n\r\nx")
	res, err := nethttp.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != nethttp.StatusRequestTimeout {
		t.Fatalf("slow body status = %d", res.StatusCode)
	}

	res, err = s.Client().Post(s.URL+"/mcp", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil || string(body) != "first\nlast\n" {
		t.Fatalf("stream = %q, %v", body, err)
	}
}

type eofReadProbe struct {
	reader io.Reader
	sawEOF bool
}

func (p *eofReadProbe) Read(buf []byte) (int, error) {
	n, err := p.reader.Read(buf)
	if errors.Is(err, io.EOF) {
		p.sawEOF = true
	}
	return n, err
}

func TestHTTP2BodyDeadlineAndJSONStreaming(t *testing.T) {
	const deadline = 100 * time.Millisecond
	h := bodyReadDeadline(nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		w.Header().Set("X-Test-Peer", r.RemoteAddr)
		if r.ProtoMajor != 2 {
			nethttp.Error(w, "expected HTTP/2", nethttp.StatusHTTPVersionNotSupported)
			return
		}
		var input map[string]any
		probe := &eofReadProbe{reader: r.Body}
		if err := json.NewDecoder(probe).Decode(&input); err != nil {
			nethttp.Error(w, "body timeout", nethttp.StatusRequestTimeout)
			return
		}
		if probe.sawEOF {
			w.Header().Set("X-Read-EOF", "yes")
		} else {
			w.Header().Set("X-Read-EOF", "no")
		}
		_, _ = io.WriteString(w, "first\n")
		w.(nethttp.Flusher).Flush()
		time.Sleep(3 * deadline)
		_, _ = io.WriteString(w, "last\n")
	}), deadline)
	s := httptest.NewUnstartedServer(h)
	s.EnableHTTP2 = true
	s.StartTLS()
	defer s.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	request, err := nethttp.NewRequestWithContext(ctx, nethttp.MethodPost, s.URL+"/mcp", strings.NewReader(`{"value":1}`))
	if err != nil {
		t.Fatal(err)
	}
	stream, err := s.Client().Do(request)
	if err != nil {
		t.Fatalf("stream request: %v", err)
	}
	defer stream.Body.Close()
	streamReader := bufio.NewReader(stream.Body)
	first, err := streamReader.ReadString('\n')
	if err != nil || first != "first\n" {
		t.Fatalf("first stream chunk %q, error %v", first, err)
	}

	reader, writer := io.Pipe()
	defer writer.Close()
	request, err = nethttp.NewRequestWithContext(ctx, nethttp.MethodPost, s.URL+"/mcp", reader)
	if err != nil {
		t.Fatal(err)
	}
	go func() { _, _ = io.WriteString(writer, `{"value":`) }()
	response, err := s.Client().Do(request)
	if err != nil {
		t.Fatalf("stalled request: %v", err)
	}
	_ = response.Body.Close()
	if response.ProtoMajor != 2 || response.StatusCode != nethttp.StatusRequestTimeout || response.Header.Get("X-Test-Peer") != stream.Header.Get("X-Test-Peer") {
		t.Fatalf("stalled request: protocol %s, status %d, peer %q; stream peer %q", response.Proto, response.StatusCode, response.Header.Get("X-Test-Peer"), stream.Header.Get("X-Test-Peer"))
	}

	body, err := io.ReadAll(streamReader)
	if stream.ProtoMajor != 2 || stream.Header.Get("X-Read-EOF") != "no" || err != nil || string(body) != "last\n" {
		t.Fatalf("protocol %s, EOF %s, remaining stream %q, error %v", stream.Proto, stream.Header.Get("X-Read-EOF"), body, err)
	}
}

func TestBodyDeadlineWithMCPClientStream(t *testing.T) {
	for _, http2 := range []bool{false, true} {
		name := "http1"
		if http2 {
			name = "http2"
		}
		t.Run(name, func(t *testing.T) {
			const deadline = 100 * time.Millisecond
			server := sdk.NewServer(&sdk.Implementation{Name: "test", Version: "1"}, nil)
			sdk.AddTool(server, &sdk.Tool{Name: "slow"}, func(ctx context.Context, req *sdk.CallToolRequest, _ any) (*sdk.CallToolResult, any, error) {
				if err := req.Session.NotifyProgress(ctx, &sdk.ProgressNotificationParams{ProgressToken: req.Params.GetProgressToken(), Progress: 1}); err != nil {
					return nil, nil, err
				}
				time.Sleep(3 * deadline)
				if err := req.Session.NotifyProgress(ctx, &sdk.ProgressNotificationParams{ProgressToken: req.Params.GetProgressToken(), Progress: 2}); err != nil {
					return nil, nil, err
				}
				return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "finished"}}}, nil, nil
			})
			h := sdk.NewStreamableHTTPHandler(func(*nethttp.Request) *sdk.Server { return server }, &sdk.StreamableHTTPOptions{Stateless: true})
			var protocol atomic.Int32
			wrapped := nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
				protocol.Store(int32(r.ProtoMajor))
				h.ServeHTTP(w, r)
			})
			s := httptest.NewUnstartedServer(bodyReadDeadline(wrapped, deadline))
			s.EnableHTTP2 = http2
			s.StartTLS()
			defer s.Close()

			notifications := make(chan float64, 2)
			client := sdk.NewClient(&sdk.Implementation{Name: "test-client", Version: "1"}, &sdk.ClientOptions{
				ProgressNotificationHandler: func(_ context.Context, req *sdk.ProgressNotificationClientRequest) {
					notifications <- req.Params.Progress
				},
			})
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			session, err := client.Connect(ctx, &sdk.StreamableClientTransport{Endpoint: s.URL, HTTPClient: s.Client(), DisableStandaloneSSE: true}, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			result, err := session.CallTool(ctx, &sdk.CallToolParams{Name: "slow", Meta: sdk.Meta{"progressToken": "test"}})
			wantProtocol := int32(1)
			if http2 {
				wantProtocol = 2
			}
			if err != nil || result.IsError || protocol.Load() != wantProtocol {
				t.Fatalf("tool result = %#v, error = %v, HTTP major = %d (want %d)", result, err, protocol.Load(), wantProtocol)
			}
			seen := map[float64]bool{}
			for range 2 {
				select {
				case progress := <-notifications:
					seen[progress] = true
				case <-ctx.Done():
					t.Fatalf("missing progress notifications: got %v", seen)
				}
			}
			if !seen[1] || !seen[2] {
				t.Fatalf("progress notifications = %v, want 1 and 2", seen)
			}
		})
	}
}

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

func TestParseServeTrustedProxies(t *testing.T) {
	t.Setenv("NUCLEUS_TRUSTED_PROXIES", "")
	c, err := parseServe(nil, &bytes.Buffer{})
	if err != nil || c.trustedProxies != nil {
		t.Fatalf("default = %v %v, want off", c.trustedProxies, err)
	}
	t.Setenv("NUCLEUS_TRUSTED_PROXIES", "127.0.0.1/32")
	if c, err = parseServe(nil, &bytes.Buffer{}); err != nil || c.trustedProxies.String() != "127.0.0.1/32" {
		t.Fatalf("env = %v %v", c.trustedProxies, err)
	}
	// The flag wins over the environment.
	if c, err = parseServe([]string{"--trusted-proxies", "10.0.0.0/8"}, &bytes.Buffer{}); err != nil || c.trustedProxies.String() != "10.0.0.0/8" {
		t.Fatalf("flag = %v %v", c.trustedProxies, err)
	}
	if _, err := parseServe([]string{"--trusted-proxies", "nope"}, &bytes.Buffer{}); err == nil {
		t.Fatal("bad proxy list accepted")
	}
}
