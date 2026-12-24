package sqlite

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/NucleusBaseDev/nucleus/internal/kb"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

func TestNameLimitMigrationPreservesCollidingPages(t *testing.T) {
	ctx := context.Background()
	db, err := sql.Open("sqlite", dsn(filepath.Join(t.TempDir(), "org.db"), Options{}.withDefaults(), false))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := migrateTo(ctx, db, pipeline.FileOrg, 7); err != nil {
		t.Fatal(err)
	}
	base := strings.Repeat("界", 50)
	whitespaceBase := strings.Repeat("X", 49)
	seedLongNames(t, db, base, whitespaceBase)
	snapshot := seedVersion(t, db, base+"long")
	if err := migrate(ctx, db, pipeline.FileOrg); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"a": strings.Repeat("界", 49) + "2", "b": strings.Repeat("界", 49) + "3", "c": strings.Repeat("界", 49) + "1", "d": base, "e": whitespaceBase + "1", "f": strings.ToLower(whitespaceBase),
		"g": "Dup", "h": "Dup1", "trashed": base} {
		var name string
		if err := db.QueryRow(`SELECT name FROM page WHERE page_id=?`, id).Scan(&name); err != nil || name != want {
			t.Fatalf("%s: name=%q want=%q err=%v", id, name, want, err)
		}
	}
	for id, want := range map[string]string{"f1": strings.Repeat("界", 49) + "1", "f2": strings.Repeat("界", 49) + "2", "f3": base} {
		var name, parent string
		if err := db.QueryRow(`SELECT name, parent_id FROM folder WHERE folder_id=?`, id).Scan(&name, &parent); err != nil || name != want || parent != "h" {
			t.Fatalf("folder %s: name=%q parent=%q err=%v", id, name, parent, err)
		}
	}
	var title string
	if err := db.QueryRow(`SELECT title FROM issue WHERE issue_id='i'`).Scan(&title); err != nil || title != base {
		t.Fatalf("issue title %q: %v", title, err)
	}
	var blob []byte
	if err := db.QueryRow(`SELECT snapshot FROM version WHERE version_id='v'`).Scan(&blob); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(blob, snapshot) {
		t.Fatal("migration changed immutable version snapshot")
	}
}

// seedLongNames writes pages and folders whose names collide once they are
// cut to the limit, and an issue with a long title, in the schema before it.
func seedLongNames(t *testing.T, db *sql.DB, base, whitespaceBase string) {
	t.Helper()
	for _, q := range []string{
		`INSERT INTO org (org_id,name,created_by,created_at) VALUES ('o','Org','u','a')`,
		`INSERT INTO workspace (org_id,workspace_id,name,created_by,created_at) VALUES ('o','w','Workspace','u','a')`,
		`INSERT INTO kb (org_id,kb_id,workspace_id,created_at) VALUES ('o','k','w','a')`,
		`INSERT INTO folder (org_id,folder_id,kb_id,workspace_id,parent_id,name,name_fold,is_home,created_by,created_at,updated_at) VALUES ('o','h','k','w',NULL,'Home','home',1,'u','a','a')`,
	} {
		if _, err := db.ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	for _, row := range []struct{ id, name, at string }{{"a", base + "a", "1"}, {"b", base + "b", "2"}, {"c", strings.Repeat("界", 49) + "1", "3"}, {"d", base, "4"}, {"e", whitespaceBase + " \u200b" + "long", "5"}, {"f", strings.ToLower(whitespaceBase), "6"}} {
		if _, err := db.ExecContext(t.Context(), `INSERT INTO page (org_id,page_id,workspace_id,folder_id,name,name_fold,content,created_by,created_at,updated_at) VALUES ('o',?,'w','h',?,?,'{}','u',?,?)`, row.id, row.name, kb.FoldName(row.name), row.at, row.at); err != nil {
			t.Fatal(err)
		}
	}
	// g takes the name h still has, until h's own turn.
	for _, row := range []struct{ id, name, at string }{{"g", "\u200bDup", "7"}, {"h", "Dup", "8"}, {"trashed", base + "t", "0"}} {
		if _, err := db.ExecContext(t.Context(), `INSERT INTO page (org_id,page_id,workspace_id,folder_id,name,name_fold,content,created_by,created_at,updated_at) VALUES ('o',?,'w','h',?,?,'{}','u',?,?)`, row.id, row.name, kb.FoldName(row.name), row.at, row.at); err != nil {
			t.Fatal(err)
		}
	}
	// A name in the trash takes no place among the live ones.
	if _, err := db.ExecContext(t.Context(), `UPDATE page SET trash_unit_id = 'u1' WHERE page_id = 'trashed'`); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct{ id, name, at string }{{"f1", base + "x", "1"}, {"f2", base + "y", "2"}, {"f3", base, "3"}} {
		if _, err := db.ExecContext(t.Context(), `INSERT INTO folder (org_id,folder_id,kb_id,workspace_id,parent_id,name,name_fold,created_by,created_at,updated_at) VALUES ('o',?,'k','w','h',?,?,'u',?,?)`, row.id, row.name, kb.FoldName(row.name), row.at, row.at); err != nil {
			t.Fatal(err)
		}
	}
	for _, q := range []string{
		`INSERT INTO project (org_id,project_id,workspace_id,name,key_prefix,created_by,created_at,updated_at) VALUES ('o','p','w','Project','PR','u','a','a')`,
		`INSERT INTO status (org_id,status_id,project_id,name,category,rank) VALUES ('o','s','p','Todo','unstarted','a')`,
		`INSERT INTO issue_type (org_id,type_id,project_id,name,rank) VALUES ('o','t','p','Task','a')`,
	} {
		if _, err := db.ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.ExecContext(t.Context(), `INSERT INTO issue (org_id,issue_id,project_id,number,title,description,status_id,type_id,created_by,created_at,updated_at) VALUES ('o','i','p',1,?,'{}','s','t','u','a','a')`, base+"long"); err != nil {
		t.Fatal(err)
	}
}

// seedVersion writes a version of the issue with the title, and returns its
// stored snapshot.
func seedVersion(t *testing.T, db *sql.DB, title string) []byte {
	t.Helper()
	var compressed bytes.Buffer
	zw := gzip.NewWriter(&compressed)
	raw, _ := json.Marshal(map[string]any{"tree": map[string]any{"content": []any{}}, "attributes": map[string]any{"title": title, "statusId": "s"}})
	if _, err := zw.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), `INSERT INTO version (org_id,version_id,item_kind,item_id,number,kind,author_id,author_label,revision,content_revision,snapshot,created_at) VALUES ('o','v','issue','i',1,'save','u','User',1,1,?,'a')`, compressed.Bytes()); err != nil {
		t.Fatal(err)
	}
	return compressed.Bytes()
}
