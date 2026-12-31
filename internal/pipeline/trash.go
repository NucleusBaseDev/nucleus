package pipeline

import (
	"context"
	"fmt"
	"sync"

	"github.com/NucleusBaseDev/nucleus/internal/access"
)

// The AD-28 trash seam. Trash units are owned by history; the modules that
// own an item kind register how to stamp an item and its descendants into a
// unit, so history never imports kb or issues.

// TrashRequest is one trash of a root item into a unit.
type TrashRequest struct {
	ID     string
	UnitID string
	Actor  access.Actor
	// SubIssues is "trash" or "detach" for an issue, or "" (AD-28).
	SubIssues string
}

// Trashed is what a stamp changed: every item stamped (the root first), the
// items it changed without trashing them (sub-issues detached from the
// root, AD-28), and the root's parent before the trash (a folder id, or ""
// for none). ChangedBefore holds the state of each changed item before
// the change, in Changed's order, so history keeps a version of it, and
// ChangedValues the field that changed on each.
type Trashed struct {
	Items         []ItemRef
	Changed       []ItemRef
	ChangedBefore []Snapshot
	ChangedValues []FieldChange
	ParentID      string
}

// Trashable is implemented by the module owning a trashable item kind.
type Trashable interface {
	// Stamp sets r.UnitID on the live root and each live descendant. A
	// missing or trashed root is `not_found`.
	Stamp(ctx context.Context, tx Tx, r TrashRequest) (Trashed, error)
}

var (
	trashMu    sync.RWMutex
	trashKinds = map[string]Trashable{}
)

// RegisterTrashable registers the trash stamp of an item kind. It panics on
// a duplicate kind.
func RegisterTrashable(kind string, t Trashable) {
	trashMu.Lock()
	defer trashMu.Unlock()
	if _, dup := trashKinds[kind]; dup {
		panic(fmt.Sprintf("pipeline: trashable kind %q registered twice", kind))
	}
	trashKinds[kind] = t
}

// TrashableKind returns the registered trash stamp of a kind, if any.
func TrashableKind(kind string) (Trashable, bool) {
	trashMu.RLock()
	defer trashMu.RUnlock()
	t, ok := trashKinds[kind]
	return t, ok
}
