package sqlite

import (
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/history"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

// A row from before values were recorded is kept, and reads without any.
func TestOldActivityHasNoValues(t *testing.T) {
	db := oldClaimsFile(t)
	if _, err := db.Exec(`INSERT INTO activity (org_id, activity_id, command_id, command, workspace_id, actor_id, actor_label, actor_kind, action,
		  item_kind, item_id, item_name, changed_fields, created_at, updated_at)
		VALUES ('o', 'a', 'c', 'issues.SetStatus', 'w', 'u', 'User', 'user', 'update', 'issue', 'i', 'Paint', '["status"]',
		  '2026-01-01T00:00:00.000000000Z', '2026-01-01T00:00:00.000000000Z')`); err != nil {
		t.Fatal(err)
	}
	if err := migrate(t.Context(), db, pipeline.FileOrg); err != nil {
		t.Fatal(err)
	}
	rows, err := queryRows(t.Context(), db, scanItemEvent, `SELECT activity_id, created_at, updated_at, actor_id, actor_label, actor_kind, client, command, action,
		changed_fields, changes FROM activity`)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Changes != nil || len(rows[0].ChangedFields) != 1 || rows[0].Action != history.ActionUpdate {
		t.Fatalf("rows = %+v", rows)
	}
}
