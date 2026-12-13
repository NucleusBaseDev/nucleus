package http

import nethttp "net/http"

func (a *api) getWorkspaceTrash(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	items, err := a.history.WorkspaceTrash(r.Context(), s.info.Actor(), r.PathValue("orgId"), r.PathValue("wsId"))
	if err != nil {
		WriteError(w, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"items": items})
}
