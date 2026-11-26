---
title: Reconcile review — ARCHITECTURE-SPINE.md vs PRD, addendum, UX, memlog
reviewed: ARCHITECTURE-SPINE.md (draft, AD-1..AD-26)
inputs: prd.md (final), addendum.md (A1–A5), EXPERIENCE.md (final), DESIGN.md (technical constraints only), .memlog.md
date: 2026-11-26
---

# Reconcile review: spine vs source inputs

## Verdict

The spine is strong on the write pipeline, tenancy, document model and permissions, and the memlog-backed overrides (per-org files, block tree at rest, FR-60 relaxed for attributes, folder purpose as attribute) are applied consistently. It still leaves 30 seams undecided, deferred or unflagged where independently built stories will diverge. The biggest are: how Undo works, what activity and derivation do on autosave, the trash model, durability settings for NFR-12, revocation on long-lived SSE streams, a footprint decision from the memlog that never reached the spine, the shared error-code set, and the policy on outbound network calls and external content. There are also 7 statements that contradict the PRD or UX with no matching memlog decision, or that narrow them. None is a paradigm problem. Each fix is a rule added to an existing AD or one new AD.

Severity key: **critical** = will cause a security, data-loss or cross-story incompatibility defect if left; **high** = a likely divergence point across epics, or a confirmed NFR at risk; **medium** = a real seam, but local or recoverable; **low** = hygiene or traceability.

No critical findings. 8 high, 17 medium, 12 low.

---

## A. Requirements / constraints that did not land (missing invariant or seam)

### A1 — Undo has no architectural model · **high**
- **Source:** EXPERIENCE State Patterns → Undo (toast, `⌘Z` outside text, "single most recent action", E11); UJ-1 step 6; PRD §1.1 "every action is reversible"; palette command "Undo last action".
- **Missing:** The spine never says what an Undo *is*. It could be a client-computed inverse command, a server `Undo(command_id)`, or a version restore. Without a rule, each feature will invent its own: status undo as a field write, trash undo as restore, move undo as a re-move, create undo as trash. The interaction with AD-12 last-write-wins is also undefined (does undo overwrite a newer agent field write?), as are versioning (AD-11) and activity.
- **Fix:** Add AD-27: "Undo dispatches the inverse command the original command declared (`Inverse()` on the command struct, computed from the pre-image and stored with the `command_id` result). Undo is a normal write through `Dispatch`. Commands without an inverse get no toast."

### A2 — Activity, derivation and events on every autosave are unbounded · **high**
- **Source:** AD-1 ("activity row … on every write"), AD-24 (FTS, links and refs re-derived on every content write), FR-70 (feed of creates/updates/deletes), NFR-1 (1 CPU / 1 GB, 10k-word pages), NFR-5.
- **Missing:** Autosave fires every few seconds. As written, each autosave appends an activity row, re-derives the whole 10k-word tree into FTS and link rows, and emits an event. The feed fills with "updated" noise, and the work done per write on 1 CPU is unbounded. Nothing in the spine says how activity is coalesced.
- **Fix:** In AD-1 / AD-24: "Activity rows coalesce per (item, actor, session) within a window. Derivation diffs block ids and updates only changed blocks' FTS and link rows."

### A3 — No trash model invariant · **high**
- **Source:** Glossary "Trash"; FR-20, FR-21, FR-69 (subtree as one unit, restore to Home if parent gone, trashed items absent from tree, search and Today, never expire); AD-4 (grants on trashed resources ignored); memlog "trash org = move org file to instance trash".
- **Missing:** The spine names trash only as cross-file steps (AD-2) and as a guard (AD-14). Not decided: how an item is marked trashed (a flag, or a `trash_root_id` per subtree); who filters trashed rows out (every query by hand, or `actor.Accessible`, or the store port); what happens to backlinks, FTS rows, issue keys and the Cmd-K index of trashed items; where trashed org files sit on disk and whether backups include them. Every module would implement this differently.
- **Fix:** Add AD-28: "Trash sets `trashed_by_root=<id>` on the subtree in one command. Store ports exclude trashed rows by default. Derived rows are retained but filtered out. Restore re-parents to Home if the parent is gone. Trashed org files live in `data/trash/orgs/` and are included in backups."

### A4 — NFR-12 durability is not pinned to SQLite settings · **high**
- **Source:** NFR-12 ("a confirmed write survives a crash or power loss"); AD-2 relies on WAL atomicity.
- **Missing:** WAL with the common `synchronous=NORMAL` can lose the last commits on power loss. The spine doesn't fix `synchronous`, `busy_timeout`, `foreign_keys`, or the fsync order of attachment bytes against their metadata commit. A storage story could pick the "fast" default and break NFR-12 without anyone noticing.
- **Fix:** In AD-2 or Conventions › SQL: "Every file opens with WAL, `synchronous=FULL`, `foreign_keys=ON` and a fixed `busy_timeout`. An attachment is written and fsynced before its metadata commits. A command is acked only after commit."

### A5 — Long-lived SSE streams vs per-request actor and revocation · **high**
- **Source:** FR-10 ("revoking takes effect on the user's next request, including agents"); FR-9 / AD-19 (deactivation); AD-4 ("nothing cached across requests"); AD-15 (events filtered per stream by `actor.Accessible`).
- **Missing:** An SSE stream is one request that lasts for hours. The spine doesn't say whether the actor is rebuilt per event, refreshed on grant changes, or fixed at connect. As written, a revoked or deactivated user keeps receiving event metadata (ids, changed fields, container ids). Grant changes live in `instance.db`, which has no outbox, so nothing can tell open streams to drop. The client's Cmd-K index (AD-24) also stays stale after a grant or revoke.
- **Fix:** In AD-15: "A grant, revoke or deactivation bumps a per-user access epoch in `instance.db`. Streams recheck the epoch before each send, then rebuild the actor or close with `resync` or `unauthenticated`."

### A6 — Memlog footprint decision did not land · **high**
- **Source:** memlog line 31 "(decision) Org files opened lazily, closed when idle, per-file page-cache cap (1GB host)"; NFR-1, NFR-2.
- **Missing:** This decision is missing from the spine. It is the only footprint control for N org files on 1 GB. The spine also sets no budget for SSE connections, the Cmd-K index payload (about 60k titles for a big org) or converter memory.
- **Fix:** Add to AD-3: "The org-file manager opens files lazily, closes them after idle, caps the page cache per file and caps the number of open files. Memory budgets are tested against NFR-1."

### A7 — Shared error-code set is incomplete · **high**
- **Source:** AD-18 error set; AD-4 (inaccessible → `not_found`); FR-10 (Read-only "can change nothing"); FR-38/FR-62 and AD-14 (tag and permanent-delete commands outside the web UI); FR-27 (over the upload limit); AD-21 (org "not served" while migrating); FR-3 (before root setup); EXPERIENCE "This {item} is in the trash"; FR-42/FR-44 (cycle, status still in use).
- **Missing:** There is no code for these cases:
  - a Read-only user writing to an item they can see (`not_found` would be a lie, and `validation` is wrong)
  - an adapter-forbidden command
  - a payload over the upload limit
  - an org that is upgrading
  - setup still required
  - a trashed item
  - a domain-constraint conflict

  Stories will each make up codes, or overload `validation`.
- **Fix:** Extend AD-18 codes: add `forbidden` (visible but role or adapter disallows), `conflict` (domain constraint), `too_large`, `trashed`, `unavailable` (upgrading or setup required), plus a rule for which code applies when.

### A8 — No policy on outbound calls and external content (CSP, embeds, hotlinked images) · **high**
- **Source:** §1.1 "AI only calls in" / "zero dependencies"; §6; FR-73 ("no theme loads fonts, images or styles from an external host"); FR-25 (image URL displays as image); FR-26 (video links play in place); §9 prompt-injection risk; DESIGN "Nothing loads from a CDN".
- **Missing:** The spine never states "the server makes no outbound calls except ACME", so a future link-preview or oEmbed story could quietly add one. There is no CSP or iframe allowlist for video embeds. External image URLs that agents write render in the user's browser, which is a tracking and exfiltration path, and the PRD names prompt injection as a risk. Sanitization of agent-written HTML-ish Markdown at render time is not stated either.
- **Fix:** Add AD-29: "The server makes no outbound network calls except ACME. The UI is served with a strict CSP: `self` for scripts, styles and fonts. `img-src` and `frame-src` for content are limited by an allowlist of video hosts and a decided image-URL policy. The tree→HTML render is sanitized."

### A9 — List pagination / cursor convention is absent · **medium** (borderline high)
- **Source:** NFR-1 (50k issues, 10k pages); AD-16 (lists hold "ordered ids", list responses return ids plus rows); FR-58 (read a whole folder in one call); FR-59 (list and filter issues); FR-70 (activity feed).
- **Missing:** There is no rule for page size, cursors, or how id lists grow (windowed vs complete). Today and the tree are naturally bounded. Activity, large issue lists, search and MCP folder reads are not. MCP tool responses also need a size cap.
- **Fix:** Add a Convention row: "Every list query and MCP list or read-many tool is cursor-paginated with a server max page size. `issueList` id lists are windowed by cursor."

### A10 — Manual ordering (rank) is undecided · **medium**
- **Source:** EXPERIENCE Board card / List row ("Move up / Move down", drag within a column, slot); FR-44 (reorder statuses); FR-24 (reorder table rows and columns inside the tree).
- **Missing:** There is no persistent ordering field or scheme (fractional index vs integer reindex) for issues within a column or list, or for statuses. AD-12 doesn't list `rank` as a field-level attribute. Board, list and MCP stories will each pick their own.
- **Fix:** In AD-12: "Manual order is a `rank` field (fractional string index) on issues and statuses, set by a field-level `Reorder` command, last write wins."

### A11 — Current-organization context carrier and URL scheme undecided · **medium**
- **Source:** FR-40 (issue view has its own shareable URL); FR-50/52 ("current organization"); FR-51 (deep links); AD-15 (one stream per current org); AD-16 `today(org)`; Conventions › Web state (only view state).
- **Missing:** Where "current org" lives is not decided: the URL path, the session, or local state. Nor is the deep-link shape (by key or by id; org and workspace in the path). Two tabs on different orgs and deep links across orgs depend on it.
- **Fix:** In Conventions › Web state: "Routes are `/o/<orgId>/…`. The current org is read from the URL only. Issue deep links are `/o/<orgId>/issue/<KEY>`, and page links use the page id."

### A12 — Per-user preferences have no home · **medium**
- **Source:** FR-76 (light/dark/system); FR-77 (safe mode); AD-22 (user time zone "user-level setting"); EXPERIENCE single-key shortcuts switch, content-box expand persisted per user, width toggle "remembered per page", E18 persistence of the Today toggle and collapse state.
- **Missing:** AD-6 defines a four-level cascade, and "no other code reads setting rows". User-level settings are outside it, but AD-22 relies on one. The spine doesn't say which file they live in (`instance.db` presumably), which module owns them, or whether UI-state preferences go to the server or the browser (the memlog says IndexedDB holds only the outbox).
- **Fix:** In AD-6: "User preferences are a separate `settings.User(key)` store in `instance.db`, not part of the cascade, with the time zone, appearance, safe mode and shortcuts keys. UI layout state is browser `localStorage` only."

### A13 — Theme resolution vs safe mode, appearance, preview and the non-themeable token set · **medium**
- **Source:** FR-75 (preview before apply, AA warning, two reset levels); FR-77 (safe mode overrides every level); FR-76; DESIGN Appendix — Themes (themeable vs non-overridable tokens, D22); Conventions › Themes ("resolved theme served as CSS custom properties").
- **Missing:** A server-resolved stylesheet doesn't cover a client preview of pending values or a per-user safe-mode bypass. It also doesn't say where the themeable or locked token list is enforced (server validation vs UI only), or where the AA check runs. The token schema has to be one artifact shared by Go and web, or they will drift.
- **Fix:** In Conventions › Themes: "One token schema file (themeable flag per token) is generated for Go and TS. The server validates theme writes against it. Safe mode and preview apply on the client by swapping the token set. AA is checked on the client and advisory only."

### A14 — Comments: format, versioning and conflict rules undefined · **medium**
- **Source:** FR-48 (flat comments, agent-marked); FR-59 (agents add comments); FR-63 (every agent write creates a version).
- **Missing:** AD-7 and AD-11 cover pages and descriptions only. It is undecided whether comments are block trees or Markdown, whether they can be edited or deleted, whether an agent comment creates an issue version, and whether they are revision-checked.
- **Fix:** Add to AD-7 / AD-11: "A comment is an append-only block tree (round-trippable blocks only). Adding one bumps the issue revision and writes activity. It is not versioned and not revision-checked."

### A15 — Bulk agent create vs one-command-one-file and idempotency · **medium**
- **Source:** FR-59 ("create issues … many in one call"); FR-58 (read a whole folder in one call); AD-1, AD-2, AD-13.
- **Missing:** It is undecided whether a bulk create is one command (atomic, one `command_id`, all-or-nothing) or N commands with N ids. Partial failure (one invalid status in 30) and the per-item version and activity rows are also undecided.
- **Fix:** In AD-13: "A bulk MCP tool dispatches one `BulkCreate` command that is atomic in one transaction. It returns per-item keys, rejects the whole batch with per-item `validation` details, and caps the batch size."

### A16 — Inline reference nodes (issue chips, page links, section links) lack a projection rule · **medium**
- **Source:** FR-24 (links to pages and issues); FR-34 (section links); EXPERIENCE Inline issue chip (live status, struck through when done, "updating live without editing the page").
- **Missing:** AD-9 governs *block* types. Inline nodes carry live, derived display, such as an issue's status. Their Markdown projection (link syntax by key or id), their corpus coverage, and the rule that renders take the display from the referenced entity rather than the tree are not stated. Event fan-out also matters: a page needs refreshing when an issue it embeds changes status.
- **Fix:** Extend AD-9 to "every block and inline node type". Inline references store only the target id, render from the target's row (`issueRow`), and project as canonical `[title](nucleus://issue/KEY)` with corpus cases.

### A17 — MCP session state and `clientInfo` labelling · **medium**
- **Source:** FR-63 (client label from self-reported name); AD-18 (label = `clientInfo.name`); FR-57 streamable HTTP; NFR-1.
- **Missing:** `clientInfo` arrives only on `initialize`. The spine doesn't say whether the MCP server is stateful (session id → clientInfo, memory, idle expiry) or stateless, in which case every call falls back to the token name. Session expiry and re-initialize behavior are also unstated.
- **Fix:** In AD-18: "The MCP server is stateful. `Mcp-Session-Id` maps to {user, token, clientInfo} in memory with an idle TTL, and the actor is still rebuilt per request from the token."

### A18 — Revert / restore vs per-field LWW · **medium**
- **Source:** FR-63 ("revert any agent write in one action"); FR-70 (revert from an activity entry); AD-11 (versions snapshot tree + attributes); AD-12.
- **Missing:** Restoring a full snapshot (tree plus every attribute) to undo one agent status change also wipes later user changes to other fields. Reverting an agent *create* has no defined meaning. Nothing says what "revert this write" dispatches.
- **Fix:** In AD-11: "Restore version N restores content plus all attributes. 'Revert this write' from activity dispatches the inverse of that command (see A1). Reverting a create means trash."

### A19 — Optimistic create failure vs queue rollback · **medium** (contradiction-adjacent)
- **Source:** EXPERIENCE State Patterns → Optimistic create (on failure the row stays with "Couldn't save… Retry", E7); AD-16 ("rolls back on rejection").
- **Missing:** AD-16 doesn't separate transport failure (keep the command and retry) from server rejection (roll back), or say what a queued command does when its retry later meets `stale_revision`.
- **Fix:** In AD-16: "Network or 5xx failures keep the command queued and retry with the same `command_id`. 4xx rejections roll back, except a rejected create, which stays as a failed row with Retry or Discard."

### A20 — PWA service worker and client/server version skew · **medium**
- **Source:** FR-81 (PWA); addendum A2 (PWA); EXPERIENCE Responsive (no offline content cache); AD-21 (upgrades replace the binary); Stack `vite-plugin-pwa`.
- **Missing:** There is no service-worker caching rule: app shell only, never `/api`, `/events`, `/mcp` or file URLs. There is no skew rule for a cached old UI bundle against a new binary, or for queued IndexedDB commands built by the old UI being replayed against a new command schema.
- **Fix:** Add to AD-21: "The service worker precaches the app shell only. Every response carries the build version, and a mismatch forces a reload once the outbox drains. Command payloads are versioned, and the server accepts N-1."

### A21 — No instance-level event channel · **medium**
- **Source:** AD-15 (outbox in the org file only); FR-72 (instance theme); FR-12 / FR-9 (deactivation, root setting); FR-10.
- **Missing:** Changes to the instance theme, instance settings, grants and users have no event path. Open tabs never learn of them (see A5 as well).
- **Fix:** In AD-15: "`instance.db` has its own outbox. Its events fan out to every stream whose user is affected (grants, deactivation) or to all streams (instance settings)."

### A22 — Client keyboard command registry · **medium**
- **Source:** FR-54/55 (palette runs commands, `?` lists every shortcut); EXPERIENCE Interaction Primitives (single-key scope rules, a switch to disable them, `Esc` order, `F6`, `⌘Z`); NFR-15 / WCAG 2.1.4.
- **Missing:** The spine has a server command registry but no client one. Without a single registry for actions, shortcuts, palette entries and the shortcut list, features will bind keys locally, and the single-key switch and "never fire while typing" rule will be applied unevenly.
- **Fix:** Add a Convention row: "Every user action is registered once in `web/src/ui/commands` (id, label, shortcut, scope, enabled predicate). The palette, the `?` list and key handling read only that registry."

### A23 — `done_at` / status-changed time not modelled · **low**
- **Source:** EXPERIENCE "N done today" on Today; board Done column "last 7 days"; FR-34 (backlinks sorted by date).
- **Missing:** No derived timestamp for when an issue entered a done-category status. Each feature would query activity differently.
- **Fix:** In AD-12: "Issues carry server-maintained `status_changed_at` and `completed_at`, set in the `SetStatus` handler."

### A24 — Browser image processing seam · **low**
- **Source:** FR-73 (images resized and compressed in the browser before upload); addendum A4 (WebP).
- **Missing:** It is undecided whether the rule covers theme images only or content images too, and whether the server re-validates format and size.
- **Fix:** In AD-20: "Theme and branding images are resized and converted to WebP in the client before upload. The server checks MIME type and size only and never transcodes."

### A25 — Setup mode gate (FR-3) not placed · **low**
- **Source:** FR-3 (every route except root setup is unavailable; the token works once; env var alternative).
- **Missing:** No rule says where the gate lives or how the setup token is stored (hashed, single-use) and invalidated.
- **Fix:** In AD-18: "While root has no password, `adapter/http` serves only the setup routes and `/healthz`. The setup token is held in memory only, single-use, and regenerated on each start."

### A26 — Version compaction and space reclaim (addendum A2) · **low**
- **Source:** addendum A2 ("attachment limits and version compaction to control bloat"); NFR-1.
- **Missing:** Pruning deletes rows, but SQLite doesn't shrink files without VACUUM. Full snapshots on every agent write of a 10k-word page grow files quickly within the 3 days.
- **Fix:** In AD-25: "Add an idle-time `incremental_vacuum` job per org file. Files are created with `auto_vacuum=INCREMENTAL`."

### A27 — No automated accessibility gate · **low**
- **Source:** NFR-15 (fully keyboard usable, WCAG AA); EXPERIENCE Accessibility Floor (WCAG 2.2 AA, live regions, focus rules).
- **Missing:** AD-26 has no accessibility check, so "verification is generated" doesn't cover NFR-15.
- **Fix:** In AD-26: "Playwright runs axe-core on every key screen in light and dark, plus a keyboard-only pass of UJ-1."

### A28 — Live-region announcer as a single seam · **low**
- **Source:** EXPERIENCE Live regions table (polite vs assertive per event; announce once).
- **Missing:** No shared announcer. Components will each mount their own `aria-live` nodes, which produces double or missed announcements.
- **Fix:** In Conventions › Themes or Web state: "Announcements go only through `web/src/ui/announce(polite|assertive, text)`, which uses two app-level live regions."

### A29 — UI copy ownership vs server `message` · **low**
- **Source:** §1.1 Tone; EXPERIENCE Voice and Tone (drafted copy per state).
- **Missing:** Nothing says whether the UI renders the server's `message` or maps the `code` to its own copy. Stories will mix both, and the tone will be inconsistent.
- **Fix:** In AD-18: "The UI renders copy from `code` + `details`. The server `message` is for MCP agents and logs."

### A30 — Skills folder identification and exposure · **low**
- **Source:** FR-37, FR-65 (a folder *named* Skills, offered to agents as prompts).
- **Missing:** Not decided whether the folder is found by name (rename breaks it) or by a flag, whether there is one per KB, or whether skills are exposed as MCP `prompts` or as tools.
- **Fix:** In AD-23: "The Skills folder is the Home child whose `purpose`=`skills` (set on creation). Its pages are exposed as MCP prompts via `prompts/list`."

---

## B. Spine statements that contradict or narrow PRD/UX without a matching memlog decision

### B1 — Permission-denied UX vs `not_found` existence rule · **medium**
- **Spine:** AD-4 "Anything the actor cannot access returns `not_found`, never a distinct forbidden."
- **Input:** EXPERIENCE Permission denied copy: "You don't have access to this {page/issue/project}. Ask an admin of {container} to add you." It also has a "Move failed: You don't have access to Build." message.
- **Conflict:** The UX names the item type and the container, which leaks existence. No memlog entry reconciles the two.
- **Fix:** Note in AD-4 that the UI shows a generic "not found or no access" state without the container name. Raise it as a UX delta (E17).

### B2 — Today key scoped to org vs UX P1 workspace default · **low**
- **Spine:** AD-16 list key `today(org)`.
- **Input:** EXPERIENCE PRD delta P1: Today defaults to the current workspace, with an "All workspaces" toggle.
- **Fix:** Rename the key to `today(org, scope)` with scope = `workspace:<id>` | `all`.

### B3 — Phone verification narrowed to five screens · **medium**
- **Spine:** AD-26 Playwright covers "the five key screens on desktop and on a phone touch viewport".
- **Input:** FR-81: "Every web-UI FR in §4 has an acceptance check on a phone-sized viewport with touch input."
- **Fix:** In AD-26: "Each story's Playwright acceptance runs in both desktop and phone-touch projects by default."

### B4 — Root audit frequency relaxed without a recorded PRD delta · **low**
- **Spine:** AD-5 "the first time in a session root touches an org where it holds no grant … one audit append."
- **Input:** FR-12: "Every time root opens a resource in an organization where it holds no explicit role, an entry is written."
- **Memlog:** line 34 says "first access per org"; "once per session" is only a distill-time *assumption* (line 58). This is not an owner decision.
- **Fix:** Get owner confirmation, then list it as a PRD delta (see B7).

### B5 — Version retention and upload limit placed in the cascade · **low**
- **Spine:** AD-6 binds "upload limit, version retention" as cascading settings.
- **Input:** FR-27 and FR-68 make both of these *instance* settings.
- **Fix:** In AD-6, mark both as instance-only keys (not settable below instance), or record a delta.

### B6 — Spine `binds` claims FRs that no AD governs · **low**
- **Spine:** front matter `binds: [FR-1..FR-84, …]`.
- **Gap:** FR-3 (setup), FR-36 (templates), FR-37/FR-65 (Skills), FR-48 (comments) and FR-49 (custom attributes) have no governing AD in the Capability map. A14, A25 and A30 cover three of them.
- **Fix:** Add the rows, or narrow `binds` to the FRs it actually governs.

### B7 — PRD deltas carried only in the memlog · **medium**
- **Spine:** silent.
- **Memlog:** lines 24 and 36 record PRD deltas (FR-60 relaxed for attributes; Glossary "Instance = one database" → instance db plus per-org files). AD-12 extends the relaxation to page and folder metadata (memlog line 58, assumption), and B4 adds the AD-5 audit relaxation.
- **Conflict:** Downstream story writers read the PRD and see the contradiction, not the decision.
- **Fix:** Add a "PRD deltas" section to the spine that lists each override and its memlog line, mirroring EXPERIENCE's delta table.

---

## C. Checked and found landed (no action)

- **A2 direction:** Go single binary with embedded UI; SQLite WAL behind ports and no SQLite-only features in core (Conventions › SQL); React + TS; TipTap without CRDT; SSE; FTS5 plus a browser index (narrowed by the memlog to titles and keys); autocert HTTPS; idempotent client-id commands; canonical Markdown with a golden corpus; argon2id; server-side sessions; streamable-HTTP MCP with a static bearer.
- **Memlog overrides applied:** per-org DB files (AD-3); block tree at rest (AD-7); FR-60 relaxed for attributes (AD-12); folder purpose as an attribute (AD-23); no downgrade migrations (AD-21); the user's time zone for Today (AD-22).
- **Headless primitives (radix-ui), motion, reduce-motion, CSS-token theming:** Conventions › Themes.
- **Token only in the Authorization header; hashed tokens and sessions; rate limiting per username and IP; logging hygiene; no MCP tools for tags, settings, members or permanent delete.**
- **Changed-item notice, KeepAsVersion, per-tab `origin_session`:** AD-17. The IndexedDB outbox covers FR-66's "no loss on tab close".
- **Backup set with manifest, restore refusing newer schemas, CI rollback test:** AD-21 and AD-26.

## D. Ignored as pure UI or visual detail

Motion durations, glow recipes, palette colors, rail layout, hit areas, forced-colors styling, copy wording, phone tab bar and sheets, breakpoints (E14), stepper visuals.
