// Package http is the thin HTTP adapter: routing, the AD-18 error shape,
// request ids, panic recovery, the AD-33 security headers, sessions, CSRF,
// the sign-in rate limiter, the command route, the embedded web app and the
// /mcp mount. It holds no domain logic and no SQL.
package http

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	nethttp "net/http"
	"path"
	"runtime/debug"
	"strings"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/links"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
)

// dist is the Vite build output (make web). The .gitkeep keeps the embed
// valid before the first build.
//
//go:embed all:dist
var dist embed.FS

// mcpPath is where the MCP adapter is served, on the same listener as the UI.
const mcpPath = "/mcp"

// Config wires the adapter.
type Config struct {
	Logger *slog.Logger
	// Static overrides the embedded web app (tests).
	Static fs.FS
	// Dispatcher runs commands; Org serves sessions and org reads. Without
	// them only /healthz and the web app are served.
	Dispatcher Dispatcher
	Org        *org.Reader
	// KB serves the knowledge-base reads; optional.
	KB *kb.Reader
	// Issues serves the project and issue reads; optional.
	Issues *issues.Reader
	// Links serves backlinks, issue links and the title index; optional.
	Links *links.Reader
	// History serves version lists and previews; optional.
	History  *history.Reader
	Settings *settings.Reader
	// Seen receives session use (the AD-30 side-effect sink); optional.
	Seen SessionRecorder
	// MCP serves /mcp behind the setup gate (internal/adapter/mcp, which
	// authenticates by access token); optional.
	MCP nethttp.Handler
	// Now is the clock (tests); default time.Now.
	Now func() time.Time
}

// New returns the root handler.
func New(cfg Config) nethttp.Handler {
	log := cfg.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	static := cfg.Static
	if static == nil {
		sub, err := fs.Sub(dist, "dist")
		if err != nil {
			panic(err)
		}
		static = sub
	}

	mux := nethttp.NewServeMux()
	mux.HandleFunc("GET /html-preview", func(w nethttp.ResponseWriter, _ *nethttp.Request) {
		// The shell holds no user data. Its opaque-origin sandbox persists even
		// when untrusted content navigates the frame to a different document.
		w.Header().Set("Content-Security-Policy", "sandbox allow-scripts; default-src http: https: data: blob:; script-src http: https: blob: 'unsafe-inline' 'unsafe-eval'; worker-src blob:; style-src http: https: 'unsafe-inline'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'self'")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(`<!doctype html><html><head><meta charset="utf-8"></head><body><script>
addEventListener('message', function receive(event) {
  if (event.source !== parent || !event.data || typeof event.data.source !== 'string') return;
  removeEventListener('message', receive);
  parent.postMessage('nucleus-html-preview-ready', '*');
  document.open(); document.write(event.data.source); document.close();
});
</script></body></html>`))
	})
	mux.HandleFunc("GET /healthz", func(w nethttp.ResponseWriter, _ *nethttp.Request) {
		writeJSON(w, nethttp.StatusOK, map[string]string{"status": "ok"})
	})
	apiNotFound := func(w nethttp.ResponseWriter, r *nethttp.Request) {
		WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "no route for %s %s", r.Method, r.URL.Path))
	}
	mux.HandleFunc("/api", apiNotFound)
	mux.HandleFunc("/api/", apiNotFound)
	if cfg.MCP != nil {
		mux.Handle(mcpPath, cfg.MCP)
	} else {
		mux.HandleFunc(mcpPath, apiNotFound)
	}
	// Nothing lives under these: a client probing for OAuth metadata gets a
	// 404, not the web app.
	mux.HandleFunc(mcpPath+"/", apiNotFound)
	mux.HandleFunc("/.well-known/", apiNotFound)
	mux.Handle("/", spa(static))

	var h nethttp.Handler = mux
	if cfg.Dispatcher != nil && cfg.Org != nil {
		now := cfg.Now
		if now == nil {
			now = time.Now
		}
		a := &api{d: cfg.Dispatcher, org: cfg.Org, kb: cfg.KB, issues: cfg.Issues, links: cfg.Links, history: cfg.History, settings: cfg.Settings, seen: cfg.Seen, log: log, now: now, limit: newLimiter()}
		a.routes(mux)
		h = a.gate(mux)
	}
	return SecurityHeaders(recoverPanics(log, requestID(h)))
}

// contentSecurityPolicy is the AD-33 policy. frame-src lists only the video
// players the editor embeds (AD-35, web/src/editor/schema/model.ts
// videoTarget).
const contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self'; font-src 'self'; " +
	"connect-src 'self'; img-src 'self' data: blob: https:; " +
	"frame-src 'self' https://www.youtube-nocookie.com https://player.vimeo.com https://www.loom.com; " +
	"object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// SecurityHeaders sets the AD-33 headers on every response: the CSP,
// nosniff and no-referrer always, and HSTS when the request came over TLS.
func SecurityHeaders(next nethttp.Handler) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		if r.TLS != nil {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

// statusFor maps AD-18 codes to HTTP statuses.
var statusFor = map[pipeline.Code]int{
	pipeline.CodeUnauthenticated: nethttp.StatusUnauthorized,
	pipeline.CodeNotFound:        nethttp.StatusNotFound,
	pipeline.CodeForbidden:       nethttp.StatusForbidden,
	pipeline.CodeStaleRevision:   nethttp.StatusConflict,
	pipeline.CodeValidation:      nethttp.StatusBadRequest,
	pipeline.CodeConflict:        nethttp.StatusConflict,
	pipeline.CodeLocked:          nethttp.StatusLocked,
	pipeline.CodeNonAI:           nethttp.StatusForbidden,
	pipeline.CodeTrashed:         nethttp.StatusGone,
	pipeline.CodeTooLarge:        nethttp.StatusRequestEntityTooLarge,
	pipeline.CodeRateLimited:     nethttp.StatusTooManyRequests,
	pipeline.CodeUnavailable:     nethttp.StatusServiceUnavailable,
}

// WriteError renders err as AD-18 `{code, message, details}` JSON.
func WriteError(w nethttp.ResponseWriter, err error) {
	e := pipeline.AsError(err)
	status, ok := statusFor[e.Code]
	if !ok {
		status = nethttp.StatusInternalServerError
	}
	writeJSON(w, status, e)
}

func writeJSON(w nethttp.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// requestID gives every request an id, echoed in X-Request-Id and carried in
// the context for logging.
func requestID(next nethttp.Handler) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		id := uuid.NewV7().String()
		w.Header().Set("X-Request-Id", id)
		next.ServeHTTP(w, r.WithContext(pipeline.WithRequestID(r.Context(), id)))
	})
}

// recoverPanics turns a handler panic into a logged stack trace and a 500.
func recoverPanics(log *slog.Logger, next nethttp.Handler) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		defer func() {
			v := recover()
			if v == nil {
				return
			}
			if err, ok := v.(error); ok && errors.Is(err, nethttp.ErrAbortHandler) {
				panic(v)
			}
			log.ErrorContext(r.Context(), "panic",
				slog.String("request_id", pipeline.RequestID(r.Context())),
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.Any("panic", v),
				slog.String("stack", string(debug.Stack())),
			)
			// AD-18 has no internal-error code: unavailable with a 500 status.
			writeJSON(w, nethttp.StatusInternalServerError,
				&pipeline.Error{Code: pipeline.CodeUnavailable, Message: "internal error"})
		}()
		next.ServeHTTP(w, r)
	})
}

// spa serves files from the web build and falls back to index.html for
// extensionless paths outside assets/, so client routes such as
// /o/<org>/page/<id> load the app.
func spa(static fs.FS) nethttp.Handler {
	files := nethttp.FileServerFS(static)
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
		index, err := fs.ReadFile(static, "index.html")
		if err != nil {
			WriteError(w, pipeline.Errorf(pipeline.CodeUnavailable, "web app not built"))
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(index)
	})
}
