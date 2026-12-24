package sqlite

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"time"

	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

func scanAuditEvent(row scanner) (org.AuditEvent, error) {
	var e org.AuditEvent
	var at string
	if err := row.Scan(&e.ID, &at, &e.Kind, &e.Actor, &e.ActorKind, &e.TargetKind, &e.TargetID,
		&e.Name, &e.Username, &e.OrgID, &e.Role, &e.Via, &e.Setting); err != nil {
		return e, err
	}
	var err error
	if e.At, err = parseTime(at); err != nil {
		return e, err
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
	return e, nil
}

// AuditEvents selects only public fields. Use the insertion sequence even
// when many records share a timestamp or the system clock moved backwards.
func (s OrgStore) AuditEvents(ctx context.Context, before int64, limit int) ([]org.AuditEvent, error) {
	events := []org.AuditEvent{}
	last := int64(math.MaxInt64)
	if before > 0 {
		last = before - 1
	}
	err := s.m.Read(ctx, pipeline.InstanceFile(), func(q Querier) (err error) {
		events, err = queryList(ctx, q, scanAuditEvent, `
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
		return err
	})
	return events, err
}

// AuditHook writes the audit row of instance commands that declare one
// (pipeline.Auditor; FR-71). Details come from pipeline.AuditDetailer.
type AuditHook struct{ Now func() time.Time }

var _ pipeline.Auditor = AuditHook{}

func (h AuditHook) Record(ctx context.Context, ptx pipeline.Tx, c *pipeline.Call, kind string) error {
	t, ok := ptx.(*tx)
	if !ok || t.file.Kind != pipeline.FileInstance {
		return fmt.Errorf("sqlite: audit row outside an instance.db transaction")
	}
	var details any
	if d, ok := c.Command.(pipeline.AuditDetailer); ok && len(d.AuditDetails()) > 0 {
		b, err := json.Marshal(d.AuditDetails())
		if err != nil {
			return err
		}
		details = string(b)
	}
	at := time.Now()
	if h.Now != nil {
		at = h.Now()
	}
	target := c.Command.Target()
	kindOf := string(c.Actor.Kind)
	if c.Actor.IsAnonymous() {
		kindOf = "anonymous"
	}
	_, err := t.sql.ExecContext(ctx,
		`INSERT INTO audit_log (at, kind, command_id, actor_id, actor_kind, target_kind, target_id, details)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		fmtTime(at), kind, c.CommandID, c.Actor.UserID, kindOf, target.Kind, target.ID, details)
	return err
}
