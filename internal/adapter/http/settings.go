package http

import (
	nethttp "net/http"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
)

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
