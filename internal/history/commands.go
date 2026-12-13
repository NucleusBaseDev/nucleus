package history

import (
	"context"
	"encoding/json"
	"errors"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/doc"
	"github.com/NucleusBaseDev/nucleus/internal/files"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

func init() {
	// Editor actions (AD-4): saving, keeping and restoring versions write
	// the item's history. Root passes through the access bypass.
	pipeline.Register(CmdSaveVersion, access.RoleEditor, saveVersion)
	pipeline.Register(CmdKeepAsVersion, access.RoleEditor, keepAsVersion)
	pipeline.Register(CmdRestoreVersion, access.RoleEditor, restoreVersion)
}

// itemCmd holds what every history command shares: the org file, the item
// and no audit row.
type itemCmd struct {
	OrgID    string `json:"orgId"`
	ItemKind string `json:"itemKind"`
	ItemID   string `json:"itemId"`
}

func (c *itemCmd) File() pipeline.FileRef { return pipeline.OrgFile(c.OrgID) }
func (c *itemCmd) Target() access.Target {
	return access.Target{Kind: c.ItemKind, ID: c.ItemID, OrgID: c.OrgID}
}
func (c *itemCmd) Audit() string { return "" }
func (c *itemCmd) VersionItem() pipeline.ItemRef {
	return pipeline.ItemRef{Kind: c.ItemKind, ID: c.ItemID}
}

func invalid(reason, format string, args ...any) error {
	return pipeline.Errorf(pipeline.CodeValidation, format, args...).WithDetails(map[string]any{"reason": reason})
}

func conflict(reason, format string, args ...any) error {
	return pipeline.Errorf(pipeline.CodeConflict, format, args...).WithDetails(map[string]any{"reason": reason})
}

func isUUIDv7(s string) bool {
	id, err := uuid.Parse(s)
	return err == nil && id.String() == s && id[6]>>4 == 7 && id[8]&0xc0 == 0x80
}

// check validates the item and returns its kind's versioned state.
func (c *itemCmd) check(ctx context.Context, tx pipeline.Tx) (pipeline.VersionedKind, pipeline.Snapshot, error) {
	if c.ItemKind != ItemPage && c.ItemKind != ItemIssue {
		return nil, pipeline.Snapshot{}, invalid("itemKind", "itemKind must be page or issue")
	}
	if !isUUIDv7(c.ItemID) {
		return nil, pipeline.Snapshot{}, invalid("itemId", "itemId must be a lowercase UUIDv7")
	}
	vk, ok := pipeline.Versioned(c.ItemKind)
	if !ok {
		return nil, pipeline.Snapshot{}, invalid("itemKind", "%s has no versions", c.ItemKind)
	}
	snap, found, err := vk.Snapshot(ctx, tx, c.ItemID)
	if err != nil {
		return nil, pipeline.Snapshot{}, err
	}
	if !found {
		return nil, pipeline.Snapshot{}, pipeline.Errorf(pipeline.CodeNotFound, "%s not found", c.ItemKind)
	}
	return vk, snap, nil
}

// Saved is the result of history.SaveVersion and history.KeepAsVersion.
type Saved struct {
	Version Version `json:"version"`
	// Details.unchanged: a Save found the state already in Version.
	Details map[string]any `json:"details,omitempty"`
	// LatestBy is who last wrote the item (KeepAsVersion), for the changed
	// notice: "{LatestBy} saved a newer version."
	LatestBy string `json:"latestBy,omitempty"`
}

// ---- history.SaveVersion ----------------------------------------------------

// SaveVersion (⌘S) snapshots the item's current state. If the newest
// version already holds it (same revision), that version is returned with
// details.unchanged and nothing is inserted.
type SaveVersion struct {
	itemCmd

	recorded  Version
	unchanged bool
}

func (c *SaveVersion) Action() string                                  { return CmdSaveVersion }
func (c *SaveVersion) Affects(pipeline.Tx) ([]pipeline.ItemRef, error) { return nil, nil }
func (c *SaveVersion) MutatesItem() bool                               { return false }
func (c *SaveVersion) History() pipeline.HistoryPolicy                 { return pipeline.HistorySave }
func (c *SaveVersion) Inverse() *pipeline.Inverse                      { return nil }

type savedResult struct {
	c *SaveVersion
}

func (r savedResult) Finalize(context.Context, pipeline.Tx) (any, error) {
	out := Saved{Version: r.c.recorded}
	if r.c.unchanged {
		out.Details = map[string]any{"unchanged": true}
	}
	return out, nil
}

func saveVersion(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *SaveVersion) (any, error) {
	if _, _, err := c.check(ctx, tx); err != nil {
		return nil, err
	}
	return savedResult{c}, nil
}

// ---- history.KeepAsVersion --------------------------------------------------

// KeepAsVersion keeps a tab's tree, rejected as stale, as a kept_unsaved
// version at BaseContentRevision (AD-11, AD-17). It never changes the item,
// bumps nothing and skips the stale check.
type KeepAsVersion struct {
	itemCmd
	BaseContentRevision int64           `json:"baseContentRevision"`
	Content             json.RawMessage `json:"content"`

	tree     json.RawMessage
	recorded Version
	latestBy string
}

func (c *KeepAsVersion) Action() string                                  { return CmdKeepAsVersion }
func (c *KeepAsVersion) Affects(pipeline.Tx) ([]pipeline.ItemRef, error) { return nil, nil }
func (c *KeepAsVersion) MutatesItem() bool                               { return false }
func (c *KeepAsVersion) History() pipeline.HistoryPolicy                 { return pipeline.HistoryKeep }
func (c *KeepAsVersion) Inverse() *pipeline.Inverse                      { return nil }

type keptResult struct {
	c *KeepAsVersion
}

func (r keptResult) Finalize(context.Context, pipeline.Tx) (any, error) {
	return Saved{Version: r.c.recorded, LatestBy: r.c.latestBy}, nil
}

func keepAsVersion(ctx context.Context, tx pipeline.Tx, a access.Actor, c *KeepAsVersion) (any, error) {
	if c.BaseContentRevision < 0 {
		return nil, invalid("baseContentRevision", "baseContentRevision must not be negative")
	}
	tree, err := canonical(c.Content)
	if err != nil {
		return nil, err
	}
	_, cur, err := c.check(ctx, tx)
	if err != nil {
		return nil, err
	}
	// A base the item never reached is not a tab's base.
	if c.BaseContentRevision > cur.ContentRevision {
		return nil, invalid("baseContentRevision", "baseContentRevision %d is above the item's %d", c.BaseContentRevision, cur.ContentRevision)
	}
	// A kept version is a reference too (Reader serves through retained
	// versions): the same check as a content write (AD-20).
	if err := files.CheckRefs(ctx, files.TxRefs(tx), a, c.OrgID, files.Item{Kind: c.ItemKind, ID: c.ItemID}, cur.Tree, tree); err != nil {
		return nil, err
	}
	c.tree = tree
	return keptResult{c}, nil
}

// canonical validates a tree with doc.ParseJSON and returns its canonical
// JSON, as the content writes do.
func canonical(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, invalid("content", "content is required")
	}
	d, err := doc.ParseJSON(raw)
	if err != nil {
		var ve *doc.ValidationError
		if errors.As(err, &ve) {
			return nil, pipeline.Errorf(pipeline.CodeValidation, "content: %s", ve.Message).
				WithDetails(map[string]any{"reason": "content", "path": ve.Path})
		}
		return nil, err
	}
	b, err := doc.MarshalJSON(d)
	if err == nil && len(b) > MaxContentBytes {
		return nil, pipeline.Errorf(pipeline.CodeTooLarge, "content is over %d bytes", MaxContentBytes)
	}
	return b, err
}

// ---- history.RestoreVersion -------------------------------------------------

// RestoreVersion puts an item back to a version (AD-11). It is decomposed
// into one strict content write plus one field command per differing
// attribute, each run through its own handler and constraints with
// pipeline.Sub. A field that is refused (a page name now taken, a status
// deleted) is skipped and listed; a page restore never moves the page. The
// restore records a `restore` version (and a `pre_write` one when the
// state before had none), and its undo restores that earlier version.
//
// BaseRevision is the item revision the restore was chosen against: a
// restore of an item that changed since (one replayed from a client's
// outbox much later) is `stale_revision`, never a silent overwrite. A
// restore that would change nothing bumps nothing and records nothing.
type RestoreVersion struct {
	itemCmd
	VersionID    string `json:"versionId"`
	BaseRevision int64  `json:"baseRevision"`

	pipeline.VersionInverse
	recorded  Version
	target    Version
	skipped   []Skipped
	changed   bool
	unchanged bool
}

func (c *RestoreVersion) Action() string { return CmdRestoreVersion }
func (c *RestoreVersion) Affects(pipeline.Tx) ([]pipeline.ItemRef, error) {
	if !c.changed {
		return nil, nil
	}
	return []pipeline.ItemRef{c.VersionItem()}, nil
}
func (c *RestoreVersion) MutatesItem() bool               { return true }
func (c *RestoreVersion) History() pipeline.HistoryPolicy { return pipeline.HistoryRestore }

// Skipped is a field a restore could not put back.
type Skipped struct {
	Field  string        `json:"field"`
	Code   pipeline.Code `json:"code"`
	Reason string        `json:"reason,omitempty"`
}

// Restored is history.RestoreVersion's result: the restore version, or
// with details.unchanged the version restored to when the item already
// held its state ("already at version n").
type Restored struct {
	Version Version        `json:"version"`
	Skipped []Skipped      `json:"skipped"`
	Details map[string]any `json:"details,omitempty"`
}

type restoredResult struct {
	c *RestoreVersion
}

func (r restoredResult) Finalize(context.Context, pipeline.Tx) (any, error) {
	s := r.c.skipped
	if s == nil {
		s = []Skipped{}
	}
	if r.c.unchanged {
		return Restored{Version: r.c.target, Skipped: s, Details: map[string]any{"unchanged": true}}, nil
	}
	return Restored{Version: r.c.recorded, Skipped: s}, nil
}

func restoreVersion(ctx context.Context, tx pipeline.Tx, _ access.Actor, c *RestoreVersion) (any, error) {
	vk, cur, err := c.check(ctx, tx)
	if err != nil {
		return nil, err
	}
	if !isUUIDv7(c.VersionID) {
		return nil, invalid("versionId", "versionId must be a lowercase UUIDv7")
	}
	tv, blob, ok, err := port(tx).Get(ctx, c.ItemKind, c.ItemID, c.VersionID)
	if err != nil {
		return nil, err
	}
	if !ok {
		// Pruned past retention (or never this item's): the client shows
		// the expired copy.
		return nil, pipeline.Errorf(pipeline.CodeNotFound, "version not found").
			WithDetails(map[string]any{"reason": "version_expired"})
	}
	if cur.Revision != c.BaseRevision {
		return nil, pipeline.Errorf(pipeline.CodeStaleRevision, "%s is at revision %d, not %d", c.ItemKind, cur.Revision, c.BaseRevision).
			WithDetails(map[string]any{"revision": cur.Revision})
	}
	c.target = tv
	target, err := decode(blob)
	if err != nil {
		return nil, err
	}
	for _, sc := range vk.RestoreCommands(c.OrgID, c.ItemID, cur, target) {
		if _, err := pipeline.Sub(ctx, tx, sc.Name, sc.Payload); err != nil {
			pe := pipeline.AsError(err)
			if sc.Field == "" || !skippable(pe.Code) {
				return nil, err
			}
			reason, _ := pe.Details["reason"].(string)
			c.skipped = append(c.skipped, Skipped{Field: sc.Field, Code: pe.Code, Reason: reason})
			continue
		}
		c.changed = true
	}
	c.unchanged = !c.changed
	return restoredResult{c}, nil
}

// skippable: a field refused by its own constraints is skipped; anything
// else fails the restore.
func skippable(code pipeline.Code) bool {
	switch code {
	case pipeline.CodeConflict, pipeline.CodeValidation, pipeline.CodeNotFound, pipeline.CodeForbidden, pipeline.CodeLocked, pipeline.CodeNonAI:
		return true
	}
	return false
}
