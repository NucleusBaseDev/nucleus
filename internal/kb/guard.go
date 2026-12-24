package kb

import (
	"context"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// GuardPort is what the Non-AI guard (AD-14) reads.
type GuardPort interface {
	FolderLookup
	PageLookup
	NonAIBelowLookup
	// TrashedNonAI reports whether a trashed folder or page, anything in its
	// trash unit, or any folder above it (trashed or not) is tagged Non-AI;
	// false when no such item is in the trash.
	TrashedNonAI(ctx context.Context, kind, id string) (bool, error)
}

// NonAIBelowLookup looks for Non-AI tags inside a folder.
type NonAIBelowLookup interface {
	// HasNonAIBelow reports whether any folder or page inside the folder,
	// at any depth, is tagged Non-AI.
	HasNonAIBelow(ctx context.Context, folderID string) (bool, error)
}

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
type tagReader struct{ p GuardPort }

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
