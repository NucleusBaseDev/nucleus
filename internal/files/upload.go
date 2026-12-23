package files

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/settings"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// LimitReader resolves the instance upload_limit (settings.CascadeReader).
type LimitReader interface {
	Resolve(ctx context.Context, key string, at settings.Scope) (settings.Effective, error)
}

// Uploader is the one upload path (AD-20): the HTTP upload route and the MCP
// file_upload tool both call Upload.
type Uploader struct {
	store  Store
	blobs  BlobStore
	limits LimitReader
}

// NewUploader returns an Uploader reading items through s, writing blobs
// through b and reading the upload limit through l.
func NewUploader(s Store, b BlobStore, l LimitReader) *Uploader {
	return &Uploader{store: s, blobs: b, limits: l}
}

// Limit is the instance upload limit in bytes.
func (u *Uploader) Limit(ctx context.Context) (int64, error) {
	e, err := u.limits.Resolve(ctx, settings.KeyUploadLimit, settings.Scope{})
	if err != nil {
		return 0, err
	}
	return settings.UploadLimitBytes(e), nil
}

// TooLarge is the `too_large` refusal of a file over limit bytes.
func TooLarge(limit int64) error {
	return pipeline.Errorf(pipeline.CodeTooLarge, "the file is over the %d byte upload limit", limit).
		WithDetails(map[string]any{"limit": limit})
}

// Video is the refusal of a video file (FR-26).
func Video() error {
	return shared.Invalid("video", "videos cannot be uploaded; paste a link to the video instead")
}

// sniffLen is how many first bytes decide a file's type.
const sniffLen = 512

// Upload stores body as a new file of the item, as actor, and returns it.
// In order: the actor must be able to edit the live item (checked before
// a byte is read, `not_found` or `forbidden` per AD-4, `trashed`), the name
// and declared type must not be a video, contentLength (-1 when unknown)
// must be within the limit; then the first bytes are sniffed (a video is
// refused before anything is written), the blob is streamed to disk with
// the limit enforced, and files.CreateFile records it, with the actor's
// roles read again (one revoked meanwhile refuses the upload).
func (u *Uploader) Upload(ctx context.Context, d Dispatcher, actor access.Actor, orgID string, item Item,
	name, declaredType string, contentLength int64, body io.Reader) (Info, error) {
	if item.Kind != KindPage && item.Kind != KindIssue {
		return Info{}, shared.Invalid("item", "give a page or an issue")
	}
	if !shared.IsUUIDv7(item.ID) {
		return Info{}, shared.NotFound(item.Kind)
	}
	target := access.Target{Kind: item.Kind, ID: item.ID, OrgID: orgID}
	if actor.IsAnonymous() {
		return Info{}, pipeline.Errorf(pipeline.CodeUnauthenticated, "uploads need a signed-in actor")
	}
	if !access.Can(actor, access.Action{Name: CmdCreateFile, MinRole: access.RoleEditor}, target) {
		if access.Visible(actor, target) {
			return Info{}, pipeline.Errorf(pipeline.CodeForbidden, "%s not allowed on %s", CmdCreateFile, item.Kind)
		}
		return Info{}, shared.NotFound(item.Kind)
	}
	live, err := u.store.ItemLive(ctx, orgID, item.Kind, item.ID)
	if err != nil {
		return Info{}, err
	}
	if !live {
		return Info{}, shared.NotFound(item.Kind)
	}
	if IsVideo(name, declaredType, nil) {
		return Info{}, Video()
	}
	limit, err := u.Limit(ctx)
	if err != nil {
		return Info{}, err
	}
	if contentLength > limit {
		return Info{}, TooLarge(limit)
	}
	head := make([]byte, sniffLen)
	n, err := io.ReadFull(body, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return Info{}, readError(err)
	}
	head = head[:n]
	if IsVideo(name, "", head) {
		return Info{}, Video()
	}
	sha, size, err := u.blobs.PutBlob(ctx, orgID, io.MultiReader(bytes.NewReader(head), body), limit)
	if err != nil {
		return Info{}, readError(err)
	}
	payload, err := json.Marshal(CreateFile{OrgID: orgID, FileID: uuid.NewV7().String(), ItemKind: item.Kind, ItemID: item.ID, Name: name})
	if err != nil {
		return Info{}, err
	}
	res, err := d.Dispatch(PrepareBlob(ctx, PreparedBlob{SHA256: sha, Size: size, ContentType: storedType(name, declaredType, head)}),
		pipeline.Envelope{CommandID: uuid.NewV7().String(), Name: CmdCreateFile, Payload: payload, Actor: actor})
	if err != nil {
		return Info{}, err
	}
	var info Info
	err = json.Unmarshal(res, &info)
	return info, err
}

// readError keeps an AD-18 error (too_large from the blob store) and turns
// a body read failure into `validation`: the upload stopped before its end.
func readError(err error) error {
	var pe *pipeline.Error
	if errors.As(err, &pe) {
		return pe
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return shared.Invalid("body", "the upload could not be read: %v", err)
}
