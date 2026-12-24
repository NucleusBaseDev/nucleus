package http

import (
	"errors"
	"io"
	nethttp "net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// writeRoutes are the routes that take a body.
var writeRoutes = map[string]string{
	"/api/v1/cmd/{name}":      "POST",
	"/api/v1/paste/markdown":  "POST",
	"/api/v1/theme-assets":    "POST",
	"/api/v1/o/{orgId}/files": "POST",
	"/api/backup/s3":          "PUT",
	"/api/backup/runs":        "POST",
}

// everyRoute lists the adapter's routes as method and path, each path
// parameter filled with an id that names nothing.
func everyRoute(t *testing.T) [][2]string {
	t.Helper()
	id := newID()
	fill := func(pattern string) string {
		parts := strings.Split(pattern, "/")
		for i, p := range parts {
			switch {
			case p == "{name}":
				parts[i] = "kb.CreatePage"
			case strings.HasPrefix(p, "{"):
				parts[i] = id
			}
		}
		return strings.Join(parts, "/")
	}
	var out [][2]string
	for _, p := range ReadRoutes() {
		out = append(out, [2]string{"GET", fill(p)})
	}
	for p, method := range writeRoutes {
		out = append(out, [2]string{method, fill(p)})
	}
	if len(out) < 40 {
		t.Fatalf("only %d routes: the server doesn't serve everything", len(out))
	}
	return out
}

// unread is a body that a refused request must leave alone.
type unread struct{ read bool }

func (u *unread) Read([]byte) (int, error) {
	u.read = true
	return 0, errors.New("the body was read")
}

// send serves one request with the client's cookies.
func (c *client) send(method, path string, body io.Reader, hdr map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, body)
	req.RemoteAddr = c.ip + ":5555"
	for _, ck := range c.cookies {
		req.AddCookie(ck)
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	c.s.h.ServeHTTP(rec, req)
	return rec
}

// A method that a path doesn't serve never reaches a handler, whoever asks.
func TestRoutesRefuseOtherMethods(t *testing.T) {
	root := newAPITour(t).client
	served := map[string]map[string]bool{}
	for _, r := range everyRoute(t) {
		if served[r[1]] == nil {
			served[r[1]] = map[string]bool{}
		}
		served[r[1]][r[0]] = true
	}
	for path, methods := range served {
		for _, method := range []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"} {
			if methods[method] {
				continue
			}
			for who, c := range map[string]*client{"signed in": root, "signed out": root.s.client()} {
				body := &unread{}
				rec := c.send(method, path, body, map[string]string{csrfHeader: c.csrf, "Origin": "https://evil.example"})
				status, code := 404, "not_found"
				if strings.HasPrefix(path, "/files/") {
					status, code = 405, "validation" // the web app's answer
				}
				if rec.Code != status || errOf(t, rec).Code != code || body.read {
					t.Errorf("%s %s %s = %d %s (body read: %v)", who, method, path, rec.Code, rec.Body, body.read)
				}
			}
		}
	}
}

// Without a valid session every route but the session read is refused, before
// its body is read and with one answer whatever the path names.
func TestRoutesRefuseSignedOut(t *testing.T) {
	s := newAPITour(t).s
	for _, r := range everyRoute(t) {
		if r[1] == "/api/v1/session" {
			continue
		}
		for name, cookie := range map[string]string{"no cookie": "", "malformed": "x", "unknown": strings.Repeat("A", 43)} {
			for _, origin := range []string{"", "https://evil.example"} {
				c, body := s.client(), &unread{}
				if cookie != "" {
					c.cookies[sessionCookie] = &nethttp.Cookie{Name: sessionCookie, Value: cookie}
				}
				hdr := map[string]string{csrfHeader: "x"}
				if origin != "" {
					hdr["Origin"] = origin
				}
				rec := c.send(r[0], r[1], body, hdr)
				if e := errOf(t, rec); rec.Code != 401 || e.Code != "unauthenticated" || e.Message != "no valid session" || body.read {
					t.Errorf("%s, origin %q: %s %s = %d %s (body read: %v)", name, origin, r[0], r[1], rec.Code, rec.Body, body.read)
				}
			}
		}
	}
}

// Every write needs the CSRF token, before its body is read. A signed-in
// request is judged by the token, not by its Origin.
func TestWritesNeedTheCSRFToken(t *testing.T) {
	root := newAPITour(t).client
	for _, r := range everyRoute(t) {
		if r[0] == "GET" {
			continue
		}
		for _, token := range []string{"", "x" + root.csrf, root.csrf[1:]} {
			body := &unread{}
			rec := root.send(r[0], r[1], body, map[string]string{csrfHeader: token})
			if e := errOf(t, rec); rec.Code != 403 || e.Message != "missing or wrong CSRF token" || body.read {
				t.Errorf("token %q: %s %s = %d %s (body read: %v)", token, r[0], r[1], rec.Code, rec.Body, body.read)
			}
		}
	}
	for _, r := range everyRoute(t) {
		own := root.send(r[0], r[1], strings.NewReader("{"), map[string]string{csrfHeader: root.csrf})
		foreign := root.send(r[0], r[1], strings.NewReader("{"), map[string]string{csrfHeader: root.csrf, "Origin": "https://evil.example"})
		if own.Code != foreign.Code {
			t.Errorf("%s %s = %d %s, from a foreign Origin %d %s", r[0], r[1], own.Code, own.Body, foreign.Code, foreign.Body)
		}
	}
}

// Until root has a password the API answers `unavailable` before anything
// else, except the session read and the root setup.
func TestRoutesWaitForSetup(t *testing.T) {
	newAPITour(t) // serves, and so names, every route
	s := newServer(t, "")
	for _, r := range everyRoute(t) {
		// A file needs a session, and there is none before setup.
		if r[1] == "/api/v1/session" || strings.HasPrefix(r[1], "/files/") {
			continue
		}
		body := &unread{}
		rec := s.client().send(r[0], r[1], body, nil)
		if e := errOf(t, rec); rec.Code != 503 || e.Details["reason"] != "setup_required" || body.read {
			t.Errorf("%s %s = %d %s (body read: %v)", r[0], r[1], rec.Code, rec.Body, body.read)
		}
	}
}
