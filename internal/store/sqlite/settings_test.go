package sqlite

import (
	"context"
	"database/sql"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

func TestRetirePointerFocusMigration(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`PRAGMA user_version = 12;
 CREATE TABLE user_settings (user_id TEXT, key TEXT, value INTEGER, PRIMARY KEY(user_id,key));
 INSERT INTO user_settings VALUES ('a','pointer_focus',1), ('b','pointer_focus',0),
 ('a','single_key_shortcuts',0), ('b','other',1);`); err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, pipeline.FileInstance); err != nil {
		t.Fatal(err)
	}
	var got string
	if err := db.QueryRow(`SELECT group_concat(user_id || ':' || key || ':' || value ORDER BY user_id) FROM user_settings`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != "a:single_key_shortcuts:0,b:other:1" {
		t.Fatalf("remaining preferences: %s", got)
	}
}
