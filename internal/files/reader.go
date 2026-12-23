package files

import (
	"context"
	"io"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// Reader serves files (AD-20). A file is read through the item a request
// names: the actor must be able to read that item, the item must be live,
// and it must reference the file (it was uploaded there, or its current
// content, a retained version or, for an issue, a comment refers to it).
// Anything else is `not_found`, naming nothing.
type Reader struct {
	store Store
}

// NewReader returns a Reader over s.
func NewReader(s Store) *Reader { return &Reader{store: s} }

// Meta reads a file's metadata through item.
func (r *Reader) Meta(ctx context.Context, a access.Actor, orgID, fileID string, item Item) (Info, error) {
	f, err := r.file(ctx, a, orgID, fileID, item)
	if err != nil {
		return Info{}, err
	}
	return InfoOf(f), nil
}

// Open opens a file's bytes through item. Raster is the file's sniffed
// raster image type, "" for anything else (served as a download).
func (r *Reader) Open(ctx context.Context, a access.Actor, orgID, fileID string, item Item) (File, Blob, string, error) {
	f, err := r.file(ctx, a, orgID, fileID, item)
	if err != nil {
		return File{}, nil, "", err
	}
	b, err := r.store.OpenBlob(ctx, orgID, f.SHA256)
	if err != nil {
		return File{}, nil, "", err
	}
	head := make([]byte, sniffLen)
	n, _ := io.ReadFull(b, head)
	if _, err := b.Seek(0, io.SeekStart); err != nil {
		_ = b.Close()
		return File{}, nil, "", err
	}
	return f, b, IsRaster(head[:n]), nil
}

func (r *Reader) file(ctx context.Context, a access.Actor, orgID, fileID string, item Item) (File, error) {
	if (item.Kind != KindPage && item.Kind != KindIssue) || !shared.IsUUIDv7(item.ID) || !shared.IsUUIDv7(fileID) {
		return File{}, shared.NotFound("file")
	}
	if !access.CanRead(a, access.Target{Kind: item.Kind, ID: item.ID, OrgID: orgID}) {
		return File{}, shared.NotFound("file")
	}
	live, err := r.store.ItemLive(ctx, orgID, item.Kind, item.ID)
	if err != nil || !live {
		return File{}, orNotFound(err)
	}
	f, found, err := r.store.File(ctx, orgID, fileID)
	if err != nil || !found {
		return File{}, orNotFound(err)
	}
	if f.ItemKind != item.Kind || f.ItemID != item.ID {
		ok, err := r.store.References(ctx, orgID, item.Kind, item.ID, fileID)
		if err != nil || !ok {
			return File{}, orNotFound(err)
		}
	}
	return f, nil
}

func orNotFound(err error) error {
	if err != nil {
		return err
	}
	return shared.NotFound("file")
}
