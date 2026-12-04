package pipeline

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/NucleusBaseDev/nucleus/internal/access"
)

// The AD-11 version seams. The versions hook (implemented by history) needs
// to read an item's state and, for a restore, to know which of the owning
// module's commands put each part back. Modules register both per item kind
// here, so history never imports kb or issues, and the pipeline never
// imports a domain module.

// HistoryKeep is KeepAsVersion's policy: a kept_unsaved version of a tab's
// tree, which never changes the item (AD-11).
const HistoryKeep HistoryPolicy = "keep"

// Snapshot is an item's versioned state: its tree and attributes, and the
// counters it was read at.
type Snapshot struct {
	Tree            json.RawMessage `json:"tree"`
	Attributes      map[string]any  `json:"attributes"`
	Revision        int64           `json:"-"`
	ContentRevision int64           `json:"-"`
	// CreatedBy is the item's immutable owner (the fallback last writer).
	CreatedBy string `json:"-"`
}

// SubCommand is one command a restore dispatches. Field is the attribute it
// restores, or "" for the content write.
type SubCommand struct {
	Field   string
	Name    string
	Payload map[string]any
}

// VersionedKind is implemented by the module owning a versioned item kind.
type VersionedKind interface {
	// Snapshot reads the item's current state; false when it is missing or
	// trashed.
	Snapshot(ctx context.Context, tx Tx, id string) (Snapshot, bool, error)
	// RestoreCommands lists the commands that bring the item from cur back
	// to target: one strict content write first (when the trees differ),
	// then one field command per differing attribute the kind restores.
	RestoreCommands(orgID, id string, cur, target Snapshot) []SubCommand
}

var (
	verMu    sync.RWMutex
	verKinds = map[string]VersionedKind{}
)

// RegisterVersioned registers the versioned state of an item kind. It
// panics on a duplicate kind.
func RegisterVersioned(kind string, v VersionedKind) {
	verMu.Lock()
	defer verMu.Unlock()
	if _, dup := verKinds[kind]; dup {
		panic(fmt.Sprintf("pipeline: versioned kind %q registered twice", kind))
	}
	verKinds[kind] = v
}

// Versioned returns the registered versioned kind, if any.
func Versioned(kind string) (VersionedKind, bool) {
	verMu.RLock()
	defer verMu.RUnlock()
	v, ok := verKinds[kind]
	return v, ok
}

// VersionTarget is implemented by a command whose History() names an item
// it may not change (a Save, a KeepAsVersion, a restore): the versions hook
// records for that item even when Affects does not list it, without a
// revision bump.
type VersionTarget interface {
	VersionItem() ItemRef
}

// VersionItemOf is the item a command's version policy applies to: its
// VersionTarget, else the item of its strict content write.
func VersionItemOf(cmd Command) (ItemRef, bool) {
	if v, ok := cmd.(VersionTarget); ok {
		return v.VersionItem(), true
	}
	if w, ok := cmd.(ContentWrite); ok {
		it, _ := w.ContentBase()
		return it, true
	}
	return ItemRef{}, false
}

// PreWriteDeclarer is implemented by a command that changes more than one
// existing versioned item: it names every one before the handler runs, so
// each gets its pre_write version when its current state has none (AD-11).
// Without it, the command's version item (VersionItemOf, else its Target)
// is the only one.
type PreWriteDeclarer interface {
	PreWriteItems(ctx context.Context, tx Tx) ([]ItemRef, error)
}

// VersionInverse is embedded by commands whose undo is a restore of the
// version the versions hook recorded before them (AD-34: a content write
// restores its pre_write version). It is not part of the payload.
type VersionInverse struct {
	inverse *Inverse
}

// SetInverse records the command's inverse (the versions hook calls it).
func (v *VersionInverse) SetInverse(i *Inverse) { v.inverse = i }

// Inverse implements Command: the recorded inverse, or none.
func (v *VersionInverse) Inverse() *Inverse { return v.inverse }

// InverseSetter is implemented by commands embedding VersionInverse.
type InverseSetter interface {
	SetInverse(*Inverse)
}

// Savepointer is optionally implemented by a Tx: a restore's field
// sub-commands run inside savepoints so a refused one leaves nothing.
type Savepointer interface {
	Savepoint(ctx context.Context, name string) error
	ReleaseSavepoint(ctx context.Context, name string) error
	RollbackToSavepoint(ctx context.Context, name string) error
}

// ---- sub-commands -------------------------------------------------------------

type subKey struct{}

type subRunner struct {
	d      *Dispatcher
	parent *Call
}

// CommandID is the id of the command Dispatch is running, for a handler that
// derives ids from it (a bulk create's items, so a rerun makes the same
// ones); "" outside Dispatch.
func CommandID(ctx context.Context) string {
	if r, ok := ctx.Value(subKey{}).(*subRunner); ok {
		return r.parent.CommandID
	}
	return ""
}

// Sub runs a registered command inside the current command's transaction,
// as the same actor: access, guards, the revision check, the handler, the
// per-item steps and derived data run as for any org command, but nothing
// is stored for replay and no version is recorded (the parent's policy
// covers the whole write). Only a handler run by Dispatch can call it. A
// refused sub-command leaves no write behind when the Tx supports
// savepoints.
func Sub(ctx context.Context, tx Tx, name string, payload any) (json.RawMessage, error) {
	r, ok := ctx.Value(subKey{}).(*subRunner)
	if !ok {
		return nil, Errorf(CodeValidation, "pipeline.Sub outside Dispatch")
	}
	return r.d.sub(ctx, tx, r.parent, name, payload)
}

func (d *Dispatcher) sub(ctx context.Context, tx Tx, parent *Call, name string, payload any) (json.RawMessage, error) {
	e, ok := lookup(name)
	if !ok {
		return nil, Errorf(CodeValidation, "unknown command %q", name)
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	cmd, err := e.decode(raw)
	if err != nil {
		return nil, err
	}
	if f := cmd.File(); f != tx.File() {
		return nil, Errorf(CodeValidation, "sub-command %s writes %s, not %s", name, f, tx.File())
	}
	target := cmd.Target()
	if !d.authz.Can(parent.Actor, access.Action{Name: e.name, MinRole: e.minRole}, target) {
		if d.authz.CanRead(parent.Actor, target) {
			return nil, Errorf(CodeForbidden, "%s not allowed on %s", e.name, target.Kind)
		}
		return nil, Errorf(CodeNotFound, "%s not found", target.Kind)
	}
	if err := actorKind(e.name, cmd, parent.Actor); err != nil {
		return nil, err
	}
	c := &Call{CommandID: parent.CommandID, Name: e.name, TabID: parent.TabID, Actor: parent.Actor, Command: cmd, Parent: parent}
	sp, _ := tx.(Savepointer)
	const point = "sub_command"
	if sp != nil {
		if err := sp.Savepoint(ctx, point); err != nil {
			return nil, err
		}
	}
	bumped := parent.bumpedSnapshot()
	res, err := d.runSub(ctx, tx, e, c)
	if err != nil {
		parent.restoreBumped(bumped)
		if sp != nil {
			if rerr := sp.RollbackToSavepoint(ctx, point); rerr != nil {
				return nil, rerr
			}
			_ = sp.ReleaseSavepoint(ctx, point)
		}
		return nil, err
	}
	if sp != nil {
		if err := sp.ReleaseSavepoint(ctx, point); err != nil {
			return nil, err
		}
	}
	return res, nil
}

func (d *Dispatcher) runSub(ctx context.Context, tx Tx, e *entry, c *Call) (json.RawMessage, error) {
	for _, g := range d.hooks.Guards {
		if err := g.Check(ctx, tx, c); err != nil {
			return nil, err
		}
	}
	res, err := d.runOrg(ctx, tx, e, c)
	if err != nil {
		return nil, err
	}
	if f, ok := res.(Finalizer); ok {
		if res, err = f.Finalize(ctx, tx); err != nil {
			return nil, err
		}
	}
	return json.Marshal(res)
}
