package http

import (
	"encoding/json"
	nethttp "net/http"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// statusFor maps AD-18 codes to HTTP statuses.
var statusFor = map[pipeline.Code]int{
	pipeline.CodeUnauthenticated: nethttp.StatusUnauthorized,
	pipeline.CodeNotFound:        nethttp.StatusNotFound,
	pipeline.CodeForbidden:       nethttp.StatusForbidden,
	pipeline.CodeStaleRevision:   nethttp.StatusConflict,
	pipeline.CodeValidation:      nethttp.StatusBadRequest,
	pipeline.CodeConflict:        nethttp.StatusConflict,
	pipeline.CodeLocked:          nethttp.StatusLocked,
	pipeline.CodeNonAI:           nethttp.StatusForbidden,
	pipeline.CodeTrashed:         nethttp.StatusGone,
	pipeline.CodeTooLarge:        nethttp.StatusRequestEntityTooLarge,
	pipeline.CodeRateLimited:     nethttp.StatusTooManyRequests,
	pipeline.CodeUnavailable:     nethttp.StatusServiceUnavailable,
}

// WriteError renders err as AD-18 `{code, message, details}` JSON.
func WriteError(w nethttp.ResponseWriter, err error) {
	e := pipeline.AsError(err)
	status, ok := statusFor[e.Code]
	if !ok {
		status = nethttp.StatusInternalServerError
	}
	writeJSON(w, status, e)
}

func writeJSON(w nethttp.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
