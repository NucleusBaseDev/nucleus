package http

import nethttp "net/http"

// getSingleKeyShortcuts serves the signed-in user's single-key shortcut
// switch (FR-55), on by default.
func (a *api) getSingleKeyShortcuts(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	enabled, err := a.settings.SingleKeyShortcuts(r.Context(), s.info.Actor())
	if err != nil {
		WriteError(w, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]bool{"enabled": enabled})
}
