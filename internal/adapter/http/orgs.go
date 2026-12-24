package http

import (
	nethttp "net/http"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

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

// getTrashedOrgs serves the instance trash: root only.
func (a *api) getTrashedOrgs(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	orgs, err := a.org.TrashedOrgs(r.Context(), s.info.Actor())
	if err != nil {
		WriteError(w, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, map[string]any{"orgs": orgs})
}
