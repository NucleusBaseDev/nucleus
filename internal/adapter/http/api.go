package http

import (
	"context"
	"encoding/json"
	"log/slog"
	nethttp "net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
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

// Dispatcher runs commands (pipeline.Dispatcher).
type Dispatcher interface {
	Dispatch(ctx context.Context, env pipeline.Envelope) (json.RawMessage, error)
}

// SessionRecorder receives session use for the AD-30 side-effect sink.
type SessionRecorder interface {
	SessionSeen(hash string, at time.Time)
}

// api serves /api/v1: the setup gate (which also covers /mcp), sessions,
// CSRF, the sign-in rate limiter, reads and
// POST /api/v1/cmd/<module>.<Command> (AD-18, AD-33).
type api struct {
	d           Dispatcher
	backup      BackupService
	org         *org.Reader
	kb          *kb.Reader
	issues      *issues.Reader
	links       *links.Reader
	search      *search.Reader
	history     *history.Reader
	events      pipeline.EventStore
	shutdown    <-chan struct{}
	settings    *settings.Reader
	cascade     *settings.CascadeReader
	themeAssets *settings.ThemeAssets
	files       *files.Reader
	uploader    *files.Uploader
	seen        SessionRecorder
	log         *slog.Logger
	now         func() time.Time
	limit       *limiter
	// rootTrail records root entering organizations (FR-12).
	rootTrail *org.RootTrail
}

// readRoutes holds the GET patterns any api has served, for the permission
// matrix: a read with no expectation there fails it.
var readRoutes sync.Map

// ReadRoutes lists the GET patterns served so far, sorted.
func ReadRoutes() []string {
	var out []string
	readRoutes.Range(func(k, _ any) bool {
		out = append(out, k.(string))
		return true
	})
	sort.Strings(out)
	return out
}

// get serves a GET route and records it in ReadRoutes.
func get(mux *nethttp.ServeMux, pattern string, h nethttp.HandlerFunc) {
	readRoutes.Store(pattern, true)
	mux.HandleFunc("GET "+pattern, h)
}

func (a *api) routes(mux *nethttp.ServeMux) {
	get(mux, "/api/v1/session", a.getSession)
	get(mux, "/api/v1/orgs", a.withSession(a.listOrgs))
	get(mux, "/api/v1/orgs/{orgId}", a.withSession(a.getOrg))
	if a.settings != nil {
		get(mux, "/api/v1/settings/appearance", a.withSession(a.getAppearance))
		get(mux, "/api/v1/settings/single-key-shortcuts", a.withSession(a.getSingleKeyShortcuts))
	}
	if a.cascade != nil {
		get(mux, "/api/v1/settings", a.withSession(a.getSettings))
		get(mux, "/api/v1/theme", a.withSession(a.getInstanceTheme))
	}
	if a.themeAssets != nil {
		get(mux, "/api/v1/theme-assets/{id}", a.withSession(a.getThemeAsset))
		mux.HandleFunc("POST /api/v1/theme-assets", a.withSession(a.uploadThemeAsset))
	}
	get(mux, "/api/v1/orgs/{orgId}/access", a.withSession(a.getAccess))
	get(mux, "/api/v1/orgs/{orgId}/members", a.withSession(a.getMembers))
	get(mux, "/api/v1/users", a.withSession(a.listUsers))
	get(mux, "/api/v1/audit", a.withSession(a.getAudit))
	get(mux, "/api/v1/tokens", a.withSession(a.listTokens))
	mux.HandleFunc("POST /api/v1/cmd/{name}", a.command)
	mux.HandleFunc("POST /api/v1/paste/markdown", a.pasteMarkdown)
	if a.kb != nil {
		get(mux, "/api/v1/o/{orgId}/w/{wsId}/tree", a.withSession(a.getTree))
		get(mux, "/api/v1/o/{orgId}/w/{wsId}/templates", a.withSession(a.getTemplates))
		get(mux, "/api/v1/o/{orgId}/pages/{pageId}", a.withSession(a.getPage))
	}
	if a.issues != nil {
		get(mux, "/api/v1/o/{orgId}/today", a.withSession(a.getToday))
		get(mux, "/api/v1/o/{orgId}/w/{wsId}/projects", a.withSession(a.getProjects))
		get(mux, "/api/v1/o/{orgId}/projects/{projectId}/issues", a.withSession(a.getIssues))
		get(mux, "/api/v1/o/{orgId}/projects/{projectId}/issues/overview", a.withSession(a.getIssueOverview))
		get(mux, "/api/v1/o/{orgId}/issue/{key}", a.withSession(a.getIssue))
		get(mux, "/api/v1/o/{orgId}/issues/{issueId}/timeline", a.withSession(a.getTimeline))
		get(mux, "/api/v1/o/{orgId}/attributes", a.withSession(a.getAttributes))
	}
	if a.links != nil {
		get(mux, "/api/v1/o/{orgId}/pages/{pageId}/backlinks", a.withSession(a.getBacklinks))
		get(mux, "/api/v1/o/{orgId}/issues/{issueId}/links", a.withSession(a.getIssueLinks))
		get(mux, "/api/v1/o/{orgId}/titles", a.withSession(a.getTitles))
		get(mux, "/api/v1/o/{orgId}/search", a.withSession(a.getSearch))
	}
	if a.history != nil {
		for _, kind := range []string{history.ItemPage, history.ItemIssue} {
			get(mux, "/api/v1/o/{orgId}/"+kind+"s/{id}/versions", a.withSession(a.getVersions(kind)))
			get(mux, "/api/v1/o/{orgId}/"+kind+"s/{id}/versions/{versionId}", a.withSession(a.getVersion(kind)))
		}
		get(mux, "/api/v1/o/{orgId}/w/{wsId}/activity", a.withSession(a.getActivity))
		get(mux, "/api/v1/o/{orgId}/trash", a.withSession(a.getTrash))
		get(mux, "/api/v1/o/{orgId}/w/{wsId}/trash", a.withSession(a.getWorkspaceTrash))
	}
	get(mux, "/api/v1/trash/orgs", a.withSession(a.getTrashedOrgs))
	if a.events != nil {
		get(mux, "/api/v1/o/{orgId}/events", a.withSession(a.getEvents))
	}
	a.fileRoutes(mux)
	a.backupRoutes(mux)
}

// gate answers `unavailable` while root has no password (AD-33) on /mcp and
// on every /api/v1 route except the session and root-setup routes.
func (a *api) gate(next nethttp.Handler) nethttp.Handler {
	return nethttp.HandlerFunc(func(w nethttp.ResponseWriter, r *nethttp.Request) {
		gated := r.URL.Path == mcpPath || r.URL.Path == "/api/backup" ||
			strings.HasPrefix(r.URL.Path, "/api/backup/") || (strings.HasPrefix(r.URL.Path, "/api/v1/") &&
			r.URL.Path != "/api/v1/session" && r.URL.Path != "/api/v1/cmd/"+org.CmdSetupRoot)
		if gated {
			required, err := a.org.SetupRequired(r.Context())
			if err != nil {
				WriteError(w, err)
				return
			}
			if required {
				WriteError(w, pipeline.Errorf(pipeline.CodeUnavailable, "setup required").
					WithDetails(map[string]any{"reason": "setup_required"}))
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// pageParams reads the cursor-pagination query parameters (Conventions:
// Pagination); the module caps the limit.
func pageParams(r *nethttp.Request) (cursor string, limit int, ok bool) {
	q := r.URL.Query()
	cursor = q.Get("cursor")
	if l := q.Get("limit"); l != "" {
		n, err := strconv.Atoi(l)
		if err != nil || n <= 0 {
			return "", 0, false
		}
		limit = n
	}
	return cursor, limit, true
}
