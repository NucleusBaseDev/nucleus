package http

import (
	"errors"
	"log/slog"
	nethttp "net/http"
	"runtime/debug"
	"strings"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

const epochHeader = "X-Nucleus-Data-Epoch"

// An old tab can reconnect by posting a pending command before receiving
// an SSE frame. Reject that request before opening the command pipeline.
func withDataEpoch(cfg Config, next nethttp.Handler) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		if cfg.DataEpoch != "" {
			w.Header().Set(epochHeader, cfg.DataEpoch)
			// Only a never-restored instance may adopt edits from older
			// browser versions that did not stamp durable commands.
			if !cfg.Restored {
				w.Header().Set("X-Nucleus-Data-Restored", "false")
			}
			epoch := r.Header.Get(epochHeader)
			write := r.Method != nethttp.MethodGet && r.Method != nethttp.MethodHead && r.Method != nethttp.MethodOptions
			browser := r.Header.Get("X-Tab-Id") != ""
			if write && strings.HasPrefix(r.URL.Path, "/api/") && epoch != cfg.DataEpoch && (epoch != "" || cfg.Restored && browser) {
				WriteError(w, pipeline.Errorf(pipeline.CodeConflict, "data restored, reload before writing"))
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// contentSecurityPolicy is the AD-33 policy. frame-src lists only the video
// players the editor embeds (AD-35, web/src/editor/schema/model.ts
// videoTarget).
const contentSecurityPolicy = "default-src 'self'; script-src 'self'; style-src 'self'; font-src 'self'; " +
	"connect-src 'self'; img-src 'self' data: blob: https:; " +
	"frame-src 'self' https://www.youtube-nocookie.com https://player.vimeo.com https://www.loom.com; " +
	"object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// SecurityHeaders sets the AD-33 headers on every response: the CSP,
// nosniff and no-referrer always, and HSTS when the request came over TLS
// (directly, or through a trusted proxy).
func SecurityHeaders(next nethttp.Handler) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", contentSecurityPolicy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		if requestInfo(r).Secure {
			h.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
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
