package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/org"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// EventStore implements both transactional outboxes and bounded replay (AD-15).
type EventStore struct{ m *Manager }

func NewEventStore(m *Manager) EventStore { return EventStore{m} }

func (EventStore) Append(ctx context.Context, ptx pipeline.Tx, c *pipeline.Call, item pipeline.ItemRef) error {
	t := ptx.(*tx)
	e := pipeline.Event{Kind: item.Kind, ID: item.ID, Fields: history.ChangedFields(c.NameOn(item))}
	if id, err := uuid.Parse(c.TabID); err == nil && id.String() == c.TabID && id[6]>>4 == 7 && id[8]&0xc0 == 0x80 {
		e.OriginTab = c.TabID
	}
	// The permission boundary for both folders and pages is their KB. Moves
	// stay within one KB, and an issue cannot move between projects.
	var query string
	switch item.Kind {
	case "page":
		query = "SELECT p.revision, p.content_revision, p.workspace_id, 'kb', k.kb_id FROM page p JOIN kb k USING(workspace_id) WHERE p.page_id=?"
	case "folder":
		query = "SELECT revision, 0, workspace_id, 'kb', kb_id FROM folder WHERE folder_id=?"
	case "issue":
		query = "SELECT i.revision, i.content_revision, p.workspace_id, 'project', i.project_id FROM issue i JOIN project p USING(project_id) WHERE i.issue_id=?"
	case "project":
		query = "SELECT revision, 0, workspace_id, 'project', project_id FROM project WHERE project_id=?"
	case "workspace":
		query = "SELECT revision, 0, workspace_id, 'workspace', workspace_id FROM workspace WHERE workspace_id=?"
	case "org":
		query = "SELECT revision, 0, '', 'org', org_id FROM org WHERE org_id=?"
	default:
		// Comments and catalog entries also affect their issue or project.
		return nil
	}
	err := t.sql.QueryRowContext(ctx, query, item.ID).Scan(&e.Revision, &e.ContentRevision, &e.WorkspaceID, &e.NewContainer.Kind, &e.NewContainer.ID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	e.OldContainer = e.NewContainer
	switch c.Name {
	case history.CmdPurgeWorkspaceItem:
		e.Fields = []string{"trash"}
	case history.CmdTrashItem:
		e.NewContainer = pipeline.ItemRef{}
		e.Fields = []string{"trash"}
	case history.CmdRestoreItem, history.CmdRestoreWorkspaceItem:
		e.Fields = []string{"trash"}
		e.OldContainer = pipeline.ItemRef{}
	case "kb.CreateFolder", "kb.CreatePage", "issues.CreateIssue", "issues.CreateIssues", "issues.CreateProject":
		e.OldContainer = pipeline.ItemRef{}
	}
	return insertEvent(ctx, t, e)
}

func (EventStore) AppendInstance(ctx context.Context, ptx pipeline.Tx, c *pipeline.Call) error {
	event := pipeline.Event{Kind: "access_changed"}
	switch command := c.Command.(type) {
	case *org.GrantRole:
		event.AudienceUserID = command.UserID
	case *org.RevokeRole:
		event.AudienceUserID = command.UserID
	case *org.ResetPassword:
		event.AudienceUserID = command.UserID
	case *org.SetUserActive:
		event.AudienceUserID = command.UserID
	case *org.SetOrgCreator:
		event.AudienceUserID = command.UserID
	case *org.SignOut, *org.ChangePassword, *org.RevokeAccessToken:
		event.AudienceUserID = c.Actor.UserID
	case *org.CreateOrg:
		event = pipeline.Event{Kind: "instance_changed", AudienceOrgID: command.OrgID}
	case *org.TrashOrg:
		event = pipeline.Event{Kind: "instance_changed", AudienceOrgID: command.OrgID}
	case *org.RestoreOrg:
		event = pipeline.Event{Kind: "instance_changed", AudienceOrgID: command.OrgID}
	case *org.PurgeOrg:
		event = pipeline.Event{Kind: "instance_changed", AudienceOrgID: command.OrgID}
	default:
		switch c.Name {
		case "settings.Set", "settings.Clear", "settings.Lock":
			event.Kind = "instance_changed"
		default:
			return nil
		}
	}
	if event.Kind == "access_changed" && (event.AudienceUserID == "" || c.Command.Audit() == "") {
		return nil
	}
	return insertEvent(ctx, ptx.(*tx), event)
}

func insertEvent(ctx context.Context, t *tx, e pipeline.Event) error {
	payload, err := json.Marshal(e)
	if err != nil {
		return err
	}
	if t.file.Kind == pipeline.FileOrg {
		_, err = t.sql.ExecContext(ctx, "INSERT INTO live_event(org_id,event) VALUES (?,?)", t.file.OrgID, string(payload))
	} else {
		_, err = t.sql.ExecContext(ctx, "INSERT INTO live_event(event) VALUES (?)", string(payload))
	}
	if err != nil {
		return err
	}
	_, err = t.sql.ExecContext(ctx, "DELETE FROM live_event WHERE sequence <= last_insert_rowid() - 2048")
	return err
}

func (s EventStore) ReadEvents(ctx context.Context, file pipeline.FileRef, after int64) (pipeline.EventBatch, error) {
	var batch pipeline.EventBatch
	err := s.m.Read(ctx, file, func(q Querier) error {
		var head, first int64
		if err := q.QueryRowContext(ctx, "SELECT COALESCE((SELECT MAX(sequence) FROM live_event),0), COALESCE((SELECT MIN(sequence) FROM live_event),0)").Scan(&head, &first); err != nil {
			return err
		}
		batch.Cursor = head
		if after < 0 || after == head {
			return nil
		}
		if after > head || after < first-1 {
			batch.Resync = true
			return nil
		}
		return eachRow(ctx, q, func(row scanner) error {
			var data string
			if err := row.Scan(&batch.Cursor, &data); err != nil {
				return err
			}
			var e pipeline.Event
			if err := json.Unmarshal([]byte(data), &e); err != nil {
				return fmt.Errorf("read live event: %w", err)
			}
			batch.Events = append(batch.Events, e)
			return nil
		}, "SELECT sequence,event FROM live_event WHERE sequence>? ORDER BY sequence LIMIT 256", after)
	})
	return batch, err
}
