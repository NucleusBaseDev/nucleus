package org

import (
	"context"
	"strconv"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/access"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
	"github.com/NucleusBaseDev/nucleus/internal/shared"
)

// AuditEvent is the public projection of a security event (FR-71). The raw
// details may include credential references and setting values.
type AuditEvent struct {
	ID         int64     `json:"id,string"`
	At         time.Time `json:"at"`
	Kind       string    `json:"kind"`
	Actor      string    `json:"actor,omitempty"`
	ActorKind  string    `json:"actorKind"`
	TargetKind string    `json:"targetKind"`
	TargetID   string    `json:"targetId,omitempty"`
	Name       string    `json:"name,omitempty"`
	Username   string    `json:"username,omitempty"`
	OrgID      string    `json:"orgId,omitempty"`
	Role       string    `json:"role,omitempty"`
	Via        string    `json:"via,omitempty"`
	Setting    string    `json:"setting,omitempty"`
}

type AuditPage struct {
	Events     []AuditEvent `json:"events"`
	NextCursor string       `json:"nextCursor,omitempty"`
}

// Audit is instance-wide. As with instance trash, only root in a browser
// session can see it. A root token cannot read the log.
func (r *Reader) Audit(ctx context.Context, a access.Actor, cursor string, limit int) (AuditPage, error) {
	if !a.Root || a.Kind != access.KindUser {
		return AuditPage{}, pipeline.Errorf(pipeline.CodeNotFound, "not found")
	}
	var before int64
	if cursor != "" {
		id, err := strconv.ParseInt(cursor, 10, 64)
		if err != nil || id <= 0 || strconv.FormatInt(id, 10) != cursor {
			return AuditPage{}, shared.Invalid("cursor", "cursor is not one this list returned")
		}
		before = id
	}
	if limit <= 0 {
		limit = 50
	}
	limit = min(limit, 100)
	events, err := r.store.AuditEvents(ctx, before, limit+1)
	if err != nil {
		return AuditPage{}, err
	}
	out := AuditPage{Events: events}
	if len(events) > limit {
		out.Events = events[:limit]
		out.NextCursor = strconv.FormatInt(events[limit-1].ID, 10)
	}
	return out, nil
}
