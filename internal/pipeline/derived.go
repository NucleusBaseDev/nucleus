package pipeline

import (
	"context"
	"encoding/json"
	"slices"
	"sync"
)

// The AD-24 derived-data step. Dispatch's default Derived hook runs, for
// each affected item, the steps registered for its kind by the modules that
// derive data from it (links now; search and attachment references later),
// so the pipeline never imports a domain module and the module owning an
// item never imports the module deriving from it.

// ItemDerived updates one module's derived data for one affected item,
// inside the command's transaction.
type ItemDerived interface {
	Update(ctx context.Context, tx Tx, c *Call, item ItemRef) error
}

// ContentSource is implemented by a command that wrote the tree of some of
// the items it affects: NewContent returns the item's new canonical tree
// (internal/doc JSON), so derived steps read it from the command rather
// than from the owning module. A derived step reports the items whose
// derived reads changed through DerivedChanged, so the command's result can
// tell clients what to refresh. Commands get both by embedding
// ContentWrites.
type ContentSource interface {
	NewContent(item ItemRef) (json.RawMessage, bool)
	DerivedChanged(what string, items ...ItemRef)
}

// DerivedLinks names the link rows in DerivedChanged and Changed.
const DerivedLinks = "links"

// ContentWrites records the trees a command's handler stored and what the
// derived steps changed. Embed it in a content-writing command; it is not
// part of the payload.
type ContentWrites struct {
	trees   map[ItemRef]json.RawMessage
	derived map[string][]ItemRef
}

// Wrote records the canonical tree stored for item.
func (w *ContentWrites) Wrote(item ItemRef, tree json.RawMessage) {
	if w.trees == nil {
		w.trees = map[ItemRef]json.RawMessage{}
	}
	w.trees[item] = tree
}

// NewContent implements ContentSource.
func (w *ContentWrites) NewContent(item ItemRef) (json.RawMessage, bool) {
	t, ok := w.trees[item]
	return t, ok
}

// DerivedChanged implements ContentSource; each item is kept once.
func (w *ContentWrites) DerivedChanged(what string, items ...ItemRef) {
	if w.derived == nil {
		w.derived = map[string][]ItemRef{}
	}
	for _, it := range items {
		if !slices.Contains(w.derived[what], it) {
			w.derived[what] = append(w.derived[what], it)
		}
	}
}

// Changed lists the items a derived step reported for what.
func (w *ContentWrites) Changed(what string) []ItemRef { return w.derived[what] }

var (
	derivedMu    sync.RWMutex
	derivedKinds = map[string][]ItemDerived{}
)

// RegisterDerived adds a derived-data step for an item kind. Several modules
// may register for one kind; their steps run in registration order.
func RegisterDerived(kind string, d ItemDerived) {
	derivedMu.Lock()
	defer derivedMu.Unlock()
	derivedKinds[kind] = append(derivedKinds[kind], d)
}

func derivedFor(kind string) []ItemDerived {
	derivedMu.RLock()
	defer derivedMu.RUnlock()
	return derivedKinds[kind]
}

// kindDerived is the default Derived hook.
type kindDerived struct{}

func (kindDerived) Update(ctx context.Context, tx Tx, c *Call, items []ItemRef) error {
	for _, it := range items {
		for _, d := range derivedFor(it.Kind) {
			if err := d.Update(ctx, tx, c, it); err != nil {
				return err
			}
		}
	}
	return nil
}
