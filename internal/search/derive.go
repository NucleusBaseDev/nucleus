package search

import (
	"context"

	"github.com/NucleusBaseDev/nucleus/internal/doc"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

func init() {
	pipeline.RegisterDerived(KindPage, derived{})
	pipeline.RegisterDerived(KindIssue, derived{})
}

func port(tx pipeline.Tx) Port { return tx.Port(PortSearch).(Port) }

// derived is the AD-24 step for pages and issues: every write affecting an
// item re-reads its title, and a write of its tree updates the rows of the
// blocks whose text changed.
type derived struct{}

func (derived) Update(ctx context.Context, tx pipeline.Tx, c *pipeline.Call, item pipeline.ItemRef) error {
	p := port(tx)
	if err := p.SyncTitle(ctx, item.Kind, item.ID); err != nil {
		return err
	}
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
	return Reindex(ctx, p, item.Kind, item.ID, blocks(d))
}

// blocks lists d's text blocks.
func blocks(d *doc.Doc) []Block {
	var out []Block
	for _, b := range doc.BlockTexts(d) {
		out = append(out, Block{ID: b.BlockID, Text: b.Text})
	}
	return out
}

// Reindex makes the item's block rows match blocks, touching only the rows
// whose text changed (AD-24).
func Reindex(ctx context.Context, p Port, kind, id string, blocks []Block) error {
	old, err := p.Blocks(ctx, kind, id)
	if err != nil {
		return err
	}
	var put []Block
	for _, b := range blocks {
		if text, ok := old[b.ID]; !ok || text != b.Text {
			put = append(put, b)
		}
		delete(old, b.ID)
	}
	var del []string
	for blockID := range old {
		del = append(del, blockID)
	}
	if len(put) == 0 && len(del) == 0 {
		return nil
	}
	return p.WriteBlocks(ctx, kind, id, put, del)
}

// BackfillItem is one stored item to index, for a file's first index.
type BackfillItem struct {
	Kind    string
	ID      string
	Content []byte
}

// Backfill indexes items: titles and blocks. A tree that does not parse is
// indexed by title only.
func Backfill(ctx context.Context, p Port, items []BackfillItem) error {
	for _, it := range items {
		if err := p.SyncTitle(ctx, it.Kind, it.ID); err != nil {
			return err
		}
		d, err := doc.ParseJSON(it.Content)
		if err != nil {
			continue
		}
		if err := Reindex(ctx, p, it.Kind, it.ID, blocks(d)); err != nil {
			return err
		}
	}
	return nil
}
