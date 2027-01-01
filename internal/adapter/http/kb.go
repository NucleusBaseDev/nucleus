package http

import (
	nethttp "net/http"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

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

// getPage serves one page: metadata, content, both counters and, for an
// AI-tagged page, what its banner says.
func (a *api) getPage(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	p, ok, err := a.kb.PageView(r.Context(), s.info.Actor(), r.PathValue("orgId"), r.PathValue("pageId"))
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
