package pipeline

import (
	"context"
	"fmt"
	"sync"
)

// The AD-10 revision steps. Dispatch's default Revisions hook dispatches by
// item kind to the module that owns the kind, registered from its init, so
// the pipeline never imports a domain module.

// ItemRevisions is implemented by a domain module for the item kinds it owns.
type ItemRevisions interface {
	// CheckContent returns a `stale_revision` *Error, whose details carry the
	// latest content_revision and content, when item's content_revision is
	// not base (cmd is the content write, for modules that recognize a write
	// already applied). A missing item is `not_found`.
	CheckContent(ctx context.Context, tx Tx, cmd Command, item ItemRef, base int64) error
	// Bump increments item's revision, and its content_revision too when
	// content is true.
	Bump(ctx context.Context, tx Tx, item ItemRef, content bool) error
}

// ContentWrite is implemented by a command that replaces an item's tree
// against a base content_revision (AD-10 strict content writes). Dispatch
// checks the base before the handler runs.
type ContentWrite interface {
	ContentBase() (item ItemRef, base int64)
}

// ContentChanger is implemented by a command that changes the tree of some
// of the items it affects: their content_revision is bumped with their
// revision.
type ContentChanger interface {
	ChangesContent(item ItemRef) bool
}

var (
	revMu    sync.RWMutex
	revKinds = map[string]ItemRevisions{}
)

// RegisterRevisions registers the revision steps for an item kind. It panics
// on a duplicate kind.
func RegisterRevisions(kind string, r ItemRevisions) {
	revMu.Lock()
	defer revMu.Unlock()
	if _, dup := revKinds[kind]; dup {
		panic(fmt.Sprintf("pipeline: revisions for %q registered twice", kind))
	}
	revKinds[kind] = r
}

func revisionsFor(kind string) (ItemRevisions, bool) {
	revMu.RLock()
	defer revMu.RUnlock()
	r, ok := revKinds[kind]
	return r, ok
}

// kindRevisions is the default Revisions hook. Kinds without registered
// steps are left alone (their module bumps nothing yet).
type kindRevisions struct{}

func (kindRevisions) Check(ctx context.Context, tx Tx, c *Call) error {
	w, ok := c.Command.(ContentWrite)
	if !ok {
		return nil
	}
	item, base := w.ContentBase()
	r, ok := revisionsFor(item.Kind)
	if !ok {
		return Errorf(CodeValidation, "%s writes content of %s, which has no revision steps", c.Name, item.Kind)
	}
	return r.CheckContent(ctx, tx, c.Command, item, base)
}

func (kindRevisions) Bump(ctx context.Context, tx Tx, c *Call, item ItemRef) error {
	r, ok := revisionsFor(item.Kind)
	if !ok {
		return nil
	}
	content := false
	if cc, ok := c.Command.(ContentChanger); ok {
		content = cc.ChangesContent(item)
	}
	return r.Bump(ctx, tx, item, content)
}

// Finalizer is optionally implemented by a handler's result: Dispatch calls
// Finalize after every write step (revision bumps included), inside the
// transaction, and stores and returns what it gives. Results that report an
// item's counters use it so they show the bumped values.
type Finalizer interface {
	Finalize(ctx context.Context, tx Tx) (any, error)
}
