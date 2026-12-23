---
name: nucleus-db
description: The Nucleus standard for the SQLite store - schema, migrations and queries, with an example paged query to copy. Use before writing, changing or reviewing SQL, a migration, or Go code in internal/store/sqlite. Load nucleus-go with it.
---

# Nucleus database standard

Runs the same way on Claude Code and Codex (Cursor later). It applies to new
and changed code; old code moves over in its module's refactor, not in
passing. A rule marked *not enforced* has no automatic check yet: follow it
anyway. One marked *not built* needs code that doesn't exist yet.

SQLite for now; Postgres is possible later. Design for 50,000 issues, 10,000
pages and 100 users per organization, and more later.

## Schema (*not enforced*)

- Every table is `STRICT`, with foreign keys, and `CHECK` constraints for
  closed lists of values. `migrations/org/0017_comments_attributes.sql` shows
  all three, and how to rebuild a table to widen a `CHECK`.
- Add an index for a query that needs it, and name that query in the commit.

## Migrations

- Scripts are in `internal/store/sqlite/migrations/instance` and `/org`, named
  `NNNN_name.sql` and numbered without gaps. The server refuses a gap.
- During a release, each sprint that changes the schema adds one numbered
  script.
- Never change a script that production has run (*not enforced*). A correction
  is a new script.
- Work SQL can't do goes in `goSteps` in `migrate.go`, in the same
  transaction.
- **Not built (BEN-92)**: at release, the sprint scripts are merged into one,
  which keeps the last version number it replaces. Production runs the last
  sprint script before the merged release is deployed. Until BEN-92 ships,
  don't merge, renumber or delete a script: `migrations()` and `Restore` need
  one file per version.

## Queries

- SQL lives only in `internal/store/sqlite`. `internal/archtest` enforces it
  for imports of `database/sql` and the driver.
- Values are always parameters. Join only constant fragments, such as a column
  list, into SQL text (*not enforced*).
- After a loop over rows, check `rows.Err()`: without it, a read that stops
  half-way passes as complete. Lint checks this and the `Close` in new and
  changed code.
- **Not built (BEN-91)**: one shared helper that scans, closes and checks. Use
  it once it exists; until then, copy the loop below.
- A new list query is bounded and paginated (*not enforced*): a `LIMIT`, an
  `ORDER BY` that ends in a unique column, and an "after" position instead of
  `OFFSET`.

## Example to copy

`ChildFolders` in `internal/store/sqlite/kb.go`: a constant column list,
parameters, a stable order, a limit, and every error returned.

```go
func (s KBStore) ChildFolders(ctx context.Context, orgID, folderID, after string, limit int) ([]kb.Folder, error) {
	var out []kb.Folder
	_, err := s.readOrg(ctx, orgID, func(q Querier) error {
		rows, err := q.QueryContext(ctx,
			`SELECT `+folderCols+` FROM folder
			  WHERE org_id = ? AND parent_id = ? AND trash_unit_id IS NULL
			    AND (? = '' OR (name_fold, folder_id) > (SELECT name_fold, folder_id FROM folder WHERE org_id = ? AND folder_id = ?))
			  ORDER BY name_fold, folder_id LIMIT ?`, orgID, folderID, after, orgID, after, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			f, err := scanFolder(rows)
			if err != nil {
				return err
			}
			out = append(out, f)
		}
		return rows.Err()
	})
	return out, err
}
```
