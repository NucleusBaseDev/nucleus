package pipeline

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"slices"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
)

// Envelope is one command submission from an adapter or a job.
type Envelope struct {
	// CommandID is the client-generated UUIDv7 idempotency key (AD-13).
	CommandID string
	// Name is the registered command name, "<module>.<VerbNoun>".
	Name    string
	Payload json.RawMessage
	Actor   access.Actor
	// TabID is the browser tab that sent the command, if any (AD-17).
	TabID string
}

// authorizer is the access seam. Production uses package access; tests swap it.
type authorizer interface {
	Can(actor access.Actor, action access.Action, target access.Target) bool
	CanRead(actor access.Actor, target access.Target) bool
}

type accessAuthorizer struct{}

func (accessAuthorizer) Can(a access.Actor, act access.Action, t access.Target) bool {
	return access.Can(a, act, t)
}

// CanRead decides forbidden versus not_found: a target the actor can read,
// or a container they can see (a role inside it), is `forbidden`.
func (accessAuthorizer) CanRead(a access.Actor, t access.Target) bool { return access.Visible(a, t) }

// Dispatcher runs every write (AD-1).
type Dispatcher struct {
	store Store
	hooks Hooks
	log   *slog.Logger
	authz authorizer
	now   func() time.Time
}

// New returns a Dispatcher writing through store. A nil logger discards logs.
func New(store Store, hooks Hooks, log *slog.Logger) *Dispatcher {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Dispatcher{
		store: store,
		hooks: hooks.withDefaults(),
		log:   log,
		authz: accessAuthorizer{},
		now:   time.Now,
	}
}

// Dispatch runs one command through its file kind's step table, in one
// transaction on the command's File(), and returns the handler's result as
// JSON. A matching replay returns the stored result after current authorization,
// without running guards or the handler again.
func (d *Dispatcher) Dispatch(ctx context.Context, env Envelope) (result json.RawMessage, err error) {
	start := d.now()
	outcome := "ok"
	var target access.Target
	defer func() {
		var cause slog.Attr
		if err != nil {
			cause = slog.String("error", err.Error())
			err = AsError(err)
			outcome = string(err.(*Error).Code)
		}
		d.log.LogAttrs(ctx, slog.LevelInfo, "dispatch",
			slog.String("request_id", RequestID(ctx)),
			slog.String("cmd", env.Name),
			slog.String("actor_id", env.Actor.UserID),
			slog.String("org_id", target.OrgID),
			slog.String("target_id", target.ID),
			slog.String("outcome", outcome),
			slog.Int64("duration_ms", d.now().Sub(start).Milliseconds()),
			cause,
		)
	}()

	id, perr := uuid.Parse(env.CommandID)
	if perr != nil || id[6]>>4 != 7 || id[8]&0xc0 != 0x80 {
		return nil, Errorf(CodeValidation, "command_id must be a UUIDv7")
	}
	// Canonical lowercase form, so a replay in another spelling is a replay.
	commandID := id.String()
	e, ok := lookup(env.Name)
	if !ok {
		return nil, Errorf(CodeValidation, "unknown command %q", env.Name)
	}
	cmd, err := decodePrecomputed(ctx, e, env.Payload, env.Actor)
	if err != nil {
		return nil, err
	}
	target = cmd.Target()
	// Commands that store no result (sign-in, root setup) are not hashed
	// either: nothing derived from their payload is kept.
	_, ephemeral := cmd.(NoStoredResult)
	var hash string
	if !ephemeral {
		if hash, err = payloadHash(env.Name, env.Actor, cmd); err != nil {
			return nil, err
		}
	}
	file := cmd.File()
	if file.Kind != FileInstance && file.Kind != FileOrg {
		return nil, Errorf(CodeValidation, "command %s declares no file", env.Name)
	}
	if file.Kind == FileOrg && target.OrgID != file.OrgID {
		return nil, Errorf(CodeValidation, "command %s targets org %q but writes org %q", env.Name, target.OrgID, file.OrgID)
	}

	preparer, probe := cmd.(Preparable)
	probe = probe && preparer.NeedsPreparation()
	probeCtx := ctx
	var firstSnapshot *preparationSnapshot
	if _, ok := cmd.(SnapshotPreparable); probe && ok {
		// Record only the size decision in the first probe: no snapshot bytes
		// may be retained until the shared preparation permit is held.
		firstSnapshot = &preparationSnapshot{}
		probeCtx = context.WithValue(ctx, preparationSnapshotKey{}, firstSnapshot)
	}
	// Work done outside the writer leaves time for a role to be revoked, so
	// the transaction that follows it reads the actor's roles again (AD-4).
	result, replay, err := d.dispatchOnce(probeCtx, env, e, cmd, file, target, commandID, hash, ephemeral, probe, workedOutside(cmd) && !probe)
	if probe && err == errPreparationRequired {
		// The probe rolled back before entering the parser. Re-decode the command
		// to discard any transient handler state accumulated by the probe.
		cmd, err = decodePrecomputed(ctx, e, env.Payload, env.Actor)
		if err != nil {
			return nil, err
		}
		preparer = cmd.(Preparable)
		if snapshot, ok := cmd.(SnapshotPreparable); ok && !firstSnapshot.oversized {
			var release func()
			release, err = snapshot.AcquirePreparation(ctx)
			if err != nil {
				return nil, err
			}
			defer release()
			capture := &preparationSnapshot{captureAllowed: true}
			captureCtx := context.WithValue(ctx, preparationSnapshotKey{}, capture)
			result, replay, err = d.dispatchOnce(captureCtx, env, e, cmd, file, target, commandID, hash, ephemeral, true, true)
			if err != errPreparationRequired {
				if replay {
					outcome = "replay"
				}
				return result, err
			}
			// The second probe may have changed transient command state too.
			cmd, err = decodePrecomputed(ctx, e, env.Payload, env.Actor)
			if err != nil {
				return nil, err
			}
			snapshot = cmd.(SnapshotPreparable)
			preparedCtx, prepErr := snapshot.PrepareWithSnapshot(ctx, capture.bytes, capture.captured)
			if prepErr != nil {
				return nil, prepErr
			}
			ctx = preparedCtx
		} else {
			var release func()
			preparedCtx, release, prepErr := preparer.Prepare(ctx)
			if prepErr != nil {
				return nil, prepErr
			}
			ctx = preparedCtx
			if release != nil {
				defer release()
			}
		}
		result, replay, err = d.dispatchOnce(ctx, env, e, cmd, file, target, commandID, hash, ephemeral, false, true)
	}
	if replay {
		outcome = "replay"
	}
	return result, err
}

// workedOutside reports whether work was done for cmd outside the writer before
// its first transaction: its own precomputation, or its caller's.
func workedOutside(cmd Command) bool {
	if _, ok := cmd.(Precomputer); ok {
		return true
	}
	_, ok := cmd.(ActorRefresher)
	return ok
}

// decodePrecomputed decodes the payload and runs the command's pure
// precomputation outside any transaction. It runs only for a signed-in
// actor: an anonymous request is refused before any costly work.
func decodePrecomputed(ctx context.Context, e *entry, payload json.RawMessage, actor access.Actor) (Command, error) {
	cmd, err := e.decode(payload)
	if err != nil {
		return nil, err
	}
	if p, ok := cmd.(Precomputer); ok && !actor.IsAnonymous() {
		p.Precompute(ctx)
	}
	return cmd, nil
}

// dispatchOnce runs a whole transaction. A probe executes normal checks until
// the domain reaches Markdown conversion, or commits normally if no parse is
// needed. Its rollback errors are propagated and never followed by preparation.
// refresh re-reads the actor's roles once the transaction holds the writer.
func (d *Dispatcher) dispatchOnce(ctx context.Context, env Envelope, e *entry, cmd Command, file FileRef, target access.Target, commandID, hash string, ephemeral, probe, refresh bool) (result json.RawMessage, replay bool, err error) {
	if probe {
		ctx = context.WithValue(ctx, preparationProbeKey{}, true)
		if _, ok := cmd.(SnapshotPreparable); ok {
			ctx = context.WithValue(ctx, preparationSnapshotEligibleKey{}, true)
		}
	}
	tx, err := d.store.Begin(ctx, file)
	if err != nil {
		return nil, false, err
	}
	committed := false
	defer func() {
		if !committed {
			if rollbackErr := tx.Rollback(); rollbackErr != nil && probe {
				err = Errorf(CodeUnavailable, "preparation preflight rollback failed")
			}
		}
	}()

	if refresh && d.hooks.Actors != nil && !env.Actor.IsAnonymous() {
		agent := env.Actor.Agent
		if env.Actor, err = d.hooks.Actors.ActorFor(ctx, env.Actor.UserID, env.Actor.Kind, env.Actor.Client); err != nil {
			return nil, false, err
		}
		env.Actor.Agent = agent // The request's own, not stored with the user.
	}

	// Idempotency lookup (both tables).
	var stored StoredResult
	found := false
	if !ephemeral {
		if stored, found, err = tx.LookupResult(ctx, commandID); err != nil {
			return nil, false, err
		}
	}
	// access.Can (both tables). Only RolePublic commands accept an anonymous
	// actor; for any other command there is no session, so `unauthenticated`.
	if err := d.authorize(env.Actor, e, target, cmd); err != nil {
		return nil, false, err
	}
	if found {
		if stored.PayloadHash != hash {
			return nil, false, Errorf(CodeValidation, "command_id %s was already used with a different payload", commandID)
		}
		return stored.Result, true, nil
	}

	call := &Call{CommandID: commandID, Name: e.name, TabID: env.TabID, Actor: env.Actor, Command: cmd}

	// Guards (both tables).
	for _, g := range d.hooks.Guards {
		if err := g.Check(ctx, tx, call); err != nil {
			return nil, false, err
		}
	}

	var res any
	switch file.Kind {
	case FileOrg:
		res, err = d.runOrg(ctx, tx, e, call)
	case FileInstance:
		res, err = d.runInstance(ctx, tx, e, call)
	}
	if err != nil {
		return nil, false, err
	}
	if f, ok := res.(Finalizer); ok {
		if res, err = f.Finalize(ctx, tx); err != nil {
			return nil, false, err
		}
	}

	out, err := json.Marshal(res)
	if err != nil {
		return nil, false, err
	}
	var inv json.RawMessage
	if i := cmd.Inverse(); i != nil {
		if inv, err = json.Marshal(i); err != nil {
			return nil, false, err
		}
	}
	// A NoStoredResult command keeps nothing: a retry with its id runs again.
	if !ephemeral {
		if err := tx.SaveResult(ctx, StoredResult{
			CommandID:   commandID,
			Name:        e.name,
			PayloadHash: hash,
			Result:      out,
			Inverse:     inv,
			CreatedAt:   d.now().UTC(),
		}); err != nil {
			return nil, false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	committed = true
	if file.Kind == FileOrg {
		d.auditOrgCommand(ctx, call)
	}
	if d.hooks.Committed != nil {
		d.hooks.Committed.Committed(ctx, call)
	}
	return out, false, nil
}

// auditOrgCommand writes the audit row of an org-file command that declares
// one (creating or deleting a container). audit_log lives in instance.db, so
// it is written in its own transaction after the org file commits; a failure
// is logged, since the command has already happened.
func (d *Dispatcher) auditOrgCommand(ctx context.Context, c *Call) {
	kind := c.Command.Audit()
	if kind == "" {
		return
	}
	err := func() error {
		tx, err := d.store.Begin(ctx, InstanceFile())
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if err := d.hooks.Auditor.Record(ctx, tx, c, kind); err != nil {
			return err
		}
		return tx.Commit()
	}()
	if err != nil {
		d.log.Error("audit row of an org command not written", "command", c.Name, "commandId", c.CommandID, "kind", kind, "err", err)
	}
}

func (d *Dispatcher) authorize(actor access.Actor, e *entry, target access.Target, cmd Command) error {
	if actor.IsAnonymous() && e.minRole != access.RolePublic {
		return Errorf(CodeUnauthenticated, "%s needs a signed-in actor", e.name)
	}
	targets := []access.Target{target}
	if m, ok := cmd.(MultiTarget); ok {
		targets = append(targets, m.MoreTargets()...)
	}
	for _, t := range targets {
		if !d.authz.Can(actor, access.Action{Name: e.name, MinRole: e.minRole}, t) {
			if d.authz.CanRead(actor, t) {
				return Errorf(CodeForbidden, "%s not allowed on %s", e.name, t.Kind)
			}
			return Errorf(CodeNotFound, "%s not found", t.Kind)
		}
	}
	return actorKind(e.name, cmd, actor)
}

// runOrg is the org step table after guards: revision check → pre-write
// version → handler → per affected item (revision bump, version, outbox) →
// activity → derived data → written items. Commit follows in Dispatch.
func (d *Dispatcher) runOrg(ctx context.Context, tx Tx, e *entry, c *Call) (any, error) {
	h := d.hooks
	if err := h.Revisions.Check(ctx, tx, c); err != nil {
		return nil, err
	}
	// Versions follow the dispatched command's policy only: a restore's
	// sub-commands are covered by the restore's own version (AD-11).
	versioned := c.Parent == nil
	if versioned {
		if err := h.Versions.PreWrite(ctx, tx, c); err != nil {
			return nil, err
		}
	}
	res, err := e.run(context.WithValue(ctx, subKey{}, &subRunner{d: d, parent: c}), tx, c.Actor, c.Command)
	if err != nil {
		return nil, err
	}
	items, err := c.Command.Affects(tx)
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		content := false
		if cc, ok := c.Command.(ContentChanger); ok {
			content = cc.ChangesContent(it)
		}
		if c.bump(it, content) {
			if err := h.Revisions.Bump(ctx, tx, c, it); err != nil {
				return nil, err
			}
		}
		if versioned {
			if err := h.Versions.Record(ctx, tx, c, it); err != nil {
				return nil, err
			}
		}
		if err := h.Outbox.Append(ctx, tx, c, it); err != nil {
			return nil, err
		}
	}
	// A Save or KeepAsVersion names an item it does not change: its version
	// is recorded without a bump.
	if it, ok := c.Command.(VersionTarget); ok && versioned && !slices.Contains(items, it.VersionItem()) {
		if err := h.Versions.Record(ctx, tx, c, it.VersionItem()); err != nil {
			return nil, err
		}
	}
	if err := h.Activity.Record(ctx, tx, c, items); err != nil {
		return nil, err
	}
	if err := h.Derived.Update(ctx, tx, c, items); err != nil {
		return nil, err
	}
	if err := itemsWritten(ctx, tx, c, items); err != nil {
		return nil, err
	}
	return res, nil
}

// runInstance is the instance step table after guards: handler → audit row if
// declared → instance outbox. Commit follows in Dispatch.
func (d *Dispatcher) runInstance(ctx context.Context, tx Tx, e *entry, c *Call) (any, error) {
	res, err := e.run(ctx, tx, c.Actor, c.Command)
	if err != nil {
		return nil, err
	}
	if kind := c.Command.Audit(); kind != "" {
		if err := d.hooks.Auditor.Record(ctx, tx, c, kind); err != nil {
			return nil, err
		}
	}
	if err := d.hooks.Outbox.AppendInstance(ctx, tx, c); err != nil {
		return nil, err
	}
	return res, nil
}

// payloadHash is the SHA-256 of the command name, the actor and the
// command's canonical JSON. Including the actor makes another actor's replay
// of a command_id a mismatch (`validation`), never a free stored result.
func payloadHash(name string, actor access.Actor, cmd Command) (string, error) {
	b, err := json.Marshal(cmd)
	if err != nil {
		return "", Errorf(CodeValidation, "payload not encodable: %v", err)
	}
	h := sha256.New()
	h.Write([]byte(name))
	h.Write([]byte{0})
	h.Write([]byte(actor.UserID))
	h.Write([]byte{0})
	h.Write([]byte(actor.Kind))
	h.Write([]byte{0})
	h.Write(b)
	return hex.EncodeToString(h.Sum(nil)), nil
}
