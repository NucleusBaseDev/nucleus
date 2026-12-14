// Package http is the thin HTTP adapter: routing, the AD-18 error shape,
// request ids, panic recovery, the AD-33 security headers, sessions, CSRF,
// the sign-in rate limiter, the command route, the embedded web app and the
// /mcp mount. It holds no domain logic and no SQL.
package http

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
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

	"github.com/NucleusBaseDev/nucleus/internal/files"
	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/issues"
	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/links"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/search"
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
	Version   string
	DataEpoch string
	Restored  bool
	Logger    *slog.Logger
	// Static overrides the embedded web app (tests).
	Static fs.FS
	// Dispatcher runs commands; Org serves sessions and org reads. Without
	// them only /healthz and the web app are served.
	Dispatcher Dispatcher
	Backup     BackupService
	Org        *org.Reader
	// KB serves the knowledge-base reads; optional.
	KB *kb.Reader
	// Issues serves the project and issue reads; optional.
	Issues *issues.Reader
	// Links serves backlinks, issue links and the title index; optional.
	Links *links.Reader
	// Search searches an organization (FR-52).
	Search *search.Reader
	// History serves version lists and previews; optional.
	History *history.Reader
	// Events supplies the transactional outbox for live updates.
	Events pipeline.EventStore
	// Shutdown closes long-lived event streams before the HTTP server drains.
	Shutdown <-chan struct{}
	Settings *settings.Reader
	// Cascade reads the settings cascade (AD-6).
	Cascade     *settings.CascadeReader
	ThemeAssets *settings.ThemeAssets
	// Files serves uploaded files and Uploader takes uploads (AD-20);
	// optional.
	Files    *files.Reader
	Uploader *files.Uploader
	// Seen receives session use (the AD-30 side-effect sink); optional.
	Seen SessionRecorder
	// MCP serves /mcp behind the setup gate (internal/adapter/mcp, which
	// authenticates by access token); optional.
	MCP nethttp.Handler
	// SignInLimiter shares sign-in state with the local recovery control.
	SignInLimiter *SignInLimiter
	// Now is the clock (tests); default time.Now.
	Now func() time.Time
	// TrustedProxies turns on the trusted-proxy mode (nil: off).
	TrustedProxies *TrustedProxies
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
  if (!event.data.automatic) return;
  // Root scrollHeight has a viewport-sized floor. Measure visible content instead.
  var timer, lastHeight = 0, observedRoot;
  function elementSizing(element) {
    var explicit = false, viewportRelative = false, top = '', bottom = '';
    function check(style) {
      ['height', 'min-height'].forEach(function(name) {
        var value = style.getPropertyValue(name);
        if (value && value !== 'auto' && value !== '0' && value !== '0px') explicit = true;
        if (/(?:[svld]?vh|%)/i.test(value)) viewportRelative = true;
      });
      ['top', 'bottom'].forEach(function(name) {
        var value = style.getPropertyValue(name);
        if (/(?:[svld]?vh|%)/i.test(value)) viewportRelative = true;
        if (value && name === 'top') top = value;
        if (value && name === 'bottom') bottom = value;
      });
    }
    function rules(list) {
      for (var i = 0; i < list.length; i++) {
        var rule = list[i];
        if (rule.selectorText) {
          try { if (element.matches(rule.selectorText)) check(rule.style); } catch (_) {}
        } else if (rule.cssRules && (!rule.conditionText || !rule.media || matchMedia(rule.conditionText).matches)) {
          rules(rule.cssRules);
        }
      }
    }
    for (var i = 0; i < document.styleSheets.length; i++) {
      try { rules(document.styleSheets[i].cssRules); } catch (_) {} // Cross-origin sheets may not expose rules.
    }
    check(element.style);
    if (element.computedStyleMap) {
      var map = element.computedStyleMap(), height = map.get('height').toString(), min = map.get('min-height').toString();
      explicit = (height !== 'auto' || (min !== 'auto' && min !== '0px'));
      top = map.get('top').toString(); bottom = map.get('bottom').toString();
    }
    return { explicit: explicit, viewportRelative: viewportRelative, bottomAnchored: (!top || top === 'auto') && !!bottom && bottom !== 'auto' };
  }
  function measure() {
    timer = null;
    var body = document.body, bottom = 1, fixedBottom = 0;
    if (!body) return;
    var scrollY = window.scrollY;
    function visibleBottom(element, rect, margin) {
      var top = rect.top, end = rect.bottom + margin;
      for (var ancestor = element.parentElement; ancestor; ancestor = ancestor.parentElement) {
        var overflow = getComputedStyle(ancestor).overflowY;
        if (overflow === 'hidden' || overflow === 'clip' || overflow === 'scroll' || overflow === 'auto') {
          var clip = ancestor.getBoundingClientRect();
          top = Math.max(top, clip.top + ancestor.clientTop);
          end = Math.min(end, clip.top + ancestor.clientTop + ancestor.clientHeight);
        }
      }
      return end > top ? end + scrollY : 0;
    }
    // A range over the entire body includes invisible overflow; only measure its direct text.
    for (var node = body.firstChild; node; node = node.nextSibling) {
      if (node.nodeType !== 3 || !node.textContent.trim()) continue;
      var range = document.createRange(); range.selectNode(node);
      var rects = range.getClientRects();
      for (var r = 0; r < rects.length; r++) bottom = Math.max(bottom, rects[r].bottom + scrollY);
    }
    var elements = body.querySelectorAll('*');
    for (var i = 0; i < elements.length; i++) {
      var element = elements[i], rect = element.getBoundingClientRect(), style = getComputedStyle(element);
      if (style.display === 'none' || style.visibility === 'hidden') continue;
      var end = visibleBottom(element, rect, parseFloat(style.marginBottom) || 0);
      if (style.position === 'fixed') {
        var fixedSizing = elementSizing(element);
        if (fixedSizing.viewportRelative || fixedSizing.bottomAnchored) end = Math.min(end, innerHeight + scrollY);
        fixedBottom = Math.max(fixedBottom, end);
        continue;
      }
      bottom = Math.max(bottom, end);
    }
    var bodyStyle = getComputedStyle(body), bodyRect = body.getBoundingClientRect();
    function pseudoHeight(name) {
      var style = getComputedStyle(body, name);
      if (style.content === 'none' || style.content === 'normal' || style.display === 'none') return 0;
      return (parseFloat(style.height) || parseFloat(style.lineHeight) || parseFloat(style.fontSize) || 0) +
        (parseFloat(style.marginTop) || 0) + (parseFloat(style.marginBottom) || 0) +
        (parseFloat(style.paddingTop) || 0) + (parseFloat(style.paddingBottom) || 0) +
        (parseFloat(style.borderTopWidth) || 0) + (parseFloat(style.borderBottomWidth) || 0);
    }
    bottom = Math.max(bottom, bodyRect.top + scrollY + pseudoHeight('::before')) + pseudoHeight('::after');
    bottom += (parseFloat(bodyStyle.paddingBottom) || 0) + (parseFloat(bodyStyle.borderBottomWidth) || 0) + (parseFloat(bodyStyle.marginBottom) || 0);
    bottom = Math.max(bottom, fixedBottom);
    var sizing = elementSizing(body);
    if (sizing.explicit) {
      var bodyBottom = bodyRect.bottom + scrollY + (parseFloat(bodyStyle.marginBottom) || 0);
      // A viewport-relative body must not grow its own viewport by its margins.
      if (sizing.viewportRelative) bodyBottom = Math.min(bodyBottom, innerHeight + scrollY);
      bottom = Math.max(bottom, bodyBottom);
    }
    var height = Math.min(1000000, Math.max(1, Math.ceil(bottom)));
    if (height !== lastHeight) {
      lastHeight = height;
      parent.postMessage({ type: 'nucleus-html-preview-height', height: height }, '*');
    }
  }
  function schedule() { if (!timer) timer = setTimeout(measure, 100); }
  var observer = new ResizeObserver(schedule);
  function visit(node, method) {
    if (node.nodeType !== 1) return;
    observer[method](node);
    node.querySelectorAll('*').forEach(function(element) { observer[method](element); });
  }
  var mutations = new MutationObserver(function(records) {
    records.forEach(function(record) {
      record.removedNodes.forEach(function(node) { visit(node, 'unobserve'); });
      record.addedNodes.forEach(function(node) { visit(node, 'observe'); });
    });
    schedule();
  });
  function connect() {
    if (document.documentElement === observedRoot) return;
    observer.disconnect(); mutations.disconnect();
    observedRoot = document.documentElement;
    if (!observedRoot) return;
    visit(observedRoot, 'observe');
    mutations.observe(observedRoot, { childList: true, subtree: true, attributes: true, characterData: true });
    ['load', 'animationstart', 'animationend', 'animationcancel', 'transitionrun', 'transitionend', 'transitioncancel'].forEach(function(name) {
      observedRoot.addEventListener(name, schedule, true);
    });
    addEventListener('resize', schedule);
    schedule();
  }
  if (document.fonts) document.fonts.addEventListener('loadingdone', schedule);
  // document.open() removes listeners and replaces the observed tree. Timers survive it.
  setInterval(function() {
    connect();
    if (document.getAnimations && document.getAnimations().some(function(animation) { return animation.playState === 'running'; })) schedule();
  }, 250);
  connect();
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
	// Include the hashed entry URLs even when the binary version is "dev".
	index, indexErr := fs.ReadFile(static, "index.html")
	digest := sha256.Sum256(append([]byte(cfg.Version+"\x00"), index...))
	build := hex.EncodeToString(digest[:])
	index = bytes.Replace(index, []byte("__NUCLEUS_BUILD__"), []byte(build), 1)
	mux.Handle("/", spa(static, index, indexErr))

	var h nethttp.Handler = mux
	if cfg.Dispatcher != nil && cfg.Org != nil {
		now := cfg.Now
		if now == nil {
			now = time.Now
		}
		limit := cfg.SignInLimiter
		if limit == nil {
			limit = newLimiter()
		}
		a := &api{d: cfg.Dispatcher, backup: cfg.Backup, org: cfg.Org, kb: cfg.KB, issues: cfg.Issues, links: cfg.Links, search: cfg.Search, history: cfg.History, events: cfg.Events, shutdown: cfg.Shutdown, settings: cfg.Settings, cascade: cfg.Cascade, themeAssets: cfg.ThemeAssets, files: cfg.Files, uploader: cfg.Uploader, seen: cfg.Seen, log: log, now: now, limit: limit, rootTrail: org.NewRootTrail(cfg.Dispatcher)}
		a.routes(mux)
		h = a.gate(mux)
	}
	next := recoverPanics(log, requestID(withDataEpoch(cfg, h)))
	return withRequestInfo(cfg.TrustedProxies, SecurityHeaders(nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		w.Header().Set("X-Nucleus-Build", build)
		next.ServeHTTP(w, r)
	})))
}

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
func spa(static fs.FS, index []byte, indexErr error) nethttp.Handler {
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
				if name == "sw.js" || name == "manifest.webmanifest" {
					w.Header().Set("Cache-Control", "no-cache")
				}
				if name == "manifest.webmanifest" {
					w.Header().Set("Content-Type", "application/manifest+json")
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
