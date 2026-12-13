package sqlite

import (
	"context"
	"math"

	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// AuditEvents selects only public fields. Use the insertion sequence even
// when many records share a timestamp or the system clock moved backwards.
func (s OrgStore) AuditEvents(ctx context.Context, before int64, limit int) ([]org.AuditEvent, error) {
	events := []org.AuditEvent{}
	last := int64(math.MaxInt64)
	if before > 0 {
		last = before - 1
	}
	err := s.m.Read(ctx, pipeline.InstanceFile(), func(q Querier) error {
		rows, err := q.QueryContext(ctx, `
			SELECT a.audit_id, a.at, a.kind, COALESCE(actor.username, a.actor_id), a.actor_kind,
			       COALESCE(a.details->>'itemKind', a.target_kind),
			       COALESCE(a.details->>'itemId', a.details->>'workspaceId', a.target_id),
			       COALESCE(a.details->>'name', ''),
			       COALESCE(a.details->>'username', subject.username, ''),
			       COALESCE(a.details->>'orgId', ''), COALESCE(a.details->>'role', ''),
			       COALESCE(a.details->>'via', ''), COALESCE(a.details->>'key', '')
			  FROM audit_log a
			  LEFT JOIN users actor ON actor.user_id = a.actor_id
			  LEFT JOIN users subject ON subject.user_id = a.details->>'userId'
			 WHERE a.audit_id <= ?
			 ORDER BY a.audit_id DESC LIMIT ?`, last, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var e org.AuditEvent
			var at string
			if err := rows.Scan(&e.ID, &at, &e.Kind, &e.Actor, &e.ActorKind, &e.TargetKind, &e.TargetID,
				&e.Name, &e.Username, &e.OrgID, &e.Role, &e.Via, &e.Setting); err != nil {
				return err
			}
			if e.At, err = parseTime(at); err != nil {
				return err
			}
			switch e.Kind {
			case org.AuditWorkspaceCreated:
				e.TargetKind = org.ResourceWorkspace
			case org.AuditOrgCreated, org.AuditOrgRestored, org.AuditOrgPurged, org.AuditRootOrgAccess:
				e.TargetKind, e.TargetID = org.ResourceOrg, e.OrgID
			case org.AuditSignIn:
				// The sign-in command starts anonymously and identifies the account on success.
				e.Actor, e.ActorKind = e.Username, "user"
			case org.AuditTokenCreated, org.AuditTokenRevoked:
				// The token name and owner identify the target without a credential reference.
				e.TargetID = ""
			}
			events = append(events, e)
		}
		return rows.Err()
	})
	return events, err
}
