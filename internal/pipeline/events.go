package pipeline

import "context"

// Event is an invalidation. The content and actor are never part of a stream.
type Event struct {
	// Audience is persisted for instance outbox filtering. The HTTP adapter
	// sends an invalidation kind alone for matching instance events.
	AudienceUserID  string   `json:"audienceUserId,omitempty"`
	AudienceOrgID   string   `json:"audienceOrgId,omitempty"`
	Kind            string   `json:"kind"`
	ID              string   `json:"id,omitempty"`
	Revision        int64    `json:"revision,omitempty"`
	ContentRevision int64    `json:"contentRevision,omitempty"`
	OriginTab       string   `json:"originTab,omitempty"`
	Fields          []string `json:"fields,omitempty"`
	OldContainer    ItemRef  `json:"oldContainer,omitzero"`
	NewContainer    ItemRef  `json:"newContainer,omitzero"`
	WorkspaceID     string   `json:"workspaceId,omitempty"`
}

// EventBatch advances a single file's cursor, including past inaccessible changes.
type EventBatch struct {
	Cursor int64
	Resync bool
	Events []Event
}

// EventStore reads only committed events. A negative cursor starts at the head.
type EventStore interface {
	ReadEvents(context.Context, FileRef, int64) (EventBatch, error)
}
