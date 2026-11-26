package http

import (
	"encoding/json"
	"log/slog"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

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
