package issues

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// ---- the timeline -----------------------------------------------------------

// Timeline entry kinds.
const (
	EntryComment = "comment"
	EntryEvent   = "event"
)

// TimelineEntry is one entry of an issue's timeline: a comment, or an
// activity row about the issue (an event).
type TimelineEntry struct {
	Kind string    `json:"kind"`
	ID   string    `json:"id"`
	At   time.Time `json:"at"`
	// UpdatedAt is when an event last changed, when that is later than At: a
	// burst of autosaves is one event. The list's order is At's.
	UpdatedAt  *time.Time `json:"updatedAt,omitempty"`
	ActorID    string     `json:"actorId"`
	ActorLabel string     `json:"actorLabel"`
	ActorKind  string     `json:"actorKind"`
	Client     string     `json:"client,omitempty"`
	// A comment's tree, and whether the reader may trash it.
	Body     json.RawMessage `json:"body,omitempty"`
	CanTrash bool            `json:"canTrash,omitempty"`
	// An event's command, action and changed fields.
	Command       string   `json:"command,omitempty"`
	Action        string   `json:"action,omitempty"`
	ChangedFields []string `json:"changedFields,omitempty"`
	// The old and new values of an event's changed fields. One whose command
	// records none has none, and neither has one from before values were
	// recorded.
	Changes []pipeline.FieldChange `json:"changes,omitempty"`
}

func commentEntry(cm Comment, a access.Actor, orgID string) TimelineEntry {
	return TimelineEntry{
		Kind: EntryComment, ID: cm.ID, At: cm.CreatedAt, ActorID: cm.CreatedBy, ActorLabel: cm.ActorLabel,
		ActorKind: cm.ActorKind, Client: cm.Client, Body: cm.Body, CanTrash: canTrashComment(a, orgID, cm),
	}
}

// TimelineCursor is the position after the last entry returned, in the
// list's order (Newest: newest first).
type TimelineCursor struct {
	At     time.Time `json:"a"`
	ID     string    `json:"i"`
	Newest bool      `json:"n,omitempty"`
}

// TimelineEvent is an activity row about the issue, as the event source
// reads it.
type TimelineEvent struct {
	ID            string
	At            time.Time
	UpdatedAt     time.Time
	ActorID       string
	ActorLabel    string
	ActorKind     string
	Client        string
	Command       string
	Action        string
	ChangedFields []string
	Changes       []pipeline.FieldChange
}

// EventSource reads the issue's activity after the position, in the
// timeline's order, at most limit, without TimelineHiddenCommands; false when
// the viewer may not read it. The adapters give history's item activity
// reader, which applies the activity access rule (issues does not import
// history).
type EventSource func(ctx context.Context, after *TimelineCursor, newest bool, limit int) ([]TimelineEvent, bool, error)

// TimelineHiddenCommands are the commands whose activity rows are not
// events: the comments themselves show.
var TimelineHiddenCommands = []string{CmdAddComment, CmdTrashComment, CmdRestoreComment}

// Timeline is one page of an issue's timeline, oldest first (newest first
// when asked).
type Timeline struct {
	IssueID    string          `json:"issueId"`
	Entries    []TimelineEntry `json:"entries"`
	NextCursor string          `json:"nextCursor,omitempty"`
}

// Page sizes of the timeline.
const (
	DefaultTimelineLimit = 50
	MaxTimelineLimit     = 200
)

func encodeTimelineCursor(c TimelineCursor) string {
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeTimelineCursor(s string) (*TimelineCursor, error) {
	if s == "" {
		return nil, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return nil, badCursor()
	}
	var c TimelineCursor
	if json.Unmarshal(b, &c) != nil || !shared.IsUUIDv7(c.ID) || c.At.IsZero() {
		return nil, badCursor()
	}
	return &c, nil
}

// Timeline lists an issue's live comments merged with its activity events
// (from events), oldest first (newest first when newest is set, for a view
// that opens at the end and loads older entries on request),
// cursor-paginated; false when the issue is not readable.
func (r *Reader) Timeline(ctx context.Context, a access.Actor, orgID, issueID, cursor string, limit int, newest bool, events EventSource) (Timeline, bool, error) {
	after, err := decodeTimelineCursor(cursor)
	if err != nil {
		return Timeline{}, false, err
	}
	if after != nil && after.Newest != newest {
		return Timeline{}, false, badCursor()
	}
	if !shared.IsUUIDv7(orgID) || !shared.IsUUIDv7(issueID) ||
		!access.CanRead(a, access.Target{Kind: KindIssue, ID: issueID, OrgID: orgID}) {
		return Timeline{}, false, nil
	}
	if _, ok, err := r.store.IssueByID(ctx, orgID, issueID); err != nil || !ok {
		return Timeline{}, false, err
	}
	if limit <= 0 {
		limit = DefaultTimelineLimit
	}
	limit = min(limit, MaxTimelineLimit)
	comments, err := r.store.Comments(ctx, orgID, issueID, after, newest, limit+1)
	if err != nil {
		return Timeline{}, false, err
	}
	evs, ok, err := events(ctx, after, newest, limit+1)
	if err != nil || !ok {
		return Timeline{}, false, err
	}
	entries := make([]TimelineEntry, 0, len(comments)+len(evs))
	for _, cm := range comments {
		entries = append(entries, commentEntry(cm, a, orgID))
	}
	for _, e := range evs {
		fields := e.ChangedFields
		if fields == nil {
			fields = []string{}
		}
		var updated *time.Time
		if e.UpdatedAt.After(e.At) {
			updated = &e.UpdatedAt
		}
		entries = append(entries, TimelineEntry{
			Kind: EntryEvent, ID: e.ID, At: e.At, UpdatedAt: updated, ActorID: e.ActorID, ActorLabel: e.ActorLabel,
			ActorKind: e.ActorKind, Client: e.Client, Command: e.Command, Action: e.Action, ChangedFields: fields,
			Changes: e.Changes,
		})
	}
	slices.SortFunc(entries, func(x, y TimelineEntry) int {
		c := x.At.Compare(y.At)
		if c == 0 {
			c = strings.Compare(x.ID, y.ID)
		}
		if newest {
			c = -c
		}
		return c
	})
	out := Timeline{IssueID: issueID, Entries: entries}
	if len(entries) > limit {
		out.Entries = entries[:limit]
		last := entries[limit-1]
		out.NextCursor = encodeTimelineCursor(TimelineCursor{At: last.At, ID: last.ID, Newest: newest})
	}
	return out, true, nil
}
