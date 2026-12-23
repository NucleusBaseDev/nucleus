package pipeline

import (
	"context"
	"maps"

	"github.com/NucleusBaseDev/nucleus/internal/access"
)

// Call is what Dispatch hands to every step hook.
type Call struct {
	CommandID string
	Name      string
	TabID     string
	Actor     access.Actor
	Command   Command
	// Parent is the command that ran this one through Sub (a restore's
	// content and field writes); nil for a dispatched command.
	Parent *Call

	// bumped records, on the root call, the items whose revision (and
	// content_revision) this write already bumped: a decomposed write bumps
	// each counter at most once.
	bumped map[ItemRef]bool
	// state is scratch space for step hooks, keyed by the hook.
	state map[any]any
}

// Root is the dispatched command this call belongs to.
func (c *Call) Root() *Call {
	for c.Parent != nil {
		c = c.Parent
	}
	return c
}

// State returns the step hooks' scratch value under key on the root call.
func (c *Call) State(key any) any { return c.Root().state[key] }

// SetState sets the step hooks' scratch value under key on the root call.
func (c *Call) SetState(key, v any) {
	r := c.Root()
	if r.state == nil {
		r.state = map[any]any{}
	}
	r.state[key] = v
}

// bumpedSnapshot copies the root's bump record, so a sub-command rolled
// back to its savepoint can put it back (its bumps were undone too).
func (c *Call) bumpedSnapshot() map[ItemRef]bool {
	return maps.Clone(c.Root().bumped)
}

func (c *Call) restoreBumped(m map[ItemRef]bool) { c.Root().bumped = m }

// bump reports whether item still needs the bump of this kind, and marks
// it done. A content bump after a field bump is still needed.
func (c *Call) bump(item ItemRef, content bool) bool {
	r := c.Root()
	if r.bumped == nil {
		r.bumped = map[ItemRef]bool{}
	}
	had, seen := r.bumped[item]
	if seen && (had || !content) {
		return false
	}
	r.bumped[item] = content || had
	return true
}

// The hook interfaces below are the step-table positions not yet backed by a
// module. Dispatch calls each in its AD-1 position; the defaults do nothing.
// The owning module (history, links, search, events, audit, ...) supplies the
// real implementation when it lands.

// Guard is a safety guard (AD-14): Non-AI, actor-kind commands, locks.
type Guard interface {
	Check(ctx context.Context, tx Tx, c *Call) error
}

// Revisions checks base revisions before the handler and bumps them per
// affected item after it (AD-10).
type Revisions interface {
	Check(ctx context.Context, tx Tx, c *Call) error
	Bump(ctx context.Context, tx Tx, c *Call, item ItemRef) error
}

// Versions writes the pre-write version before the handler and a version per
// policy for each affected item after it (AD-11).
type Versions interface {
	PreWrite(ctx context.Context, tx Tx, c *Call) error
	Record(ctx context.Context, tx Tx, c *Call, item ItemRef) error
}

// Outbox appends invalidation events in the transaction (AD-15): one per
// affected item on org files, one per command on the instance file.
type Outbox interface {
	Append(ctx context.Context, tx Tx, c *Call, item ItemRef) error
	AppendInstance(ctx context.Context, tx Tx, c *Call) error
}

// Activity writes the one activity row per org command (AD-32).
type Activity interface {
	Record(ctx context.Context, tx Tx, c *Call, items []ItemRef) error
}

// Derived updates derived data (links, FTS, attachment refs) in the
// transaction (AD-24).
type Derived interface {
	Update(ctx context.Context, tx Tx, c *Call, items []ItemRef) error
}

// Auditor writes the audit row of a command that declares one: an instance
// command's in its own transaction, an org command's in an instance.db
// transaction after the org file commits.
type Auditor interface {
	Record(ctx context.Context, tx Tx, c *Call, kind string) error
}

// Committer is told about each command after it commits.
type Committer interface {
	Committed(ctx context.Context, c *Call)
}

// Committers tells each of its committers in turn.
type Committers []Committer

func (cs Committers) Committed(ctx context.Context, c *Call) {
	for _, x := range cs {
		x.Committed(ctx, c)
	}
}

// Hooks holds the step implementations. A nil field is a no-op, except
// Revisions and Derived, whose defaults run the per-kind steps registered
// with RegisterRevisions and RegisterDerived.
type Hooks struct {
	// Actors re-reads an actor's roles for the final transaction of a command
	// whose document was prepared, or whose upload was received, outside the
	// writer. Nil keeps the actor the
	// request began with.
	Actors    ActorSource
	Guards    []Guard
	Revisions Revisions
	Versions  Versions
	Outbox    Outbox
	Activity  Activity
	Derived   Derived
	Auditor   Auditor
	// Committed runs after a command commits, outside its transaction (a
	// change that other files derive from, such as an instance setting).
	Committed Committer
}

// ActorSource builds a user's or agent's actor from their current grants; a
// deactivated or unknown user is anonymous. org.Reader implements it.
type ActorSource interface {
	ActorFor(ctx context.Context, userID string, kind access.ActorKind, client string) (access.Actor, error)
}

type noop struct{}

func (noop) Check(context.Context, Tx, *Call) error                     { return nil }
func (noop) Bump(context.Context, Tx, *Call, ItemRef) error             { return nil }
func (noop) PreWrite(context.Context, Tx, *Call) error                  { return nil }
func (noop) Record(context.Context, Tx, *Call, ItemRef) error           { return nil }
func (noop) Append(context.Context, Tx, *Call, ItemRef) error           { return nil }
func (noop) AppendInstance(context.Context, Tx, *Call) error            { return nil }
func (noopActivity) Record(context.Context, Tx, *Call, []ItemRef) error { return nil }
func (noopAuditor) Record(context.Context, Tx, *Call, string) error     { return nil }

type noopActivity struct{}
type noopAuditor struct{}

func (h Hooks) withDefaults() Hooks {
	if h.Revisions == nil {
		h.Revisions = kindRevisions{}
	}
	if h.Versions == nil {
		h.Versions = noop{}
	}
	if h.Outbox == nil {
		h.Outbox = noop{}
	}
	if h.Activity == nil {
		h.Activity = noopActivity{}
	}
	if h.Derived == nil {
		h.Derived = kindDerived{}
	}
	if h.Auditor == nil {
		h.Auditor = noopAuditor{}
	}
	return h
}
