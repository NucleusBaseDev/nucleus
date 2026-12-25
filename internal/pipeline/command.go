// Package pipeline owns Dispatch, the command registry and the write step
// tables (AD-1). Every write in the system is a registered command run by
// Dispatch. The pipeline never imports a domain module: domain knowledge it
// needs arrives through the hook interfaces in steps.go.
package pipeline

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/NucleusBaseDev/nucleus/internal/access"
)

// FileKind is the kind of database file a command's transaction opens on.
type FileKind string

const (
	FileInstance FileKind = "instance"
	FileOrg      FileKind = "org"
)

// FileRef names one database file: instance.db or orgs/<OrgID>.db (AD-3).
type FileRef struct {
	Kind  FileKind
	OrgID string
}

// InstanceFile is the ref for data/instance.db.
func InstanceFile() FileRef { return FileRef{Kind: FileInstance} }

// OrgFile is the ref for data/orgs/<id>.db.
func OrgFile(id string) FileRef { return FileRef{Kind: FileOrg, OrgID: id} }

func (f FileRef) String() string {
	if f.Kind == FileOrg {
		return "org(" + f.OrgID + ")"
	}
	return string(f.Kind)
}

// ItemRef names one item whose stored row a command changes.
type ItemRef struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

// HistoryPolicy is a command's version policy (AD-11).
type HistoryPolicy string

const (
	// HistoryNone: the command never creates a version (fields, comments, autosave).
	HistoryNone HistoryPolicy = "none"
	// HistorySave: a user Save; skipped when unchanged since the last version.
	HistorySave HistoryPolicy = "save"
	// HistoryContent: an item write (content or fields); versioned when the
	// actor is an agent.
	HistoryContent HistoryPolicy = "content"
	// HistoryRestore: a restore; always versioned.
	HistoryRestore HistoryPolicy = "restore"
)

// Inverse is the command that undoes a command (AD-34).
type Inverse struct {
	Name    string          `json:"name"`
	Payload json.RawMessage `json:"payload"`
}

// Command is a registered write. Every write declares these (AD-1). Command
// values are decoded from the JSON payload; handlers receive a pointer so a
// handler may record its pre-image for Affects and Inverse.
type Command interface {
	// File is the database file the transaction opens on.
	File() FileRef
	// Target is the resource authorized against.
	Target() access.Target
	// Action is the registered command name, "<module>.<VerbNoun>".
	Action() string
	// Affects lists every item whose stored row the command changed. It is
	// called after the handler, inside the transaction.
	Affects(tx Tx) ([]ItemRef, error)
	// MutatesItem reports whether the command changes an item's row.
	MutatesItem() bool
	// History is the version policy (AD-11).
	History() HistoryPolicy
	// Inverse is how to undo the command, or nil for none (AD-34).
	Inverse() *Inverse
	// Audit is the FR-71 audit event kind, or "" for none.
	Audit() string
}

// Handler runs a command's domain logic inside the open transaction. Handlers
// are unexported in their modules and invoked only by Dispatch.
type Handler[PT Command] func(ctx context.Context, tx Tx, actor access.Actor, cmd PT) (any, error)

// AuditDetailer is optionally implemented by a command that declares an audit
// kind: its details are stored with the audit row. Details never hold
// secrets (passwords, tokens, session ids).
type AuditDetailer interface {
	AuditDetails() map[string]any
}

// UserOnly marks a command only a signed-in user may run (AD-14 actor-kind
// commands, such as managing access tokens): Dispatch refuses an agent actor
// with `forbidden`, whatever its role.
type UserOnly interface {
	UserOnly()
}

// AgentOnly marks a command only an agent may run (AD-14: setting the AI
// tag through kb.SetAITag): Dispatch refuses a user actor with `forbidden`,
// whatever its role.
type AgentOnly interface {
	AgentOnly()
}

// Precomputer is implemented by a command with pure, payload-only work
// (validating and canonicalizing a JSON tree): Dispatch runs Precompute
// after decoding, before the write transaction opens, and the handler uses
// the cached result at the point it used to compute it, so error order is
// unchanged (BEN-7). ctx bounds any wait for capacity to do it.
type Precomputer interface {
	Precompute(ctx context.Context)
}

// ActorRefresher is implemented by a command dispatched after slow work done
// outside the writer by its caller (receiving an uploaded file): Dispatch
// reads the actor's roles again inside the transaction, as it does after its
// own precomputation and preparation (AD-4, BEN-83).
type ActorRefresher interface {
	RefreshActor()
}

// MultiTarget is implemented by a command that needs its action on more
// than its Target, such as a move's destination folder: Dispatch authorizes
// every one with the command's minimum role.
type MultiTarget interface {
	MoreTargets() []access.Target
}

// actorKind refuses an actor whose kind the command does not accept.
func actorKind(name string, cmd Command, actor access.Actor) error {
	if _, ok := cmd.(UserOnly); ok && actor.Kind != access.KindUser {
		return Errorf(CodeForbidden, "%s is only for signed-in users", name)
	}
	if _, ok := cmd.(AgentOnly); ok && actor.Kind != access.KindAgent {
		return Errorf(CodeForbidden, "%s is only for agents", name)
	}
	return nil
}

// NoStoredResult marks a command whose result is not stored for replay and
// whose payload is not hashed (AD-13 exception, owner decision in story 5):
// sign-in and root setup, whose payloads carry secrets and whose results
// name a session that only the first attempt creates. The client sends a
// fresh command id per attempt.
type NoStoredResult interface {
	NoStoredResult()
}

// Preparable commands can prepare expensive, request-local input outside the
// write transaction. The returned release must be held until Dispatch ends.
type Preparable interface {
	NeedsPreparation() bool
	Prepare(context.Context) (context.Context, func(), error)
}

// SnapshotPreparable acquires the existing preparation capacity before a
// second short probe copies old stored content. Preparation runs only after
// that probe has rolled back.
type SnapshotPreparable interface {
	AcquirePreparation(context.Context) (func(), error)
	PrepareWithSnapshot(context.Context, []byte, bool) (context.Context, error)
}

type preparationProbeKey struct{}
type preparationSnapshotKey struct{}
type preparationSnapshotEligibleKey struct{}

type preparationSnapshot struct {
	bytes          []byte
	captured       bool
	captureAllowed bool
	oversized      bool
}

var errPreparationRequired = errors.New("pipeline: preparation required")

// RequirePreparation stops a probe at the normal conversion point. The
// dispatcher rolls its transaction back before preparing the input.
func RequirePreparation(ctx context.Context) error {
	if probe, _ := ctx.Value(preparationProbeKey{}).(bool); probe {
		return errPreparationRequired
	}
	return nil
}

// PreparingStoredSnapshot reports whether this is an update probe that may
// capture old content. The first probe validates but never retains a copy.
func PreparingStoredSnapshot(ctx context.Context) bool {
	eligible, _ := ctx.Value(preparationSnapshotEligibleKey{}).(bool)
	return eligible
}

// RequirePreparationWithSnapshot stops the probe at conversion, retaining a
// bounded copy only in the second probe, after capacity has been acquired.
func RequirePreparationWithSnapshot(ctx context.Context, old []byte, max int) error {
	if capture, ok := ctx.Value(preparationSnapshotKey{}).(*preparationSnapshot); ok {
		capture.oversized = len(old) > max
		if capture.captureAllowed && !capture.oversized {
			capture.bytes = append([]byte(nil), old...)
			capture.captured = true
		}
	}
	return RequirePreparation(ctx)
}
