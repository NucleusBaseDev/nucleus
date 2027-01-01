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
  closed lists of values. `migrations/org/0001_0022_v1.sql` shows
  all three. SQLite can't widen a `CHECK` in place: make a new table, copy the
  rows, drop the old one, rename, and make its indexes and triggers again.
- Add an index for a query that needs it, and name that query in the commit.

## Migrations

- Scripts are in `internal/store/sqlite/migrations/instance` and `/org`. A
  sprint script is `NNNN_name.sql`; a merged one is `NNNN_NNNN_name.sql`, the
  first and last version it replaces. The server refuses a gap or an overlap.
- During a release, each sprint that changes the schema adds one numbered
  script.
- Never change a script that production has run (*not enforced*). A correction
  is a new script.
- Work SQL can't do goes in `goSteps` in `migrate.go`, in the same
  transaction, under the script's last version.
- At release, the sprint scripts are merged into one, which keeps the last
  version number it replaces. Production runs the last sprint script, in every
  organization, before the merged release is deployed: a file inside a merged
  range is refused. Follow README, "Merge the scripts at a release". Don't
  merge, renumber or delete a script at any other time.

## Queries

- SQL lives only in `internal/store/sqlite`. `internal/archtest` enforces it
  for imports of `database/sql` and the driver.
- Values are always parameters. Join only constant fragments, such as a column
  list, into SQL text (*not enforced*).
- Read more than one row with the helpers in `internal/store/sqlite/rows.go`,
  not a loop of your own (*not enforced*). They close the rows and check that
  the read reached the end: without that check, a read that stops half-way
  passes as complete.
  - `queryRows` returns a slice, nil when there are no rows. `queryList` is the
    same but never nil, for a list that goes out as JSON.
  - `eachRow` calls a function on each row and keeps none: to fill a map, to
    stop early (return `errStopRows`), or for a result too large to hold.
  - The function given to them runs no other query: the rows are still open.
  - A loop they can't express says why in a comment.
- A new list query is bounded and paginated (*not enforced*): a `LIMIT`, an
  `ORDER BY` that ends in a unique column, and an "after" position instead of
  `OFFSET`.

## Example to copy

`ChildFolders` in `internal/store/sqlite/kb.go`: a constant column list,
parameters, a stable order (`byNameFold`, for every list of folder or page
names), a limit, and the shared helper with a named scan
function.

```go
func (s KBStore) ChildFolders(ctx context.Context, orgID, folderID, after string, limit int) ([]kb.Folder, error) {
	var out []kb.Folder
	_, err := s.readOrg(ctx, orgID, func(q Querier) (err error) {
		out, err = queryRows(ctx, q, scanFolder,
			`SELECT `+folderCols+` FROM folder
			  WHERE org_id = ? AND parent_id = ? AND trash_unit_id IS NULL
			    AND (? = '' OR (`+byNameFold+`, folder_id) > (SELECT name_fold, folder_id FROM folder WHERE org_id = ? AND folder_id = ?))
			  ORDER BY `+byNameFold+`, folder_id LIMIT ?`, orgID, folderID, after, orgID, after, limit)
		return err
	})
	return out, err
}
```
