package http

import (
	"crypto/subtle"
	"mime"
	nethttp "net/http"

	"github.com/NucleusBaseDev/nucleus/internal/files"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Uploaded files (FR-25..FR-27, AD-20): the upload route, a file's
// metadata, the instance upload limit, and /files, which serves a file's
// bytes through the page or issue named in the query.

// fileCSP is the policy of a served file: nothing in it may load or run.
const fileCSP = "default-src 'none'; sandbox"

func (a *api) fileRoutes(mux *nethttp.ServeMux) {
	if a.uploader != nil {
		mux.HandleFunc("POST /api/v1/o/{orgId}/files", a.uploadFile)
		get(mux, "/api/v1/upload-limit", a.withSession(a.getUploadLimit))
	}
	if a.files != nil {
		get(mux, "/api/v1/o/{orgId}/files/{fileId}", a.withSession(a.getFileMeta))
		get(mux, "/files/{orgId}/{fileId}", a.withSession(a.serveFile))
	}
}

// fileItem reads the item a files request names: ?page=<id> or
// ?issue=<id>, exactly one.
func fileItem(r *nethttp.Request) (files.Item, bool) {
	q := r.URL.Query()
	page, issue := q.Get("page"), q.Get("issue")
	switch {
	case page != "" && issue == "":
		return files.Item{Kind: files.KindPage, ID: page}, true
	case issue != "" && page == "":
		return files.Item{Kind: files.KindIssue, ID: issue}, true
	}
	return files.Item{}, false
}

func badItem() error {
	return pipeline.Errorf(pipeline.CodeValidation, "name the page or the issue: ?page=<id> or ?issue=<id>").
		WithDetails(map[string]any{"reason": "item"})
}

// uploadFile is POST /api/v1/o/{orgId}/files?page=|issue=&name=: the raw
// body is the file, its Content-Type the declared type. It needs the
// session and its CSRF token, like a command (AD-33).
func (a *api) uploadFile(w nethttp.ResponseWriter, r *nethttp.Request) {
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
	orgID := r.PathValue("orgId")
	if err := a.rootTrail.EnterSession(r.Context(), s.info, orgID); err != nil {
		WriteError(w, err)
		return
	}
	item, ok := fileItem(r)
	if !ok {
		WriteError(w, badItem())
		return
	}
	info, err := a.uploader.Upload(r.Context(), a.d, s.info.Actor(), orgID, item,
		r.URL.Query().Get("name"), r.Header.Get("Content-Type"), r.ContentLength, r.Body)
	if err != nil {
		WriteError(w, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"file": info})
}

// getUploadLimit is the instance upload limit in bytes, for the client's
// check before it sends a file (any signed-in user).
func (a *api) getUploadLimit(w nethttp.ResponseWriter, r *nethttp.Request, _ requestSession) {
	limit, err := a.uploader.Limit(r.Context())
	if err != nil {
		WriteError(w, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]int64{"limit": limit})
}

// getFileMeta is a file's name, size and type, read through its item.
func (a *api) getFileMeta(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	item, ok := fileItem(r)
	if !ok {
		WriteError(w, badItem())
		return
	}
	info, err := a.files.Meta(r.Context(), s.info.Actor(), r.PathValue("orgId"), r.PathValue("fileId"), item)
	if err != nil {
		WriteError(w, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"file": info})
}

// serveFile is GET /files/{orgId}/{fileId}?page=|issue=: the bytes, only
// when the session's user can read the named live item and it references
// the file (AD-20). Raster images go inline with their sniffed type;
// everything else, SVG included, is a download of application/octet-stream.
func (a *api) serveFile(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	item, ok := fileItem(r)
	if !ok {
		WriteError(w, badItem())
		return
	}
	f, blob, raster, err := a.files.Open(r.Context(), s.info.Actor(), r.PathValue("orgId"), r.PathValue("fileId"), item)
	if err != nil {
		WriteError(w, err)
		return
	}
	defer blob.Close()
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", fileCSP)
	h.Set("Cache-Control", "private, max-age=300")
	disposition := "attachment"
	if raster != "" {
		disposition = "inline"
		h.Set("Content-Type", raster)
	} else {
		h.Set("Content-Type", "application/octet-stream")
	}
	if v := mime.FormatMediaType(disposition, map[string]string{"filename": f.Name}); v != "" {
		h.Set("Content-Disposition", v)
	} else {
		h.Set("Content-Disposition", disposition)
	}
	nethttp.ServeContent(w, r, "", blob.ModTime(), blob)
}
