package history

import (
	"context"
	"strconv"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// Reader is the history module's query interface for adapters. Every read
// is authorized with access (AD-4); an item the actor cannot read, a
// missing or trashed one, and another organization's version all read as
// not found.
type Reader struct {
	store Store
}

// NewReader returns a Reader over s.
func NewReader(s Store) *Reader { return &Reader{store: s} }

// Page size of the version list.
const (
	DefaultLimit = 50
	MaxLimit     = 100
)

// VersionList is one page of an item's versions, newest first.
type VersionList struct {
	Versions   []Version `json:"versions"`
	NextCursor string    `json:"nextCursor,omitempty"`
}

func (r *Reader) readable(ctx context.Context, a access.Actor, orgID, kind, id string) (bool, error) {
	if (kind != ItemPage && kind != ItemIssue) || !shared.IsUUIDv7(orgID) || !shared.IsUUIDv7(id) ||
		!access.CanRead(a, access.Target{Kind: kind, ID: id, OrgID: orgID}) {
		return false, nil
	}
	return r.store.ItemLive(ctx, orgID, kind, id)
}

// Versions lists the item's versions after cursor (a version number),
// newest first; false when the item is not readable.
func (r *Reader) Versions(ctx context.Context, a access.Actor, orgID, kind, id, cursor string, limit int) (VersionList, bool, error) {
	if ok, err := r.readable(ctx, a, orgID, kind, id); err != nil || !ok {
		return VersionList{}, false, err
	}
	var before int64
	if cursor != "" {
		n, err := strconv.ParseInt(cursor, 10, 64)
		if err != nil || n <= 0 {
			return VersionList{}, false, pipeline.Errorf(pipeline.CodeValidation, "cursor must be a positive version number").
				WithDetails(map[string]any{"reason": "cursor"})
		}
		before = n
	}
	if limit <= 0 {
		limit = DefaultLimit
	}
	limit = min(limit, MaxLimit)
	vs, err := r.store.Versions(ctx, orgID, kind, id, before, limit+1)
	if err != nil {
		return VersionList{}, false, err
	}
	out := VersionList{Versions: vs}
	if len(vs) > limit {
		out.Versions = vs[:limit]
		out.NextCursor = strconv.FormatInt(vs[limit-1].Number, 10)
	}
	if out.Versions == nil {
		out.Versions = []Version{}
	}
	return out, true, nil
}

// Version returns one version with its snapshot for preview; false when it
// is not readable or not the item's.
func (r *Reader) Version(ctx context.Context, a access.Actor, orgID, kind, id, versionID string) (Preview, bool, error) {
	if ok, err := r.readable(ctx, a, orgID, kind, id); err != nil || !ok || !shared.IsUUIDv7(versionID) {
		return Preview{}, false, err
	}
	v, blob, ok, err := r.store.Version(ctx, orgID, kind, id, versionID)
	if err != nil || !ok {
		return Preview{}, false, err
	}
	s, err := decode(blob)
	if err != nil {
		return Preview{}, false, err
	}
	if s.Attributes == nil {
		s.Attributes = map[string]any{}
	}
	return Preview{Version: v, Tree: s.Tree, Attributes: s.Attributes}, true, nil
}
