package links

import (
	"context"
	"encoding/json"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/doc"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

func init() {
	pipeline.RegisterDerived(KindPage, derived{})
	pipeline.RegisterDerived(KindIssue, derived{})
}

var now = func() time.Time { return time.Now().UTC() }

func port(tx pipeline.Tx) Port { return tx.Port(PortLinks).(Port) }

// derived is the AD-24 step for pages and issues: a command that wrote an
// item's tree (pipeline.ContentSource) gets its content links replaced, and
// learns which items' link reads changed. Other commands touching the item
// leave its links alone.
type derived struct{}

func (derived) Update(ctx context.Context, tx pipeline.Tx, c *pipeline.Call, item pipeline.ItemRef) error {
	src, ok := c.Command.(pipeline.ContentSource)
	if !ok {
		return nil
	}
	content, ok := src.NewContent(item)
	if !ok {
		return nil
	}
	d, err := doc.ParseJSON(content)
	if err != nil {
		return err
	}
	changed, err := ReplaceDerived(ctx, tx, item, doc.References(d), c.Actor.UserID)
	if err != nil {
		return err
	}
	src.DerivedChanged(pipeline.DerivedLinks, changed...)
	return nil
}

// rowKey is what makes a content link row: the source block and the target.
type rowKey struct{ block, kind, id, heading string }

// ReplaceDerived makes source's content links match set, the inline
// references of its new tree, inside the content write's transaction
// (AD-29). It diffs row by row on (block, target, heading): rows that stay
// keep their id and date, and only rows that differ are deleted or
// inserted. Explicit links are never touched. A reference to an id with no
// page or issue row in this org file (a bogus id, or another organization's
// item) is not stored, nor is a reference to the source itself; a section
// link whose heading is not in the target page is stored as a page link.
// It returns the items whose link reads changed: the source and the
// targets of every row added or removed (none when nothing changed).
func ReplaceDerived(ctx context.Context, tx pipeline.Tx, source pipeline.ItemRef, set []doc.Ref, by string) ([]pipeline.ItemRef, error) {
	return replace(ctx, port(tx), source, set, by, now())
}

func replace(ctx context.Context, p Port, source pipeline.ItemRef, set []doc.Ref, by string, at time.Time) ([]pipeline.ItemRef, error) {
	existing, err := p.ContentLinks(ctx, source.Kind, source.ID)
	if err != nil {
		return nil, err
	}
	old := map[rowKey]Link{}
	for _, l := range existing {
		old[rowKey{l.SourceBlockID, l.TargetKind, l.TargetID, l.TargetBlockID}] = l
	}
	known := map[[2]string]bool{}
	headings := map[string]map[string]bool{}
	next := map[rowKey]bool{}
	var order []rowKey
	for _, r := range set {
		if r.TargetKind == source.Kind && r.TargetID == source.ID {
			continue
		}
		k := [2]string{r.TargetKind, r.TargetID}
		ok, seen := known[k]
		if !seen {
			if ok, err = p.ItemExists(ctx, r.TargetKind, r.TargetID); err != nil {
				return nil, err
			}
			known[k] = ok
		}
		if !ok {
			continue
		}
		heading := r.TargetBlockID
		if heading != "" && r.TargetKind == KindPage {
			hs, seen := headings[r.TargetID]
			if !seen {
				if hs, err = pageHeadings(ctx, p, r.TargetID); err != nil {
					return nil, err
				}
				headings[r.TargetID] = hs
			}
			if !hs[heading] {
				heading = ""
			}
		}
		key := rowKey{r.BlockID, r.TargetKind, r.TargetID, heading}
		if !next[key] {
			next[key] = true
			order = append(order, key)
		}
	}

	var gone []string
	var touched []pipeline.ItemRef
	for k, l := range old {
		if !next[k] {
			gone = append(gone, l.ID)
			touched = append(touched, pipeline.ItemRef{Kind: k.kind, ID: k.id})
		}
	}
	if len(gone) > 0 {
		if err := p.DeleteLinks(ctx, gone); err != nil {
			return nil, err
		}
	}
	for _, k := range order {
		if _, had := old[k]; had {
			continue
		}
		if err := p.InsertLink(ctx, Link{
			ID: uuid.NewV7().String(), Origin: OriginContent,
			SourceKind: source.Kind, SourceID: source.ID, SourceBlockID: k.block,
			TargetKind: k.kind, TargetID: k.id, TargetBlockID: k.heading,
			CreatedBy: by, CreatedAt: at,
		}); err != nil {
			return nil, err
		}
		touched = append(touched, pipeline.ItemRef{Kind: k.kind, ID: k.id})
	}
	if len(touched) == 0 {
		return nil, nil
	}
	out := []pipeline.ItemRef{source}
	for _, t := range touched {
		dup := false
		for _, o := range out {
			dup = dup || o == t
		}
		if !dup {
			out = append(out, t)
		}
	}
	return out, nil
}

// pageHeadings is the set of heading block ids in a page's stored tree.
func pageHeadings(ctx context.Context, p Port, pageID string) (map[string]bool, error) {
	out := map[string]bool{}
	content, ok, err := p.PageContent(ctx, pageID)
	if err != nil || !ok {
		return out, err
	}
	d, err := doc.ParseJSON(content)
	if err != nil {
		return out, nil
	}
	var walk func([]*doc.Node)
	walk = func(ns []*doc.Node) {
		for _, n := range ns {
			if n.Type == doc.TypeHeading {
				if id, _ := n.Attrs["id"].(string); id != "" {
					out[id] = true
				}
			}
			walk(n.Content)
		}
	}
	walk(d.Content)
	return out, nil
}

// BackfillItem is one stored tree to derive content links from.
type BackfillItem struct {
	Kind      string
	ID        string
	CreatedBy string
	Content   json.RawMessage
}

// Backfill derives the content links of trees stored before the link table
// existed (the 0005 migration's Go step). A tree that does not parse is
// skipped: it gets its links on its next save.
func Backfill(ctx context.Context, p Port, items []BackfillItem, at time.Time) error {
	for _, it := range items {
		d, err := doc.ParseJSON(it.Content)
		if err != nil {
			continue
		}
		if _, err := replace(ctx, p, pipeline.ItemRef{Kind: it.Kind, ID: it.ID}, doc.References(d), it.CreatedBy, at); err != nil {
			return err
		}
	}
	return nil
}
