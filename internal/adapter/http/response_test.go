package http

import (
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Each pipeline code keeps its status, and the body names it with its message
// and details. Any other error says nothing about itself.
func TestErrorResponses(t *testing.T) {
	c, d := recordedServer(t)
	status := map[pipeline.Code]int{
		pipeline.CodeUnauthenticated: 401, pipeline.CodeNotFound: 404, pipeline.CodeForbidden: 403,
		pipeline.CodeStaleRevision: 409, pipeline.CodeValidation: 400, pipeline.CodeConflict: 409,
		pipeline.CodeLocked: 423, pipeline.CodeNonAI: 403, pipeline.CodeTrashed: 410,
		pipeline.CodeTooLarge: 413, pipeline.CodeRateLimited: 429, pipeline.CodeUnavailable: 503,
	}
	check := func(what string, err error, wantStatus int, wantBody string) {
		t.Helper()
		direct := httptest.NewRecorder()
		WriteError(direct, err)
		d.err = err
		for by, rec := range map[string]*httptest.ResponseRecorder{"WriteError": direct, "a command": c.cmd(kb.CmdCreatePage, map[string]any{})} {
			if rec.Code != wantStatus || strings.TrimSpace(rec.Body.String()) != wantBody ||
				rec.Header().Get("Content-Type") != "application/json; charset=utf-8" || rec.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("%s by %s = %d %s %v, want %d %s", what, by, rec.Code, rec.Body, rec.Header(), wantStatus, wantBody)
			}
		}
	}
	for _, code := range pipeline.Codes {
		if status[code] == 0 {
			t.Errorf("%s: name its status here", code)
		}
		plain := pipeline.Errorf(code, "why")
		check(string(code), plain, status[code], fmt.Sprintf(`{"code":%q,"message":"why"}`, code))
		check("wrapped "+string(code), fmt.Errorf("saving: %w", plain.WithDetails(map[string]any{"reason": "x"})), status[code],
			fmt.Sprintf(`{"code":%q,"message":"why","details":{"reason":"x"}}`, code))
	}
	check("another error", errors.New("disk path and secrets"), 503, `{"code":"unavailable","message":"internal error"}`)
	rec := httptest.NewRecorder()
	WriteError(rec, pipeline.Errorf("strange", "why"))
	if rec.Code != 500 {
		t.Errorf("a code with no status = %d", rec.Code)
	}
}
