package http

import (
	"embed"
	"errors"
	"io/fs"
	nethttp "net/http"
	"path"
	"strings"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// dist is the Vite build output (make web). The .gitkeep keeps the embed
// valid before the first build.
//
//go:embed all:dist
var dist embed.FS

// licencesFile holds the licence notices of everything in the binary
// (dev licences). Anyone may read it at /third-party-licences.txt.
const licencesFile = "third-party-licences.txt"

// Licences is the text of the licence notices, from the embedded web build.
func Licences() ([]byte, error) { return readLicences(dist, "dist/"+licencesFile) }

func readLicences(files fs.FS, name string) ([]byte, error) {
	text, err := fs.ReadFile(files, name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errors.New("the licence notices are not in this binary: it was built without the web app (run make build)")
	}
	return text, err
}

// spa serves files from the web build and falls back to index.html for
// extensionless paths outside assets/, so client routes such as
// /o/<org>/page/<id> load the app.
func spa(static fs.FS, index []byte, indexErr error) nethttp.Handler {
	files := nethttp.FileServerFS(static)
	smaller := compressedCopies(static)
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		if r.Method != nethttp.MethodGet && r.Method != nethttp.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			writeJSON(w, nethttp.StatusMethodNotAllowed,
				pipeline.Errorf(pipeline.CodeValidation, "method %s not allowed on %s", r.Method, r.URL.Path))
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name != "" && name != "index.html" {
			if st, err := fs.Stat(static, name); err == nil && !st.IsDir() {
				if strings.HasPrefix(name, "assets/") {
					// Vite content-hashes everything under assets/.
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				if name == "sw.js" || name == "manifest.webmanifest" {
					w.Header().Set("Cache-Control", "no-cache")
				}
				if name == "manifest.webmanifest" {
					w.Header().Set("Content-Type", "application/manifest+json")
				}
				if copies := smaller[name]; copies != nil {
					w.Header().Add("Vary", "Accept-Encoding")
					if c, ok := copies.pick(r.Header.Values("Accept-Encoding")); ok && serveCompressed(w, static, name, c) {
						return
					}
				}
				files.ServeHTTP(w, r)
				return
			}
			// A missing asset or file (e.g. a stale content-hashed bundle) is
			// a 404, never index.html served as JavaScript or CSS.
			if strings.HasPrefix(name, "assets/") || path.Ext(name) != "" {
				WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "no file %s", r.URL.Path))
				return
			}
		}
		if indexErr != nil {
			WriteError(w, pipeline.Errorf(pipeline.CodeUnavailable, "web app not built"))
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(index)
	})
}
