package http

import (
	nethttp "net/http"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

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
	f := history.ActivityFilter{ActorID: q.Get("actorId"), ActorKind: q.Get("actorKind"), Client: q.Get("client"), Action: q.Get("action"),
		ItemKind: q.Get("itemKind"), ProjectID: q.Get("projectId"), FolderID: q.Get("folderId")}
	// A slice, so that two malformed dates are always reported in this order.
	for _, d := range []struct {
		name string
		dst  *time.Time
	}{{"since", &f.Since}, {"until", &f.Until}} {
		if v := q.Get(d.name); v != "" {
			t, err := time.Parse(time.RFC3339, v)
			if err != nil {
				WriteError(w, pipeline.Errorf(pipeline.CodeValidation, "%s must be an RFC 3339 time", d.name).
					WithDetails(map[string]any{"reason": d.name}))
				return
			}
			*d.dst = t.UTC()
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

// getTrash serves the organization's trashed projects and workspaces that
// the actor administers (FR-20).
func (a *api) getTrash(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	items, err := a.history.TrashedContainers(r.Context(), s.info.Actor(), r.PathValue("orgId"))
	if err != nil {
		WriteError(w, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"items": items})
}
