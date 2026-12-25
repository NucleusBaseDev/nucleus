package http

import (
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

// The notices are public: no session, no token, and no gate before set-up.
func TestLicencesArePublic(t *testing.T) {
	const text = "Nucleus: licences and third-party notices\n"
	h := New(Config{Static: fstest.MapFS{licencesFile: {Data: []byte(text)}}})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/third-party-licences.txt", nil))
	if rec.Code != 200 || rec.Body.String() != text {
		t.Fatalf("GET = %d %q", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Errorf("content type = %q", ct)
	}
}

func TestReadLicences(t *testing.T) {
	built := fstest.MapFS{"dist/" + licencesFile: {Data: []byte("text")}}
	if text, err := readLicences(built, "dist/"+licencesFile); err != nil || string(text) != "text" {
		t.Errorf("built = %q, %v", text, err)
	}
	if _, err := readLicences(fstest.MapFS{}, "dist/"+licencesFile); err == nil || !strings.Contains(err.Error(), "make build") {
		t.Errorf("not built: %v", err)
	}
}
