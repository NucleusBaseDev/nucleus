package http

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	nethttp "net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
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

// Dispatcher runs commands (pipeline.Dispatcher).
type Dispatcher interface {
	Dispatch(ctx context.Context, env pipeline.Envelope) (json.RawMessage, error)
}

// SessionRecorder receives session use for the AD-30 side-effect sink.
type SessionRecorder interface {
	SessionSeen(hash string, at time.Time)
}

const (
	sessionCookie = "nucleus_session"
	csrfHeader    = "X-CSRF-Token"
	maxBody       = 4 << 20
)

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
// matrix (BEN-31): a read with no expectation there fails it.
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
		get(mux, "/api/v1/settings/pointer-focus", a.withSession(a.getPointerFocus))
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

func (a *api) getToday(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	actor := s.info.Actor()
	_, ok, err := a.org.Org(r.Context(), actor, r.PathValue("orgId"))
	if err != nil {
		WriteError(w, err)
		return
	}
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "organization not found"))
		return
	}
	cursor, limit, ok := pageParams(r)
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeValidation, "limit must be a positive integer"))
		return
	}
	l, ok, err := a.issues.Today(r.Context(), actor, r.PathValue("orgId"), r.URL.Query().Get("workspaceId"), cursor, limit)
	if err != nil {
		WriteError(w, err)
		return
	}
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "scope not found"))
		return
	}
	writeJSON(w, nethttp.StatusOK, l)
}

// getTrash serves the organization's trashed projects and workspaces that
// the actor administers (FR-20, BEN-39).
func (a *api) getTrash(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	items, err := a.history.TrashedContainers(r.Context(), s.info.Actor(), r.PathValue("orgId"))
	if err != nil {
		WriteError(w, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"items": items})
}

// getTrashedOrgs serves the instance trash: root only (BEN-39).
func (a *api) getTrashedOrgs(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	orgs, err := a.org.TrashedOrgs(r.Context(), s.info.Actor())
	if err != nil {
		WriteError(w, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"orgs": orgs})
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

func (a *api) getPointerFocus(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	enabled, err := a.settings.User(r.Context(), s.info.Actor())
	if err != nil {
		WriteError(w, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]bool{"enabled": enabled})
}

// getSettings serves every setting at one level (?orgId=&workspaceId=
// &projectId=; none for the instance), resolved with provenance (FR-19).
func (a *api) getSettings(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	q := r.URL.Query()
	at := settings.Scope{OrgID: q.Get("orgId"), WorkspaceID: q.Get("workspaceId"), ProjectID: q.Get("projectId")}
	if at.OrgID == "" && (at.WorkspaceID != "" || at.ProjectID != "") {
		WriteError(w, pipeline.Errorf(pipeline.CodeValidation, "orgId is required"))
		return
	}
	l, err := a.cascade.List(r.Context(), s.info.Actor(), at)
	if err != nil {
		WriteError(w, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, l)
}

// ---- sessions ---------------------------------------------------------------

// newSessionID returns a fresh 256-bit session id (the cookie value) and its
// SHA-256 (the only form ever stored or put in a command payload).
func newSessionID() (raw, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	return raw, hashSessionID(b), nil
}

func hashSessionID(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// csrfToken is the session's synchronizer token. It is derived from the
// session id, so it is never stored, and knowing the stored hash does not
// give it.
func csrfToken(raw string) string {
	b, _ := base64.RawURLEncoding.DecodeString(raw)
	sum := sha256.Sum256(append([]byte("nucleus-csrf\x00"), b...))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

type requestSession struct {
	info org.SessionInfo
	raw  string
}

// session returns the request's valid session, if any.
func (a *api) session(r *nethttp.Request) (requestSession, bool, error) {
	c, err := r.Cookie(sessionCookie)
	if err != nil || c.Value == "" {
		return requestSession{}, false, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil || len(b) != 32 {
		return requestSession{}, false, nil
	}
	now := a.now()
	info, ok, err := a.org.Session(r.Context(), hashSessionID(b), now)
	if err != nil || !ok {
		return requestSession{}, false, err
	}
	if a.seen != nil && now.Sub(info.LastSeenAt) >= time.Minute {
		a.seen.SessionSeen(info.Hash, now)
	}
	return requestSession{info: info, raw: c.Value}, true, nil
}

func setSessionCookie(w nethttp.ResponseWriter, r *nethttp.Request, raw string) {
	nethttp.SetCookie(w, &nethttp.Cookie{
		Name: sessionCookie, Value: raw, Path: "/",
		MaxAge:   int(org.SessionLifetime / time.Second),
		HttpOnly: true, SameSite: nethttp.SameSiteLaxMode, Secure: requestInfo(r).Secure,
	})
}

func clearSessionCookie(w nethttp.ResponseWriter, r *nethttp.Request) {
	nethttp.SetCookie(w, &nethttp.Cookie{
		Name: sessionCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, SameSite: nethttp.SameSiteLaxMode, Secure: requestInfo(r).Secure,
	})
}

type userJSON struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Root     bool   `json:"root"`
	// ManagesUsers: root, or an admin of any resource, who may add users
	// (FR-8).
	ManagesUsers bool `json:"managesUsers"`
	// CreatesOrgs: root, or a holder of the create-organization
	// permission (FR-11).
	CreatesOrgs bool `json:"createsOrgs"`
}

type sessionJSON struct {
	SetupRequired bool      `json:"setupRequired"`
	User          *userJSON `json:"user,omitempty"`
	CSRFToken     string    `json:"csrfToken,omitempty"`
}

func (a *api) getSession(w nethttp.ResponseWriter, r *nethttp.Request) {
	required, err := a.org.SetupRequired(r.Context())
	if err != nil {
		WriteError(w, err)
		return
	}
	out := sessionJSON{SetupRequired: required}
	if s, ok, err := a.session(r); err != nil {
		WriteError(w, err)
		return
	} else if ok {
		out.User = sessionUser(s.info)
		out.CSRFToken = csrfToken(s.raw)
	}
	writeJSON(w, nethttp.StatusOK, out)
}

func (a *api) withSession(h func(nethttp.ResponseWriter, *nethttp.Request, requestSession)) nethttp.HandlerFunc {
	return func(w nethttp.ResponseWriter, r *nethttp.Request) {
		s, ok, err := a.session(r)
		if err != nil {
			WriteError(w, err)
			return
		}
		if !ok {
			WriteError(w, pipeline.Errorf(pipeline.CodeUnauthenticated, "no valid session"))
			return
		}
		// Root entering an organization is recorded before it is answered
		// (FR-12).
		if err := a.rootTrail.EnterSession(r.Context(), s.info, r.PathValue("orgId")); err != nil {
			WriteError(w, err)
			return
		}
		h(w, r, s)
	}
}

// ---- reads ------------------------------------------------------------------

func (a *api) listOrgs(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	orgs, err := a.org.Orgs(r.Context(), s.info.Actor())
	if err != nil {
		WriteError(w, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"orgs": orgs})
}

func (a *api) getOrg(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	o, ok, err := a.org.Org(r.Context(), s.info.Actor(), r.PathValue("orgId"))
	if err != nil {
		WriteError(w, err)
		return
	}
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "organization not found"))
		return
	}
	writeJSON(w, nethttp.StatusOK, o)
}

// getAccess serves the actor's roles in one organization they can see,
// so the client hides controls the server would refuse.
func (a *api) getAccess(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	acc, ok, err := a.org.Access(r.Context(), s.info.Actor(), r.PathValue("orgId"))
	if err != nil {
		WriteError(w, err)
		return
	}
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "organization not found"))
		return
	}
	writeJSON(w, nethttp.StatusOK, acc)
}

// getMembers serves the grants on one resource (?kind=org|workspace|
// project|kb&id=…) and the ones it inherits, to a reader of it.
func (a *api) getMembers(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	q := r.URL.Query()
	m, ok, err := a.org.Members(r.Context(), s.info.Actor(), r.PathValue("orgId"), q.Get("kind"), q.Get("id"))
	if err != nil {
		WriteError(w, err)
		return
	}
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "not found"))
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"members": m})
}

// listUsers serves every account to root and admins (FR-8, FR-12).
func (a *api) listUsers(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	us, err := a.org.Users(r.Context(), s.info.Actor())
	if err != nil {
		WriteError(w, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"users": us})
}

// sessionUser is the signed-in user as the session read and a sign-in
// response both name it, from the session's own grants.
func sessionUser(info org.SessionInfo) *userJSON {
	return &userJSON{ID: info.UserID, Username: info.Username, Root: info.Root, ManagesUsers: info.ManagesUsers(), CreatesOrgs: info.Root || info.CreatesOrgs}
}

// signedInUser is the new session's user for a sign-in response: the
// session is read back exactly as the next request reads it. Should that
// read fail, the response still names the user (the client reloads the
// session) and the failure is logged.
func (a *api) signedInUser(ctx context.Context, sr org.SessionResult, hash string) *userJSON {
	info, ok, err := a.org.Session(ctx, hash, a.now())
	if err == nil && ok {
		return sessionUser(info)
	}
	if err == nil {
		err = errors.New("new session not found")
	}
	a.log.WarnContext(ctx, "sign-in: reading the new session failed", slog.String("error", err.Error()))
	return &userJSON{ID: sr.UserID, Username: sr.Username, Root: sr.Root, ManagesUsers: sr.Root, CreatesOrgs: sr.Root}
}

// listTokens serves one page of the signed-in user's own access tokens,
// newest first; never a secret or its hash.
func (a *api) listTokens(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	cursor, limit, ok := pageParams(r)
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeValidation, "limit must be a positive integer"))
		return
	}
	l, err := a.org.Tokens(r.Context(), s.info.Actor(), cursor, limit)
	if err != nil {
		WriteError(w, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, l)
}

// getTree serves a workspace's KB tree: folders and page metadata, no
// content.
func (a *api) getTree(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	t, ok, err := a.kb.Tree(r.Context(), s.info.Actor(), r.PathValue("orgId"), r.PathValue("wsId"))
	if err != nil {
		WriteError(w, err)
		return
	}
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "knowledge base not found"))
		return
	}
	writeJSON(w, nethttp.StatusOK, t)
}

// getTemplates serves the workspace's template pages the actor can read
// (FR-36), by folder path then name.
func (a *api) getTemplates(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	list, ok, err := a.kb.Templates(r.Context(), s.info.Actor(), r.PathValue("orgId"), r.PathValue("wsId"))
	if err != nil {
		WriteError(w, err)
		return
	}
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "knowledge base not found"))
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"templates": list})
}

// getPage serves one page: metadata, content and both counters.
func (a *api) getPage(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	p, ok, err := a.kb.Page(r.Context(), s.info.Actor(), r.PathValue("orgId"), r.PathValue("pageId"))
	if err != nil {
		WriteError(w, err)
		return
	}
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "page not found"))
		return
	}
	writeJSON(w, nethttp.StatusOK, p)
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

// getProjects serves one page of a workspace's projects.
func (a *api) getProjects(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	cursor, limit, ok := pageParams(r)
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeValidation, "limit must be a positive integer"))
		return
	}
	l, ok, err := a.issues.Projects(r.Context(), s.info.Actor(), r.PathValue("orgId"), r.PathValue("wsId"), cursor, limit)
	if err != nil {
		WriteError(w, err)
		return
	}
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "workspace not found"))
		return
	}
	writeJSON(w, nethttp.StatusOK, l)
}

// getIssues serves one page of a project's issues with its statuses and
// types, filtered and sorted by the query (FR-47): status, type, assignee,
// priority, label and due may repeat; q is title text; sort, dir, group and
// today (the viewer's date, YYYY-MM-DD) once each.
func (a *api) getIssues(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	cursor, limit, ok := pageParams(r)
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeValidation, "limit must be a positive integer"))
		return
	}
	v := r.URL.Query()
	q := issues.ListQuery{
		Statuses: v["status"], Types: v["type"], Assignees: v["assignee"], Priorities: v["priority"], Labels: v["label"],
		Due: v["due"], Text: v.Get("q"), Sort: v.Get("sort"), Dir: v.Get("dir"), Group: v.Get("group"), Today: v.Get("today"),
	}
	l, ok, err := a.issues.Issues(r.Context(), s.info.Actor(), r.PathValue("orgId"), r.PathValue("projectId"), q, cursor, limit)
	if err != nil {
		WriteError(w, err)
		return
	}
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "project not found"))
		return
	}
	writeJSON(w, nethttp.StatusOK, l)
}

// getIssue serves one issue by its PREFIX-N key (case-insensitive).
func (a *api) getIssue(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	v, ok, err := a.issues.IssueByKey(r.Context(), s.info.Actor(), r.PathValue("orgId"), r.PathValue("key"))
	if err != nil {
		WriteError(w, err)
		return
	}
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "issue not found"))
		return
	}
	writeJSON(w, nethttp.StatusOK, v)
}

// getTimeline serves one page of an issue's timeline: its comments and its
// activity, oldest first (FR-48).
func (a *api) getTimeline(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	cursor, limit, ok := pageParams(r)
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeValidation, "limit must be a positive integer"))
		return
	}
	// ?order=newest pages from the end: the issue view opens there.
	newest := r.URL.Query().Get("order") == "newest"
	actor, orgID, issueID := s.info.Actor(), r.PathValue("orgId"), r.PathValue("issueId")
	l, ok, err := a.issues.Timeline(r.Context(), actor, orgID, issueID, cursor, limit, newest, issueEvents(a.history.ItemEvents(actor, orgID, history.ItemIssue, issueID, issues.TimelineHiddenCommands)))
	if err != nil {
		WriteError(w, err)
		return
	}
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "issue not found"))
		return
	}
	writeJSON(w, nethttp.StatusOK, l)
}

// getAttributes serves the custom issue attributes of the organization, or
// of the workspace named by ?workspaceId with the org's it inherits (FR-49).
func (a *api) getAttributes(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	l, ok, err := a.issues.Attributes(r.Context(), s.info.Actor(), r.PathValue("orgId"), r.URL.Query().Get("workspaceId"))
	if err != nil {
		WriteError(w, err)
		return
	}
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "not found"))
		return
	}
	writeJSON(w, nethttp.StatusOK, l)
}

// getBacklinks serves a page's Backlinks panel: linked issues and pages,
// and its links out.
func (a *api) getBacklinks(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	b, ok, err := a.links.Backlinks(r.Context(), s.info.Actor(), r.PathValue("orgId"), r.PathValue("pageId"))
	if err != nil {
		WriteError(w, err)
		return
	}
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "page not found"))
		return
	}
	writeJSON(w, nethttp.StatusOK, b)
}

// getIssueLinks serves an issue's Linked pages, outgoing and incoming.
func (a *api) getIssueLinks(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	l, ok, err := a.links.IssueLinks(r.Context(), s.info.Actor(), r.PathValue("orgId"), r.PathValue("issueId"))
	if err != nil {
		WriteError(w, err)
		return
	}
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "issue not found"))
		return
	}
	writeJSON(w, nethttp.StatusOK, l)
}

// getTitles serves the org's title index (AD-24) for pickers and chips.
func (a *api) getTitles(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	t, ok, err := a.links.Titles(r.Context(), s.info.Actor(), r.PathValue("orgId"))
	if err != nil {
		WriteError(w, err)
		return
	}
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "organization not found"))
		return
	}
	writeJSON(w, nethttp.StatusOK, t)
}

// getSearch serves a search of the organization (FR-52, FR-53): q, and the
// repeatable filters workspace and project, and kind (page or issue).
func (a *api) getSearch(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	q := r.URL.Query()
	res, err := a.search.Search(r.Context(), s.info.Actor(), r.PathValue("orgId"), search.Input{
		Q: q.Get("q"), WorkspaceIDs: q["workspace"], ProjectIDs: q["project"], Kind: q.Get("kind")})
	if err != nil {
		WriteError(w, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, res)
}

// getVersions serves one page of an item's versions, newest first.
func (a *api) getVersions(kind string) func(nethttp.ResponseWriter, *nethttp.Request, requestSession) {
	return func(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
		cursor, limit, ok := pageParams(r)
		if !ok {
			WriteError(w, pipeline.Errorf(pipeline.CodeValidation, "limit must be a positive integer"))
			return
		}
		l, ok, err := a.history.Versions(r.Context(), s.info.Actor(), r.PathValue("orgId"), kind, r.PathValue("id"), cursor, limit)
		if err != nil {
			WriteError(w, err)
			return
		}
		if !ok {
			WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "%s not found", kind))
			return
		}
		writeJSON(w, nethttp.StatusOK, l)
	}
}

// getActivity serves one page of a workspace's activity (FR-70), filtered
// by the query: actorId, client, action, itemKind, projectId, folderId,
// since and until (RFC 3339).
func (a *api) getActivity(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	cursor, limit, ok := pageParams(r)
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeValidation, "limit must be a positive integer"))
		return
	}
	q := r.URL.Query()
	f := history.ActivityFilter{ActorID: q.Get("actorId"), Client: q.Get("client"), Action: q.Get("action"),
		ItemKind: q.Get("itemKind"), ProjectID: q.Get("projectId"), FolderID: q.Get("folderId")}
	for name, dst := range map[string]*time.Time{"since": &f.Since, "until": &f.Until} {
		if v := q.Get(name); v != "" {
			t, err := time.Parse(time.RFC3339, v)
			if err != nil {
				WriteError(w, pipeline.Errorf(pipeline.CodeValidation, "%s must be an RFC 3339 time", name).
					WithDetails(map[string]any{"reason": name}))
				return
			}
			*dst = t.UTC()
		}
	}
	l, ok, err := a.history.Activity(r.Context(), s.info.Actor(), r.PathValue("orgId"), r.PathValue("wsId"), f, cursor, limit)
	if err != nil {
		WriteError(w, err)
		return
	}
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "workspace not found"))
		return
	}
	writeJSON(w, nethttp.StatusOK, l)
}

// getVersion serves one version's snapshot for the read-only preview.
func (a *api) getVersion(kind string) func(nethttp.ResponseWriter, *nethttp.Request, requestSession) {
	return func(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
		v, ok, err := a.history.Version(r.Context(), s.info.Actor(), r.PathValue("orgId"), kind, r.PathValue("id"), r.PathValue("versionId"))
		if err != nil {
			WriteError(w, err)
			return
		}
		if !ok {
			WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "version not found"))
			return
		}
		writeJSON(w, nethttp.StatusOK, v)
	}
}

// ---- commands ---------------------------------------------------------------

type commandBody struct {
	CommandID string          `json:"commandId"`
	Payload   json.RawMessage `json:"payload"`
}

// sameOrigin reports whether the request's Origin, when present, names this
// host.
func sameOrigin(r *nethttp.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true
	}
	u, err := url.Parse(o)
	return err == nil && u.Host != "" && strings.EqualFold(u.Host, requestInfo(r).Host)
}

// setOwned sets a payload field only the adapter may set. Every spelling the
// client sent is dropped first: JSON field matching ignores case, so a
// "tokenhash" beside "tokenHash" would otherwise win.
func setOwned(fields map[string]json.RawMessage, name, value string) {
	for k := range fields {
		if strings.EqualFold(k, name) {
			delete(fields, k)
		}
	}
	fields[name], _ = json.Marshal(value)
}

func clientIP(r *nethttp.Request) string { return requestInfo(r).ClientIP }

func (a *api) command(w nethttp.ResponseWriter, r *nethttp.Request) {
	name := r.PathValue("name")
	reg, ok := pipeline.Lookup(name)
	if !ok || org.Internal(name) {
		WriteError(w, pipeline.Errorf(pipeline.CodeNotFound, "no command %s", name))
		return
	}

	// Who is asking. Only the exempt (public) commands run without a session,
	// as the anonymous actor; every other command needs the session and its
	// CSRF token (AD-33).
	// The zero Envelope actor is anonymous.
	env := pipeline.Envelope{Name: name, TabID: r.Header.Get("X-Tab-Id")}
	var sess requestSession
	if reg.Public() {
		if !sameOrigin(r) {
			WriteError(w, pipeline.Errorf(pipeline.CodeForbidden, "cross-origin request"))
			return
		}
	} else {
		s, ok, err := a.session(r)
		if err != nil {
			WriteError(w, err)
			return
		}
		if !ok {
			WriteError(w, pipeline.Errorf(pipeline.CodeUnauthenticated, "no valid session"))
			return
		}
		got, want := r.Header.Get(csrfHeader), csrfToken(s.raw)
		if subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
			WriteError(w, pipeline.Errorf(pipeline.CodeForbidden, "missing or wrong CSRF token"))
			return
		}
		sess, env.Actor = s, s.info.Actor()
	}

	var body commandBody
	dec := json.NewDecoder(nethttp.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&body); err != nil {
		var tooBig *nethttp.MaxBytesError
		if errors.As(err, &tooBig) {
			WriteError(w, pipeline.Errorf(pipeline.CodeTooLarge, "body over %d bytes", maxBody))
			return
		}
		WriteError(w, pipeline.Errorf(pipeline.CodeValidation, "body must be {commandId, payload}"))
		return
	}
	fields := map[string]json.RawMessage{}
	if p := bytes.TrimSpace(body.Payload); len(p) > 0 && !bytes.Equal(p, []byte("null")) {
		if err := json.Unmarshal(p, &fields); err != nil {
			WriteError(w, pipeline.Errorf(pipeline.CodeValidation, "payload must be a JSON object"))
			return
		}
	}
	ctx := r.Context()

	// Passwords never enter a payload: the adapter takes them out and the org
	// module does the argon2id work before Dispatch, outside the write
	// transaction.
	var password, current string
	switch name {
	case org.CmdSignIn, org.CmdSetupRoot, org.CmdCreateUser, org.CmdResetPassword, org.CmdChangePassword:
		raw, ok := fields["password"]
		if ok && json.Unmarshal(raw, &password) != nil {
			WriteError(w, pipeline.Errorf(pipeline.CodeValidation, "password must be a string"))
			return
		}
		delete(fields, "password")
	}
	if name == org.CmdChangePassword {
		raw, ok := fields["currentPassword"]
		if ok && json.Unmarshal(raw, &current) != nil {
			WriteError(w, pipeline.Errorf(pipeline.CodeValidation, "currentPassword must be a string"))
			return
		}
		delete(fields, "currentPassword")
	}

	// Root entering an organization is recorded before the command runs
	// (FR-12). Commands on an organization name it as orgId.
	if raw, ok := fields["orgId"]; ok && !reg.Public() {
		var orgID string
		if json.Unmarshal(raw, &orgID) == nil {
			if err := a.rootTrail.EnterSession(ctx, sess.info, orgID); err != nil {
				WriteError(w, err)
				return
			}
		}
	}

	// The adapter, not the client, names sessions in payloads: a fresh id for
	// the commands that sign in, the current one for sign-out. Likewise it
	// makes a new access token's secret: only its hash and hint go in, and
	// the secret is returned once, below.
	var newRaw, newHash, newToken string
	switch name {
	case org.CmdSignIn, org.CmdSetupRoot:
		raw, hash, err := newSessionID()
		if err != nil {
			WriteError(w, err)
			return
		}
		newRaw, newHash = raw, hash
		setOwned(fields, "sessionHash", hash)
	case org.CmdSignOut, org.CmdChangePassword:
		setOwned(fields, "sessionHash", sess.info.Hash)
	case org.CmdCreateAccessToken:
		raw, hash, hint, err := org.NewTokenSecret()
		if err != nil {
			WriteError(w, err)
			return
		}
		newToken = raw
		setOwned(fields, "tokenHash", hash)
		setOwned(fields, "prefixHint", hint)
	}

	// Sign-in: a string username, then the rate limiter (an attempt is
	// reserved atomically), then the password check, then Dispatch.
	var userKey, ipKey string
	reserved := false
	if name == org.CmdSignIn {
		var username string
		if raw, ok := fields["username"]; !ok || json.Unmarshal(raw, &username) != nil {
			WriteError(w, pipeline.Errorf(pipeline.CodeValidation, "username must be a string"))
			return
		}
		userKey = "u:" + org.NormalizeUsername(username)
		ipKey = "ip:" + clientIP(r)
		if wait, ok := a.limit.reserve(a.now(), userKey, ipKey); !ok {
			a.auditLimited(ctx)
			WriteError(w, pipeline.Errorf(pipeline.CodeRateLimited, "too many sign-in attempts").
				WithDetails(map[string]any{"retryAfterSeconds": retrySeconds(wait)}))
			return
		}
		reserved = true
		defer func() {
			if reserved {
				a.limit.release(a.now(), userKey, ipKey)
			}
		}()
		var err error
		if ctx, err = a.org.CheckSignIn(ctx, username, password); err != nil {
			WriteError(w, err)
			return
		}
	}
	// Changing one's password: the current one counts toward the sign-in
	// rate limit like a sign-in attempt (FR-9).
	if name == org.CmdChangePassword {
		userKey = "u:" + org.NormalizeUsername(sess.info.Username)
		ipKey = "ip:" + clientIP(r)
		if wait, ok := a.limit.reserve(a.now(), userKey, ipKey); !ok {
			a.auditLimited(ctx)
			WriteError(w, pipeline.Errorf(pipeline.CodeRateLimited, "too many sign-in attempts").
				WithDetails(map[string]any{"retryAfterSeconds": retrySeconds(wait)}))
			return
		}
		reserved = true
		defer func() {
			if reserved {
				a.limit.release(a.now(), userKey, ipKey)
			}
		}()
		var match bool
		var err error
		if ctx, match, err = a.org.CheckPassword(ctx, sess.info.UserID, current); err != nil {
			WriteError(w, err)
			return
		}
		if !match {
			reserved = false
			a.limit.fail(a.now(), userKey, ipKey)
			WriteError(w, pipeline.Errorf(pipeline.CodeValidation, "the current password is wrong").
				WithDetails(map[string]any{"reason": "current_password"}))
			return
		}
	}
	switch name {
	case org.CmdSetupRoot, org.CmdCreateUser, org.CmdResetPassword, org.CmdChangePassword:
		var err error
		if ctx, err = org.PrepareNewPassword(ctx, password); err != nil {
			WriteError(w, err)
			return
		}
	}

	payload, err := json.Marshal(fields)
	if err != nil {
		WriteError(w, err)
		return
	}
	env.CommandID, env.Payload = body.CommandID, payload
	res, err := a.d.Dispatch(ctx, env)
	if err != nil {
		WriteError(w, err)
		return
	}

	out := map[string]any{"result": res}
	switch name {
	case org.CmdSignIn, org.CmdSetupRoot:
		var sr org.SessionResult
		if err := json.Unmarshal(res, &sr); err != nil {
			WriteError(w, err)
			return
		}
		if !sr.Authenticated {
			if name == org.CmdSignIn {
				reserved = false
				a.limit.fail(a.now(), userKey, ipKey)
			}
			e := pipeline.Errorf(pipeline.CodeUnauthenticated, "username and password do not match")
			if sr.Reason != "" {
				e = e.WithDetails(map[string]any{"reason": sr.Reason})
			}
			WriteError(w, e)
			return
		}
		if name == org.CmdSignIn {
			reserved = false
			a.limit.succeed(a.now(), userKey, ipKey)
		} else {
			org.DiscardSetupToken()
		}
		setSessionCookie(w, r, newRaw)
		out["session"] = sessionJSON{
			User:      a.signedInUser(ctx, sr, newHash),
			CSRFToken: csrfToken(newRaw),
		}
	case org.CmdSignOut:
		clearSessionCookie(w, r)
	case org.CmdChangePassword:
		reserved = false
		a.limit.succeed(a.now(), userKey, ipKey)
	case org.CmdCreateAccessToken:
		var tr org.AccessTokenResult
		if err := json.Unmarshal(res, &tr); err != nil {
			WriteError(w, err)
			return
		}
		// A replay created nothing: there is no secret to show.
		created := map[string]string{"id": tr.ID, "name": tr.Name}
		if tr.Created {
			created["token"] = newToken
		}
		out["result"] = created
	}
	writeJSON(w, nethttp.StatusOK, out)
}

// auditLimited records a rate-limited sign-in (an instance audit row with
// nothing identifying). Best effort: the refusal stands either way.
func (a *api) auditLimited(ctx context.Context) {
	if _, err := a.d.Dispatch(ctx, pipeline.Envelope{
		CommandID: uuid.NewV7().String(),
		Name:      org.CmdRecordSignInLimited,
		Payload:   json.RawMessage(`{}`),
	}); err != nil {
		a.log.WarnContext(ctx, "audit of a rate-limited sign-in failed", slog.String("error", err.Error()))
	}
}

// issueEvents reads an issue's activity for its timeline through history's
// item activity reader, which applies the activity access rule.
func issueEvents(page history.ItemEventPage) issues.EventSource {
	return func(ctx context.Context, after *issues.TimelineCursor, newest bool, limit int) ([]issues.TimelineEvent, bool, error) {
		var pos *history.ItemPosition
		if after != nil {
			pos = &history.ItemPosition{At: after.At, ID: after.ID}
		}
		evs, ok, err := page(ctx, pos, newest, limit)
		out := make([]issues.TimelineEvent, len(evs))
		for k, e := range evs {
			out[k] = issues.TimelineEvent(e)
		}
		return out, ok, err
	}
}
