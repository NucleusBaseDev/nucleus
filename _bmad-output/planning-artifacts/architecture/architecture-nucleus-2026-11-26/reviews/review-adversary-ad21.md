# Adversarial review: AD-21 / AD-25 rewrite (on-request backup)

- **Spine:** `ARCHITECTURE-SPINE.md`, updated 2026-11-29
- **Scope:** AD-21, AD-25, the containers diagram, map row 4.13, the Off-host backup (OQ6) deferred row, and what they touch: AD-1 (writes outside Dispatch), AD-2 (cross-file org commands, quarantine), AD-3 (files/ folders), AD-11/AD-13/AD-15 (pruning, idempotency, outbox), AD-20 (attachment cleanup), AD-26/AD-27 (import graph, connections), the source tree and the layer table.
- **Lens:** for each finding, two units that each follow every AD exactly and still don't fit together.
- **Grounding:** I read `internal/store/sqlite/backup.go`, `internal/jobs/jobs.go` and `internal/archtest/arch_test.go` to check that each pair can really be built. The findings are about the spine. The code only shows which reading someone has already taken.

## Verdict

**Revise before the next story touches files/, org trash or restore.** The move to on-request backup is sound. Taking backup out of the scheduler, out of `.lock` and out of the write path is a real simplification. But AD-25 used to keep cleanup and backup apart by running one job at a time, and that protection is gone with nothing in its place. Backup now runs in another process, so it races the attachment cleanup and pruning jobs and the cross-file org commands. Restore also brings back old counters and credentials that the rest of the spine treats as only ever growing. Four holes need a new or tightened AD. Three more are documentation drift that will still split ownership.

## Findings

### F1 (high): The snapshot and the files/ copy are not one point in time, and cleanup can delete blobs between them

**Pair:**
- *Unit A, backup in `store/sqlite`* follows AD-21: `VACUUM INTO` of `orgs/<id>.db` at T1, then copies `orgs/<id>/files/` at T2.
- *Unit B, attachment cleanup in `serve`* follows AD-20 and AD-25: between T1 and T2 it deletes a blob that "no current content, retained version or trash unit references" and that is "older than 24 h". The last reference went away after T1, through version pruning, a permanent delete or an autosave that removed the image. The blob's age is its creation age, so a blob made two days ago can go the moment it loses its last reference.

**Result:** the set's database references a blob the set does not hold. The manifest still checks out, because it lists only what was copied. Restore succeeds, and the attachment is broken. The current code makes this silent: `copyTree` skips files that disappear during the walk.

**A second pair in the same window:** an upload writes `files/<sha256>` in place (AD-20 only says "written and fsynced before its metadata row commits"). Backup copies the half-written blob. Restore brings it back under its sha256 name. A later upload of the same content takes the existing file as a dedupe hit, and the attachment is corrupt from then on.

**Proposed tightened rule (AD-20 + AD-21):**
- *Cleanup:* a blob is deleted only once it has been **unreferenced for at least 24 h**. Record `unreferenced_since` when its last reference goes, and clear it when a reference comes back. The blob's creation age does not count.
- *Writes:* blobs are written to `files/.tmp/<random>`, fsynced, then renamed to `files/<sha256>`. Only names that match `^[0-9a-f]{64}$` are blobs. A dedupe hit checks the size, and the hash too if it is cheap.
- *Backup:* copies the blobs that **the snapshot's attachment metadata references**, not whatever is in the folder. It checks that each blob's SHA-256 equals its name, and fails if a referenced blob is missing. It must finish within the 24 h grace window, or it fails.
- These three together make the snapshot and the files/ copy consistent without a lock between processes.

### F2 (high): Restore brings back counters and credentials that the spine treats as only ever growing

**Pair:**
- *Unit A, `restore`* follows AD-21: it puts back `instance.db` and the org files exactly as they were snapshotted.
- *Unit B, the client data layer and `events`* follow AD-10, AD-15 and AD-16. The cache trusts `revision` and `content_revision` to only grow. SSE resumes by `Last-Event-ID`. The IndexedDB outbox replays by `command_id`.

**After a restore:**
- Outbox event ids are handed out again, so an open tab resuming at `Last-Event-ID=500` skips real invalidations or gets the wrong ones.
- A page goes from revision 10 back to 7, then edits take it to 8, 9, 10 again. A tab holding the old 10 sees "up to date" and shows stale content.
- Idempotency results written after the backup are gone, so replayed commands run a second time against older state.
- The build version has not changed, so AD-21's version-skew reload never fires.

Every rule above is followed, and the system still serves wrong data.

**The same pair for credentials:** sessions and access tokens revoked after the backup work again, and so do users deactivated after it. AD-4, AD-15 and AD-19 assume revocation is permanent.

**The same pair with pruning (AD-11, AD-13, AD-25):** on the first run of the pruning job against an old set, every version older than `version_retention`, counted from *now*, is deleted. Cleanup then deletes the blobs that only those versions referenced. If a set is older than 3 days, restoring it wipes its version history.

**Proposed new rule (AD-21 Restore):**
- Restore writes a new **data epoch** (a UUIDv7) into `instance.db`.
- Every API response and SSE stream carries the epoch next to the build version.
- When a client sees a different epoch, it drops the query cache, the title index and its IndexedDB outbox (it does not replay), and reloads.
- `events` refuses a `Last-Event-ID` from another epoch and sends `resync`.
- Restore revokes every session and access token. Root signs in again with the configured root password, and users get new tokens.
- Pruning measures age from `max(created_at, restored_at)`, or pruning does not run until 3 days after a restore. The owner picks one, and the spine records it.

### F3 (high): Who decides where an org's file lives: backup and the trash-org/delete-org commands disagree

**Pair:**
- *Unit A, backup* follows AD-21: it takes "every org in that snapshot's registry" from `data/orgs/<id>.db`.
- *Unit B, trash org* follows AD-2: it writes "the registry row before the file move". The registry keeps the trashed org's row (AD-28 org units live in `instance.db`), and the file goes somewhere AD-2 does not name.

**Result:**
- After any org trash, every backup fails because a file listed in the registry is missing. The current code does exactly this.
- If backup instead skips missing files, a trashed org can no longer be restored from any set.
- A trash or permanent delete running *during* a backup gives the same failure or skip either way.
- Quarantine (AD-2 startup reconciliation) is a third mover of org files, and nothing says whether a set includes `data/quarantine/`.

**Proposed tightened rule (AD-2 + AD-21):**
- One function in `store/sqlite`, `OrgFilePath(registryRow)`, maps a registry row's state (`active`, `trashed`, `deleting`) to its file and `files/` folder.
- `serve`, backup, restore and startup reconciliation all use it, and nothing else builds an org path.
- Backup includes active and trashed orgs at the paths that function gives. It skips orgs in `deleting` state.
- A missing file is an error only for `active` orgs.
- Permanent delete marks the registry row `deleting` before it removes the file.
- Quarantine is never backed up.

### F4 (medium): The Markdown rendering and the backup code are bound to modules that can't build them, and `internal/backup` still exists as a second owner

**Pair:**
- *Unit A* follows AD-21: it puts backup "inside `store/sqlite`" and adds the per-page Markdown rendering there later in v1.
- But AD-8 says the one converter is in `internal/doc`, and the import graph (AD-26, `archtest`) allows `store` → {`pipeline`, `domain`} only, never `doc`. So unit A can't call the converter.
- *Unit B* follows the layer table and the source tree, which still list `internal/backup` as a domain module and `adapter/cli` as the CLI. It builds the rendering in `internal/backup` through query ports.

**Result:** two backup owners and two set writers. The set's layout is defined in two places.

**Separately:** the dependency diagram has no `MAIN → STORE` edge, but AD-21 needs `cmd/nucleus` to call `store/sqlite` directly. The archtest allows it, with a code comment saying main is the composition root. The spine says "arrows are the only allowed import directions", so a reviewer can rightly reject that edge.

**Proposed tightened rule:**
- Remove `backup` from the domain-module list and the source tree, or make `internal/backup` the **only** owner of the set, so that `store/sqlite` exposes just `Snapshot(file, dst)`.
- Say which module renders Markdown: `internal/backup` through `doc` plus the `kb` query ports, writing `pages/<org>/<page_id>.md`.
- Add `MAIN → STORE` (composition root) to the diagram.
- Either remove `adapter/cli` or give it the `backup` and `restore` subcommands. Then map row 4.13 and the AD-21 binds name one place.

### F5 (medium): `.lock` has one name and no defined mechanism

**Pair:**
- *Unit A, `serve`* takes `data/.lock` as an advisory `flock`.
- *Unit B, `restore`* follows AD-21 ("refuses to run while `serve` holds `.lock`") by checking that the file exists, or the PID inside it. It never acquires the lock itself.

Either way, a `serve` started during a restore can open a half-restored folder. There is also a third party. Backup never takes `.lock`, so a backup pointed at a folder being restored reads instance.db and some org files but only part of files/. It then writes a set whose manifest is consistent but which is incomplete. Restore copies `certs/` < `instance.db` < `orgs/...` in path order.

**Proposed tightened rule (AD-21 + AD-27):**
- `.lock` is an OS exclusive advisory lock (`flock` on Unix, `LockFileEx` where it applies), owned by `store/sqlite`.
- `serve` and `restore` both **acquire** it for their whole run. Nobody checks for it by the file existing.
- Restore writes into `data/.restoring/` and renames into place last, or it writes a `data/.restoring` marker. Backup refuses a folder that has the marker.
- Backup never acquires `.lock`.

### F6 (low): The manifest is a format shared by three writers and readers, and nobody owns it

**Pair:**
- *Unit A* is the Go writer in `store/sqlite`.
- *Units B and C* are `deploy/backup.sh` and `deploy/backup.ps1`, which "read it without a JSON parser" (code comment) and depend on one field per line and on the indentation.

AD-21 lists the manifest's fields but not their encoding or a version. A change to the Go encoder, for example compact output or a new nested field, still follows the spine and breaks both scripts silently.

**Proposed rule:** the manifest carries `manifest_version`. Its line format is part of the contract. CI runs both scripts against a set the current binary produced.

### F7 (low): Each file migrates on its own, but no rule forbids a migration that depends on another file

**Pair:**
- *Unit A* is an instance.db migration Mi.
- *Unit B* is an org-file migration Mo that assumes Mi has already run, for example by reading a new grant column through `access`.

AD-21 lets a set mix a migrated `instance.db` with unmigrated org files, because snapshots are taken in sequence while serve migrates lazily. It also says older files migrate forward when opened. So a set can have instance at vN+1 and org at vM. Restore accepts it, and Mo runs against an instance state it did not expect.

The set is also only consistent **per file**. Grants in the instance snapshot can name workspaces the later org snapshot doesn't have, or the other way round.

**Proposed rule (AD-21):**
- A migration reads and writes only its own file and never needs another file's schema version.
- A set is consistent per file, not across files.
- Startup and `access` must accept cross-file skew: ignore grants that point to missing containers, and give a workspace with no grant only to Admins.

## Smaller notes (not holes)

- **"Never writes the live files":** a read-only WAL connection still creates or updates `-shm`. Say "never writes live database pages or blobs", so a strict reviewer doesn't reject `VACUUM INTO` on a WAL file.
- **`certs/` holds the autocert private key:** the off-host helpers copy it off the machine. AD-21 should say sets are secret (0700/0600, which the code already does) and that the helpers keep those modes.
- **AD-1's list of writes outside `Dispatch`** correctly leaves backup out. AD-25's "Backup is not a job" is clear.
- **The containers diagram** shows the set outside `data/` correctly.
