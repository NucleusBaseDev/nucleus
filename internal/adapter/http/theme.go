package http

import (
	"crypto/subtle"
	nethttp "net/http"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
)

func (a *api) getInstanceTheme(w nethttp.ResponseWriter, r *nethttp.Request, _ requestSession) {
	theme, err := a.cascade.Resolve(r.Context(), settings.KeyTheme, settings.Scope{})
	if err != nil {
		WriteError(w, err)
		return
	}
	writeJSON(w, nethttp.StatusOK, theme)
}

func (a *api) uploadThemeAsset(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	if subtle.ConstantTimeCompare([]byte(r.Header.Get(csrfHeader)), []byte(csrfToken(s.raw))) != 1 {
		WriteError(w, pipeline.Errorf(pipeline.CodeForbidden, "missing or wrong CSRF token"))
		return
	}
	q := r.URL.Query()
	scope := settings.Scope{OrgID: q.Get("orgId"), WorkspaceID: q.Get("workspaceId"), ProjectID: q.Get("projectId")}
	if scope.OrgID == "" && scope.Level() != settings.LevelInstance {
		WriteError(w, pipeline.Errorf(pipeline.CodeValidation, "orgId is required"))
		return
	}
	if scope.OrgID != "" {
		if err := a.rootTrail.EnterSession(r.Context(), s.info, scope.OrgID); err != nil {
			WriteError(w, err)
			return
		}
	}
	id := uuid.NewV7().String()
	if err := a.themeAssets.Upload(r.Context(), s.info.Actor(), id, scope, r.Header.Get("Content-Type"), r.Body); err != nil {
		WriteError(w, err)
		return
	}
	writeJSON(w, nethttp.StatusCreated, map[string]string{"id": id})
}

func (a *api) getThemeAsset(w nethttp.ResponseWriter, r *nethttp.Request, s requestSession) {
	asset, err := a.themeAssets.Read(r.Context(), s.info.Actor(), r.PathValue("id"))
	if err != nil {
		WriteError(w, err)
		return
	}
	if asset.Scope.OrgID != "" {
		if err := a.rootTrail.EnterSession(r.Context(), s.info, asset.Scope.OrgID); err != nil {
			WriteError(w, err)
			return
		}
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Security-Policy", fileCSP)
	w.Header().Set("Content-Type", asset.ContentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(asset.Bytes)
}
