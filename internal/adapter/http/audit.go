package http

import (
	nethttp "net/http"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

func (a *api) getAudit(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	cursor, limit, ok := pageParams(r)
	if !ok {
		WriteError(w, pipeline.Errorf(pipeline.CodeValidation, "limit must be a positive integer"))
		return
	}
	page, err := a.org.Audit(r.Context(), s.info.Actor(), cursor, limit)
	if err != nil {
		WriteError(w, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, page)
}
