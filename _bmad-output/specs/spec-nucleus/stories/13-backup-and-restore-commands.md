---
title: 'Backup and restore commands'
type: 'feature'
created: '2026-11-29'
status: 'done'
baseline_commit: 'a5d6beea37d27868fa42c43f7da512d4a15d3218'
route: 'dispatch'
review_loop_iteration: 0
context:
  - '{project-root}/_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md'
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** The only way to back up production today is to stop Nucleus and copy `/var/lib/nucleus`, because copying live WAL-mode SQLite files can give a torn copy. The owner takes no more backups until a proper command exists (CAP-22, FR-83, FR-84).

**Approach:** `nucleus backup` writes an online, consistent backup set (every SQLite file, the org file folders, the certificate cache and a manifest) while `serve` keeps running. `nucleus restore` puts a set back into an empty data folder. Helper scripts for macOS and Windows run the backup on the VM over SSH, copy the set to a local folder and remove it from the VM.

## Boundaries & Constraints

**Always:**
- **On request only** (owner, 2026-11-28): no schedule and no retention. This overrides the AD-21 "daily by default, keeps 7" rule; the rest of AD-21 stands.
- **Backup** (`nucleus backup [--data DIR] --out PARENT`):
  - Creates `PARENT/<YYYY-MM-DD_HH-MM-SS>/` (UTC) and prints its path. Directories are 0700 and files 0600.
  - Takes each SQLite file with SQLite's own online copy (the backup API or `VACUUM INTO`), never a file copy. It snapshots `instance.db` first, then every org listed in that snapshot's `org_registry` (active and trashed). An org created mid-backup is therefore in neither.
  - Copies `orgs/<id>/files/` and `certs/`. Skips `.lock`, `-wal` and `-shm` files and `quarantine/`.
  - Never takes `.lock`, never migrates and never writes the live files. It works the same whether `serve` is running or not.
  - Writes `manifest.json`: the binary version, the creation time, and for each file its path, size, SHA-256 and, for SQLite files, kind and `user_version`.
  - On any failure it exits non-zero with the reason and removes the partial set.
- **Restore** (`nucleus restore [--data DIR] <set>`):
  - Takes the data folder's exclusive `.lock`, so it refuses while `serve` runs.
  - Refuses a data folder that holds anything but `.lock`, a set whose files do not match the manifest, and a schema newer than the binary.
  - Copies the set in with the same 0700/0600 modes. Older schemas migrate when `serve` next opens them, as they do today.
- **Helpers:** `deploy/backup.sh` (macOS, also Linux; bash 3.2) and `deploy/backup.ps1` (Windows PowerShell 5.1 with the built-in Windows OpenSSH client).
  - Arguments: the SSH target and the local destination folder; extra SSH options from `NUCLEUS_SSH_OPTS`. Neither is ever stored in the repo.
  - Each one runs `nucleus backup` on the VM as the `nucleus` user with `--data /var/lib/nucleus` into a fresh temporary folder, copies the set to `<dest>/<set name>/`, checks every SHA-256 against the manifest, and always deletes the VM copy, even on failure.
  - They use only tools already on the host and the client. Nothing is installed on the VM.
- The README "Back up" section documents the helpers, the set format and the restore steps: stop the service, move the old data folder aside, create an empty `nucleus`-owned one, run `restore` as `nucleus`, start the service.

**Never:** No scheduled job, no retention or pruning, no restore helper script, no per-page Markdown rendering, no backup before migrating (later v1 work), no off-host or S3 target, no single-org restore, and no packages installed on the VM.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----------|--------------|---------------------------|----------------|
| Online backup | `serve` running, writes in flight | set restores to a state that passes `integrity_check`, with every registry org present and consistent | N/A |
| Offline backup | `serve` stopped | same set as online | N/A |
| Trashed org | org with status trashed | its file is in the set | N/A |
| Backup fails | `--out` not writable, or a snapshot fails | exit 1 with the reason | no partial set left |
| Restore while serving | `serve` holds `.lock` | refused | message names the running process |
| Restore into used folder | data folder has `instance.db` or other files | refused, nothing changed | message says to use an empty folder |
| Tampered set | a file's SHA-256 differs from the manifest | refused, nothing written | names the file |
| Newer schema | manifest `user_version` above the binary's | refused | names the file and versions |
| Round trip | backup, then restore into an empty folder, then `serve` | same users, orgs, pages, issues, versions and tokens | N/A |

</frozen-after-approval>

## Code Map

- `cmd/nucleus/main.go` -- `run` switch at :43 and the hand-written usage at :71-76: add `backup` and `restore`, each with its own FlagSet like `parseServe` (:98) and `--data` from `envOr("NUCLEUS_DATA_DIR","data")`. `lockDataDir` (:346, flock `LOCK_EX|LOCK_NB`, "held by another nucleus process") is reused by restore.
- `internal/store/sqlite/file.go` -- modernc.org/sqlite v1.63.0; the `dsn()` pragmas at :29. The online copy goes here: `sql.Conn.Raw` → `NewBackup`, or `VACUUM INTO`. Open the source read-only and without running migrations.
- `internal/store/sqlite/manager.go` -- `Dir()` :97, `instance.db` :80, `orgPath` :99, `orgs/<id>/files/` created in `CreateOrgFile` :104.
- `internal/store/sqlite/org.go` -- `QuarantineOrphans` :455 shows how to read `org_registry`.
- `internal/store/sqlite/migrate.go` -- `user_version` per file (:132-171); the binary's target is `len(migrations(kind))`; newer files are refused at :150.
- `internal/archtest/arch_test.go` -- `database/sql` and `modernc.org/sqlite` are allowed only in `internal/store/sqlite` (:92). Keep all SQLite and manifest code in `store/sqlite`, with the CLI wiring in `cmd/nucleus` (main may import store). Do not add `internal/backup` unless it holds non-SQL logic.
- `internal/store/sqlite/sqlite_test.go` :21 `open(t, Options)`, `internal/org/org_test.go` :34-39 `newEnv`/`openEnv`, and `CmdCreateOrg` -- test fixtures for orgs and writes.
- `deploy/nucleus.service`, `deploy/deploy.sh` -- the `nucleus` user (nologin, home `/var/lib/nucleus`), binary `/usr/local/bin/nucleus`. `sudo -u nucleus` does not inherit the unit's environment, so pass `--data`.

## Tasks & Acceptance

**Execution:**
- [x] `internal/store/sqlite/backup.go` (+ tests) -- the online snapshot of the instance and registry orgs, the folder copies, the manifest, and restore with checksum and schema checks.
- [x] `cmd/nucleus/main.go` (+ tests) -- the `backup` and `restore` commands, flags, exit codes, usage, and restore under `.lock`.
- [x] Go tests -- every matrix row, including a backup taken while a goroutine keeps writing through the pipeline, followed by a restore and checks of counts and `integrity_check`.
- [x] `deploy/backup.sh`, `deploy/backup.ps1` -- the helpers as specified.
- [x] `README.md` -- the "Back up" section: replace the cp steps with the helpers, the set format and the restore steps.
- [x] VM -- deploy with `deploy/deploy.sh`, then run `deploy/backup.sh` to the owner's backup folder (given out of band). Record the result in Implementation Notes.

**Acceptance Criteria:**
- Given production is serving, when the owner runs `deploy/backup.sh <target> <dest>`, then a verified set appears under `<dest>/<date-time>/`, the VM keeps no copy, and the site keeps answering throughout.
- Given a set from production, when it is restored into an empty folder and served locally, then the owner's org and content are present.

## Design Notes

- `VACUUM INTO` is the simplest consistent copy: it reads one snapshot and writes a compact file. The backup API is equivalent. Either one, run on a read-only connection, cannot block `serve` for longer than its `busy_timeout`.
- The PowerShell helper cannot be run here (no `pwsh`). Keep it close to the bash one, and the owner runs it on Windows.

## Verification

**Commands:**
- `make lint && make test` -- expected: clean
- `make build && make e2e` -- expected: all pass
- `bash -n deploy/backup.sh` -- expected: no error

**Manual checks:**
- The production backup run from the acceptance criteria. Then `curl https://<domain>/healthz` returns ok.

## Implementation Notes

- Snapshots use `VACUUM INTO` on a `mode=ro` connection (busy_timeout 5s), then `PRAGMA quick_check` on the snapshot. The snapshot keeps `user_version` and is in rollback-journal mode; `serve` switches it back to WAL on open.
- A read-only open of a WAL file whose `-wal`/`-shm` are absent (serve stopped) creates empty ones next to it. They are harmless, but root-owned ones would stop `serve`, so `backup` refuses to run as anyone but the data folder's owner (hint: `sudo -u nucleus`).
- `restore` names the `.lock` holder's pid (written by `lockDataDir`). A used folder without `.lock` is refused before `.lock` is created, so it is left unchanged. On a copy failure everything written is removed; every org gets its `files/` folder even when the set held none.
- `manifest.json` is written one field per line without HTML escaping, so `backup.sh` reads it with `awk` (no `jq`); `backup.ps1` uses `ConvertFrom-Json` and `Get-FileHash`. A helper removes a local copy that fails verification, and keeps a verified one even if deleting the VM copy fails (it says so and exits 1).
- Verified locally: `make lint`, `make test`, `make build`, `make e2e` (176 passed), `bash -n deploy/backup.sh`, race runs of the new tests, and `backup.sh` under bash 3.2 against shimmed `ssh`/`scp`/`sudo` with `serve` running (ok, tampered copy refused and removed, remote failure cleans the temp folder, shasum and sha256sum paths). `backup.ps1` is not run here (no PowerShell).
- Open: the VM task (deploy, then `deploy/backup.sh` to the owner's folder) needs the owner's go and backup folder.
- **Production run (2026-11-29):** deployed `93a1b96` with `deploy/deploy.sh`, then `deploy/backup.sh` took set `2026-11-28_20-09-33` (UTC) while serving: 60/60 health checks answered 200 during the run, 4 files verified against the manifest, no temp folder left on the VM. Restored into an empty scratch folder: `integrity_check` ok on every file, the owner's user, the org "Vipin Personal", 8 pages, 2 folders and 8 versions present, and `serve` on the restored folder answered `/healthz`. The scratch copy was deleted. `backup.ps1` is still to be run by the owner on Windows.

## Spec Change Log

## Review Triage Log

| # | Layer | Finding | Verdict | Evidence | Route |
|---|---|---|---|---|---|
| 1 | blind, edge, verification-gap | A refused `--out` inside the data folder still creates a folder there; the refusal is untested | medium | `os.MkdirAll(outParent)` runs before the `filepath.Rel` check (backup.go:82-90). | patch |
| 2 | blind, edge | A file that vanishes mid-walk (autocert temp-file rename in `certs/`) aborts an online backup | medium | `copyTree` returns the `os.Open` ENOENT error; DirCache writes a temp file and renames it. | patch |
| 3 | edge | `skipCopy` drops `*-wal`/`*-shm` files inside `files/` and `certs/` | low | Applied to every name in `copyTree`; direct correction. | patch |
| 4 | blind, edge | A refused restore rewrites an existing `.lock` | low | The pre-check refuses only when `.lock` is absent, then `lockDataDir` truncates it (main.go:455-471). | patch |
| 5 | blind | The round trip compares row counts, not content | medium | `tableCounts` counts rows only; the matrix promises the same content. | patch |
| 6 | verification-gap, edge | Manifest layout and set-name pattern the helpers rely on are untested | medium | Pre-verified: tests read the manifest with `json.Unmarshal` and compare the layout with itself. | patch |
| 7 | verification-gap, blind | `checkOwner` refusal untested | medium | Pre-verified: only the accept branch runs. | patch |
| 8 | edge | Helpers leak the VM temp folder if mktemp output is rejected or the run is interrupted early | low | The trap and try are installed after validation; direct reorder. | patch |
| 9 | blind, edge | `NUCLEUS_SSH_OPTS` splits on spaces and globs; `-p` means preserve to scp | low | `ssh_opts=(${NUCLEUS_SSH_OPTS:-})`; fixed with `set -f` and documentation. | patch |
| 10 | blind | README restore gives no command to get a set onto the VM | low | Only "copy the set there"; documentation fix. | patch |
| 11 | blind | Restore is not atomic on a crash, and the restored files are not fsynced | medium (unverified) | A crash mid-copy leaves a partial folder that `serve` opens. Closing it needs staging plus rename, or a marker `serve` refuses. | defer |
| 12 | verification-gap | Restore's cleanup after a copy failure is untested | medium (unverified) | No seam makes a copy fail after the first write; needs a test hook. | defer |
| 13 | blind | Instance and org snapshots are not one point in time | low | One owner; a user created during a backup is the only gap. | reject |
| 14 | blind | Restore does not check that the registry and the org files agree | low | Sets come only from `Backup`; hand-assembled sets are out of scope. | reject |
| 15 | blind, edge | Ctrl-C is not honoured during folder copies | low | The folders are tiny today; fix adds checks. | reject |
| 16 | blind | Two backups in one second give a bare "file exists" | low | Fails cleanly and nothing is overwritten. | reject |
| 17 | blind | `/tmp` may be tmpfs on the VM, and there is no free-space check | false | `/tmp` is on the 30 GB root volume (df), and the data is 452 KB. | reject |
| 18 | blind | README lists story 13 as delivered while the VM task is open | false | Becomes true once the VM task closes, before the commit is final. | reject |
| 19 | blind | `backup.ps1` has never run | n/a | Known and recorded; needs the owner on Windows. | reject |
| 20 | edge | Symlinked `certs/` or `files/` is skipped silently | low | Not how Nucleus lays out its folders; fix adds a guard. | reject |
| 21 | edge | Arguments after `--` are parsed again as flags | low | Unusual usage; fix adds a branch. | reject |
| 22 | edge | A negative `user_version` is accepted | low | Never written by Nucleus; the checksum covers tampering. | reject |
| 23 | edge | `checkOwner` checks only the data folder, not `orgs/` | low | All files are created by the same user; fix adds stats. | reject |
| 24 | edge | Escaped manifest paths break the awk check | low | Names are UUIDs, the domain and app-made file names; finding 6 pins the layout. | reject |
