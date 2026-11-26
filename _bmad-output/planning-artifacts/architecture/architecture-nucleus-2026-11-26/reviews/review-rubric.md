---
reviews: ARCHITECTURE-SPINE.md (Nucleus v1, altitude: initiative, status: draft)
inputs: ARCHITECTURE-SPINE.md, .memlog.md, prds/prd-nucleus-2026-11-24/prd.md
reviewer: rubric walker
date: 2026-11-26
---

# Rubric Review: Architecture Spine for Nucleus v1

## Verdict

The spine is strong and mostly at the right altitude. It has a real paradigm, enforceable pipeline rules, and good tenancy, document-model and client-data decisions. It is **not ready to bind epics yet**, for four reasons:

- One critical internal contradiction: one `revision` counter versus a separate "content revision".
- The dependency diagram cannot compile as drawn.
- Storage concurrency and durability are undecided, and NFR-12 depends on them.
- The security posture leaves several dimensions silent for a public-facing host.

Most findings are cheap to fix: add a rule, a field or a sentence.

Counts: 1 critical, 8 high, 15 medium, 8 low.

## Rubric Scorecard

| # | Criterion | Result |
|---|---|---|
| 1 | Fixes real divergence points, misses none | Partial. Misses: trash representation, the storage concurrency and durability model, audit-write ownership, bulk/MCP batch semantics, section boundaries, the forbidden-vs-not_found error code, the token-on-/api policy, instance-level live events, and the keymap/command registry. |
| 2 | Rules enforceable and actually prevent the divergence | Mostly. AD-10/AD-12 contradict each other. AD-8's id matching is vague. AD-25 has a loophole. No rule says how the import and lint constraints are mechanically enforced. |
| 3 | Nothing deferred lets units diverge now | Mostly yes. The FTS tokenizer deferral touches the index schema and key search. Open questions from the memlog are missing from the spine entirely. |
| 4 | Capability map complete | Partial. Templates (FR-36), Skills (FR-37/65), comments (FR-48), trash (FR-20/69), the setup token (FR-3), KB enable/disable (FR-14) and custom attributes (FR-49) have no governing AD or point to irrelevant ones. |
| 5 | Every owned dimension decided, deferred or open | Partial. Deployment and environments are decided. Observability (metrics, request correlation), release/CI pipeline, the memory envelope, the SQLite pragma/concurrency model and several security-posture items are silent. There is no Open Questions section. |
| 6 | Decisions not rationale; minimal; valid mermaid; no placeholders; no bloat | Good. Small issues: the undefined `[ADOPTED]` tag, a naming convention its own examples break, ER cardinality errors, and the TypeScript version left conditional. |
| 7 | Internal consistency | Two real contradictions (revision model; pipeline↔module import direction). Further mismatches: the source tree vs the layer table (where ports live; `events`/`jobs` missing), CLI restore vs AD-1, and the root audit frequency vs the PRD. |

## Findings

### Critical

**C1. AD-10 / AD-12 / AD-17 / AD-15: one revision counter cannot support "attributes never conflict with content edits".**
- **Issue:** AD-10 defines one integer `revision` per item, bumped by *every* successful write. AD-12 says issue attribute and metadata writes bump that revision. It also says content writes are checked against "the item's content revision" and that attribute writes "never conflict with content edits".
  - With a single counter, an agent `SetStatus` bumps `revision`. The user's next description autosave then carries a stale `base_revision` and is rejected with `stale_revision`. That is exactly the failure AD-12 claims to prevent, and the UJ-2 scenario.
  - AD-17 compares "a content revision above the editor's base", but AD-15 events carry only one `revision`.
  - The memlog shows the intent ("issue description has its own content revision"), but the distilled spine lost it.
- **Fix:** In AD-10, define two counters per item:
  - `revision`, bumped by every write, used for cache reconciliation and events.
  - `content_revision`, bumped only by content writes (autosave, Save, agent content write, restore).

  Then:
  - AD-10/AD-12: content writes name `base_content_revision` and are checked only against `content_revision`.
  - AD-15: the event shape carries both values (or `content_changed: bool` plus `content_revision`).
  - AD-17: compare against `content_revision`.
  - AD-26: the "attribute racing description" pipeline test asserts that the description write is accepted.

### High

**H1. Dependency diagram / AD-1: pipeline and modules import each other.**
- **Issue:** The diagram says `P --> M` and that "arrows are the only allowed import directions", so pipeline imports the domain modules. AD-1 says handlers are "registered in the module's `init` with the pipeline registry", so the modules import pipeline. In Go that is an import cycle and will not compile.
- **Also:**
  - The pipeline writes the outbox, activity and idempotency rows, but there is no `P --> PORT` arrow.
  - The Non-AI guard (AD-14) needs the nearest tag from `kb`, and the lock guard needs `settings`. The diagram doesn't show how pipeline reaches kb.
  - `events` and `jobs` appear in the source tree but in neither the layer table nor the diagram.
- **Fix:** Redraw the diagram as follows:
  - Domain modules → pipeline (registry types and `Dispatch` interface).
  - Adapters → pipeline.
  - pipeline → access, settings, ports (idempotency, outbox, activity, version store).
  - pipeline → a `guards` port that kb implements (for Non-AI tag resolution).
  - Add `events` (adapter-side SSE fan-out reading the outbox port) and `jobs` (imports pipeline).

  State that `main` blank-imports the modules to trigger registration. Add an arch test (depguard or `go list` deps check) that fails on any edge not in the diagram.

**H2. AD-2 / AD-3 / NFR-12: SQLite concurrency and durability model undecided.**
- **Issue:** NFR-12 ("a confirmed write survives a crash or power loss") depends on `synchronous=FULL` in WAL mode, because `NORMAL` can lose the last commits on power loss. Nothing decides:
  - the pragmas (journal_mode, synchronous, busy_timeout, foreign_keys);
  - the writer model (one writer connection per file vs pooled connections);
  - how `Dispatch` serializes writes per file;
  - the reader pool size.

  Stories building `store/sqlite`, `backup` and `jobs` will each pick differently, and modernc's defaults are not right for this.
- **Also lost:** The memlog's "org files opened lazily, closed when idle, per-file page-cache cap" never made it into the spine, and it is the main lever on the 1 GB envelope.
- **Fix:** Add AD-27, "Storage connection model":
  - Every file uses WAL with `synchronous=FULL`, `foreign_keys=ON` and `busy_timeout=<n>`.
  - Exactly one write connection per file; `Dispatch` uses `BEGIN IMMEDIATE` on it.
  - A small read pool per open file.
  - Org files open lazily and close after an idle timeout.
  - `cache_size` is capped per file; `GOMEMLIMIT` is set from config.

  Record the FTS5 assumption ("verify FTS5 in the modernc build in the first spike") as an open question.

**H3. Missing AD: trash representation and exclusion.**
- **Issue:** Trash is touched by FR-20, FR-21, FR-38, FR-62, FR-64, FR-69, AD-3, AD-4 ("grants on trashed resources ignored") and AD-20, but no AD fixes how trash works:
  - soft-delete column vs trash table;
  - the "subtree as one unit" grouping;
  - how every query excludes trashed items (tree, search/FTS rows, Today, backlinks, activity, rows endpoint, SSE);
  - restore-to-Home when the parent is gone;
  - what permanent delete removes (versions, links, FTS rows, attachments).

  The `kb`, `issues`, `search` and `org` epics will each implement it differently. The capability map row 4.10 lists no trash owner.
- **Fix:** Add an AD, "Trash is a state, filtered in one place":
  - Each trashable row carries `trashed_at` and `trash_unit_id`. Trashing a container stamps its whole subtree with one unit id in one command.
  - All queries go through a shared `live()` predicate or view in `store/sqlite`.
  - FTS and link rows are deleted on trash and re-derived on restore (or filtered by the same predicate).
  - Restore re-parents to Home when the parent is missing.
  - Permanent delete removes the unit, its versions, links and FTS rows, and leaves attachments to the GC.

  Add `history`/`org` as owners in the map.

**H4. AD-18: error code set has no code for "visible but not allowed".**
- **Issue:** AD-4 maps every inaccessible item to `not_found`, which is right for existence leaks. But some cases need a code for an item the actor *can* see:
  - a Read-only user writing to an item they can see;
  - a grantor granting a higher role (FR-10: "refused");
  - an admin acting outside their scope on a visible resource;
  - MCP trying permanent delete on an item it can see.

  `not_found` there would be a lie the UI can't explain, and `validation` is wrong. Stories will invent `forbidden` ad hoc.
- **Fix:** Add `forbidden` to the shared code set. Define it in AD-4: `not_found` when the actor cannot read the target; `forbidden` when the actor can read it but lacks the action. Also say which code domain-constraint failures use (cycle, duplicate name, deleting a status still in use, deleting the last done status): `validation` or a new `conflict`. Pick one.

**H5. AD-1 / AD-2 / FR-71: no owner for audit writes.**
- **Issue:** The pipeline step list has activity but no audit step. FR-71 security events come from different paths:
  - grant and revoke, token create and revoke, and user deactivate are commands on instance.db;
  - permanent delete is cross-file;
  - root access comes from reads (AD-5);
  - sign-in and failed sign-in have no actor and arguably aren't commands.

  Each story will write audit rows its own way, or forget to.
- **Fix:**
  - Add `Audit()` to the command metadata in AD-1. `Dispatch` appends the audit row in the same tx when the target is instance.db; for org-file targets it uses the AD-2 cross-file step.
  - Declare sign-in, sign-out and failed sign-in as anonymous-actor commands on instance.db that go through `Dispatch`, with the rate limiter as a pre-step.
  - AD-5's read-path audit is the one sanctioned write outside `Dispatch`. Say so explicitly in AD-1.

**H6. Security posture: several dimensions silent (criterion 5).**
- **Issue:** For a host on the public internet with HTTPS, the spine decides hashing, cookies, CSRF presence, the bearer-only rule and the sign-in rate limit. It is silent on:
  - session lifetime and idle timeout, and rotation on sign-in or password change;
  - the CSRF mechanism (double-submit vs synchronizer);
  - Content-Security-Policy, HSTS and other security headers;
  - MCP Origin-header validation (the MCP streamable-HTTP spec requires it against DNS rebinding);
  - attachment serving: `Content-Disposition: attachment`, `X-Content-Type-Options: nosniff`, and SVG/HTML uploads executing script from the app origin;
  - video embeds versus CSP `frame-src`;
  - token format and entropy;
  - the password policy;
  - the setup-token lifetime and storage (FR-3);
  - whether access tokens work on `/api/v1` or only `/mcp`.
- **Fix:** Add AD-28, "HTTP security envelope":
  - Sessions: 30-day sliding window with a 14-day idle timeout (or whatever you choose); a fresh session id on sign-in; all sessions revoked on password change.
  - CSRF: synchronizer token on `/api/v1/cmd/*`.
  - CSP: `default-src 'self'`, with `frame-src` limited to the allowlisted video hosts.
  - HSTS when serving TLS.
  - `/mcp`: validate `Origin` when it is present.
  - Attachments: served with `nosniff` and `Content-Disposition: attachment`, except for an allowlist of raster image types. SVG is served only as an attachment.
  - Access tokens: 256-bit random, prefixed `nuc_`, accepted only on `/mcp`. `/api/v1` is session-only, which also makes "web UI session adapter" in AD-14 well-defined.
  - Setup token: in memory only, valid until root is set.
  - Password: minimum length 12.

**H7. Missing Open Questions section: memlog questions and PRD deltas dropped (criteria 5, 7).**
- **Issue:** The memlog records two `(question)` entries that the spine never surfaces:
  - "FR-60 relaxed for issue attribute writes";
  - "Glossary Instance 'one binary, one database' → one instance db + one per org".

  The spine also silently weakens FR-12: the PRD says "every time root opens a resource ... an entry is written", while AD-5 says "the first time in a session". That is a distill-time fill marked `(assumption)` in the memlog. Downstream story writers who read the PRD will build against FR-60 and FR-12 as written, and the conflict will show up in review or QA.
- **Fix:** Add an `## Open Questions` section listing:
  1. The FR-60 delta for attribute writes.
  2. The Glossary "Instance" delta.
  3. The FR-12 audit frequency (once per session per org vs every open).
  4. The FTS5 availability spike.

  Each should name its owner (PM or architect) and say "blocks: none" or which epic it blocks. Alternatively, update the PRD now and remove the deltas.

**H8. FR-59 / FR-58 / AD-1 / AD-13: bulk and multi-item MCP calls undefined.**
- **Issue:** FR-59 has agents create "many issues in one call", and FR-58 has agents "read a whole folder in one call". AD-1 is one command → one target → one tx, and AD-13 is one `command_id` per command. Nothing says:
  - whether a bulk create is one command (atomic, one file, so possible) or N commands (partial success);
  - how per-item `command_id`s and keys come back;
  - per-call size limits.

  MCP stories and issue stories will diverge.
- **Fix:** Add to AD-18:
  - Bulk tools submit N independent commands, each with its own `command_id` derived from the call's id plus index.
  - The result is a per-item array of `{ok, key, error}`.
  - Calls are capped at 100 items. Folder reads are capped at a byte budget and return a continuation cursor.

  Alternatively, declare `issues.CreateIssues` a single atomic command. Pick one.

### Medium

**M1. AD-8 / AD-24 / FR-34 / FR-61: section extent and section-link targets undefined.**
- **Issue:** AD-8 says "sections are the heading blocks of the tree" but not where a section ends. Nor does it say what happens with duplicate heading text, or how MCP names a section (heading text vs block id). AD-24 derives "link rows to page sections" without saying whether a section link targets the heading's block id or its text. If it targets text, renaming the heading breaks the link, which contradicts FR-34 ("renaming ... does not break links").
- **Fix:** In AD-8, add:
  - A section is a heading block plus every following block up to the next heading of the same or higher level.
  - MCP addresses a section by heading block id, or by heading text when that text is unique, and otherwise returns `validation` listing the candidates.
  - Section links store the heading block id.

**M2. AD-8: block-id preservation heuristic is vague.**
- **Issue:** "matches by position and content" doesn't say whether both must match, either can, or by what similarity threshold. Block ids anchor section links and future CRDT, so the heuristic matters. It has a single implementer, but nothing pins it down for review.
- **Fix:** Give the algorithm in one line, for example: "LCS diff over (type, normalized text) sequences; matched blocks keep their ids; modified-in-place blocks at the same index with the same type keep their id." Require id-preservation golden cases in `testdata/corpus` (AD-26).

**M3. AD-17 / AD-11 / AD-10: `KeepAsVersion` semantics incomplete.**
- **Issue:** `KeepAsVersion` writes a version of content that was never the current state. Several things are unspecified:
  - whether it bumps `revision` (AD-10's list of revision-bumping writes doesn't include it);
  - whether it is checked for staleness (it must not be);
  - how it appears in history and activity.
- **Fix:** In AD-11, add: "`KeepAsVersion` stores a version labelled as the user's unsaved edits. It is never stale-checked, does not change current content, does not bump `revision` or `content_revision`, and writes no activity row."

**M4. AD-15 / AD-4: SSE streams outlive revocation.**
- **Issue:** AD-4 computes the Actor per request with no cache. An SSE stream is one long request, so a user whose grant is revoked keeps receiving invalidations (ids, changed fields, container ids) until reconnect. That contradicts FR-10's "takes effect on the next request".
- **Fix:** In AD-15, add: "Streams are closed server-side when the user's grants, deactivation state or session change; the client reconnects with a fresh Actor." Alternatively: "the stream's Actor is rebuilt at most every N seconds."

**M5. AD-15: no live events for instance.db changes.**
- **Issue:** The outbox exists only in org files. Some changes go to instance.db: grants (UJ-3), instance-level settings and themes, user deactivation, and the org registry (a new org appearing in the switcher). These produce no events, so how those changes reach open tabs is undecided against NFR-7.
- **Fix:** Either add an instance.db outbox delivered on every stream, or declare "instance-level changes are seen on next navigation or reload; NFR-7 covers org content only" and note it as a PRD delta.

**M6. AD-1 vs CLI `restore`.**
- **Issue:** AD-1 says CLI writes go through `Dispatch`. Restore replaces whole files and cannot go through a one-file transaction. It is also undecided whether `restore` requires `serve` to be stopped, and how it locks.
- **Fix:** In AD-21, add: "`restore` and migrations are the only writes outside `Dispatch`. `restore` refuses to run while a server holds the data-dir lock file (`data/.lock`); `serve` takes that lock." Amend AD-1 to reference these exceptions.

**M7. AD-20 / AD-21 / AD-25: GC can race backup and trash-org.**
- **Issue:** A backup snapshots the DBs, then copies attachment files. If attachment GC runs between those two steps, it deletes a file the snapshot references. Separately, trashing an org moves `orgs/<id>.db` but AD-3 doesn't say what happens to `orgs/<id>/files/`. Upload is also a two-store write (blob, then metadata row), with orphan blobs possible.
- **Fix:**
  - In AD-25: "The scheduler runs jobs one at a time; GC never overlaps a backup."
  - In AD-20: "Upload writes the blob first, then the metadata row; GC deletes unreferenced blobs older than 24 h."
  - In AD-3: "Trashing an org moves its db file and its files directory together."

**M8. AD-14 / AD-18: "web UI session adapter" and "actor kind" not well defined.**
- **Issue:** The guards key on actor kind and adapter. It is never stated whether a bearer token on `/api/v1` is an agent, or whether tokens are accepted there at all. If tokens work on `/api/v1`, an agent could call tag or permanent-delete commands over HTTP.
- **Fix:** This is covered by H6: tokens on `/mcp` only. Also state in AD-14: "actor kind = `agent` iff authenticated by access token; `user` iff by session cookie."

**M9. Observability is only logging (criterion 5).**
- **Issue:** The spine decides slog JSON, `/healthz` and backup state shown to root. It doesn't decide:
  - request or command correlation ids;
  - which fields every log line carries (command name, actor id, org id, duration, outcome);
  - whether metrics exist (even "none in v1");
  - slow-query or slow-command logging against NFR-4/5;
  - panic recovery in handlers and jobs.
- **Fix:** Add to the Logging convention:
  - Every request gets a `request_id`.
  - `Dispatch` logs one line per command (`cmd`, `actor_id`, `org_id`, `target_id`, `outcome`, `duration_ms`).
  - Queries slower than 100 ms log at warn.
  - Adapters and the scheduler recover panics and log them with a stack trace.
  - No metrics endpoint in v1 (deferred).

**M10. Release, build and CI pipeline silent.**
- **Issue:** AD-26 assumes CI ("CI runs upgrade then rollback ... from the previous release"), and AD-21's manifest records a binary version. None of the following is decided:
  - the CI provider;
  - how releases are cut and versioned (semver, tags);
  - where release artifacts live (the rollback test needs the previous release);
  - build orchestration: the `web/` build must run before `go build` because of `go:embed`.
- **Fix:** Add a "Build and release" row to the Structural Seed:
  - CI provider (for example GitHub Actions).
  - A `make build` that runs the Vite build into `internal/adapter/http/dist`, then `go build` with `-ldflags` version stamping from the git tag.
  - Semver tags; release artifacts published per build target.
  - The rollback test pulls the previous tagged release.

**M11. AD-6 / AD-22 / AD-3: user-level settings have no home.**
- **Issue:** AD-22 uses a "user-level setting" (time zone), and FR-76/FR-77 add appearance and safe mode. The cascade in AD-6 is instance → project only, and AD-3's instance.db list has no user preferences.
- **Fix:** In AD-3, list "user preferences" in instance.db. In AD-6, add: "User preferences (time zone, appearance, safe mode) are not part of the cascade; read via `settings.UserPref(user, key)`; safe mode overrides the resolved theme at render."

**M12. Capability map gaps (criterion 4).**
- **Issue:** Several rows have no owner or no governing AD:
  - FR-36 (page templates);
  - FR-37/FR-65 (Skills folder): identified by name? one per KB? exposed as MCP *prompts* or *tools*? This is a real divergence point;
  - FR-48 (comments: versioned? editable? does agent commenting create an issue version?);
  - FR-3 (setup token);
  - FR-14 (KB disabled: hidden from queries, search, MCP?);
  - FR-49 (custom attributes: where values live; AD-12's attribute list omits them);
  - FR-30 (Mermaid: round-trippable as a fenced `mermaid` code block?).

  Row 4.1 cites AD-21, which is irrelevant to install.
- **Fix:** Add the map rows and short rules:
  - Skills: "the folder named `Skills` directly under Home; exposed as MCP prompts via `prompts/list`, plus a `kb_list_skills` tool for clients without prompt support."
  - Templates: "`is_template` page metadata (an AD-12 field)."
  - Comments: "append-only `issues.AddComment`, no version, activity row."
  - Disabled KB: "returns `not_found` from every KB query and MCP tool."
  - Custom attributes: "values stored on the issue as field-level attributes (AD-12)."
  - Mermaid: "a round-trippable fenced block."

**M13. Web conventions: keymap and command registry missing.**
- **Issue:** FR-54 (Cmd-K runs commands), FR-55 (list all shortcuts with `?`), FR-41 (single-key shortcuts) and FR-40 (J/K) are spread across feature folders. Without one registry, features will bind keys independently and collide, and `?` cannot list them.
- **Fix:** Add a Conventions row: "Shortcuts and palette commands are registered in one registry (`web/src/ui/commands`) with scope (global, list, issue, editor); no component binds keydown for app shortcuts directly; `?` and Cmd-K render from the registry."

**M14. No mechanical enforcement for the import and lint rules (criterion 2).**
- **Issue:** Several rules are enforceable in principle but nothing says how:
  - "adapters: no SQL";
  - "doc imports no domain module";
  - "components never call `fetch` directly";
  - "no literal colors";
  - "No other code reads setting rows".

  Agent-written code will drift unless CI enforces them.
- **Fix:** Extend AD-26 with an architecture-conformance step:
  - depguard / `go list -deps` rules matching the diagram;
  - a test that `database/sql` is imported only under `store/sqlite`;
  - ESLint `no-restricted-globals: fetch` outside `web/src/data`;
  - stylelint `color-no-hex` / `declaration-property-value-disallowed-list` outside the token files.

**M15. AD-13: idempotency record lifecycle unspecified.**
- **Issue:** Several questions are open:
  - how long `command_id` results are kept, which matters because IndexedDB may replay a command after a long tab sleep;
  - what happens when a replayed `command_id` arrives with a different payload;
  - what a create with an existing entity id but a new `command_id` does (FR-39 says one issue).
- **Fix:** In AD-13, add:
  - Results are kept 7 days and pruned by a job.
  - A replay with a different payload hash returns `validation`.
  - A create whose entity id already exists returns the existing entity's result.

  Put the retention number under Deferred as tuning.

### Low

**L1. Conventions/Naming contradict their own examples.** "Go packages are singular lowercase nouns", but the listed packages include `issues`, `links`, `settings` and `jobs`. **Fix:** say "short lowercase nouns, as named in the source tree", or rename the packages.

**L2. `[ADOPTED]` tag undefined.** AD-3, AD-5, AD-7, AD-8 and AD-12 carry `[ADOPTED]` with no legend. It looks like a template or workflow marker. **Fix:** remove it, or define it in one line (for example "user-confirmed in session").

**L3. ER diagram cardinalities wrong or incomplete.** `LINK }o--|| PAGE` and `LINK }o--|| ISSUE` say every link has exactly one page and exactly one issue, which is false for page↔page and issue↔issue links. Attachments are drawn only on PAGE, but FR-27 also allows issues. **Fix:** model `LINK }o--o| PAGE : from/to` and `LINK }o--o| ISSUE : from/to` (or a polymorphic `ITEM`), and add `ISSUE }o--o{ ATTACHMENT`. The mermaid syntax of all three diagrams looks valid on inspection (no renderer available here).

**L4. "Session" means two things.** `origin_session` and "this tab's session id" (AD-15, AD-17) are per-tab ids, while "session" in AD-18/AD-19 is the server-side login session. **Fix:** rename the per-tab one to `tab_id` / `origin_tab`.

**L5. AD-25 loophole.** "go through `Dispatch` or a `store` port" lets any job bypass the pipeline. **Fix:** list the jobs allowed to use a port directly (version prune, outbox prune, idempotency prune, attachment GC, backup); everything else goes through `Dispatch`.

**L6. AD-20 upload limit enforcement ambiguous.** "checked ... before upload" reads as client-only. **Fix:** "the client checks before upload; the server enforces the same limit while streaming and aborts with `validation`."

**L7. PWA and browser persistence not stated.** The memlog's "IndexedDB command outbox is the only browser persistence" didn't reach the spine, and the service-worker caching scope is undecided. A cached `/api` response could survive sign-out. **Fix:** in AD-16, add: "the service worker precaches the static shell only and never caches `/api`, `/events`, `/mcp` or `/files`; sign-out clears the IndexedDB outbox and query cache."

**L8. Deferred: FTS tokenizer is not purely tuning; small seed omissions.** The tokenizer choice (unicode61 vs trigram) changes the FTS schema and whether type-ahead prefix and substring matching or `PROJ-123` search work server-side. Changing it later is a per-file migration, which is acceptable but should be named. Separately, the Stack's TypeScript version is conditional ("7.0.2 or latest 6.x"), and the Prod environment row omits macOS (launchd/foreground), which the memlog decided. **Fix:** in Deferred, say "tokenizer change = index rebuild migration; key lookup uses an exact-match column, not FTS." Pin TypeScript at scaffold and update the Stack. Add the macOS row to Environments.

## What is good (keep)

- AD-1 and AD-2 together give a real, testable chokepoint. The cross-file operation list is closed ("a new cross-file operation needs a new AD").
- Per-org files (AD-3) make cross-org leaks structurally impossible, and AD-26's foreign-org matrix case backs that up.
- AD-7, AD-8 and AD-9 (block tree, one Go converter, a projection declared per block type, a corpus test that fails on an unregistered block) protect FR-29 as the editor grows.
- AD-15 (events are invalidations only, filtered by `actor.Accessible`) closes the second permission path.
- AD-21 (backup manifest, no downgrades, CI rollback test) is concrete and complete for v1.
- The Deferred table is disciplined: almost every item names why it can't cause divergence now.
