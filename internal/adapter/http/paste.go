package http

import (
	"crypto/subtle"
	"errors"
	"io"
	nethttp "net/http"

	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// pasteMarkdown is POST /api/v1/paste/markdown (FR-28, AD-8): the raw body
// is Markdown text pasted into an editor, and the answer `{"doc": tree}` is
// that text as internal/doc's canonical parser reads it, with fresh block
// ids and nothing resolved. It writes nothing and reads no stored data, but
// needs the session and its CSRF token, like a command (AD-33).
func (a *api) pasteMarkdown(w nethttp.ResponseWriter, r *nethttp.Request) {
	s, ok, err := a.session(r)
	if err != nil {
		WriteError(w, err)
		return
	}
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeUnauthenticated, "no valid session"))
		return
	}
	if got, want := r.Header.Get(csrfHeader), csrfToken(s.raw); subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		WriteError(w, pipeline.Errorf(pipeline.CodeForbidden, "missing or wrong CSRF token"))
		return
	}
	body, err := io.ReadAll(nethttp.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		var tooBig *nethttp.MaxBytesError
		if errors.As(err, &tooBig) {
			WriteError(w, pipeline.Errorf(pipeline.CodeTooLarge, "body over %d bytes", maxBody))
			return
		}
		WriteError(w, pipeline.Errorf(pipeline.CodeValidation, "unreadable body"))
		return
	}
	tree, err := kb.PasteMarkdown(string(body))
	if err != nil {
		WriteError(w, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"doc": tree})
}
