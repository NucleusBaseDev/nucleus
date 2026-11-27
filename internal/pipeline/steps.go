package pipeline

import (
	"context"

	"github.com/NucleusBaseDev/nucleus/internal/access"
)

// Call is what Dispatch hands to every step hook.
type Call struct {
	CommandID string
	Name      string
	TabID     string
	Actor     access.Actor
	Command   Command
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

// Auditor writes the audit row of an instance command that declares one.
type Auditor interface {
	Record(ctx context.Context, tx Tx, c *Call, kind string) error
}

// Hooks holds the step implementations. A nil field is a no-op, except
// Revisions, whose default runs the per-kind steps registered with
// RegisterRevisions.
type Hooks struct {
	Guards    []Guard
	Revisions Revisions
	Versions  Versions
	Outbox    Outbox
	Activity  Activity
	Derived   Derived
	Auditor   Auditor
}

type noop struct{}

func (noop) Check(context.Context, Tx, *Call) error                     { return nil }
func (noop) Bump(context.Context, Tx, *Call, ItemRef) error             { return nil }
func (noop) PreWrite(context.Context, Tx, *Call) error                  { return nil }
func (noop) Record(context.Context, Tx, *Call, ItemRef) error           { return nil }
func (noop) Append(context.Context, Tx, *Call, ItemRef) error           { return nil }
func (noop) AppendInstance(context.Context, Tx, *Call) error            { return nil }
func (noop) Update(context.Context, Tx, *Call, []ItemRef) error         { return nil }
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
		h.Derived = noop{}
	}
	if h.Auditor == nil {
		h.Auditor = noopAuditor{}
	}
	return h
}
