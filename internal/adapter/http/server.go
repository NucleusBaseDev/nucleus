// Package http is the thin HTTP adapter: routing, the AD-18 error shape,
// request ids, panic recovery, the AD-33 security headers, sessions, CSRF,
// the sign-in rate limiter, the command route, the embedded web app and the
// /mcp mount. It holds no domain logic and no SQL.
package http

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"log/slog"
	nethttp "net/http"
	"time"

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
	mux.HandleFunc("GET /html-preview", htmlPreview)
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
