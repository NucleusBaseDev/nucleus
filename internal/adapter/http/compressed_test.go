package http

import (
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestCompressedFiles(t *testing.T) {
	h := New(Config{Static: fstest.MapFS{
		"index.html":              {Data: []byte("<!doctype html>")},
		"assets/app-1.js":         {Data: []byte("plain js")},
		"assets/app-1.js.br":      {Data: []byte("br js")},
		"assets/app-1.js.gz":      {Data: []byte("gzip js")},
		"assets/font-1.woff2":     {Data: []byte("font")},
		"manifest.webmanifest":    {Data: []byte("{}")},
		"manifest.webmanifest.gz": {Data: []byte("gzip manifest")},
	}})
	const immutable = "public, max-age=31536000, immutable"
	for _, c := range []struct {
		name, path, accept      string
		body, encoding, caching string
		varies                  bool
	}{
		{"a browser gets Brotli", "/assets/app-1.js", "gzip, deflate, br, zstd", "br js", "br", immutable, true},
		{"gzip when there is no Brotli", "/assets/app-1.js", "gzip", "gzip js", "gzip", immutable, true},
		{"neither", "/assets/app-1.js", "", "plain js", "", immutable, true},
		{"only an encoding there is no copy of", "/assets/app-1.js", "zstd", "plain js", "", immutable, true},
		{"refused with q=0", "/assets/app-1.js", "br;q=0, gzip; q=0.5", "gzip js", "gzip", immutable, true},
		{"a refusal beats the wildcard", "/assets/app-1.js", "*, br;q=0", "gzip js", "gzip", immutable, true},
		{"everything refused", "/assets/app-1.js", "*;q=0", "plain js", "", immutable, true},
		{"only the copy it has", "/manifest.webmanifest", "br, gzip", "gzip manifest", "gzip", "no-cache", true},
		{"a file without copies", "/assets/font-1.woff2", "br, gzip", "font", "", immutable, false},
		{"the shell", "/o/x", "br, gzip", "<!doctype html>", "", "no-cache", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			get := func(accept string) *httptest.ResponseRecorder {
				req := httptest.NewRequest("GET", c.path, nil)
				if accept != "" {
					req.Header.Set("Accept-Encoding", accept)
				}
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				return rec
			}
			rec, plain := get(c.accept), get("")
			head := rec.Header()
			if rec.Code != 200 || rec.Body.String() != c.body || head.Get("Content-Encoding") != c.encoding {
				t.Fatalf("got %d %q, encoding %q", rec.Code, rec.Body.String(), head.Get("Content-Encoding"))
			}
			if got := head.Get("Cache-Control"); got != c.caching {
				t.Errorf("Cache-Control = %q", got)
			}
			if got := head.Get("Vary") == "Accept-Encoding"; got != c.varies {
				t.Errorf("Vary = %q", head.Get("Vary"))
			}
			if got, want := head.Get("Content-Type"), plain.Header().Get("Content-Type"); got != want {
				t.Errorf("Content-Type = %q, the plain file has %q", got, want)
			}
		})
	}
}

// A private answer is never compressed, whatever the browser accepts.
func TestPrivateAnswersAreNotCompressed(t *testing.T) {
	c := newServer(t, rootPassword).client()
	if rec := c.signIn(rootPassword); rec.Code != 200 {
		t.Fatalf("sign in = %d %s", rec.Code, rec.Body)
	}
	rec := c.do("GET", "/api/v1/session", nil, map[string]string{"Accept-Encoding": "br, gzip"})
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "csrfToken") || rec.Header().Get("Content-Encoding") != "" {
		t.Fatalf("session = %d, encoding %q: %s", rec.Code, rec.Header().Get("Content-Encoding"), rec.Body)
	}
}
