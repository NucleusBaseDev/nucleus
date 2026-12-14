package http

import nethttp "net/http"

func (a *api) getAppearance(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	value, err := a.settings.Appearance(r.Context(), s.info.Actor())
	if err != nil {
		WriteError(w, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, value)
}
