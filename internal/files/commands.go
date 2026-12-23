package files

import (
	"context"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

func init() {
	// AD-4: adding a file to a page or issue is an Editor action on it.
	pipeline.Register(CmdCreateFile, access.RoleEditor, createFile)
}

// CreateFile records the blob the uploader wrote as a file of the item. It
// changes no item row: no revision bump, version, inverse or audit row. The
// blob's sha256, size and type come only from the context the uploader
// prepared (PrepareBlob), never from the payload, so a command sent
// through /api/v1/cmd cannot point a row at another item's blob.
type CreateFile struct {
	OrgID    string `json:"orgId"`
	FileID   string `json:"fileId"`
	ItemKind string `json:"itemKind"`
	ItemID   string `json:"itemId"`
	Name     string `json:"name"`
}

func (c *CreateFile) File() pipeline.FileRef { return pipeline.OrgFile(c.OrgID) }
func (c *CreateFile) Target() access.Target {
	return access.Target{Kind: c.ItemKind, ID: c.ItemID, OrgID: c.OrgID}
}
func (*CreateFile) Action() string                                  { return CmdCreateFile }
func (*CreateFile) Affects(pipeline.Tx) ([]pipeline.ItemRef, error) { return nil, nil }
func (*CreateFile) MutatesItem() bool                               { return false }
func (*CreateFile) History() pipeline.HistoryPolicy                 { return pipeline.HistoryNone }
func (*CreateFile) Inverse() *pipeline.Inverse                      { return nil }
func (*CreateFile) Audit() string                                   { return "" }

// RefreshActor has Dispatch read the actor's roles again: they may have been
// revoked while the file was being received (pipeline.ActorRefresher).
func (*CreateFile) RefreshActor() {}

// PreparedBlob is what the uploader wrote: the blob's sha256 and size, and
// the content type to keep.
type PreparedBlob struct {
	SHA256      string
	Size        int64
	ContentType string
}

type blobKey struct{}

// PrepareBlob returns ctx carrying the blob the uploader wrote, for
// files.CreateFile.
func PrepareBlob(ctx context.Context, b PreparedBlob) context.Context {
	return context.WithValue(ctx, blobKey{}, b)
}

func port(tx pipeline.Tx) Port { return tx.Port(PortFiles).(Port) }

func createFile(ctx context.Context, tx pipeline.Tx, a access.Actor, c *CreateFile) (any, error) {
	b, ok := ctx.Value(blobKey{}).(PreparedBlob)
	if !ok || b.SHA256 == "" {
		return nil, shared.Invalid("upload", "%s is made only by an upload", CmdCreateFile)
	}
	switch {
	case c.ItemKind != KindPage && c.ItemKind != KindIssue:
		return nil, shared.Invalid("item", "itemKind must be page or issue")
	case !shared.IsUUIDv7(c.ItemID):
		return nil, shared.Invalid("item", "itemId must be a UUIDv7")
	case !shared.IsUUIDv7(c.FileID):
		return nil, shared.Invalid("fileId", "fileId must be a UUIDv7")
	}
	p := port(tx)
	if f, found, err := p.File(ctx, c.FileID); err != nil {
		return nil, err
	} else if found {
		// AD-13: a create with an existing id returns that entity, when it is
		// the same upload.
		if f.ItemKind != c.ItemKind || f.ItemID != c.ItemID || f.SHA256 != b.SHA256 {
			return nil, pipeline.Errorf(pipeline.CodeConflict, "file id is taken").WithDetails(map[string]any{"reason": "id_taken"})
		}
		return InfoOf(f), nil
	}
	exists, live, err := p.ItemState(ctx, c.ItemKind, c.ItemID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, shared.NotFound(c.ItemKind)
	}
	if !live {
		return nil, pipeline.Errorf(pipeline.CodeTrashed, "%s is in the trash", c.ItemKind)
	}
	// The cleanup job deletes blobs holding this same writer lock: a blob
	// it removed after the upload wrote it is gone now, and the upload is
	// retried rather than committing a row without bytes.
	if ok, err := p.BlobExists(ctx, b.SHA256); err != nil {
		return nil, err
	} else if !ok {
		return nil, pipeline.Errorf(pipeline.CodeUnavailable, "the uploaded file was removed before it was recorded; upload it again").
			WithDetails(map[string]any{"reason": "retry"})
	}
	f := File{
		ID: c.FileID, OrgID: c.OrgID, SHA256: b.SHA256, Name: CleanName(c.Name), ContentType: b.ContentType,
		Size: b.Size, ItemKind: c.ItemKind, ItemID: c.ItemID, CreatedBy: a.UserID, CreatedAt: time.Now().UTC(),
	}
	if err := p.InsertFile(ctx, f); err != nil {
		return nil, err
	}
	return InfoOf(f), nil
}
