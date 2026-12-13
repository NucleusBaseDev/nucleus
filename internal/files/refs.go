package files

import (
	"context"
	"regexp"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// The write-time check on file references (AD-20). Reader serves a file
// through any live item whose content, comments or retained versions refer
// to it, so a reference is a grant: every content writer (page create,
// update and section update, kb.LinkPage, issue create, description and
// section, criteria, comments, history.KeepAsVersion) calls CheckRefs on
// the tree it is about to store, inside its write transaction, and the
// Markdown converters' attachment check (KnownFile) uses MayUse. Only the
// server's own copies skip it: a page made from a template copies the
// template's references (the actor reads the template), and a version
// restore writes a retained version of the same item, which passes anyway.

// refPattern finds the file ids stored JSON refers to, exactly the marks
// Reader's References looks for: an image's (or any text's)
// `nucleus://file/<id>`, an attachment's `"fileId":"<id>"`.
var refPattern = regexp.MustCompile(`(?:nucleus://file/|"fileId":")([0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})`)

// RefIDs lists, once each and in order, the file ids b refers to.
func RefIDs(b []byte) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range refPattern.FindAllSubmatch(b, -1) {
		if id := string(m[1]); !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// RefPort is what the reference check reads, on the write transaction's
// org file. The kb, issues and files ports implement it (store/sqlite).
type RefPort interface {
	// FileOwner reads the page or issue a file was uploaded into; false
	// when no file row has the id.
	FileOwner(ctx context.Context, fileID string) (kind, itemID string, ok bool, err error)
	// ItemReferences reports whether the item's current content, (for an
	// issue) its live comments or one of its retained versions refers to
	// the file: what Reader checks.
	ItemReferences(ctx context.Context, kind, itemID, fileID string) (bool, error)
	// FileReferrers lists the live pages and issues whose current content
	// or live comments refer to the file; with versions, those whose
	// retained versions do instead.
	FileReferrers(ctx context.Context, fileID string, versions bool) ([]Item, error)
}

// TxRefs is the files module's RefPort on a write transaction, for a module
// whose own port has none (history).
func TxRefs(tx pipeline.Tx) RefPort { return port(tx) }

// MayUse reports whether a file row has the id (exists) and whether the
// actor may write a reference to it into item (ok): the item owns it or
// already refers to it, or the actor can read the item that owns it, or
// another live page or issue that refers to it. Each step runs only when
// the ones before fail; the scans of other items come last.
func MayUse(ctx context.Context, p RefPort, a access.Actor, orgID string, item Item, fileID string) (exists, ok bool, err error) {
	kind, owner, found, err := p.FileOwner(ctx, fileID)
	if err != nil || !found {
		return false, false, err
	}
	if kind == item.Kind && owner == item.ID {
		return true, true, nil
	}
	if access.CanRead(a, access.Target{Kind: kind, ID: owner, OrgID: orgID}) {
		return true, true, nil
	}
	if ok, err := p.ItemReferences(ctx, item.Kind, item.ID, fileID); err != nil || ok {
		return true, ok, err
	}
	for _, versions := range []bool{false, true} {
		its, err := p.FileReferrers(ctx, fileID, versions)
		if err != nil {
			return true, false, err
		}
		for _, it := range its {
			if it != item && access.CanRead(a, access.Target{Kind: it.Kind, ID: it.ID, OrgID: orgID}) {
				return true, true, nil
			}
		}
	}
	return true, false, nil
}

// CheckRefs refuses next, the tree about to be stored in item, when it
// refers to a file the actor may not use (MayUse). Only references prev
// (the item's content before the write, nil for a new item or comment)
// does not hold are checked; an id no file row has is left alone, as an
// unknown file is (it serves nothing). The refusal is `validation`
// (reason file_ref) and names nothing about the file: a content write
// refused `not_found` would read as the item gone.
func CheckRefs(ctx context.Context, p RefPort, a access.Actor, orgID string, item Item, prev, next []byte) error {
	ids := RefIDs(next)
	if len(ids) == 0 {
		return nil
	}
	had := map[string]bool{}
	for _, id := range RefIDs(prev) {
		had[id] = true
	}
	for _, id := range ids {
		if had[id] {
			continue
		}
		exists, ok, err := MayUse(ctx, p, a, orgID, item, id)
		if err != nil {
			return err
		}
		if exists && !ok {
			return pipeline.Errorf(pipeline.CodeValidation, "the content refers to a file that is not available to you here; upload it again").
				WithDetails(map[string]any{"reason": "file_ref"})
		}
	}
	return nil
}
