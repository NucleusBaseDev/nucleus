# Tech-currency review: AD-21, AD-25, containers diagram, 4.13 and OQ6 rows

- **Date:** 2026-11-29
- **Lens:** every committed decision in the changed sections was confirmed against the web, the code or the toolchain, not asserted from memory.
- **Scope:** AD-21 (backup, restore, upgrade, version skew), AD-25 (scheduler), the containers diagram, the capability map row 4.13, and the deferred-decisions row "Off-host backup (OQ6)". Other sections were only checked where they now contradict these.

## Verdict

**PASS with minor findings.** Every technical claim in the changed text holds up against the code, the installed toolchain and the current SQLite documentation. No library, version or tool named in these sections is stale or unconfirmed. Three other places in the spine still describe the old design (a `backup` domain module and the old `restore` signature), and two behaviours the design relies on rest on unstated SQLite defaults or conditions. Neither breaks anything today.

## What was checked, and how

| Claim in the spine | Check | Result |
|---|---|---|
| `modernc.org/sqlite` is the driver | `go.mod`: `modernc.org/sqlite v1.63.0`. `go list -m -versions` gives v1.63.0 as the newest release (published 2026-11-22). | Current. |
| Bundled SQLite supports `VACUUM INTO` (added in 3.27.0) | The module's `lib/` declares `SQLITE_VERSION = "3.54.1"`. | Supported. |
| `VACUUM INTO` gives a consistent online snapshot | sqlite.org/lang_vacuum.html: "the generated output database is a consistent snapshot of the original database". The page also separates VACUUM, which is a write, from VACUUM INTO, which is not ("VACUUM (but not VACUUM INTO) is a write operation"), and says "the original database file is unchanged". | Confirmed. |
| `VACUUM INTO` works on a **read-only** connection (`mode=ro`) with modernc | The SQLite docs don't state this outright; it follows from VACUUM INTO not being a write. Confirmed empirically: `go test ./internal/store/sqlite -run 'Backup\|Restore\|Manifest'` passes. That covers `TestBackupOfflineMatchesOnline` (a snapshot with serve's manager open matches one taken after it closes) and `TestBackupWhileWriting` (a snapshot taken during concurrent pipeline writes and org creation restores, passes `integrity_check`, and leaves no orphan org files). | Confirmed against the code. |
| A read-only WAL connection can open a live WAL database | sqlite.org/wal.html §5: since 3.22.0 this works if the `-shm`/`-wal` files exist and are readable, or the directory is writable, or `immutable` is set. | Holds because the backup runs as the data folder's owner (writable directory). `cmd/nucleus/main.go` `checkOwner` enforces this, and its comment gives the reason: root-owned side files would block serve. |
| The target file must not exist | lang_vacuum: "must not previously exist, or else it must be an empty file". | Met: each set is a new `os.Mkdir` folder named by UTC time. |
| Backup never takes `.lock`; restore refuses while serve holds it | `main.go`: `backup` never calls `lockDataDir`. `restore` takes `flock(LOCK_EX\|LOCK_NB)` and checks the folder again under the lock. | Matches. |
| Restore refuses a set that doesn't match its manifest or has a newer schema | `backup.go` `Restore`: rejects extra or missing files and any size or SHA-256 mismatch, cross-checks the header's `user_version` against the manifest, and compares it with `len(migrations(kind))`. All of this runs before anything is written. | Matches. |
| `deploy/backup.sh` runs on macOS and Linux; `deploy/backup.ps1` runs on Windows | `backup.sh` is written for bash 3.2 (`${arr[@]+...}`, no `mapfile`) and falls back to `shasum -a 256` when `sha256sum` is missing. `backup.ps1` targets Windows PowerShell 5.1 with the built-in OpenSSH client and uses `Get-FileHash` and `ConvertFrom-Json`. Both depend on the VM's `mktemp -d` returning `/tmp/tmp.XXXXXXXXXX` (GNU coreutils), which is true of the production host's Linux distribution. Nothing is installed on the VM. | Fits. The last commit (fbbbd3f) records a production backup and restore check. |
| AD-25: backup is no longer a scheduler job | `internal/jobs/jobs.go`: the package comment is updated (uncommitted diff), and no backup job is registered. | Matches. |
| Diagram: the set lives outside `data/` | `Backup` refuses an `--out` under the data folder (`within`, symlinks resolved) before it creates anything. | Matches. |

## Findings

### F1: LOW: Three other places in the spine still describe the old design
- **Where:** line 32 (domain modules `internal/{…,backup}`), line 599 (seed tree `… audit/ backup/`), line 551 (binary commands `restore <backup>`).
- **Evidence:** no `internal/backup` package exists (`ls internal`). AD-21 now binds `store/sqlite` and `cmd/nucleus`. The CLI is `backup [--data DIR] --out DIR` and `restore [--data DIR] SET`.
- **Fix:** drop `backup` from the domain module list and the seed tree. Change the commands row to `serve`, `backup --out PARENT`, `restore SET`, `version`.

### F2: LOW: Snapshot durability depends on an unstated default
- **Evidence:** lang_vacuum says SQLite fsyncs the VACUUM INTO output only when the source connection's `synchronous` is NORMAL or FULL. `openReadOnly` sets only `mode=ro` and `busy_timeout`, so it relies on the compile-time default (FULL). Only the files `copyFile` writes are explicitly synced; the snapshot files are not. The parent directory is never fsynced either.
- **Fix:** add `_pragma=synchronous(FULL)` to `openReadOnly`, or state in AD-21 that snapshots are synced. Durability then stops depending on the driver's build flags. This is a code-level note; the spine text is otherwise correct.

### F3: INFO: The read-only WAL condition is the real reason for "runs as the data folder's owner"
- **Evidence:** wal.html §5. A read-only connection may create the `-shm` and `-wal` files, and if root creates them serve can no longer open the database. The code comment explains this; AD-21 states the rule but not the reason.
- **Fix (optional):** add a few words to AD-21, for example "(a read-only WAL reader may create the `-shm`/`-wal` side files)", so a later story doesn't relax the rule to "any user with read access".

### F4: INFO: The earlier tech-currency review preferred the backup API
- **Evidence:** reviews/review-tech-currency.md F9 named `NewBackup` through `sql.Conn.Raw` as the mechanism, with `VACUUM INTO` as the verified fallback. AD-21 now commits to `VACUUM INTO`. The choice is sound: it is portable `database/sql`, needs no driver type assertion, and compacts the output. The cost is that each snapshot holds one read transaction for its whole duration, so the live WAL cannot be checkpointed past it until the snapshot ends. That is negligible at v1 file sizes.
- **Fix:** none needed. Optionally mark F9 as superseded.

### F5: INFO: "Markdown rendering of each page (later v1)" is not built
- The spine marks it as later v1, and the code doesn't produce it. The two agree; nothing to change.

## Not re-checked (unchanged by this run)
The Go toolchain (`go 1.27.4`) matches the installed `go1.27.4 darwin/arm64`. The frontend stack versions were outside this run's scope.
