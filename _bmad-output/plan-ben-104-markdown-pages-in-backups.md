---
title: 'BEN-104: a Markdown copy of each page in backups'
type: feature
ticket: ''
created: '2027-01-01'
status: built
baseline_revision: '23009730b83ba03e5f3ae6b7bbd88f26c56f913f'
route: oneshot
route_source: pinned
risk: medium
review: none
review_source: pinned
lenses_ran: []
review_loop_iteration: 0
followup_review_recommended: false
context: []
warnings: []
deferred: []
---

<intent-contract>

## Intent

**Problem:** FR-83 promises a Markdown rendering of each page in a backup, so that the owner can read their pages without Nucleus. Sets hold only the databases and blobs.

**Approach:** A set also holds `pages/<organization>/<workspace>/<folders>/<page>.md`, made from the set's own snapshots by a new `internal/backup` module through `doc`. The text is what `kb_read_page` returns, except that file targets are relative links to the set's blobs. The manifest lists the files; restore checks them and doesn't copy them. Names are made safe for macOS and Windows, and `pages/README.md` explains the folder and lists changed names and pages without a copy. A page that can't be rendered is counted in the result and doesn't fail the backup; a write error does. Pages only, no issues, and no second copy of the files.

</intent-contract>

## Implementation Notes

- Built in this session, without an implementing subagent: the session's rules allow one only when the owner asks. Hence the oneshot route although the change is larger than the route's usual size.
- The working tree already held BEN-76, as the brief says.
- Manifest version 2: an older binary refused the new paths anyway, but as an unexpected file, which reads like damage.
- Files are written first and flushed 16 at a time: 10,000 pages took 22 s on an Apple M4, against 56 s one by one and 1 s without pages.
- `.DS_Store`, `desktop.ini` and `Thumbs.db` no longer make a set fail verification, since people now open its folders.

## Plan Change Log

## Review Triage Log

## Verification

**Commands:**
- `go test ./internal/backup/... ./internal/doc/... ./internal/store/sqlite/... ./internal/archtest/... ./cmd/nucleus/... ./internal/adapter/http/... ./tools/dev/...` -- expected: pass
- `cd web && npx vitest run --project unit src/features/settings/Backup.test.tsx` -- expected: pass

## Auto Run Result

Status: built

- **Change:** backups hold `pages/`, a Markdown copy of each page that isn't in the trash, linked to the set's blobs.
- **Files:** `internal/backup` (layout, names, index), `internal/doc/relink.go` (file links), `internal/store/sqlite/backup*.go` and `restore.go` (source, writer, manifest 2, verification), `cmd/nucleus`, `internal/adapter/http/backup.go`, `web/src/features/settings/Backup.tsx` and `tools/dev/backup.go` (the count), docs.
- **Review:** none, no lenses launched; the batch is reviewed afterwards by `nucleus-reviewer`.
- **Verification:** the commands above passed, with `go-lint`. A binary built from the baseline refused a new set before writing, and the new one restored a set of the old one.
- **Residual risks:** many small files make `dev backup` (scp) and S3 uploads, one file at a time, slower; not measured.
- Not committed: the batch is committed once by the main session.
