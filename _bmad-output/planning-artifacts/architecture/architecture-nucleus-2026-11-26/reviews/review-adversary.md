---
review: adversary
target: ARCHITECTURE-SPINE.md (AD-1..AD-26), Nucleus v1
date: 2026-11-26
lens: pairs of units, built independently and each obeying every AD, that still build incompatibly
inputs: ARCHITECTURE-SPINE.md, .memlog.md, prd-nucleus-2026-11-24/prd.md
---

# Adversarial Review: Architecture Spine, Nucleus v1

## Verdict

The pipeline spine (AD-1, AD-2, AD-3) is strong. Ownership below it is underspecified. Trash, links, multi-item commands, instance-file commands, revision counters and access-change propagation each have no single owner or rule. Two agents that follow the ADs exactly will build incompatible units in all of these areas. Four holes are Critical: a data leak, a lost-edit path, a contradiction between ADs, and an unowned entity. They must be closed before epics are cut.

Severity scale:
- **Critical:** a leak, data loss, or a direct contradiction between ADs.
- **High:** guaranteed rework between epics.
- **Medium:** divergent behavior that a user can see.
- **Low:** a nit.

## Summary

| # | Sev | Hole | Fix |
|---|---|---|---|
| AH-1 | Critical | Access changes and other instance.db writes emit no events. SSE streams and the client title index keep revoked data. | New AD-27 (instance event bus) + tighten AD-15, AD-24 |
| AH-2 | Critical | One `revision` counter contradicts AD-12 and AD-17, so an attribute change makes a description autosave stale | Tighten AD-10 (two counters) |
| AH-3 | Critical | Trash has no owner, no data model and no subtree rule (history, org and kb each claim it) | New AD-28 (trash units) |
| AH-4 | Critical | Reverting an agent write cannot recover pre-agent content that was only autosaved | Tighten AD-11 (pre-write snapshot) |
| AH-5 | High | The link table has three would-be owners. Re-deriving content links erases explicit and typed links. | New AD-29 (links ownership) |
| AH-6 | High | `Target()` is singular, so commands that touch many items have no rule for revisions, events, activity or versions | Tighten AD-1 (`Affects()`) + MCP bulk rule |
| AH-7 | High | Commands that write instance.db have no defined pipeline (no activity, outbox, revision or version there) | Tighten AD-1, AD-2 (`File()` + per-file step table) |
| AH-8 | High | Some reads have side effects (root audit, token last-used) but bypass Dispatch, and `access` would have to import `audit` | New AD-30 (read side-effect sink) |
| AH-9 | High | Two queued writes to one item with the same base revision: the client's own second autosave is rejected and triggers a false changed notice | Tighten AD-16, AD-17 (per-item serial queue, rebasing) |
| AH-10 | High | The Non-AI guard checks only the target, so an agent can trash or move a Non-AI page by acting on its parent folder | Tighten AD-14 (subtree check) |
| AH-11 | High | Restoring a version that includes attributes can bypass AD-12 domain constraints (deleted status, a parent cycle, a non-member assignee) | Tighten AD-11, AD-12 (restore decomposition) |
| AH-12 | High | KB as a grantable resource: the ancestor chain is undefined, and so is whether a KB-only grantee can see the workspace | Tighten AD-4 (resource graph, `visible` vs `role`) |
| AH-13 | Medium | `KeepAsVersion` is a "write" (bump, event) or a "version" (no bump), so it either ping-pongs or overwrites | Tighten AD-11 (version-only command) |
| AH-14 | Medium | Section edits by heading: duplicate headings, section extent and the addressing key are undefined | New AD-31 (section addressing) |
| AH-15 | Medium | Issue keys on a move between projects, prefix renames, and links that store keys as text | Tighten AD-13 (key is display; moves out of v1) |
| AH-16 | Medium | Activity vs versions vs outbox: autosave spam, links from activity entries to pruned versions, comments | New AD-32 (activity record) |
| AH-17 | Medium | Solo-mode assignee default is applied by the client or the handler, with explicit null vs omitted | Tighten AD-6 (setting scope) + create-defaults rule |
| AH-18 | Medium | Copying status and type templates into a new project: org writes issues' tables, or issues reads setting rows | Tighten AD-6 + seed port rule |
| AH-19 | Medium | Page name vs leading H1, and issue title, classed as neither content nor attribute. FTS refreshes only on content writes. | Tighten AD-12, AD-24 |
| AH-20 | Medium | Events about moves and trash are filtered by the item's new location, so old viewers keep ghost rows | Tighten AD-15 |
| AH-21 | Low | User-level settings (time zone, appearance) have no level in the AD-6 cascade | Tighten AD-6 |
| AH-22 | Low | A replayed `command_id` with a different payload | Tighten AD-13 |

---

## AH-1 — Access changes produce no events; revoked data stays on the client (Critical)

**Unit A: Grants epic (`access`).** Per AD-3, `RevokeRole` writes `instance.db`. Per AD-15, outboxes exist only in org files, so the command appends no event. Per AD-4, the next request recomputes `Actor`. Every AD is obeyed.

**Unit B: SSE and Cmd-K epic (`events`, `web/src/data`).** The stream builds `Actor` at connect time, because AD-4 says "at the start of each request" and an SSE stream is one request. It filters events with that actor for the life of the connection. Per AD-24, the client holds a title-and-key index of "accessible items", "kept fresh by events". Every AD is obeyed.

**Divergence:** after a revocation, the open stream keeps sending invalidations for the revoked project. The client keeps every title and key in memory, and in IndexedDB if Unit B persists the index. Cmd-K still shows revoked items, which breaks FR-10 ("takes effect on the user's next request"). The reverse also fails: a new grant never reaches an open tab. The same gap affects every instance.db write that changes what a client sees: instance settings (theme, locks), the `root_access` toggle, user deactivation, token revocation for a live MCP stream, and org rename in the registry.

**Fix: new AD-27 (instance event bus):**
> Instance-file commands append to an `instance_outbox` table in `instance.db` in the same transaction. After commit, the event hub delivers `access_changed{user_ids}` and `instance_setting_changed{keys}` to the affected streams in every org. An SSE stream rebuilds its `Actor` on every `access_changed` for its user, and on a timer of at most 60 s, and re-filters every subsequent event with it. A stream whose user has lost all access to its org, or is deactivated, is closed with a final `resync`. A stream whose token or session was revoked is closed outright, with no resync. On `access_changed` the client discards and refetches the title index, all list keys and all open rows. The title index is held in memory only and never persisted.

Tighten AD-24: "The client index is built from a query, never persisted, and dropped on `access_changed`."

## AH-2 — One revision counter contradicts AD-12 and AD-17 (Critical)

**Unit A: Issues epic.** Per AD-10, "each item carries an integer `revision` that every successful write bumps." `SetStatus` bumps the item to revision 6. It obeys AD-12, which says attribute writes "still bump the revision."

**Unit B: Editor and description epic.** A description autosave is sent with `base_revision=5`. Per AD-10, "a mismatch is rejected with `stale_revision`." The server compares 5 with 6 and rejects it.

**Divergence:** AD-12 promises that attributes "never conflict with content edits", but AD-10 makes them conflict. AD-12 and AD-17 also refer to a "content revision" that AD-10 never defines. The AD-15 event carries only `revision`, so the client cannot apply AD-17 ("content revision above the editor's base"). One agent builds a single counter and the other builds two. The pipeline test "attribute change racing a description edit" (AD-26) passes or fails depending on which agent wrote it.

**Fix: rewrite AD-10:**
> Each item carries `revision` (bumped by every successful write; used only for cache freshness and ordering) and `content_revision` (bumped only by writes that change the block tree: autosave, Save, agent content write, section edit, restore of content). Content writes name `base_content_revision` and are rejected with `stale_revision` on mismatch. Field-level writes (AD-12) name `base_revision` for the record only. Events carry both counters. AD-17 compares `content_revision`.

## AH-3 — Trash has no owner and no model (Critical)

**Unit A: KB epic.** `kb.TrashPage` and `kb.TrashFolder` set `trashed_at` on the page row, or on the folder row only, and rely on queries to hide descendants. This is allowed: the capability map puts 4.5 in `kb`, and AD-1 runs the command through Dispatch.

**Unit B: History and Safety epic (4.10 → `history`).** It builds a `trash_item` table with one row per trashed unit. The workspace trash screen (FR-69) lists those rows, and `history.Restore(trash_item_id)` restores them.

**Unit C: Hierarchy epic (4.3 → `org`, `history`).** It trashes projects and workspaces with yet another flag.

**Divergence:**
- A page trashed by Unit A never appears in Unit B's trash list.
- A page inside a trashed folder is it "trashed" for AD-4 ("grants on trashed resources are ignored"), for search, for Today and for backlinks (FR-69)? Each epic answers differently.
- Trashing a page and then its folder creates nested units. Restoring the folder resurrects or orphans the page.
- An issue inside a trashed project still shows on Today unless every query knows the ancestor rule.
- Restore when the original folder is gone goes to Home (FR-69), but nothing defines the rule for projects.
- Comments (agents can trash comments) have no home at all.
- AD-3 says "workspace and org trash" live in the org file, but names no owner.

**Fix: new AD-28 (trash units):**
> `history` owns trash. Trashing creates one `trash_unit` row (id, root kind, root id, original parent, actor label, time) and sets `trash_unit_id` on the root and on every descendant row, in the same Dispatch transaction (AD-24 style). An item is trashed if and only if `trash_unit_id IS NOT NULL`. `store` exposes one `NotTrashed` predicate, and every list, search, Today, tree, backlink, title-index and `access` ancestor walk uses it. Items already in a unit when their ancestor is trashed keep their own unit. Restoring the ancestor does not restore them, and restoring them first is refused while their ancestor is trashed. Restore and permanent delete take the `trash_unit` id. A restore re-parents to the original parent or, if that is gone, to Home (pages and folders) or refuses with `validation` (projects). Trash and restore bump `revision` on the root and emit events for the root and its container. Comments are trashed as single-item units. Deleting an organization follows AD-2's cross-file sequence. Its unit lives in `instance.db`.

## AH-4 — Reverting an agent write loses autosaved user work (Critical)

**Unit A: History epic.** Per AD-11, a version is created "on any write whose actor is an agent", and the snapshot is the post-write state, which is the natural reading of "snapshot of the item."

**Unit B: Activity feed revert (FR-63, FR-70).** "Revert" restores the version before the agent's version.

**Divergence:** a user types for an hour. Autosave bumps the revision, but AD-11 creates no version. Then an agent rewrites the page. The only version before the agent's is the user's last Save, possibly pruned, possibly days old. "Revert the agent write" discards the hour of work. FR-63 ("revert any agent write in one action") is not met, and FR-66 ("nothing is lost") is broken.

**Fix: tighten AD-11:**
> Before an agent write (or a restore) changes an item whose current `content_revision` or attributes have no version, the pipeline first writes a `pre_write` version of the current state, attributed to the item's last writer. Each version row records `kind` (`save`, `agent`, `pre_write`, `kept_unsaved`, `restore`) and the `revision`/`content_revision` it captures. "Revert this agent write" means: restore the version whose revision equals the agent write's base.

## AH-5 — Link rows have three owners (High)

**Unit A: KB epic.** Per AD-24, "the owning module derives … link rows" on every content write. To stay exact, it deletes every link row with `source=page` and re-inserts the links found in the tree.

**Unit B: Issues epic (FR-43 typed links).** `issues.LinkIssues` inserts `(from, to, type)` rows into the same table, because the ER diagram has one `LINK` entity. It stores both directions so each end reads its own row.

**Unit C: Links epic (`links` in the module list).** It owns a `link` table and exposes `links.Create`. MCP `kb_link` ("link pages to pages and issues", FR-58) calls this, and so creates an explicit page→issue link with no content change.

**Divergence:**
- Unit A's next autosave of the page deletes Unit C's explicit link.
- Units B and C disagree on one row vs two per typed link, so each draws the inverse differently.
- Unit A writing the table that `links` owns violates "never through another module's tables", but AD-24 tells it to.
- A typed link has two ends, but AD-1's single `Target()` bumps and notifies only one, so the other end's open view never learns about it.
- Section links: FR-34 ("rename does not break links") needs block ids, but AD-24 does not say whether links store the heading text or the heading block's id.

**Fix: new AD-29 (links ownership):**
> `links` owns the single `link` table. Each row has `origin` = `content` (derived, keyed by source item and block id) or `explicit` (created by a command). Content-owning modules call `links.ReplaceDerived(tx, source, set)` inside the Dispatch transaction, and it touches only `origin=content` rows of that source. Explicit links exist only for issue→issue (typed) and issue→page. A page's outgoing links are always content-derived, so the MCP page-link tool is a content write that inserts a reference block. A typed link is stored once, in canonical direction (`blocks`, `duplicates`; `relates` ordered by lower id), and the inverse label is computed on read. Targets are `(item_id, block_id?)`, never text. An explicit link command declares both ends in `Affects()` (AH-6). Links to trashed items are hidden by the `NotTrashed` predicate and come back on restore.

## AH-6 — Commands that touch many items (High)

**Unit A: Issues epic.** `DeleteLabel` (FR-45: "removes it from every issue that carries it") targets the label. Its handler deletes the join rows. AD-1's revision bump, version, activity row and outbox event all key on `Target()`, so the pipeline bumps and announces only the label.

**Unit B: Client (AD-16).** It refetches issue rows only on issue events whose `changed_fields` include `labels`.

**Divergence:** board cards keep showing the deleted label until a reload. The same pattern appears in:
- `MoveFolder` and `TrashFolder` (descendants' paths and trash state change)
- status reassignment before a status is deleted (FR-44)
- typed links (two ends)
- MCP bulk create (FR-59: "many in one call")

For bulk create, one agent builds one command with N creates in one transaction. Another builds N commands. They disagree on idempotency (one `command_id` or N), on partial failure, and on how the sub-issues in a batch reference parents that are not yet created.

**Fix: tighten AD-1:**
> A command declares `Target()` (authorization and transaction file) and `Affects(tx)`, the full set of items whose stored row it changes, computed by the handler. The pipeline bumps `revision` and emits one outbox event per affected item. It writes one activity row per command, listing the affected count and ids. It creates versions only for items whose own content or attributes changed under AD-11 policy. A folder move or trash changes no descendant row except `trash_unit_id`, so descendants get events but no versions.
>
> MCP bulk tools expand into N independent commands, with `command_id` = UUIDv5(request command_id, index). They run in order, each in its own transaction, and all items must be in one org file (otherwise `validation`). Items may reference earlier items in the batch by their client-generated ids. The response reports a per-item result, and a failure does not roll back earlier items.

## AH-7 — Instance-file commands have no pipeline definition (High)

**Unit A: Grants epic.** `GrantRole{resource: projectX}`. AD-2 says the transaction opens on "the single file that owns the command's target." The target is project X, so the transaction opens in the org file. The handler then needs to write `instance.db` grants, which violates AD-2, or it leaves the grant unwritten.

**Unit B: Users epic.** `CreateUser` (FR-8, which project admins may run) has no org target. It opens `instance.db` and tries to write the AD-1 activity row, revision bump and outbox event, none of which exist there.

**Divergence:** each instance command gets a different subset of AD-1's steps. It is unclear where idempotency is stored and which file `access.Can` reads for the ancestors when the target lives in another file.

**Fix: tighten AD-1/AD-2:**
> Each command declares `File()` = `instance` or `org(id)`, separate from its authorization `Target()`. Grants, users, tokens, the create-org permission, instance settings and the registry are `instance` commands. The pipeline step table per file kind:
> - **org:** all AD-1 steps.
> - **instance:** idempotency (in instance.db) → `access.Can` (which may read org files) → guards → handler → audit row where FR-71 lists the event → `instance_outbox` (AD-27) → commit. There are no revisions, versions or activity.

## AH-8 — Read paths with side effects (High)

**Unit A: Access epic.** AD-5 says "`access` triggers one audit append." `access.Accessible` is called from queries, so `access` opens `instance.db` and writes the audit row from inside a read. That forces `access` (a leaf) to import `audit` (a domain module), which the import arrows forbid. It also turns a GET into a write.

**Unit B: MCP epic.** The token's last-used time (FR-56) is updated on every request through a synchronous `instance.db` write. On a 1 GB host with active agents, this serializes every MCP read behind the instance writer.

**Divergence:** each unit invents its own write path for the same kind of side effect. Dedupe keys also differ. AD-5 says "once per session", but bearer-token MCP has no session, so one unit audits every call and another never audits. AD-2 lists both as "cross-file", although each writes only `instance.db`.

**Fix: new AD-30 (read side-effect sink):**
> Side effects of reads go through one `sideeffect.Record(event)` port, injected into `access` and the adapters, and never through Dispatch. One background writer drains it into `instance.db` and coalesces:
> - **Root-access audit:** at most one per (root session or token id, org id, UTC day), written before the read returns its first response, so the audit cannot be skipped by a crash.
> - **Token last-used:** at most once per minute per token, best effort.
> - **Session last-seen:** same as token last-used.
>
> These are the only writes allowed outside Dispatch. Remove "root access audit" and "token last-used" from AD-2's cross-file list.

## AH-9 — Two queued writes with the same base revision (High)

**Unit A: Command queue (AD-16).** Commands go out as they are created, several in flight at once, each carrying the base the editor knew at creation.

**Unit B: Editor.** Two autosaves 800 ms apart both carry `base_content_revision=5` because the first has not been acknowledged.

**Divergence:**
- The server accepts #1 (revision 6) and rejects #2 as stale.
- AD-17 routes that rejection to the changed notice. The tab sees a "changed by someone else" notice caused by its own write, then sends `KeepAsVersion` of its own content.
- A replay from IndexedDB after the tab is reopened hits the same problem against any newer revision, and AD-17 has no path for it because no editor is open.
- Cross-item ordering is undefined: a `CreateIssue` and then a `SetParent` on it can arrive in the wrong order.

**Fix: tighten AD-16 and AD-17:**
> The queue is FIFO per org with one command in flight per target item. Commands that depend on an unacknowledged create wait for it. Pending content writes to one item are coalesced: the newest tree replaces the queued one. A queued content write's base is set at send time to the `content_revision` returned by the previous acknowledged write *of this tab*. A `stale_revision` raises the notice only if the newer revision's `origin_session` differs from this tab's. A replayed command found stale at startup is converted to `KeepAsVersion` with its tree, and is never dropped.

## AH-10 — The Non-AI guard can be bypassed through a parent folder (High)

**Unit A: Pipeline guard (AD-14).** It checks "the nearest Non-AI tag" of the target. Folder F has no tag, so `TrashFolder(F)` by an agent passes.

**Unit B: KB/trash.** Trashing F trashes its subtree, which includes Non-AI page P (tagged directly).

**Divergence:** the agent trashes a Non-AI page. FR-62 ("every agent write to a page under the Non-AI tag is refused, including … trash") is broken. The same happens when an agent moves F, which also moves P. Both units obey AD-14 as written.

**Fix: tighten AD-14:**
> For subtree operations (move, trash, restore) the guard refuses if the target, its new parent chain, or any descendant has an effective Non-AI tag. Agents cannot restore from trash in v1.

## AH-11 — Restore with attributes bypasses domain constraints (High)

**Unit A: History epic.** AD-11 says a version is a "snapshot of tree and attributes", and AD-11 says "restoring is a normal write". It writes the snapshot back: content plus status, type, assignee, labels and parent.

**Unit B: Issues epic.** It enforces cycles, valid status, label set and project membership in the `SetStatus`, `SetParent` and `SetAssignee` handlers (AD-12 "domain constraints are still enforced").

**Divergence:** a restore brings back a status that has since been deleted (FR-44), a parent that is now a descendant (a cycle, FR-42), a label that no longer exists, or an assignee who has lost their role. It also overwrites per-field changes that came later, which contradicts AD-12's last-writer-wins. For pages, restoring a snapshot that includes the name and folder can collide with the unique-name rule, or move the page into or out of a Non-AI folder, bypassing AH-10.

**Fix: tighten AD-11:**
> A restore is decomposed by the pipeline into one strict content write, plus one field command per attribute that differs. Each field command goes through its own handler and constraints. Fields that fail are skipped and listed in the result. A page restore never restores its folder. A name conflict keeps the current name. Comments are not versioned.

## AH-12 — KB grants vs the workspace hierarchy (High)

**Unit A: Access epic.** It models ancestors as org > workspace > project and org > workspace > kb. A KB-only grantee holds a role only on the KB, so `Accessible(workspace)` is false.

**Unit B: Navigation/settings epic.** The workspace switcher lists `Accessible(workspace)`. Theme resolution for the KB page (AD-6) reads workspace settings. FR-70 workspace activity is keyed by workspace.

**Divergence:**
- The KB-only grantee (FR-10) cannot reach the KB, or reaches it with no theme and an empty switcher.
- Another agent decides that any descendant grant makes the workspace accessible, which leaks project names and the workspace activity feed.
- A KB disabled under FR-14: AD-4 ignores only grants on "missing or trashed" resources, so a KB-only grantee still reads a disabled KB through MCP.
- "Members of the project" for assignees (FR-41) can include or exclude KB-only and ancestor grantees.

**Fix: tighten AD-4:**
> The resource graph is org → workspace → {project, kb}. Folders and pages descend from kb, and issues from project. `role(r)` = the highest grant on `r` or its ancestors. `visible(container)` = `role` on the container or on any descendant container. A visible container shows its name, logo, resolved settings (read-only) and child containers that the user can see, never content. Content queries use `role`. A disabled KB returns `not_found` for its content to everyone, admins included, except through its enable setting. Project members = users with `role(project)`, excluding root (AD-5). The KB is not a settings level.

## AH-13 — `KeepAsVersion` semantics (Medium)

**Unit A: Pipeline.** Per AD-1 and AD-10, every command bumps the revision and emits an event. So does `KeepAsVersion`.

**Unit B: Editor.** It treats `KeepAsVersion` as saving local edits "as a version" only (FR-66).

**Divergence:**
- If the command replaces current content, it overwrites the agent's newer content, which is exactly what FR-66 forbids.
- If it only bumps the revision, other open tabs get an event and show the notice. Two tabs that each keep their edits trigger each other in a loop.
- The author label is unclear: the user, or "User (Client)" from the replayed session?
- The version's place in history is undefined, since it matches no revision.

**Fix: tighten AD-11:**
> `KeepAsVersion` is a `history` command that inserts a `kept_unsaved` version (author = the tab's user, `base_content_revision` recorded). It never changes current content, bumps nothing, skips the stale check, and emits only a `history_changed` event. History lists it at its base position, marked "unsaved edits". A command declares `MutatesItem()`, and the AD-1 bump, activity and version steps run only when it is true.

## AH-14 — Section addressing (Medium)

**Unit A: `internal/doc`.** `FindSection(heading)` returns the first heading whose text matches. The section runs to the next heading of any level.

**Unit B: MCP adapter.** `kb_replace_section(heading)` treats a section as extending to the next heading of the same or higher level, so it includes subsections. It matches headings with inline marks removed.

**Divergence:** on a page with two "Notes" headings, or one with nested H3s, the same request edits different blocks depending on which unit resolved it. Section-anchored links (AH-5) break on a heading rename unless they use block ids.

**Fix: new AD-31 (section addressing):**
> A section is a heading block plus every following block until the next heading of the same or higher level. `internal/doc` alone resolves sections. Page reads return a section index `[{id, level, text, path}]`. Section tools accept `heading_id` or `heading` text, matched after removing inline marks, collapsing whitespace and ignoring case. Text may be a path (`Parent > Child`). An ambiguous or missing match returns `validation` with the candidates. Section writes check the page's `content_revision` strictly and preserve the ids of blocks outside the section.

## AH-15 — Issue keys, project moves, prefix renames (Medium)

**Unit A: Issues epic.** `MoveIssue(project)` is not forbidden by the spine. It assigns a new key from the target project's counter (AD-13) and keeps the issue's id.

**Unit B: Links, search, client index and the Markdown converter.** They store a link as `PREFIX-N` text (`[[ABC-12]]`), resolve it when it is read, and key the Cmd-K index by key.

**Divergence:**
- After a move, old links resolve to nothing, or to a different issue once the old key is reused.
- Statuses, types and labels are per project (FR-44, FR-45), so a moved issue holds ids that are invalid in the target project.
- Sub-issues must stay in the same project (FR-42), so a move strands its children.
- A prefix rename has the same effect as a move.

**Fix: tighten AD-13:**
> The issue UUID is the identity, and the key is display only. Content references store the UUID: the converter resolves `PREFIX-N` to a UUID on write and renders the current key on read. Prefixes cannot change after a project is created. Moving issues between projects is not in v1. The counter never decrements or reuses a number, including after a trash or permanent delete. (If moves are added later, they need an alias table and attribute mapping.)

## AH-16 — Activity vs versions vs outbox (Medium)

**Unit A: Pipeline.** Per AD-1, it writes one activity row on every write, which includes every autosave every few seconds.

**Unit B: Activity feed (FR-70).** Each entry offers "revert to a specific version". It joins activity to versions by item and time.

**Divergence:**
- The feed fills with autosave noise.
- Most entries have no version to revert to.
- Entries outlive their versions after AD-11 pruning at 3 days, but nothing defines activity retention.
- Whether creating an agent comment counts as "any write whose actor is an agent" (and so creates an issue version) is undefined.
- One agent prunes activity alongside the outbox (AD-25), and another keeps it forever.

**Fix: new AD-32 (activity record):**
> The outbox is transport: it is pruned and never shown. Activity is the retained record. Each row holds `command_id`, actor label, action, item, `changed_fields`, `version_id?` and affected ids (AH-6). Autosaves by one (item, session) within 10 minutes update a single open activity row and do not append new ones. Activity is not pruned in v1. If its version has been pruned, the entry shows "version expired". Comments are their own entity. Creating or trashing a comment writes activity and bumps the issue's `revision`, but creates no issue version.

## AH-17 — Solo-mode assignee default (Medium)

**Unit A: Issues handler.** It reads `settings.Resolve("solo_mode", project)`. If the setting is on and `assignee` is null, it assigns the creator.

**Unit B: Client command queue.** It applies the default optimistically and sends `assignee=self` in the command.

**Divergence:**
- In team mode, when the user explicitly clears the assignee, Unit A cannot tell an explicit null from an omitted field.
- MCP creates skip Unit B's default.
- AD-6 lets a workspace or project override `solo_mode`, but the PRD defines it at org level.
- The "only while one listed member" rule (FR-6) needs the member count from `instance.db` during an org-file settings command, and no AD says that read is allowed.

**Fix: tighten AD-6, plus a create-defaults rule:**
> The settings registry declares each key's settable levels and type. `solo_mode` is set at org level only. Defaults for create commands are applied only in the handler. Commands distinguish an unset field (apply the default) from an explicit `null`. The client predicts the default from the same resolved setting for its optimistic row and reconciles it on acknowledgement. Guards and handlers may read `instance.db` through `access` queries, but never write it.

## AH-18 — Status and type template copy (Medium)

**Unit A: Org epic.** `CreateProject` is org's command. It reads the template and inserts status and type rows into the issues tables, crossing a module boundary.

**Unit B: Issues epic.** It seeds statuses lazily on first access to the project, from `settings.Resolve` at that time. That breaks FR-16 ("in effect when it is created").

**Divergence:** the projects get different statuses, and the issue tables have two writers.

**Fix:**
> `CreateProject`'s handler calls `issues.SeedProject(tx, project, settings.Resolve("issue_templates", workspace))` inside the same transaction. The template setting's value has a schema in the settings registry: ordered statuses with category, and types. The copies get fresh UUIDs and keep no link to the template. Custom attribute definitions (FR-49) are entities owned by `issues`, scoped to org or workspace, and are not setting values.

## AH-19 — Titles and names: neither content nor attribute (Medium)

**Unit A: MCP adapter.** It maps a leading `# H1` in a created page's Markdown to the page name, and emits the name as an H1 on read.

**Unit B: KB/doc.** It keeps the name as metadata (AD-12 lists "name") and the H1 as content.

**Divergence:** round-tripping a page through MCP duplicates or drops the title. AD-12 lists neither issue title nor issue description among issue attributes, so a stale-check epic treats the title as strict content. AD-24 updates FTS only "on every content write", so a rename leaves the FTS index and title index stale.

**Fix: tighten AD-12 and AD-24:**
> Page name and issue title are field-level metadata. They never appear in the Markdown body: MCP returns `{name, revision, content_revision, markdown}`. Derived data (FTS, title index events) is updated on every write that changes an indexed field, not only on content writes.

## AH-20 — Event filtering for items that leave visibility (Medium)

**Unit A: Event hub.** Per AD-15, it filters with `actor.Accessible` against the item's current, post-move or post-trash state.

**Unit B: Client.** It removes rows only when an event arrives.

**Divergence:** a user who could see an item before it moved to an inaccessible project, or before it was trashed, gets no event. The row stays in their lists and title index.

**Fix: tighten AD-15:**
> Events for move, trash, restore and permanent delete carry the old and new container ids. An event is delivered if the actor can access either container. The client treats "now not_found" on the batched row fetch as a removal.

## AH-21 — User-level settings (Low)

AD-22 calls time zone "a user-level setting", and FR-76 covers personal appearance. The AD-6 cascade has no user level, and "no other code reads setting rows", so one agent adds a user level to the cascade and another adds columns to `users`.

**Fix:**
> User preferences are a non-cascading store in `instance.db`, read only through `settings.User(key, user)`, and written by an instance command.

## AH-22 — Command_id reused with a different payload (Low)

Under AD-13, one agent returns the stored result for any repeated `command_id`. Another compares payloads.

**Fix:**
> Dispatch stores a payload hash with the result. A replay with a different hash returns `validation`.

---

## Notes for the spine author

- The ER diagram has no `TRASH_UNIT`, `COMMENT` owner module, `OUTBOX`, `INSTANCE_OUTBOX`, `ACTIVITY`→`VERSION` relation, or `LINK.origin`. Add them when adopting AD-27..AD-32.
- AD-26 pipeline tests should add four cases:
  - an attribute write racing a content autosave, under both counters
  - the Non-AI subtree trash
  - a revocation reaching an open SSE stream
  - a replayed stale command from IndexedDB
- The permission matrix should add a KB-only grantee and a disabled-KB case.
