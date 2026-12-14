package http

import (
	"crypto/tls"
	"encoding/json"
	"log/slog"
	nethttp "net/http"
	"net/http/httptest"
	"os"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

func TestVideoHostsMatchCSP(t *testing.T) {
	data, err := os.ReadFile("../../../testdata/video-hosts.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors []struct {
		Origin string `json:"origin"`
	}
	if err := json.Unmarshal(data, &vectors); err != nil {
		t.Fatal(err)
	}
	wantSet := map[string]bool{}
	for _, v := range vectors {
		wantSet[v.Origin] = true
	}
	var want []string
	for origin := range wantSet {
		want = append(want, origin)
	}
	sort.Strings(want)
	var got []string
	for _, directive := range strings.Split(contentSecurityPolicy, ";") {
		fields := strings.Fields(directive)
		if len(fields) > 0 && fields[0] == "frame-src" {
			for _, value := range fields[1:] {
				if value != "'self'" {
					got = append(got, value)
				}
			}
		}
	}
	sort.Strings(got)
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("frame-src hosts = %v, fixture = %v", got, want)
	}
}

var testStatic = fstest.MapFS{
	"index.html":      {Data: []byte("<!doctype html><title>Nucleus</title>")},
	"assets/app-1.js": {Data: []byte("console.log(1)")},
	"favicon.svg":     {Data: []byte("<svg/>")},
}

func serve(t *testing.T, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	h := New(Config{Static: testStatic})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func TestHealthz(t *testing.T) {
	rec := serve(t, "GET", "/healthz")
	if rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != `{"status":"ok"}` {
		t.Fatalf("healthz = %d %q", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-Request-Id") == "" {
		t.Fatal("missing X-Request-Id")
	}
}

func TestSPAFallback(t *testing.T) {
	for _, p := range []string{"/", "/index.html", "/o/x/page/y", "/o/x/issue/ABC-1", "/o/x"} {
		rec := serve(t, "GET", p)
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), "<title>Nucleus</title>") {
			t.Errorf("GET %s = %d %q, want index.html", p, rec.Code, rec.Body.String())
		}
		if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/html") {
			t.Errorf("GET %s content-type = %q", p, rec.Header().Get("Content-Type"))
		}
	}
	for _, p := range []string{"/missing.js", "/assets/app-0ld.js", "/assets/app-0ld", "/robots.txt"} {
		rec := serve(t, "GET", p)
		if rec.Code != 404 || !strings.Contains(rec.Body.String(), `"code":"not_found"`) {
			t.Errorf("GET %s = %d %q, want 404 not_found", p, rec.Code, rec.Body.String())
		}
	}
	rec := serve(t, "GET", "/assets/app-1.js")
	if rec.Code != 200 || rec.Body.String() != "console.log(1)" {
		t.Fatalf("asset = %d %q", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("asset cache-control = %q", rec.Header().Get("Cache-Control"))
	}
}

func TestUnknownAPIIsNotFoundJSON(t *testing.T) {
	for _, m := range []string{"GET", "POST"} {
		for _, p := range []string{"/api", "/api/v1/nope", "/api/v1/cmd/kb.CreatePage", "/api/other"} {
			rec := serve(t, m, p)
			if rec.Code != 404 {
				t.Fatalf("%s %s = %d, want 404", m, p, rec.Code)
			}
			var body struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Code != "not_found" || body.Message == "" {
				t.Fatalf("%s %s body = %q", m, p, rec.Body.String())
			}
		}
	}
}

func TestPanicRecovery(t *testing.T) {
	h := recoverPanics(slog.New(slog.DiscardHandler), nethttp.HandlerFunc(func(nethttp.ResponseWriter, *nethttp.Request) { panic("boom") }))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != 500 || !strings.Contains(rec.Body.String(), `"code":"unavailable"`) {
		t.Fatalf("panic = %d %q", rec.Code, rec.Body.String())
	}
}

func TestMissingBuildIsUnavailable(t *testing.T) {
	h := New(Config{Static: fstest.MapFS{}})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != 503 {
		t.Fatalf("no build = %d", rec.Code)
	}
}

func TestSPAMethodNotAllowedIsJSON(t *testing.T) {
	rec := serve(t, "POST", "/o/x/page/y")
	if rec.Code != 405 || rec.Header().Get("Allow") != "GET, HEAD" ||
		!strings.Contains(rec.Body.String(), `"code":"validation"`) {
		t.Fatalf("POST spa = %d allow=%q %q", rec.Code, rec.Header().Get("Allow"), rec.Body.String())
	}
}

func TestEveryCodeHasStatus(t *testing.T) {
	for _, c := range pipeline.Codes {
		if _, ok := statusFor[c]; !ok {
			t.Errorf("code %s has no HTTP status", c)
		}
	}
}

// AD-33: every response, static, API, error and panic alike, carries the
// CSP, nosniff and no-referrer; HSTS only over TLS.
func TestSecurityHeaders(t *testing.T) {
	h := New(Config{Static: testStatic})
	for _, p := range []string{"/", "/assets/app-1.js", "/healthz", "/api/v1/nope", "/missing.js", "/mcp"} {
		for _, overTLS := range []bool{false, true} {
			req := httptest.NewRequest("GET", p, nil)
			if overTLS {
				req.TLS = &tls.ConnectionState{Version: tls.VersionTLS13}
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			hd := rec.Header()
			csp := hd.Get("Content-Security-Policy")
			for _, want := range []string{
				"default-src 'self'", "script-src 'self'", "style-src 'self'", "font-src 'self'", "connect-src 'self'",
				"img-src 'self' data: blob: https:",
				"frame-src 'self' https://www.youtube-nocookie.com https://player.vimeo.com https://www.loom.com;",
				"object-src 'none'", "base-uri 'none'", "form-action 'self'", "frame-ancestors 'none'",
			} {
				if !strings.Contains(csp, want) {
					t.Errorf("GET %s: CSP %q lacks %q", p, csp, want)
				}
			}
			if hd.Get("X-Content-Type-Options") != "nosniff" || hd.Get("Referrer-Policy") != "no-referrer" {
				t.Errorf("GET %s: nosniff %q, referrer %q", p, hd.Get("X-Content-Type-Options"), hd.Get("Referrer-Policy"))
			}
			if hsts := hd.Get("Strict-Transport-Security"); (hsts == "max-age=31536000") != overTLS {
				t.Errorf("GET %s (tls %v): HSTS %q", p, overTLS, hsts)
			}
		}
	}
	// A panicking handler's 500 still carries them.
	rec := httptest.NewRecorder()
	SecurityHeaders(recoverPanics(slog.New(slog.DiscardHandler), nethttp.HandlerFunc(func(nethttp.ResponseWriter, *nethttp.Request) {
		panic("boom")
	}))).ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != 500 || rec.Header().Get("Content-Security-Policy") == "" {
		t.Fatalf("panic response = %d, CSP %q", rec.Code, rec.Header().Get("Content-Security-Policy"))
	}
}

func TestHTMLPreviewPolicy(t *testing.T) {
	rec := httptest.NewRecorder()
	New(Config{Static: testStatic}).ServeHTTP(rec, httptest.NewRequest("GET", "/html-preview", nil))
	if rec.Code != 200 {
		t.Fatalf("status: %d", rec.Code)
	}
	csp := rec.Header().Get("Content-Security-Policy")
	for _, want := range []string{"sandbox allow-scripts", "script-src http: https: blob: 'unsafe-inline'", "form-action 'none'", "frame-ancestors 'self'"} {
		if !strings.Contains(csp, want) {
			t.Errorf("CSP %q lacks %q", csp, want)
		}
	}
	if strings.Contains(csp, "allow-same-origin") || strings.Contains(csp, "allow-top-navigation") || strings.Contains(csp, "allow-popups") {
		t.Fatalf("unsafe CSP: %s", csp)
	}
}

func TestShellBuild(t *testing.T) {
	version := func(binary, entry string) string {
		t.Helper()
		h := New(Config{Version: binary, Static: fstest.MapFS{
			"index.html":           {Data: []byte("<meta name=\"nucleus-build\" content=\"__NUCLEUS_BUILD__\">" + entry)},
			"sw.js":                {Data: []byte("// worker")},
			"manifest.webmanifest": {Data: []byte("{}")},
		}})
		var build string
		for _, path := range []string{"/o/x", "/api/missing", "/sw.js", "/manifest.webmanifest"} {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
			got := rec.Header().Get("X-Nucleus-Build")
			if got == "" || build != "" && got != build {
				t.Fatalf("%s build = %q, previous %q", path, got, build)
			}
			build = got
			if path == "/o/x" && !strings.Contains(rec.Body.String(), `content="`+build+`"`) {
				t.Fatal(rec.Body.String())
			}
			if path != "/api/missing" && rec.Header().Get("Cache-Control") != "no-cache" {
				t.Errorf("%s must revalidate", path)
			}
		}
		return build
	}
	build := version("one", "a")
	if build == version("two", "a") || build == version("one", "b") {
		t.Fatal("stale build identity")
	}
}
