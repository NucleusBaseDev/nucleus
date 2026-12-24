package kb

import (
	"context"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// The AI and Non-AI tags (FR-38, FR-62).

// TagLookup reads the tag that counts for an item.
type TagLookup interface {
	// EffectiveTag is the nearest tag of the folder or page and its folder
	// chain; TagNone when there is none, or no such item.
	EffectiveTag(ctx context.Context, kind, id string) (Tag, error)
}

// TagPort is the storage of tags.
type TagPort interface {
	TagLookup
	// SetTag sets the folder's or page's own tag (TagNone clears it).
	SetTag(ctx context.Context, kind, id string, tag Tag) error
}

// ---- tag commands -----------------------------------------------------------

// tagCmd is what the tag commands share: the folder or page they tag. All
// are field commands: last write wins (AD-12).
type tagCmd struct {
	orgCmd
	ItemKind string `json:"itemKind"`
	ItemID   string `json:"itemId"`
}

func (c *tagCmd) Target() access.Target { return c.target(c.ItemKind, c.ItemID) }

// itemLookup reads a folder or a page.
type itemLookup interface {
	FolderLookup
	PageLookup
}

// current is the live item's own tag.
func (c *tagCmd) current(ctx context.Context, p itemLookup) (Tag, error) {
	if c.ItemKind != KindFolder && c.ItemKind != KindPage {
		return TagNone, shared.Invalid("itemKind", "itemKind must be folder or page")
	}
	if err := shared.CheckID("itemId", c.ItemID); err != nil {
		return TagNone, err
	}
	if c.ItemKind == KindFolder {
		f, err := liveFolder(ctx, p, c.ItemID)
		return f.Tag, err
	}
	pg, err := livePage(ctx, p, c.ItemID)
	return pg.Tag, err
}

func (c *tagCmd) write(ctx context.Context, p TagPort, tag Tag) (any, error) {
	if err := p.SetTag(ctx, c.ItemKind, c.ItemID, tag); err != nil {
		return nil, err
	}
	c.changed(c.ItemKind, c.ItemID)
	return itemResult{c.ItemKind, c.ItemID}, nil
}

// set tags an untagged item. Home takes no tag: no screen shows it. An item
// carrying the other tag is refused: replacing a tag removes it, which only
// kb.RemoveTag (an Admin) may do.
func (c *tagCmd) set(ctx context.Context, tx pipeline.Tx, tag Tag) (any, error) {
	p := port(tx)
	cur, err := c.current(ctx, p)
	if err != nil {
		return nil, err
	}
	if c.ItemKind == KindFolder {
		if f, err := liveFolder(ctx, p, c.ItemID); err != nil {
			return nil, err
		} else if f.IsHome {
			return nil, shared.Conflict("home", "Home takes no tag")
		}
	}
	switch {
	case cur == tag:
		return itemResult{c.ItemKind, c.ItemID}, nil
	case cur != TagNone:
		return nil, shared.Conflict("tagged", "the item already has a tag, which only an Admin removes")
	}
	return c.write(ctx, p, tag)
}

// SetAITag tags a folder or page AI. Only agents run it (AD-14).
type SetAITag struct{ tagCmd }

func (c *SetAITag) Action() string { return CmdSetAITag }

// AgentOnly implements pipeline.AgentOnly.
func (c *SetAITag) AgentOnly() {}

func setAITag(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *SetAITag) (any, error) {
	return c.set(ctx, tx, TagAI)
}

// SetUserAITag is a signed-in user marking a folder or page AI in the web UI.
type SetUserAITag struct{ tagCmd }

func (c *SetUserAITag) Action() string { return CmdSetUserAITag }

// UserOnly implements pipeline.UserOnly.
func (c *SetUserAITag) UserOnly() {}

func setUserAITag(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *SetUserAITag) (any, error) {
	return c.set(ctx, tx, TagAI)
}

// SetNonAITag puts a folder or page off limits to agents. Only users run it.
type SetNonAITag struct{ tagCmd }

func (c *SetNonAITag) Action() string { return CmdSetNonAITag }

// UserOnly implements pipeline.UserOnly.
func (c *SetNonAITag) UserOnly() {}

func setNonAITag(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *SetNonAITag) (any, error) {
	return c.set(ctx, tx, TagNonAI)
}

// RemoveTag removes a folder's or page's own tag, AI or Non-AI. Only users
// run it, and it is an Admin action.
type RemoveTag struct{ tagCmd }

func (c *RemoveTag) Action() string { return CmdRemoveTag }

// UserOnly implements pipeline.UserOnly.
func (c *RemoveTag) UserOnly() {}

func removeTag(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *RemoveTag) (any, error) {
	p := port(tx)
	cur, err := c.current(ctx, p)
	if err != nil {
		return nil, err
	}
	if cur == TagNone {
		return itemResult{c.ItemKind, c.ItemID}, nil
	}
	return c.write(ctx, p, TagNone)
}
