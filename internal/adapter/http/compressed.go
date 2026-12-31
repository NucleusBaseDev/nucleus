package http

import (
	"io/fs"
	"mime"
	nethttp "net/http"
	"path"
	"strconv"
	"strings"
)

// encodings are the compressed copies the web build writes beside its text
// files (web/scripts/compress.ts), the smallest first.
var encodings = []encoding{{"br", ".br"}, {"gzip", ".gz"}}

type encoding struct{ name, ext string }

// compressed is the copies one file has, in the order of encodings.
type compressed []encoding

// compressedCopies finds the copies in a web build. A build without them (a
// test's, or one made before a file was compressed) is served as it is. Only
// the build's own files are here, so nothing private is ever compressed.
func compressedCopies(static fs.FS) map[string]compressed {
	out := map[string]compressed{}
	// A folder that can't be read has no copies: its files are served plain.
	_ = fs.WalkDir(static, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		for _, e := range encodings {
			if _, err := fs.Stat(static, name+e.ext); err == nil {
				out[name] = append(out[name], e)
			}
		}
		return nil
	})
	return out
}

// pick is the first copy the client accepts. The plain file wins when the
// client accepts none, or refuses each with q=0.
func (c compressed) pick(accept []string) (encoding, bool) {
	accepted := acceptedEncodings(accept)
	for _, e := range c {
		ok, named := accepted[e.name]
		if !named {
			ok = accepted["*"]
		}
		if ok {
			return e, true
		}
	}
	return encoding{}, false
}

// acceptedEncodings reads Accept-Encoding: whether each coding it names is
// accepted (any q above 0).
func acceptedEncodings(accept []string) map[string]bool {
	out := map[string]bool{}
	for part := range strings.SplitSeq(strings.Join(accept, ","), ",") {
		name, params, _ := strings.Cut(part, ";")
		name = strings.ToLower(strings.TrimSpace(name))
		if name == "" {
			continue
		}
		ok := true
		if key, q, found := strings.Cut(params, "="); found && strings.EqualFold(strings.TrimSpace(key), "q") {
			v, err := strconv.ParseFloat(strings.TrimSpace(q), 64)
			ok = err == nil && v > 0
		}
		out[name] = ok
	}
	return out
}

// serveCompressed writes a file's compressed copy under the plain file's
// content type. It is false, with nothing written, when it can't.
func serveCompressed(w nethttp.ResponseWriter, static fs.FS, name string, e encoding) bool {
	body, err := fs.ReadFile(static, name+e.ext)
	if err != nil {
		return false
	}
	h := w.Header()
	if h.Get("Content-Type") == "" {
		ctype := mime.TypeByExtension(path.Ext(name))
		if ctype == "" {
			// Sniffing would see the compressed bytes: let the plain file go out.
			return false
		}
		h.Set("Content-Type", ctype)
	}
	h.Set("Content-Encoding", e.name)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	// A write that fails means the client is gone.
	_, _ = w.Write(body)
	return true
}
