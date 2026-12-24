package sqlite

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/NucleusBaseDev/nucleus/internal/links"
	"github.com/NucleusBaseDev/nucleus/internal/pipeline"
)

const paginationBenchTime = "2026-11-01T00:00:00.000000000Z"

func seedPaginationFixture(tb testing.TB, count int) (LinksStore, string, string) {
	return seedPaginationFixtureAt(tb, count, 0)
}

func seedPaginationFixtureAt(tb testing.TB, count, version int) (LinksStore, string, string) {
	tb.Helper()
	ctx := context.Background()
	dir := tb.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "orgs"), 0o750); err != nil {
		tb.Fatal(err)
	}
	orgID, issueID := uuid.NewV7().String(), uuid.NewV7().String()
	db := openAtVersion(tb, filepath.Join(dir, "orgs", orgID+".db"), version)
	seedPaginationRows(tb, db, orgID, issueID, count)
	if err := db.Close(); err != nil {
		tb.Fatal(err)
	}
	manager, err := Open(ctx, dir, Options{})
	if err != nil {
		tb.Fatal(err)
	}
	tb.Cleanup(func() { _ = manager.Close() })
	return NewLinksStore(manager), orgID, issueID
}

// openAtVersion makes an org file at a schema version, 0 for the newest.
func openAtVersion(tb testing.TB, path string, version int) *sql.DB {
	tb.Helper()
	ctx := context.Background()
	db, err := sql.Open("sqlite", dsn(path, Options{}.withDefaults(), false))
	if err != nil {
		tb.Fatal(err)
	}
	if version == 0 {
		err = migrate(ctx, db, pipeline.FileOrg)
	} else {
		err = migrateTo(ctx, db, pipeline.FileOrg, version)
	}
	if err != nil {
		tb.Fatal(err)
	}
	return db
}

// seedPaginationRows links an issue to count pages, the first of them in the
// trash, and some of the pages back to the issue.
func seedPaginationRows(tb testing.TB, db *sql.DB, orgID, issueID string, count int) {
	tb.Helper()
	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		tb.Fatal(err)
	}
	for _, q := range []string{
		`INSERT INTO org (org_id, name, created_by, created_at) VALUES (?, 'Acme', 'r', '` + paginationBenchTime + `')`,
		`INSERT INTO workspace (org_id, workspace_id, name, created_by, created_at) VALUES (?, 'ws', 'Acme', 'r', '` + paginationBenchTime + `')`,
		`INSERT INTO kb (org_id, kb_id, workspace_id, created_at) VALUES (?, 'kb', 'ws', '` + paginationBenchTime + `')`,
		`INSERT INTO folder (org_id, folder_id, kb_id, workspace_id, name, name_fold, is_home, created_by, created_at, updated_at) VALUES (?, 'home', 'kb', 'ws', 'Home', 'home', 1, 'r', '` + paginationBenchTime + `', '` + paginationBenchTime + `')`,
	} {
		if _, err := tx.ExecContext(ctx, q, orgID); err != nil {
			tb.Fatal(err)
		}
	}
	page, err := tx.PrepareContext(ctx, `INSERT INTO page (org_id, page_id, workspace_id, folder_id, name, name_fold, content, created_by, created_at, updated_at) VALUES (?, ?, 'ws', 'home', ?, ?, '{"schemaVersion":1,"content":[]}', 'r', ?, ?)`)
	if err != nil {
		tb.Fatal(err)
	}
	defer page.Close()
	link, err := tx.PrepareContext(ctx, `INSERT INTO link (org_id, link_id, origin, source_kind, source_id, target_kind, target_id, created_by, created_at) VALUES (?, ?, 'explicit', 'issue', ?, 'page', ?, 'r', ?)`)
	if err != nil {
		tb.Fatal(err)
	}
	defer link.Close()
	for i := range count {
		pageID := fmt.Sprintf("0198c9a0-0000-7000-8000-%012x", i+1)
		linkID := fmt.Sprintf("0198c9a1-0000-7000-8000-%012x", i+1)
		name := fmt.Sprintf("Page %d", i)
		if _, err := page.ExecContext(ctx, orgID, pageID, name, name, paginationBenchTime, paginationBenchTime); err != nil {
			tb.Fatal(err)
		}
		if _, err := link.ExecContext(ctx, orgID, linkID, issueID, pageID, paginationBenchTime); err != nil {
			tb.Fatal(err)
		}
		if i < 150 {
			incomingID := fmt.Sprintf("0198c9a2-0000-7000-8000-%012x", i+1)
			if _, err := tx.ExecContext(ctx, `INSERT INTO link (org_id, link_id, origin, source_kind, source_id, target_kind, target_id, created_by, created_at) VALUES (?, ?, 'content', 'page', ?, 'issue', ?, 'r', ?)`, orgID, incomingID, pageID, issueID, paginationBenchTime); err != nil {
				tb.Fatal(err)
			}
		}
		if i < 5 {
			contentID := fmt.Sprintf("0198c9a3-0000-7000-8000-%012x", i+1)
			if _, err := tx.ExecContext(ctx, `INSERT INTO link (org_id, link_id, origin, source_kind, source_id, source_block_id, target_kind, target_id, created_by, created_at) VALUES (?, ?, 'content', 'issue', ?, ?, 'page', ?, 'r', '2026-10-31T00:00:00.000000000Z')`, orgID, contentID, issueID, contentID, pageID); err != nil {
				tb.Fatal(err)
			}
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE page SET trash_unit_id = 'trashed' WHERE page_id = '0198c9a0-0000-7000-8000-000000000001'`); err != nil {
		tb.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		tb.Fatal(err)
	}
}

func TestLinkedPageIndexMigratesVersion8(t *testing.T) {
	for _, version := range []int{8, 9} {
		t.Run(fmt.Sprintf("version-%d", version), func(t *testing.T) {
			store, orgID, issueID := seedPaginationFixtureAt(t, 250, version)
			for _, incoming := range []bool{false, true} {
				want, _, err := legacyIssuePageGroups(context.Background(), store, orgID, issueID, incoming, time.Time{}, "", 1000)
				if err != nil {
					t.Fatal(err)
				}
				got, token, err := store.IndexedIssuePageGroups(context.Background(), orgID, issueID, incoming, time.Time{}, "", 1000)
				if err != nil || len(token) != 22 || !reflect.DeepEqual(got, want) {
					t.Fatalf("incoming=%v: indexed=%d legacy=%d token=%q err=%v", incoming, len(got), len(want), token, err)
				}
			}
		})
	}
}

func TestLinkedPageIndexTracksMutationsAndRollback(t *testing.T) {
	ctx := context.Background()
	// Populate at v9, then mutate rows after v10 backfills the counters.
	store, orgID, issueID := seedPaginationFixtureAt(t, 250, 9)
	f, err := store.m.acquire(ctx, pipeline.OrgFile(orgID), false)
	if err != nil {
		t.Fatal(err)
	}
	defer store.m.release(f)
	check := func(prior string) string {
		t.Helper()
		for _, incoming := range []bool{false, true} {
			want, _, e := legacyIssuePageGroups(ctx, store, orgID, issueID, incoming, time.Time{}, "", 1000)
			if e != nil {
				t.Fatal(e)
			}
			got, token, e := store.IndexedIssuePageGroups(ctx, orgID, issueID, incoming, time.Time{}, "", 1000)
			if e != nil || token == prior || !reflect.DeepEqual(got, want) {
				t.Fatalf("incoming=%v: token=%q previous=%q rows=%d/%d error=%v", incoming, token, prior, len(got), len(want), e)
			}
			if incoming {
				return token
			}
		}
		return ""
	}
	_, token, err := store.IndexedIssuePageGroups(ctx, orgID, issueID, false, time.Time{}, "", 1000)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`UPDATE link SET created_at = '2026-09-01T00:00:00.000000000Z' WHERE link_id = '0198c9a1-0000-7000-8000-000000000002'`,
		`UPDATE link SET target_id = '0198c9a0-0000-7000-8000-000000000100' WHERE link_id = '0198c9a1-0000-7000-8000-000000000004'`,
		`DELETE FROM link WHERE link_id = '0198c9a1-0000-7000-8000-000000000003'`,
		// Page 6 had only the migrated explicit origin; removing it drops the group.
		`DELETE FROM link WHERE link_id = '0198c9a1-0000-7000-8000-000000000006'`,
		// Page 2 retained migrated content and explicit origins; removing one
		// must leave its other origin present and its group intact.
		`DELETE FROM link WHERE link_id = '0198c9a1-0000-7000-8000-000000000002'`,
		`INSERT INTO link (org_id, link_id, origin, source_kind, source_id, target_kind, target_id, created_by, created_at) VALUES (?, '0198c9a9-0000-7000-8000-000000000003', 'explicit', 'issue', ?, 'page', '0198c9a0-0000-7000-8000-000000000003', 'r', '2026-11-01T00:00:00.000000000Z')`,
		`UPDATE page SET trash_unit_id = 'trash' WHERE page_id = '0198c9a0-0000-7000-8000-000000000002'`,
		`UPDATE workspace SET kb_enabled = 0 WHERE workspace_id = 'ws'`,
		`UPDATE workspace SET kb_enabled = 1 WHERE workspace_id = 'ws'`,
	} {
		var args []any
		if strings.Contains(q, "VALUES (?,") {
			args = []any{orgID, issueID}
		}
		if _, err := f.writer.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		token = check(token)
	}
	tx, err := f.writer.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM link WHERE source_id = ?`, issueID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	_, after, err := store.IndexedIssuePageGroups(ctx, orgID, issueID, false, time.Time{}, "", 1000)
	if err != nil || after != token {
		t.Fatalf("rollback changed token: %q -> %q, %v", token, after, err)
	}
}

func TestLinkedPageIndexReadSnapshotIsConsistent(t *testing.T) {
	ctx := context.Background()
	store, orgID, issueID := seedPaginationFixture(t, 5)
	f, err := store.m.acquire(ctx, pipeline.OrgFile(orgID), false)
	if err != nil {
		t.Fatal(err)
	}
	defer store.m.release(f)
	err = store.m.Read(ctx, pipeline.OrgFile(orgID), func(q Querier) error {
		var before, after []byte
		if err := q.QueryRowContext(ctx, `SELECT token FROM linked_page_epoch WHERE id = 1`).Scan(&before); err != nil {
			return err
		}
		if _, err := f.writer.ExecContext(ctx, `DELETE FROM link WHERE source_id = ? AND target_id = '0198c9a0-0000-7000-8000-000000000002'`, issueID); err != nil {
			return err
		}
		if err := q.QueryRowContext(ctx, `SELECT token FROM linked_page_epoch WHERE id = 1`).Scan(&after); err != nil {
			return err
		}
		var n int
		if err := q.QueryRowContext(ctx, `SELECT count(*) FROM linked_page_group WHERE org_id = ? AND issue_id = ? AND incoming = 0 AND page_id = '0198c9a0-0000-7000-8000-000000000002'`, orgID, issueID).Scan(&n); err != nil {
			return err
		}
		if !bytes.Equal(before, after) || n != 1 {
			return fmt.Errorf("snapshot mixed versions: token %x/%x group count %d", before, after, n)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	groups, _, err := store.IndexedIssuePageGroups(ctx, orgID, issueID, false, time.Time{}, "", 1000)
	if err != nil {
		t.Fatal(err)
	}
	for _, group := range groups {
		if group.ID == "0198c9a0-0000-7000-8000-000000000002" {
			t.Fatal("new snapshot retained deleted group")
		}
	}
}

// legacyIssuePageGroups is the original two-query implementation, retained
// in tests to check result and opaque-cursor compatibility and compare costs.
func legacyIssuePageGroups(ctx context.Context, s LinksStore, orgID, issueID string, incoming bool, before time.Time, beforeID string, limit int) (out []links.Grouped, fingerprint string, err error) {
	pageKind, pageID := "l.target_kind", "l.target_id"
	where := "l.source_kind = 'issue' AND l.source_id = ?"
	if incoming {
		pageKind, pageID, where = "l.source_kind", "l.source_id", "l.target_kind = 'issue' AND l.target_id = ?"
	}
	base := `SELECT ` + pageKind + `, ` + pageID + `, '', ` + groupCols + ` FROM link l
		WHERE l.org_id = ? AND ` + where + ` AND ` + pageKind + ` = 'page' AND ` + liveEnd(pageKind, pageID) + `
		GROUP BY ` + pageKind + `, ` + pageID
	baseArgs := []any{orgID, issueID, orgID, orgID}
	query := base
	args := append([]any(nil), baseArgs...)
	if !before.IsZero() {
		query += ` HAVING MIN(l.created_at) < ? OR (MIN(l.created_at) = ? AND ` + pageID + ` < ?)`
		args = append(args, fmtTime(before), fmtTime(before), beforeID)
	}
	query += ` ORDER BY MIN(l.created_at) DESC, ` + pageID + ` DESC LIMIT ?`
	args = append(args, limit)
	err = s.read(ctx, orgID, func(q Querier) error {
		hash := sha256.New()
		err := eachRow(ctx, q, func(row scanner) error {
			var kind, id, block, at, linkID string
			var content, explicit bool
			if err := row.Scan(&kind, &id, &block, &at, &content, &explicit, &linkID); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(hash, "%q %q %q %q %t %t %q\n", kind, id, block, at, content, explicit, linkID)
			return nil
		}, base+` ORDER BY MIN(l.created_at) DESC, `+pageID+` DESC`, baseArgs...)
		if err != nil {
			return err
		}
		fingerprint = base64.RawURLEncoding.EncodeToString(hash.Sum(nil)[:16])
		out, err = readGroups(ctx, q, query, args...)
		return err
	})
	return out, fingerprint, err
}

func TestIssuePageGroupsMatchesLegacyCursorAndResults(t *testing.T) {
	store, orgID, issueID := seedPaginationFixture(t, 250)
	at, err := time.Parse(time.RFC3339Nano, paginationBenchTime)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		before time.Time
		id     string
		limit  int
	}{
		{time.Time{}, "", 101},
		{at, "0198c9a0-0000-7000-8000-000000000080", 101},
		{at.Add(time.Second), "", 101},
		{at.Add(-time.Second), "", 101},
		{at, "0198c9a0-0000-7000-8000-000000000080", 0},
		{at, "0198c9a0-0000-7000-8000-000000000080", -1},
	} {
		for _, incoming := range []bool{false, true} {
			want, oldFingerprint, err := legacyIssuePageGroups(context.Background(), store, orgID, issueID, incoming, tc.before, tc.id, tc.limit)
			if err != nil {
				t.Fatal(err)
			}
			got, fingerprint, err := store.IssuePageGroups(context.Background(), orgID, issueID, incoming, tc.before, tc.id, tc.limit)
			if err != nil {
				t.Fatal(err)
			}
			if fingerprint != oldFingerprint || !reflect.DeepEqual(got, want) {
				t.Fatalf("incoming=%v %+v: got %d rows, fingerprint %q; want %d rows, fingerprint %q", incoming, tc, len(got), fingerprint, len(want), oldFingerprint)
			}
			indexed, token, err := store.IndexedIssuePageGroups(context.Background(), orgID, issueID, incoming, tc.before, tc.id, tc.limit)
			if err != nil || len(token) != 22 || !reflect.DeepEqual(indexed, want) {
				t.Fatalf("indexed incoming=%v %+v: got %d rows, token %q, error %v; want %d", incoming, tc, len(indexed), token, err, len(want))
			}
		}
	}
}

// BenchmarkIssuePageGroups compares a middle continuation over isolated
// databases. Fixture construction is excluded from timing and allocation.
func BenchmarkIssuePageGroups(b *testing.B) {
	for _, count := range []int{100, 1000, 10000, 50000} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			store, orgID, issueID := seedPaginationFixture(b, count)
			before, _ := time.Parse(time.RFC3339Nano, paginationBenchTime)
			beforeID := fmt.Sprintf("0198c9a0-0000-7000-8000-%012x", count/2+1)
			for _, implementation := range []struct {
				name string
				read func(context.Context, LinksStore, string, string, bool, time.Time, string, int) ([]links.Grouped, string, error)
			}{
				{"legacy", legacyIssuePageGroups},
				{"single_scan", func(ctx context.Context, s LinksStore, org, issue string, incoming bool, before time.Time, id string, limit int) ([]links.Grouped, string, error) {
					return s.IssuePageGroups(ctx, org, issue, incoming, before, id, limit)
				}},
				{"indexed", func(ctx context.Context, s LinksStore, org, issue string, incoming bool, before time.Time, id string, limit int) ([]links.Grouped, string, error) {
					return s.IndexedIssuePageGroups(ctx, org, issue, incoming, before, id, limit)
				}},
			} {
				b.Run(implementation.name, func(b *testing.B) {
					b.ReportAllocs()
					for b.Loop() {
						pages, snapshot, err := implementation.read(context.Background(), store, orgID, issueID, false, before, beforeID, 101)
						if err != nil || len(pages) == 0 || snapshot == "" {
							b.Fatalf("page %d, snapshot %q, error %v", len(pages), snapshot, err)
						}
					}
				})
			}
		})
	}
}

// Exercise many source blocks linking the same pair: the group must retain
// the oldest timestamp and both origin flags through incremental mutations.
func TestLinkedPageIndexMultipleLinksPerPair(t *testing.T) {
	ctx := context.Background()
	store, orgID, issueID := seedPaginationFixture(t, 2)
	f, err := store.m.acquire(ctx, pipeline.OrgFile(orgID), false)
	if err != nil {
		t.Fatal(err)
	}
	defer store.m.release(f)
	const pageID = "0198c9a0-0000-7000-8000-000000000002"
	for i := range 200 {
		id := fmt.Sprintf("multi-%04d", i)
		if _, err := f.writer.ExecContext(ctx, `INSERT INTO link (org_id,link_id,origin,source_kind,source_id,source_block_id,target_kind,target_id,created_by,created_at) VALUES (?,?,'content','issue',?,?,'page',?,'r',?)`, orgID, id, issueID, id, pageID, fmt.Sprintf("2026-10-%02dT00:00:00.000000000Z", i%28+1)); err != nil {
			t.Fatal(err)
		}
	}
	check := func() {
		t.Helper()
		got, _, err := store.IndexedIssuePageGroups(ctx, orgID, issueID, false, time.Time{}, "", 100)
		if err != nil {
			t.Fatal(err)
		}
		want, _, err := legacyIssuePageGroups(ctx, store, orgID, issueID, false, time.Time{}, "", 100)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("indexed %#v, legacy %#v: %v", got, want, err)
		}
	}
	check()
	for i := range 200 {
		if _, err := f.writer.ExecContext(ctx, `DELETE FROM link WHERE link_id = ?`, fmt.Sprintf("multi-%04d", i)); err != nil {
			t.Fatal(err)
		}
		if i%25 == 0 {
			check()
		}
	}
	check()
}

func BenchmarkLinkedPageMultiLinkWrites(b *testing.B) {
	for _, count := range []int{1000, 5000} {
		b.Run(fmt.Sprint(count), func(b *testing.B) {
			store, orgID, issueID := seedPaginationFixture(b, 2)
			ctx := context.Background()
			f, err := store.m.acquire(ctx, pipeline.OrgFile(orgID), false)
			if err != nil {
				b.Fatal(err)
			}
			defer store.m.release(f)
			b.ResetTimer()
			for b.Loop() {
				tx, err := f.writer.BeginTx(ctx, nil)
				if err != nil {
					b.Fatal(err)
				}
				insertMultiLinks(b, tx, orgID, issueID, count)
				if _, err := tx.ExecContext(ctx, `DELETE FROM link WHERE link_id LIKE 'bench-%'`); err != nil {
					b.Fatal(err)
				}
				if err := tx.Rollback(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func insertMultiLinks(b *testing.B, tx *sql.Tx, orgID, issueID string, count int) {
	ctx := context.Background()
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO link (org_id,link_id,origin,source_kind,source_id,source_block_id,target_kind,target_id,created_by,created_at) VALUES (?,?,'content','issue',?,?,'page','0198c9a0-0000-7000-8000-000000000002','r',?)`)
	if err != nil {
		b.Fatal(err)
	}
	defer stmt.Close()
	for i := range count {
		id := fmt.Sprintf("bench-%08d", i)
		if _, err := stmt.ExecContext(ctx, orgID, id, issueID, id, paginationBenchTime); err != nil {
			b.Fatal(err)
		}
	}
}
