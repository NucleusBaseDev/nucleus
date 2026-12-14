package settings

import (
	"context"
	"io"
	"mime"
	"net/http"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// ThemeAsset is a locally served raster image owned by one settings scope.
type ThemeAsset struct {
	ID          string
	Scope       Scope
	ContentType string
	Bytes       []byte
}

type ThemeAssetStore interface {
	SaveThemeAsset(context.Context, ThemeAsset) error
	ThemeAsset(context.Context, string) (ThemeAsset, bool, error)
}

type ThemeAssets struct {
	store   ThemeAssetStore
	cascade *CascadeReader
}

func NewThemeAssets(store ThemeAssetStore, cascade *CascadeReader) *ThemeAssets {
	return &ThemeAssets{store: store, cascade: cascade}
}

// Upload accepts only raster WebP prepared by the browser. The instance
// upload policy also applies, with a smaller bound for theme images.
func (s *ThemeAssets) Upload(ctx context.Context, actor access.Actor, id string, scope Scope, contentType string, body io.Reader) error {
	if _, err := s.cascade.List(ctx, actor, scope); err != nil {
		return err
	}
	if !CanEdit(actor, scope) {
		return pipeline.Errorf(pipeline.CodeForbidden, "theme images require administrator access")
	}
	limit, err := s.cascade.Resolve(ctx, KeyUploadLimit, Scope{})
	if err != nil {
		return err
	}
	maxSize := min(UploadLimitBytes(limit), 2<<20)
	data, err := io.ReadAll(io.LimitReader(body, maxSize+1))
	if err != nil {
		return invalid("could not read the image")
	}
	if int64(len(data)) > maxSize {
		return pipeline.Errorf(pipeline.CodeTooLarge, "theme image exceeds %d bytes", maxSize).
			WithDetails(map[string]any{"limit": maxSize})
	}
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil || mediaType != "image/webp" || http.DetectContentType(data) != "image/webp" {
		return invalid("theme and branding images must be WebP")
	}
	return s.store.SaveThemeAsset(ctx, ThemeAsset{ID: id, Scope: scope, ContentType: mediaType, Bytes: data})
}

func (s *ThemeAssets) Read(ctx context.Context, actor access.Actor, id string) (ThemeAsset, error) {
	missing := pipeline.Errorf(pipeline.CodeNotFound, "theme image not found")
	if actor.IsAnonymous() || !themeAssetID.MatchString(id) {
		return ThemeAsset{}, missing
	}
	asset, found, err := s.store.ThemeAsset(ctx, id)
	if err != nil {
		return ThemeAsset{}, err
	}
	if !found {
		return ThemeAsset{}, missing
	}
	scope := asset.Scope
	// Root's limited visibility of organization names does not include images.
	if actor.RootLimited {
		actor.Root = false
	}
	if scope.Level() != LevelInstance && !access.Visible(actor, scope.Target()) {
		return ThemeAsset{}, missing
	}
	if _, err := s.cascade.Resolve(ctx, KeyTheme, scope); err != nil {
		return ThemeAsset{}, err
	}
	return asset, nil
}
