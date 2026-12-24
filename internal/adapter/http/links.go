package http

import (
	nethttp "net/http"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/search"
)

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
