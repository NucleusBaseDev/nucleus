package kb

import (
	"context"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// Folder purpose (FR-35, AD-23), the AI and Non-AI tags (FR-38, FR-62) and
// the Non-AI guard (AD-14).

// ---- kb.SetFolderPurpose ----------------------------------------------------

// SetFolderPurpose sets or, with "", clears what a folder holds. A field
// command: last write wins (AD-12). Users and agents may run it.
type SetFolderPurpose struct {
	orgCmd
	FolderID string `json:"folderId"`
	Purpose  string `json:"purpose"`
}

func (c *SetFolderPurpose) Action() string        { return CmdSetFolderPurpose }
func (c *SetFolderPurpose) Target() access.Target { return c.target(KindFolder, c.FolderID) }

// cleanPurpose trims a purpose and checks it: one line of at most
// MaxPurposeLen characters; "" (or nothing visible) clears it.
func cleanPurpose(s string) (string, error) {
	t := strings.TrimFunc(norm.NFC.String(s), shared.Invisible)
	switch {
	case utf8.RuneCountInString(t) > MaxPurposeLen:
		return "", shared.Invalid("purpose_long", "purpose is over %d characters", MaxPurposeLen)
	case strings.ContainsFunc(t, unicode.IsControl):
		return "", shared.Invalid("purpose_control", "purpose is one line, without control characters")
	}
	return t, nil
}

func setFolderPurpose(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *SetFolderPurpose) (any, error) {
	if err := shared.CheckID("folderId", c.FolderID); err != nil {
		return nil, err
	}
	purpose, err := cleanPurpose(c.Purpose)
	if err != nil {
		return nil, err
	}
	p := port(tx)
	f, err := liveFolder(ctx, p, c.FolderID)
	if err != nil {
		return nil, err
	}
	if f.Purpose == purpose {
		return itemResult{KindFolder, f.ID}, nil
	}
	if err := p.SetFolderPurpose(ctx, f.ID, purpose); err != nil {
		return nil, err
	}
	c.changed(KindFolder, f.ID)
	return itemResult{KindFolder, f.ID}, nil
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

// current is the live item's own tag.
func (c *tagCmd) current(ctx context.Context, p Port) (Tag, error) {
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

func (c *tagCmd) write(ctx context.Context, p Port, tag Tag) (any, error) {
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

// ---- the Non-AI guard -------------------------------------------------------

// placed is implemented by a command that puts an item into a folder: the
// existing item it moves (none for a create) and the folder it goes into.
type placed interface {
	placement() (item pipeline.ItemRef, into string)
}

func (c *CreateFolder) placement() (pipeline.ItemRef, string) {
	return pipeline.ItemRef{}, c.ParentID
}
func (c *CreatePage) placement() (pipeline.ItemRef, string) { return pipeline.ItemRef{}, c.FolderID }
func (c *MoveFolder) placement() (pipeline.ItemRef, string) {
	return pipeline.ItemRef{Kind: KindFolder, ID: c.FolderID}, c.ParentID
}
func (c *MovePage) placement() (pipeline.ItemRef, string) {
	return pipeline.ItemRef{Kind: KindPage, ID: c.PageID}, c.FolderID
}

// NonAIGuard is the Non-AI guard (AD-14), a pipeline.Guard. It refuses with
// `non_ai` every agent command on a folder or page (create, update, rename,
// move, link, purpose, tag, version) when the item, any folder above it, the
// folder it goes into or any folder above that, or anything inside the item is
// tagged Non-AI. An AI tag nearer the item does not lift this: it changes only
// the effective tag that reads report. An item in the trash is judged with
// what its unit brings back, so a restore is guarded too. A command on an
// issue, such as linking it to a Non-AI page, is not its concern.
//
// It judges by the command's target, so a new command on folders or pages is
// guarded without being listed here; one that places an item implements
// placed, and one that copies another page (a template) implements sourced.
type NonAIGuard struct{}

var _ pipeline.Guard = NonAIGuard{}

// Check implements pipeline.Guard, reading inside the write transaction.
func (NonAIGuard) Check(ctx context.Context, tx pipeline.Tx, c *pipeline.Call) error {
	if c.Actor.Kind != access.KindAgent || tx.File().Kind != pipeline.FileOrg {
		return nil
	}
	var item pipeline.ItemRef
	into := ""
	if pl, ok := c.Command.(placed); ok {
		item, into = pl.placement()
	} else {
		t := c.Command.Target()
		item = pipeline.ItemRef{Kind: t.Kind, ID: t.ID}
	}
	var from pipeline.ItemRef
	if sc, ok := c.Command.(sourced); ok {
		from = sc.source()
	}
	if item.Kind != KindFolder && item.Kind != KindPage && into == "" && from.ID == "" {
		return nil
	}
	r := tagReader{port(tx)}
	// A page made from a template: the template is read for the agent. One
	// it cannot read is left to the handler's not_found, naming nothing.
	if from.Kind == KindPage && access.CanRead(c.Actor, access.Target{Kind: KindPage, ID: from.ID, OrgID: c.Command.Target().OrgID}) {
		if err := r.page(ctx, from.ID); err != nil {
			return err
		}
	}
	var err error
	switch item.Kind {
	case KindPage:
		err = r.page(ctx, item.ID)
	case KindFolder:
		err = r.folder(ctx, item.ID)
	}
	if err != nil {
		return err
	}
	return r.chain(ctx, into)
}

// tagReader refuses what is under a Non-AI tag, with `non_ai`.
type tagReader struct{ p Port }

// chain refuses a folder tagged Non-AI, or under one at any depth.
func (r tagReader) chain(ctx context.Context, id string) error {
	seen := map[string]bool{}
	for id != "" && !seen[id] {
		seen[id] = true
		f, ok, err := r.p.Folder(ctx, id)
		if err != nil || !ok {
			return err
		}
		if f.Tag == TagNonAI {
			return nonAI()
		}
		id = ""
		if f.ParentID != nil {
			id = *f.ParentID
		}
	}
	return nil
}

// page refuses a page tagged Non-AI or under such a folder.
func (r tagReader) page(ctx context.Context, id string) error {
	pg, ok, err := r.p.PageMeta(ctx, id)
	if err != nil {
		return err
	}
	if !ok {
		return r.trashed(ctx, KindPage, id)
	}
	if pg.Tag == TagNonAI {
		return nonAI()
	}
	return r.chain(ctx, pg.FolderID)
}

// folder refuses a folder tagged Non-AI, under such a folder or holding
// anything tagged so.
func (r tagReader) folder(ctx context.Context, id string) error {
	if err := r.chain(ctx, id); err != nil {
		return err
	}
	below, err := r.p.HasNonAIBelow(ctx, id)
	if err != nil {
		return err
	}
	if below {
		return nonAI()
	}
	return r.trashed(ctx, KindFolder, id)
}

// trashed refuses an item in the trash, such as one being restored, when
// it, anything that comes back with it or any folder above it is Non-AI.
func (r tagReader) trashed(ctx context.Context, kind, id string) error {
	found, err := r.p.TrashedNonAI(ctx, kind, id)
	if err != nil {
		return err
	}
	if found {
		return nonAI()
	}
	return nil
}

func nonAI() error {
	return pipeline.Errorf(pipeline.CodeNonAI, "the Non-AI tag keeps agents from changing this")
}
