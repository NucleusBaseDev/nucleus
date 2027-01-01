// Package history owns versions (AD-11): full, compressed snapshots of a
// page's or an issue's tree and attributes, made only by declared policy.
//
//   - history.SaveVersion (⌘S) snapshots the current state, unless the last
//     version already holds it;
//   - every write by an agent actor that changes an item records an `agent`
//     version after it;
//   - a restore records a `restore` version;
//   - before an agent write or a restore, a state that has no version gets a
//     `pre_write` version attributed to the item's last writer;
//   - history.KeepAsVersion keeps a tab's rejected tree as `kept_unsaved`.
//
// The policy runs in the pipeline's versions hook (Versions below), never in
// handlers. The item kinds' state and their restore commands come from the
// owning modules through pipeline.RegisterVersioned, so history never
// imports kb or issues.
package history

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// Command names (AD-18 `/api/v1/cmd/<module>.<Command>`).
const (
	CmdSaveVersion    = "history.SaveVersion"
	CmdKeepAsVersion  = "history.KeepAsVersion"
	CmdRestoreVersion = "history.RestoreVersion"
)

// Version kinds.
const (
	KindSave        = "save"
	KindAgent       = "agent"
	KindPreWrite    = "pre_write"
	KindKeptUnsaved = "kept_unsaved"
	KindRestore     = "restore"
)

// Item kinds that have versions.
const (
	ItemPage  = "page"
	ItemIssue = "issue"
)

// Version is one version's row, without its snapshot.
type Version struct {
	ID              string    `json:"id"`
	ItemKind        string    `json:"itemKind"`
	ItemID          string    `json:"itemId"`
	Number          int64     `json:"number"`
	Kind            string    `json:"kind"`
	AuthorID        string    `json:"-"`
	AuthorLabel     string    `json:"authorLabel"`
	Client          string    `json:"-"`
	Revision        int64     `json:"revision"`
	ContentRevision int64     `json:"contentRevision"`
	CreatedAt       time.Time `json:"createdAt"`
}

// Preview is a version with its snapshot, for the read-only preview.
type Preview struct {
	Version
	Tree       json.RawMessage `json:"tree"`
	Attributes map[string]any  `json:"attributes"`
}

// PortHistory is the pipeline.Tx.Port key of Port.
const PortHistory = "history.file"

// Port is the history module's storage on one org file, bound to one write
// transaction.
type Port interface {
	// LatestState returns the item's newest version that holds a state the
	// item had (any kind but kept_unsaved).
	LatestState(ctx context.Context, itemKind, itemID string) (Version, bool, error)
	// Insert stores v with snapshot (compressed) and returns it with its
	// number: the item's next, never reused.
	Insert(ctx context.Context, v Version, snapshot []byte) (Version, error)
	// Get reads one version of the item with its compressed snapshot.
	Get(ctx context.Context, itemKind, itemID, versionID string) (Version, []byte, bool, error)
	// Writer is the item's last writer, as last recorded.
	Writer(ctx context.Context, itemKind, itemID string) (userID, label string, ok bool, err error)
	SetWriter(ctx context.Context, itemKind, itemID, userID, label string) error
	ActivityPort
}

// Store is the read side, implemented by store/sqlite. It does no access
// filtering: Reader does. An org file that does not exist reads as not
// found.
type Store interface {
	// ItemLive reports whether the page or issue exists and is not trashed.
	ItemLive(ctx context.Context, orgID, itemKind, itemID string) (bool, error)
	// Versions lists the item's versions newest first with numbers below
	// before (0 for the start), at most limit.
	Versions(ctx context.Context, orgID, itemKind, itemID string, before int64, limit int) ([]Version, error)
	Version(ctx context.Context, orgID, itemKind, itemID, versionID string) (Version, []byte, bool, error)
	// WorkspaceLive reports whether the workspace exists and is not trashed.
	WorkspaceLive(ctx context.Context, orgID, workspaceID string) (bool, error)
	// Activity lists the workspace's rows matching f, newest first (by
	// updated_at, then id), after the cursor, at most limit.
	Activity(ctx context.Context, orgID, workspaceID string, f ActivityFilter, after *ActivityCursor, limit int) ([]StoredEntry, error)
	// TrashedContainers lists the org's trashed projects and workspaces,
	// newest trash first; projects inside a trashed workspace are left out.
	TrashedContainers(ctx context.Context, orgID string) ([]TrashedContainer, error)
	// WorkspaceTrash lists the workspace's units, newest first, or only the
	// unit unitID when it isn't empty.
	WorkspaceTrash(ctx context.Context, orgID, workspaceID, unitID string) ([]TrashedItem, error)
	// ItemActivity lists one item's rows by (created_at, id) after the
	// position, ascending (descending when newest), without the commands in
	// exclude, at most limit.
	ItemActivity(ctx context.Context, orgID, kind, itemID string, exclude []string, after *ItemPosition, newest bool, limit int) ([]ItemEvent, error)
	// ChangesSince lists the workspace's rows updated after since, newest
	// first, without those the user made in person, at most limit.
	ChangesSince(ctx context.Context, orgID, workspaceID string, since time.Time, userID string, limit int) ([]Change, error)
	// LiveItems finds the live ones among pages, issues, folders and projects.
	LiveItems(ctx context.Context, orgID string, items []pipeline.ItemRef) (map[pipeline.ItemRef]LiveItem, error)
	// StatusSince is when each of the project's issues last changed status.
	StatusSince(ctx context.Context, orgID, projectID string, issueIDs []string) (map[string]time.Time, error)
	// IntoStatus is the issue's last change of status, or its creation; nil
	// when the activity has neither.
	IntoStatus(ctx context.Context, orgID, projectID, issueID string) (*Change, error)
}

// ---- snapshots ----------------------------------------------------------------

// encode compresses a snapshot's tree and attributes.
func encode(s pipeline.Snapshot) ([]byte, error) {
	raw, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	if _, err := w.Write(raw); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// decode is encode's inverse.
func decode(b []byte) (pipeline.Snapshot, error) {
	var s pipeline.Snapshot
	r, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return s, err
	}
	raw, err := io.ReadAll(io.LimitReader(r, 64<<20))
	if err != nil {
		return s, err
	}
	err = json.Unmarshal(raw, &s)
	return s, err
}
