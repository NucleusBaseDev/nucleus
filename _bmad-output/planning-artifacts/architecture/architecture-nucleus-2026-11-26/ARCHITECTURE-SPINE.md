---
name: 'Nucleus v1'
type: architecture-spine
purpose: build-substrate
altitude: initiative
paradigm: 'hexagonal modular monolith with a single command pipeline'
scope: 'Nucleus v1 whole system: install, accounts and permissions, hierarchy and settings cascade, editor and document model, KB, issues, Today, search, MCP, history and safety, themes, layout and mobile web, backup and restore, operations'
status: final
created: '2026-11-26'
updated: '2026-11-29'
binds: [FR-1..FR-84, NFR-1..NFR-16]
sources:
  - _bmad-output/planning-artifacts/prds/prd-nucleus-2026-11-24/prd.md
  - _bmad-output/planning-artifacts/prds/prd-nucleus-2026-11-24/addendum.md
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md
companions: []
---

# Architecture Spine — Nucleus v1

`[ADOPTED]` marks a decision the owner made explicitly in the architecture session.

## Design Paradigm

**Hexagonal modular monolith with a single command pipeline.** One Go binary. Domain modules own their commands, queries and storage ports. Adapters (HTTP API, MCP, CLI) are thin: they parse input, build a command or call a query, and render the result. Every write runs through one `pipeline.Dispatch`. The browser mirrors this with one command queue.

| Layer | Lives in | Contains |
|---|---|---|
| Adapters | `internal/adapter/{http,mcp,cli}` | Parsing, authentication, rendering. No domain logic, no SQL. |
| Pipeline | `internal/pipeline` | `Dispatch`, the command registry, cross-cutting write steps, guard interfaces. |
| Domain modules | `internal/{org,kb,issues,links,history,search,files,audit,backup}` | Commands, handlers (domain logic only), queries, ports. |
| Policy modules | `internal/{access,settings}` | Permission and settings resolution. |
| Document | `internal/doc` | Block tree schema, block and inline registry, the one Markdown converter, section resolution. Pure, no I/O. |
| Shared helpers | `internal/shared` | Small functions with no domain knowledge that several modules need: id checks, error constructors, canonical content. Pure, no I/O. |
| Runtime | `internal/{events,jobs,sideeffect}` | SSE fan-out from outboxes, the scheduler, the read side-effect sink. |
| Storage | `internal/store/sqlite` | Port implementations, file manager, migrations, the `NotTrashed` predicate. |
| Web client | `web/` | React app. Server state only through `web/src/data` (AD-16), whose response types are generated from the Go structs (`api.gen.ts`). `ui`, `data` and `editor` import no feature; a feature imports from another only what its `index.ts` exports. |

```mermaid
flowchart TD
  MAIN[cmd/nucleus] --> HTTP[adapter/http]
  MAIN --> MCP[adapter/mcp]
  MAIN --> CLI[adapter/cli]
  MAIN -.blank-imports to register.-> DOM
  MAIN -->|backup, restore| STORE[store/sqlite]
  HTTP --> P[pipeline]
  MCP --> P
  CLI --> P
  HTTP --> QRY[module query interfaces]
  MCP --> QRY
  HTTP --> EV[events]
  HTTP -->|settings reads| ST
  MCP -->|settings reads| ST
  DOM[domain modules] --> P
  DOM --> AC[access]
  DOM --> ST[settings]
  DOM --> D[doc]
  DOM --> SH[shared]
  MCP --> SH
  SH --> P
  SH --> D
  DOM --> PORT[ports]
  P --> AC
  P --> ST
  P --> PORT
  AC --> SE[sideeffect]
  JOBS[jobs] --> P
  JOBS --> PORT
  EV --> PORT
  EV --> AC
  STORE[store/sqlite] -.implements.-> PORT
```

Arrows are the only allowed import directions; an architecture test fails the build on any other edge (AD-26). Domain modules import `pipeline` to register handlers, and `pipeline` never imports a domain module. The pipeline reaches domain knowledge it needs for guards (the effective AI or Non-AI tag) through interfaces that modules implement. Domain modules use each other only through exported query or port interfaces, never another module's tables. A helper that a second module needs moves to `shared`, which imports only `pipeline` and `doc`; a rule that belongs to one module stays there, even when two modules look alike.

## Invariants & Rules

### AD-1 — Every write goes through `Dispatch`

- **Binds:** all writes from HTTP, MCP, CLI and jobs; FR-13, FR-60, FR-63, NFR-10, NFR-13
- **Prevents:** adapters or stories wiring permission, revision, idempotency, guard, versioning, activity, audit and event steps differently
- **Rule:** A write is a registered command struct declaring:
  - `File()`: `instance` or `org(id)`, the file its transaction opens on.
  - `Target()`: the resource authorized against.
  - `Action()`.
  - `Affects(tx)`: every item whose stored row it changes, computed by the handler.
  - `MutatesItem()`.
  - `History()`: the version policy (AD-11).
  - `Inverse()`: how to undo it (AD-34), or none.
  - `Audit()`: the FR-71 event kind, or none.

  Only `Dispatch` invokes handlers; handlers are unexported and registered in the module's `init`. Step table per file kind:
  - **org:** idempotency lookup → `access.Can` → guards (AD-14) → revision check (AD-10) → pre-write version if needed (AD-11) → handler → for each affected item: revision bump, version per policy, outbox event → one activity row (AD-32) → derived data (AD-24) → commit → audit row if declared (FR-71 container events: create workspace, and the container trash and delete), written by `Dispatch` in its own `instance.db` transaction after the org file commits; a failure there is logged, since the change already happened.
  - **instance:** idempotency lookup → `access.Can` → guards → handler → audit row if declared → instance outbox (AD-15) → commit.

  Handlers never perform these steps themselves. The only writes outside `Dispatch` are the side-effect sink (AD-30), jobs listed in AD-25, migrations and `restore` (AD-21).

### AD-2 — One command writes exactly one database file

- **Binds:** `pipeline`, `store/sqlite`, every command
- **Prevents:** partially applied writes after a crash (SQLite WAL is atomic per file, not across attached files)
- **Rule:** `Dispatch` opens its transaction on `File()` and never writes a second file. The only cross-file commands are create org, trash org, restore org and permanent-delete org/workspace/project (its audit row lives in `instance.db`). Each is a sequence of ordered, idempotent steps: the org file (and its `files/` directory) before the registry row on create, and the registry row before the file move on trash. `OrgFilePath(row)` in `store/sqlite` is the only map from a registry row's state (`active`, `trashed`, `deleting`) to its file and `files/` folder; `serve`, backup, restore and startup reconciliation use only it. Permanent delete marks the row `deleting` before removing the file. Startup reconciles orphans: an org file without a registry row is quarantined. A new cross-file command needs a new AD. Guards and handlers may read the other file through `access` queries, never write it.

### AD-3 — Tenancy: one instance database plus one database per organization [ADOPTED]

- **Binds:** all persistent data; §2.3, §6, FR-12, FR-20
- **Prevents:** data crossing organizations through a missed filter; two homes for one entity
- **Rule:**
  - **`data/instance.db`** owns users, user preferences, grants, the create-organization permission, sessions, remembered browsers, access tokens, the audit log, instance settings, the org registry, the instance trash and the instance outbox.
  - **`data/orgs/<org_id>.db`** owns everything inside the org: workspaces, projects, KB folders and pages, issues and their claims, comments, statuses, types, labels, custom attribute definitions, links, versions, activity, trash units, org/workspace/project settings, the FTS index, attachment metadata, idempotency results and the outbox. Its attachment files live in `data/orgs/<org_id>/files/` and always move with the file.
  - **Isolation:** org-scoped code receives a handle for one org file and cannot open another. Every org-file row carries `org_id`. No entity has rows in both kinds of file.

### AD-4 — Permissions resolve only in `access`

- **Binds:** every command, query and event stream; FR-7..FR-14, FR-41, FR-56, NFR-10
- **Prevents:** ad-hoc permission joins; stale access after revocation; existence leaks; divergent KB-only visibility; modules disagreeing on what an Editor may do
- **Rule:**
  - **The resource graph** is org → workspace → project and workspace → KB. Folders and pages descend from the KB, issues and comments from the project.
  - **The Actor:** each request builds it from the user's grants in `instance.db`, with no cache across requests (streams: AD-15). A command whose document is prepared or validated outside the writer re-reads the grants inside its final transaction, so a role revoked meanwhile no longer counts (BEN-71, `pipeline.Hooks.Actors`); so does `files.CreateFile`, dispatched once the uploaded file has been received (BEN-83, `pipeline.ActorRefresher`).
  - **Roles:** `role(r)` is the highest grant on `r` or an ancestor (Admin > Editor > Read-only; grants only add). Grants on missing or trashed resources are ignored. `[ADOPTED]`
  - **Minimum role per action:** every registered command and query declares its minimum role (`read_only`, `editor`, `admin` or `root`) in the registry. `access.Can` compares `role(target)` with it, and no module checks roles itself.
    - **Editor** actions: create, update, move and link folders, pages, issues and comments, plus their field commands (including folder `purpose` and page `is_template`); adding the Non-AI tag (user only); setting the AI tag (agents with `kb.SetAITag`, users with `kb.SetUserAITag`). `[ADOPTED]`
    - **Admin-unless-own** actions declare `admin_or_owner` with an owner field. They are allowed at Editor when the actor's user id equals the target's owner field, and otherwise need Admin. `[ADOPTED]`
      - Trashing a page, folder, issue or comment (owner field: `created_by`): `history.TrashItem` and `issues.TrashComment`. A non-Admin's folder trash is refused (`forbidden`, with a blocking count in details) when any live descendant has another `created_by`.
      - Restoring a trash unit (owner field: `trashed_by`): `history.RestoreWorkspaceItem`.
      - Built (BEN-46, BEN-29): these commands register at Editor, and their handlers check the owner with `access.AdminOrOwner`. The rule is one for users and agents.
    - **Owner fields:** every issue, page, folder and comment stores an immutable `created_by` user id, and every trash unit stores `trashed_by`. An agent acts as its token's user, so its creates and trashes are owned by that user.
    - **Admin** actions: settings, locks, grants and members, status, type and label management, project and workspace creation, restoring others' trash, permanent delete, the KB switch, removing the Non-AI tag `[ASSUMPTION]`, and removing the AI tag (user only). `[ADOPTED]`
    - Editors grant nothing.
  - **Visibility:** `visible(container)` is true when the actor holds a role on the container or on any container inside it. A visible container exposes its name, logo, resolved settings and visible child containers. It never exposes content, activity or member lists.
  - **Authorization:** commands are authorized only by `access.Can(actor, action, target)`. Every content, list, search, Today, activity, tree, backlink, row and event query filters with `actor.Accessible(kind)`. A disabled KB is `not_found` for content to everyone, writes and trashing included. What only manages access or trash, or removes a link, still works while it is off: KB members and role revokes, unlinking an issue from a page, and the workspace trash, which shows names and no content (owner decision 2026-12-23, BEN-48). Project members (assignee candidates) are users with `role(project)`, excluding root.
  - **Error codes:** `not_found` if the actor cannot read the target; `forbidden` if they can read it but lack the action or the adapter disallows it. The UI's denied state never names an item or container the actor cannot see.

### AD-5 — Root access is a bypass in `access`, audited daily [ADOPTED]

- **Binds:** `access`, `org`, adapters, `audit`; FR-12, FR-71
- **Prevents:** root handled ad hoc per module; unaudited root reads
- **Rule:** While instance setting `root_access` is on, `access` treats root as Admin everywhere. When root reads or writes in an org where it holds no grant (root never holds one), one root-access audit is recorded per (root session or token, org, UTC day). The adapters call `org.RootTrail` for every root request that names an organization (an `{orgId}` route, a command's `orgId`, a tool's `orgId`) before they answer it; it dispatches the internal command `org.RecordRootAccess`, which stores the day in `root_access_days` and writes the audit row once. A request whose record cannot be written fails. Listing organizations is not entering one. Grant queries for member lists, assignee pickers and sharing UI exclude root. `GET /api/v1/orgs/{orgId}` carries the setting as `rootAccess` for every member, so Settings can tell them (FR-12). Root's changes carry the root label. The `root_access` switch itself ships with the settings cascade (BEN-30).

### AD-6 — Settings resolve only in `settings`

- **Binds:** themes, branding, templates, custom attributes, KB switch, solo mode, upload limit, version retention, locks, user preferences; FR-6, FR-14..FR-19, FR-27, FR-68, FR-72..FR-77
- **Prevents:** consumers reading raw setting rows; keys set at levels the PRD doesn't allow; user preferences in ad-hoc columns
- **Rule:**
  - **The registry:** a settings registry declares each key's type, schema, default and applicable levels. Instance policies can be declared read-only. `solo_mode` is org-only. `upload_limit`, `version_retention` and `root_access` are instance-only.
  - **Resolution:** `settings.Resolve(key, at)` walks instance → org → workspace → project. The highest lock wins; otherwise the nearest level that sets the key; otherwise the default. It returns the value with its provenance.
  - **Branding (BEN-65, FEN-96).** Admin commands `org.RenameOrg` and `org.RenameWorkspace` reuse creation name rules. The instance registry owns the live organization name for lists and detail. The organization file keeps the original creation seed for recovery. Workspace names live in that file. Each rename writes one database. The settings key `logo` identifies a raster asset uploaded at exactly that level. Logos are local and cannot be locked. The boolean `allow_project_logos` cascades from organization to workspace, defaults off and honors organization locks. Project reads omit the logo and mutations are refused while disabled. The existing row remains dormant until enabled again. The header reads the logo and theme accent from the same level settings response.
  - **Theme editor (FEN-97).** Each selected level owns a local draft. The preview renders the same token mapping as the shell in a nested theme with independent type, spacing and radii. Local image URLs are revoked on replacement, reset and unmount. Apply uploads pending files to the selected scope before one whole-theme settings write. Inherited asset IDs never cross scopes. Clearing the override restores the parent value or the built-in instance default.
  - **Themes (BEN-64, FEN-95):** `theme` is a single validated object at all four levels, default `{}`. Optional `preset` selects a shipped dark surface set paired with Nucleus Light. Optional `light` and `dark` objects contain only accent, font, density, radius, cover and background. The images are canonical UUIDv7 asset references. HTTP and MCP share the registry and resolve the whole value, including provenance and locks. Signed-in screens without a container read the effective instance theme at `GET /api/v1/theme`. The separate `theme_asset` table in `instance.db` holds scoped WebP and fallback PNG images up to 2 MiB. PNG uploads must have a valid header and fit within 2560 pixels per side. The table participates in instance backup. Normal trash retains restorable images. Permanent deletion removes images owned by the organization, workspace or project.
  - **Refusals:** setting a key below a lock returns `locked`, and setting it at an undeclared level returns `validation`.
  - **Personal appearance (BEN-66, FEN-98).** Session-only `GET /api/v1/settings/appearance` and `settings.SetAppearance` return the actor’s `appearance` and `safeMode`. The command accepts either or both. A transaction sets both light and dark flags in `user_settings` for an appearance change. Neither flag set means System. The safe mode flag defaults off. The client keys the query by account and starts on System while loading. Only the login screen reads the browser’s separate login choice.
  - **User preferences** are not in the cascade: time zone, appearance, safe mode and the single-key shortcut switch, read through `settings.Reader` methods and stored in `instance.db`. Safe mode overrides the resolved theme at render. The signed-in provider suppresses contextual tokens, covers, backgrounds and header logos while the preference is unknown or on. It enables local recovery immediately and keeps recovery active if the preference write fails. It leaves the underlying settings cache and editor previews intact (FEN-99). UI layout state (content-box expanded, width toggle, collapse states) is browser `localStorage` only.
    - **Built (BEN-53):** `upload_limit` is declared instance-only, type `megabytes`, default 25, a whole number from 1 to 1024; `GET /api/v1/upload-limit` gives any signed-in user the effective limit in bytes for the client pre-check.
    - **Built (BEN-52):** the single-key shortcut switch is `single_key_shortcuts`, read through `settings.Reader.SingleKeyShortcuts` (on when never set: the store's `UserBoolOr`) and written by `settings.SetSingleKeyShortcuts`; both need a user session.
  - **Readers:** no other code reads setting rows.
  - **Built (BEN-24, BEN-38):** a project's catalog. Commands `issues.CreateStatus`, `RenameStatus`, `ReorderStatuses`, `DeleteStatus`, the same four for types, and `CreateLabel`, `RenameLabel`, `DeleteLabel`. They are Admin on the project, target the project and bump its revision. Names are 1 to 30 characters, unique per list with case ignored. A create with an existing id returns the project. Reorder takes every id once and rewrites the fixed-width ranks (`r0000`…). Delete is refused `conflict` `in_use` (with the counts `issues`, trashed ones included, and `trashed`) while issues use the status or type, unless it says where they go: `moveTo`, another status or type of the same project (else `validation` `move_to`, with the valid ids). All of them, trashed ones too, then move in the delete's own transaction, with set-based statements and not one command each (FEN-299): each gets the times, the end of its claim, the revision, the event, the version before an agent's write and the history entry (`issues.SetStatus` or `SetType`) of a normal change (`statusMove` in `internal/issues`, `pipeline.ItemChanger`), and the project its own entry. 5,000 issues take about a second for a person and 2.5 for an agent (`TestDeleteStatusLatencyGuard`). Delete is also refused `last` for a list's last entry; `last_done` for the last done-category status. Labels (`label` table, migration 0013) have one of eight colors; labels on issues come with BEN-41. Results and `issue_list` carry `labels`. Activity has a `project` item kind: the catalog commands write an `update` entry about the project (changed field `statuses`, `types` or `labels`), and `issues.CreateProject` a `create` entry. **Waits for a person (BEN-109):** `issues.SetStatusWaits {projectId, statusId, waitsForPerson}` (Admin) turns `status.waits_for_person` (org migration 0024) on or off for Today (AD-22). It is off for every status until then, new projects included, whatever template made them, and refused for a done status. Other commands that touch a project as well as an issue are still about the issue. MCP: `project_status_*`, `project_type_*`, `project_label_*`.
  - **Built (BEN-35):** `org.CreateWorkspace` (org file, Admin on the organization; API only, no MCP tool) adds a workspace with its KB and Home folder. Names follow the organization name rules (1 to 80 characters) and are unique in the organization, case ignored (`validation`, reason `name_taken`). The KB inherits `kb_enabled` (off by default). A repeat with the workspace's id returns it. It writes a `workspace_created` audit row after commit.
  - **Built (BEN-30, BEN-36, BEN-37):** the registry declares `root_access` (instance, on), `kb_enabled` (instance, org, workspace; off), `status_template` and `type_template` (instance, org, workspace; FR-16 defaults); other keys are declared with their features. Instance rows live in `instance.db` `setting`, the rest in each org file's `setting` (level, scope id, key, JSON value, locked). `settings.Resolve` is pure over the chain's rows; `CascadeReader` serves reads and `ResolveTx` reads inside a command (a new project copies its templates). Commands `settings.Set`, `settings.Clear` (revert to inherited, drops this level's lock) and `settings.Lock` (lock or unlock; locking an unset level stores its current value) need Admin on the level; instance-level changes write a `setting_changed` audit row. Refusals: `locked` below a lock (also for clear and unlock), `validation` at an undeclared level. `workspace.kb_enabled` is kept as the effective KB switch, written only by the settings store (in the same transaction for org-file changes; after commit across org files for an instance change, through the pipeline's `Committed` hook, and at startup), so the KB queries keep filtering on it. Reads: `GET /api/v1/settings?orgId&workspaceId&projectId` (none: the instance, root only), MCP `settings_read`, `settings_set`, `settings_clear`, `settings_lock`. With `root_access` off, root (`Actor.RootLimited`) keeps instance administration (users, organization creation, instance settings, seeing every organization's name) and otherwise holds only its grants; the root-access trail stops.
  - **Built (BEN-46):** custom attributes are definitions, not setting rows: they don't cascade by override but add up (the org's apply to every project, a workspace's to its projects), so they live in the issues module's `attribute_def` table (level `org` or `workspace`, scope id, name, type, options) with values in `issue_attr` (issue, attribute, JSON value), migration 0017. `issues.DefineAttribute`, `RenameAttribute`, `SetAttributeOptions` and `DeleteAttribute` need Admin on the level and target it; at most 20 apply to a project (`conflict` `limit`; a trashed workspace's attributes don't count), and a name may not repeat among those that apply to any project beneath (`validation` `name_taken`). `issues.SetAttribute` (Editor) validates by type (`validation` `attribute_value` with the type and, for select, the options; a number may come as a plain decimal string). Select options match case-ignored: changing the options respells kept values and clears the rest. Issue reads carry `custom` (values by name) and the list and view carry the `attributes` that apply. Versions keep the values by attribute id under `custom`; a restore sets the ones still defined and valid and reports the rest as skipped. Deleting a workspace or project removes its definitions and values. Reads: `GET /api/v1/o/{orgId}/attributes[?workspaceId]`, MCP `attribute_list`; writes MCP `attribute_define`, `attribute_rename`, `attribute_set_options`, `attribute_delete`, `issue_set_attribute`.

### AD-7 — Content is stored as a Nucleus block tree [ADOPTED]

- **Binds:** pages, issue descriptions, comments, versions; FR-22..FR-30, FR-48, FR-58, FR-61
- **Prevents:** the storage contract tied to TipTap's JSON; future blocks forced into Markdown syntax
- **Rule:** Page content, issue descriptions and comments are stored as a Nucleus block tree. It is defined in `internal/doc`, carries a `schema_version`, has a stable UUIDv7 id on every block, and is close to ProseMirror JSON. Schema changes are versioned migrations of stored trees. Markdown is never the source of truth. Interactive HTML is a distinct `htmlBlock` whose unmarked source text is stored in the tree and has its own stable block id. Page names and issue titles are metadata, never part of the tree or of the Markdown body.

### AD-8 — One converter, in Go [ADOPTED]

- **Binds:** `internal/doc`, MCP reads and writes, paste, search text, links
- **Prevents:** two parsers disagreeing on the dialect
- **Rule:** `internal/doc` is the only code converting between the tree and canonical Markdown, in both directions. The browser exchanges ProseMirror-shaped JSON matching the tree. Pasted Markdown or HTML is converted through a server endpoint, which sanitizes HTML and drops styling. MCP writes are parsed and normalized, so reads always return canonical Markdown. When Markdown replaces existing content, block ids are preserved by an LCS diff over (block type, normalized text). Matched blocks keep their ids, a block edited in place at the same index with the same type keeps its id, and other blocks get new ids. Id-preservation cases are part of the golden corpus.
- **Built (FEN-83):** `POST /api/v1/paste/markdown` (session and CSRF token, like a command; raw body is the Markdown, at most 4 MiB) answers `{doc}`: `kb.PasteMarkdown`, which runs `doc.FromMarkdown` with a nil resolver (no key, page path or file is resolved, so they stay plain links or text) and gives every block a fresh id. It writes and reads nothing; `adapter/http` reaches the parser through `kb`, never `doc`. The editor (`web/src/editor/paste.ts`) sends plain-text pastes that look like Markdown (a heading, list or task item, fence, table separator or quote line, or a `[text](url)` link) when the clipboard holds no structured HTML, the target is not code and the paste is not the editor's own copy (`data-pm-slice`); it inserts the tree through ProseMirror's paste at the paste's position (mapped through later edits), and pastes plain text on failure or after 5 s. Clipboard HTML from elsewhere is cleaned in the browser, in an inert `DOMParser` document, before the schema parses it (scripts, styles, embedded content, form controls, comments and handlers removed; `style` kept only for bold, italic and strike-through, `class` only for `language-*`); the schema then keeps only safe links and https images. The server never parses HTML.

### AD-9 — Every block and inline type declares its Markdown projection

- **Binds:** every block and inline node type, now and later; FR-24..FR-30, FR-34
- **Prevents:** a type agents cannot read, or one destroyed by an agent's Markdown write
- **Rule:** Each type is registered with one projection kind:
  - **Round-trippable** types have golden corpus cases in both directions. Mermaid is a round-trippable fenced `mermaid` code block.
    - **Built (BEN-55):** a Mermaid block is a `codeBlock` with `language: "mermaid"`: no new type and no schema change. Its source is byte-exact through the editor, MCP, Markdown and versions; any fence (`~~~mermaid` included) reads back as a backtick fence, longer than any backtick run inside (corpus `mermaid`, `agent/mermaid-tilde`, `idpreserve/mermaid-edit`).
  - **Reference** types keep their data in their own entity. In Markdown they appear as a `:::type{id=…}` directive plus a read-only preview, and they are edited only through dedicated commands and MCP tools. A Markdown write that omits a reference directive does not delete the entity.
  - **Inline references** (page link, section link, issue chip) store only the target id, plus the heading block id for section links. They render their display (title, key, status) from the target's current row, and project as `[text](nucleus://page/<id>#<block_id>)` or `[KEY](nucleus://issue/<id>)`. The converter resolves a written `PREFIX-N` or page path to an id on write.

  An `htmlBlock` projects as a fence with its source between the lines, byte for byte: `:::html`, the HTML, `:::`. The fence is longer than any run of colons that starts a line of the source. A source text can't hold exactly (a carriage return, NUL or invalid UTF-8), or one inside quotes or lists that is deep, very long or has blank lines of spaces, projects as `:::html{base64=<UTF-8 source>}` then `:::`. Both forms are read. The parser takes the body as raw lines, so nothing in it is a heading, section or directive. An unclosed block, or one whose body opens another directive with as many colons, is refused as `validation`; other attributes and bad base64 are dropped with `malformed_html_directive_dropped`. One block holds at most 512 KiB of source: every content write refuses a larger one (`too_large`, reason `html_block`) unless the item already holds it unchanged, and restoring a version is exempt. A normal fenced `html` code block remains a code block. Converters never execute the payload.

  **Built (BEN-111):** a `taskList` has an optional attribute `choice`: `one` or `any` makes it a choice list, and a list of things to do leaves it out, so older trees keep their bytes. A choice list projects as its list between `:::choose-one` or `:::choose-any` and `:::`. Longer fences are read, never needed. A fence that isn't closed, or holds anything but one task list, is refused as `validation`; attributes on it are dropped with `choice_attributes_dropped`. The kind covers a list's own items: a task list nested in one is a list of its own, of things to do unless it has a fence.
  - **One choice:** `doc.Validate` refuses a `one` list with two ticked items, naming both, so every content write, template copy and restore is covered. `issues.CheckCriteria` ticks in place of the last choice, and refuses two items of one such list (`validation`, reason `choose_one`). The editor does the same for clicks, keys and edits that join lists.
  - **Choices done:** `choices_done` (org migration 0026) holds at most one mark per page or issue: who (user, actor kind, client, the agent's identifier), when, and `digest`, a SHA-256 over each choice list's kind and its items' own texts and ticks (`doc.ChoicesDigest`). `kb.SetChoicesDone {pageId, done}` and `issues.SetChoicesDone {issueId, done}` (Editor, users and agents) set, replace or clear it. They bump `revision` only, record no version and write activity (changed field `choicesDone`, with who marked as the value). Marking an item without a choice list is refused (reason `no_choice_list`). Page and issue reads return `choicesDone` with `current`, which compares the digest with the stored tree: nothing updates the mark on a content write, so a restore needs no rule of its own. A copy from a template has no mark, and a permanent delete removes it.

  A type without a registered projection fails the corpus test.

### AD-10 — Two counters: `revision` and `content_revision`

- **Binds:** pages, issues, folders, events, client; FR-60, FR-66, NFR-7
- **Prevents:** attribute writes making content autosaves stale; stories comparing timestamps or hashes
- **Rule:**
  - **Two counters:** each item carries `revision`, bumped by every write that changes its row, and `content_revision`, bumped only by writes that change its tree (autosave, Save, agent content write, section edit, content restore).
  - **Content writes** name `base_content_revision`. A mismatch returns `stale_revision`, whose details carry the latest `content_revision` and content.
  - **Field writes** (AD-12) name `base_revision` for the record only.
  - Events carry both counters.

### AD-11 — Versions are created only by declared policy

- **Binds:** `history`, every command's `History()`; FR-63, FR-66..FR-68
- **Prevents:** unversioned agent writes; versioned autosaves; reverts that lose autosaved work; restores that bypass constraints
- **Rule:**
  - **What a version is:** a full, compressed snapshot of the item's tree and attributes. It records `kind` (`save`, `agent`, `pre_write`, `kept_unsaved`, `restore`), the author label (`User` or `User (Client)`), and the `revision` and `content_revision` it captures.
  - **When versions are made:**
    - a user Save, skipped if unchanged since the last version
    - every write by an agent actor
    - a restore
    - before an agent write or a restore, if the item's current state has no version: a `pre_write` version attributed to its last writer
  - **`KeepAsVersion`** is a `history` command that inserts a `kept_unsaved` version of the tab's tree at its base position. It never changes the item, bumps nothing, skips the stale check and emits only a history event.
  - **Restoring a version** is decomposed by the pipeline into one strict content write plus one field command per differing attribute. Each runs through its own handler and constraints, and fields that fail are skipped and listed in the result. A page restore never changes the page's folder; a name conflict keeps the current name.
  - **Pruning:** the hourly pruning job resolves the read-only instance `version_retention` policy (three days through v1) and prunes older versions while preserving the current state. After a restore, age counts from the later of `created_at` and `restored_at`.
  - **Not versioned:** comments and autosaves.

### AD-12 — Conflict scope: content is strict, fields are last-write-wins [ADOPTED]

- **Binds:** `issues`, `kb`, client; FR-41, FR-42, FR-44, FR-49, FR-60, FR-66
- **Prevents:** an agent's attribute change forcing a reload of text being typed; inconsistent conflict rules per field
- **Rule:**
  - **Strict:** content (page tree, issue description) is checked against `content_revision`.
  - **Field-level:** everything else is a field-level command, never rejected for staleness, last write per field wins:
    - issue title, type, status, assignee, priority, labels, due date, parent, custom attribute values and `rank`
    - page and folder name, parent folder, tags, `purpose` and `is_template`
  - **Constraints** are still enforced: sub-issue cycles, unique names in a folder, valid status, type and label sets, assignee membership. A violation returns `conflict` or `validation`.
  - **Manual ordering** (issues in a list or column, statuses) is a fractional-index `rank` string set by a `Reorder` field command.
    - **Built (FEN-107):** `issue.rank` (migration 0022, index `issue_project_rank`) is one order per project, shared by everyone, compared as text with equal ranks newest first. A rank is a 12-digit whole number plus an optional base-62 fraction. New issues take the next whole number on top; trashed issues keep their rank and come back to their place; existing issues started newest first. `issues.Reorder {issueId, after?, before?}` (Editor) names neighbours by id or key and the server computes the rank inside the write transaction. Between two neighbours, the issue moves as little as it can past issues a filter or column hides; an unknown neighbour is left out (`not_found` `place` when none is left). `issue_list` and the HTTP list sort by `manual`.
    - **Exceptions:** a move bumps the issue's `revision` but creates no version, and restoring a version doesn't move the issue (AD-11): the order belongs to the project. When a gap has no room left (a rank over 64 characters, or equal ranks), the command rewrites the project's ranks in the same order without bumping the other issues' `revision` (AD-10) and answers `respread: true`. A list read page by page in manual order holds a rank as its position, so a respread between two pages can repeat or miss issues: an API or MCP caller starts that list again.
  - **Exception, claims** (BEN-108): who is working on an issue is decided first come, first served, not last write wins.
    - `issue_claim` (org migration 0023) holds at most one claim per issue: the holder (user, actor kind, client, the agent's identifier from AD-18), `place`, `claimed_at` and `last_write_at`. `issues.ClaimIssue {issueId, place?, takeOver?}` and `issues.ReleaseIssue {issueId}` (Editor) decide in the write transaction, so of two claims at once one is refused: `conflict` `claimed`, with the claim. They bump `revision` and write activity (changed field `claim`), and record no version.
    - The same holder claiming again renews; a different place makes the same identifier another holder. A claim is **quiet** when its holder hasn't written to the issue for 12 hours. With `takeOver` a person takes any claim, an agent only a quiet one. A person releases any claim, an agent only its own.
    - `issues.SetStatus` into a done-category status ends the claim, and a done issue can't be claimed (`conflict` `done`). Every status change goes through it, a restored version's too.
    - The holder's last write comes from the pipeline's written step (`RegisterWritten`), told of each successful command's target and affected items, so an upload or a comment counts. It bumps nothing and sends no event. A write without an identifier counts when the user and client fit.
    - The Go step of 0023 made claims from the texts of the workspace attribute "Claimed by" on open issues. The attribute stays. Such a claim has no user until its agent renews it.
  - **Exception, ticking criteria** (BEN-23, owner decision 2026-12-09): `issues.CheckCriteria` (`issue_check_criterion`) sets the `checked` state of named task items without a base revision. It is a targeted toggle applied to the latest tree inside the write transaction, so the last write wins; it bumps `content_revision` only when an item changes, and is versioned like any agent content write. In a choose-one list (AD-9) it also clears the item ticked before.

### AD-13 — Idempotency and identity

- **Binds:** every command, links, keys; FR-15, FR-39, FR-42, NFR-13
- **Prevents:** duplicates on retry; links broken by key changes; two id schemes
- **Rule:**
  - **Commands:** every command carries a UUIDv7 `command_id`. `Dispatch` stores the result and a payload hash per `command_id` in the command's file, for 7 days. A replay returns the stored result, and a replay with a different payload hash returns `validation`. A create whose client-generated UUIDv7 entity id already exists returns that entity.
  - **Identity:** an issue's UUID is its identity; `PREFIX-N` is display only. The per-project counter never reuses a number. Project prefixes cannot change after creation. Issues do not move between projects in v1.
  - **References:** all references store ids, never keys or names.

### AD-14 — Safety guards run in the pipeline

- **Binds:** `pipeline`, MCP; FR-21, FR-38, FR-62, FR-64
- **Prevents:** a tool or endpoint forgetting a guard; bypassing Non-AI through a parent folder
- **Rule:**
  - **Actor kind:** `agent` exactly when authenticated by access token, `user` when authenticated by session cookie.
  - **The Non-AI guard** applies to agent creates, updates, moves, trashes, restores and AI-tag sets. It refuses with `non_ai` if the target, its old or new parent chain, or any descendant has an effective Non-AI tag (nearest tag wins).
  - **Actor-kind commands:** adding or removing the Non-AI tag, removing the AI tag, and permanent deletes are accepted only from `user` actors. `kb.SetAITag` is accepted only from `agent` actors. Users set the AI tag in the web UI with `kb.SetUserAITag`, accepted only from `user` actors (owner decision, 2026-11-28). Agents restore only pages, folders, issues and comments that their user trashed, whatever the user's role, and only where the user may still do it (owner decision 2026-12-24, BEN-29). Containers are trashed and restored by users only.
  - **Locks:** writes below a setting lock return `locked`.
  - **On a restore**, the Non-AI guard judges the trashed item, everything in its trash unit and every folder above it, trashed or not (BEN-29).
  - **What MCP never offers:** Non-AI tag, AI-tag removal, setting, member, role, token, container-trash or permanent-delete tools. Its only tag tool is `kb_set_ai_tag`. Linking to a Non-AI page is allowed.

### AD-15 — Events are invalidations from two outboxes

- **Binds:** `pipeline`, `events`, client; NFR-7, FR-10, FR-66
- **Prevents:** announcing uncommitted writes; content or permission leaks through events; open streams keeping revoked access
- **Rule:**
  - **Org events:** each affected item of a committed org command appends an event to that file's outbox in the transaction. The event carries kind, id, `revision`, `content_revision`, `origin_tab`, changed fields, and the old and new container ids. It never carries content.
  - **Instance events:** instance commands append to `instance.db`'s outbox. `access_changed` covers grants, deactivation and token or session revocation; `instance_changed` covers instance settings and the org registry.
  - **Delivery:** after commit, `events` delivers each org event to that org's streams when the stream's actor can access the old or the new container.
  - **Streams follow access:** a stream rebuilds its Actor on every `access_changed` for its user, and at least every 60 s. A stream whose user lost access to the org gets `resync` and is closed. A stream whose session or token was revoked is closed outright.
  - **One stream per tab** for the current org. Reconnect resumes by `Last-Event-ID` while the event is still in the outbox; otherwise the server sends `resync`.
  - **Built (BEN-58):** both databases keep up to 2,048 committed invalidations. `GET /api/v1/o/{org}/events` uses a browser session, polls every 600 ms and rechecks the session and access before delivery and at least every 20 seconds. The cursor records a sequence in each database. Either replay window expiring requests a resync. Per-user instance changes are filtered before delivery. A trashed scope can request a resync without exposing its identifier. Shutdown closes the streams before the server drains.

### AD-16 — Client data layer: rows plus id lists in TanStack Query, one command queue

- **Binds:** `web/`; FR-39, FR-40, FR-46, FR-47, FR-50, FR-66, NFR-7, NFR-13
- **Prevents:** screens fetching or mutating their own way; row copies drifting; whole-cache refetches; false changed notices from a tab's own writes
- **Rule:**
  - **Rows** are cached once per entity: `issueRow`, `issueDetail`, `pageMeta`, `folder`, `pageContent`.
  - **Lists hold ordered ids only**, cursor-paginated: `issueList(project, view)`, `today(org, scope)`, `tree(workspace)`, `backlinks(page)`, `activity(ws, filters)`. List responses carry ids plus rows, seeded into the entity keys.
  - **What a screen says about a whole list comes from the server** (BEN-107), never from the pages loaded so far: `issueOverview(project, view, issue)` (`GET …/projects/{projectId}/issues/overview`, `issues.Reader.Overview`) gives the open count, the total, the count per group, the issues done in the last 7 days, and an issue's position and neighbours in the order the list or the board shows. Its order must match `issueView.ts` and `issueNesting.ts`; `large-projects.spec.ts` compares them. This tab's own changes go on top at once: `issueChanges.ts` remembers what each change replaced until a read that started after the server answered it. An issue screen uses its rows instead once they are all loaded. Guard: `TestOverviewLatencyGuard` (5,000 issues in one project, every sort and group; goal 100 ms, guard p95 300 ms).
  - **Criteria on board cards** (FEN-325): the list read (`issues.Reader.ScreenIssues`) sends how many boxes under Acceptance criteria are ticked, never the description. The count is made from the stored description and kept in memory by issue and content revision, so only the first read after a start or a change pays for it. A row without `criteria` comes from a read that didn't count. Guards: `TestCriteriaLatencyGuard` (200 issues), `TestDoneSinceLatencyGuard` (50,000 issues in one project).
  - **`folder` and `pageMeta` rows are never garbage-collected**: the tree model reads them from the cache without observing them, so a row dropped while `tree(workspace)` kept its id emptied Home in the rail (FEN-162). They leave only when removed (trash, `not_found`, sign-out).
  - **A `tree(workspace)` read keeps what this tab created while it was under way**: its answer may predate the create, and this tab's own events never read the tree again (FEN-219).
  - **The command queue:**
    - All writes go through one queue: FIFO per org, one command in flight per target item, and a command that depends on an unacknowledged create waits for it. New issues of one project go one at a time, so their keys follow the order they were added (FEN-202).
    - Pending content writes to one item are coalesced into the newest tree. Each one's base is taken at send time from this tab's last acknowledged `content_revision`.
    - Commands persist in IndexedDB until acknowledged. Network and 5xx failures retry with the same `command_id`. Other rejections roll back, except a rejected create, which stays as a failed row offering Retry or Discard.
    - A replayed command found stale at startup becomes `KeepAsVersion`.
    - `CommandQueue` (`web/src/data/queue.ts`) alone owns the queued commands and their order. The modules it uses own no command: `queueStorage` (stored copies, backups, deletions, storage errors), `queueAdoption` (commands of closed tabs), `queueRecovery` (exports), `queueEntries` (making and ordering), `queueRetry` (error classes, backoff) and `tabLocks`. Files in `web/src/data` import each other without cycles.
    - `KbData` (`kb.ts`) and `IssuesData` (`issues.ts`), one of each per query client, are what the screens use. Behind each, one module owns the unsaved text (`pageDrafts`, `issueDrafts`): the acknowledged revisions, newer reads waiting to be taken, and stale and kept copies. The others change cached rows (`kbTree`, `issueCache`), read (`pageRead`, `issueRead`, `issueLists`), or hold the queue's handlers for creates and field changes (`kbCreates`, `kbFields`, `issueCreates`, `issueFields`, `issueRestore`). `UndoLog` (`undo.ts`, as `kb.undo`) takes back the last status change, move or trash with ordinary commands through the same queue, after comparing each item with what the change left. A command whose `meta.follows` names a refused one is dropped with it.
  - **Events:**
    - Coalesce within ~150 ms, then refetch changed rows in one `GET /api/v1/rows`.
    - A row that comes back `not_found` is removed everywhere.
    - A list refetches its ids only when the changed fields intersect its filter, sort or group fields, per the one invalidation map in `web/src/data`.
    - On `access_changed`, discard and refetch the title index, every list and every open row.
    - Off-screen keys are marked stale only.
  - **Browser storage:** the title index and query cache live in memory; IndexedDB holds only the command outbox. Sign-out clears both, and first records a sign-out marker in localStorage (user id and the time in outbox `seq` units): whatever that user queued up to then is never read or sent again, and a deletion that failed is retried at the next start (FEN-103). localStorage also holds the ids of the pages and issues opened last, per organization, for the link suggestions; sign-out deletes them (FEN-300).
  - **Single path:** components never call `fetch`.
  - **Built (FEN-89):** the client coalesces live events for about 150 ms and invalidates the affected TanStack Query rows and list families. The existing authorized query functions fetch and seed those rows. Resync and access changes refresh organization-scoped queries. A version's snapshot never changes, so only those two read it again, and a refused read of one is not retried (FEN-210).
  - **Phone navigation (FEN-92)** uses the same TanStack Router destinations, workspace context and access checks as the rail. The Projects tab uses the existing per-workspace project preference. New issue sends a focus request to the project’s quick add, which owns creation through the existing queue.

### AD-17 — The changed-item notice is decided in the client

- **Binds:** editor, issue view; FR-66, UJ-2
- **Prevents:** autosave overwriting newer content; lost local edits; notices caused by the tab's own writes
- **Rule:** When an event for an open item carries a `content_revision` above the editor's base and an `origin_tab` other than this tab, the client shows the changed notice and pauses autosave. A `stale_revision` whose newer revision came from another tab takes the same path. Before reload, a tab with local changes sends `KeepAsVersion`. Every write carries the tab's `tab_id`.
  - **Draft recovery (FEN-89):** if `KeepAsVersion` fails during Reload, the editor keeps the current draft and offers Retry. Once the keep succeeds, Reload shows the latest authorized content.

### AD-18 — Adapter contracts

- **Binds:** `adapter/http`, `adapter/mcp`; FR-56..FR-65
- **Prevents:** divergent endpoints, tool semantics, error codes or batch behavior
- **Rule:**
  - **HTTP:** writes are `POST /api/v1/cmd/<module>.<Command>`, reads are `GET /api/v1/...`. `/api/v1` accepts only session cookies. Two POSTs are not commands, and both take the session and the CSRF token: `POST /api/v1/o/{orgId}/files` (upload) writes through the pipeline, and `POST /api/v1/paste/markdown` (convert pasted Markdown to a tree, AD-8) writes nothing.
  - **MCP:** streamable HTTP at `/mcp`, stateless mode, accepting protocol revisions 2025-11-25 and 2026-07-28, and bearer tokens only.
    - Tools are named `<module>_<verb>` and wrap the same commands and queries.
    - The agent label is `User (Client)`: Client is read from the request's `clientInfo` on every call, falling back to the token name.
    - An agent may name itself in the `Nucleus-Agent` request header (BEN-108), such as "Claude Code on MACHINE-A", because agents on several computers can share a token and a client name. It is self-reported and unchecked: it tells claims apart (AD-12) and never enters a permission decision (AD-4). It is cleaned, cut to 200 characters and carried as `access.Actor.Agent`.
    - Responses are paginated, with a byte budget and a cursor. A folder read returns pages up to the budget plus a cursor.
  - **Skills** are the pages of the folder named `Skills` directly under Home. They're exposed as MCP prompts, plus a `kb_list_skills` tool for clients without prompt support.
  - **Bulk create** is one atomic `issues.CreateIssues` command with up to 100 items in one org file. Items reference earlier ones by client id. The whole batch is accepted or rejected, with per-item details. Its descriptions hold at most 8 MiB of Markdown together (BEN-68: `too_large`, reason `batch_markdown`), the preparation budget, so none is parsed in the writer.
  - **Errors:** every adapter returns `{code, message, details}` using only these codes:

    | Code | Used when |
    |---|---|
    | `unauthenticated` | No valid session or token |
    | `not_found` | Can't read the target (AD-4), or the item doesn't exist |
    | `forbidden` | Can read the target but lacks the action, or the adapter disallows it |
    | `stale_revision` | Content write against an old `content_revision` |
    | `validation` | Bad input; includes valid values (FR-59) or section candidates |
    | `conflict` | A domain constraint was violated |
    | `locked` | Write below a setting lock |
    | `non_ai` | Agent write under a Non-AI tag |
    | `trashed` | The target is in the trash |
    | `too_large` | Over the upload or batch limit |
    | `rate_limited` | Sign-in rate limit hit |
    | `unavailable` | Setup required, org upgrading, or restore running |

### AD-19 — Users are never hard-deleted

- **Binds:** `access`, every cross-file user reference
- **Prevents:** dangling user references (no foreign keys across files)
- **Rule:** Users are deactivated, never deleted; deactivation (`org.SetUserActive`) and activation emit `access_changed`, so the user's open streams end at once. User ids are permanent, and org files reference users by id only.

### AD-20 — Attachments are content-addressed and served through `access`

- **Binds:** `files`; FR-25..FR-27, FR-73
- **Prevents:** files reachable without a check; script executing from uploads; files deleted while still referenced; orphaned blobs
- **Rule:**
  - **Storage:** blobs are stored at `data/orgs/<org_id>/files/<sha256>`. A blob is written to a temporary name, fsynced and renamed to `<sha256>` before its metadata row commits.
  - **Serving** goes only through an endpoint that checks the referencing item with `access`. Responses send `X-Content-Type-Options: nosniff`. Only raster images (PNG, JPEG, WebP, GIF, AVIF) are served inline; everything else, SVG included, as `Content-Disposition: attachment`.
  - **Uploads:** the client checks the upload limit first, the server enforces it while streaming (`too_large`), and video files are refused. Theme images are resized and compressed in the browser before upload.
  - **Cleanup:** the job deletes a blob only after no current content, retained version or trash unit has referenced it for 24 h (tracked by `unreferenced_since`).
  - **Built (BEN-53, FEN-81, FEN-82):** the `files` module (it imports no other domain module) keeps one `file` row per upload in the org file (migration 0019: id, sha256, cleaned name, content type, size, owning page or issue, creator, `unreferenced_since`); blobs are shared by sha256. `files.Uploader` is the one upload path for HTTP and MCP: Editor on the live owning item before any byte is written (else `forbidden` or `not_found`), video refused (`validation` reason `video`: declared `video/*`, extension, or sniffed), `too_large` with `details.limit` in bytes (Content-Length first, then while streaming), blob written temp → fsync → rename → dir fsync by `store/sqlite`, then `files.CreateFile` dispatched (Editor, targets the item, no version or activity). The command reads the blob's hash, size and type only from the uploader's context, so the generic command route cannot make a row (`validation` reason `upload`); under the writer lock it checks the item is live and the blob still exists (`unavailable` reason `retry` if a cleanup raced it). Serving (`GET /files/{org}/{file}?page=|issue=`, session only) and metadata (`GET /api/v1/o/{org}/files/{file}?page=|issue=`) need read access to the named live item and that the item references the file (its own upload, its current content, a retained version, or an issue comment); anything else is `not_found`. Responses carry `nosniff`, `Content-Security-Policy: default-src 'none'; sandbox` and `Cache-Control: private, max-age=300`; sniffed PNG, JPEG, GIF, WebP and AVIF are inline, all else `application/octet-stream` as an attachment with its name. Because a reference makes a file servable through the item, every content writer checks references at write time with the one predicate `files.MayUse`/`files.CheckRefs` (`kb` page create, content, section and `kb.LinkPage`; `issues` create, description, section, criteria and comments; `history.KeepAsVersion`, whose kept tree is a retained version), whichever route sent it (web, `/api/v1/cmd`, Markdown API, MCP). Each file id the new tree names (`nucleus://file/<id>` anywhere, text included, or `"fileId":"<id>"`) that the item's previous content did not, and that has a `file` row, is allowed only if the item owns it or already references it (as Reader counts: content, live comments, retained versions), or the actor can read its owner, or the actor can read another live page or issue that references it (scanned only when the owner check fails: current content and comments first, then versions). Otherwise the write is refused `validation` reason `file_ref`, naming nothing about the file (`not_found` would read as the item gone); an id with no row is left as an unknown file. `kb` and `issues` import `files` for the check (their ports embed `files.RefPort`); `history` uses `files.TxRefs`. The server's template copy skips it (the actor reads the template), and a version restore passes it (the version is the item's own). Markdown writes keep `:::attachment{id}` only for files `files.MayUse` allows (`doc.FileResolver`), so an attachment copied from a template-made page is kept, and others are dropped as unknown. Agents upload with MCP `file_upload` (base64; the MCP body cap is 48 MiB). The hourly `cleanup_files` job scans page content, issue descriptions, comments (trashed too) and every version snapshot, marks and clears `unreferenced_since`, deletes rows unreferenced for 24 h, then blobs no row names, and orphan or temporary blobs older than 24 h.

### AD-21 — Backup, restore, upgrade and version skew

- **Binds:** `store/sqlite`, `cmd/nucleus`, `deploy/backup.sh`, `deploy/backup.ps1`, `web/` service worker; FR-83, FR-84, NFR-12
- **Prevents:** unrestorable backups; upgrades with no way back; stale UI bundles writing an old command schema
- **Rule:**
  - **Backup:** on request only (`nucleus backup --out PARENT` or root’s Instance settings → Backup). Local is the default. The operator manages retention. A set holds:
    - a consistent online snapshot of every SQLite file, taken inside `store/sqlite` with `VACUUM INTO` on a read-only connection with `synchronous(FULL)`: `instance.db` first, then every `active` or `trashed` org in that snapshot's registry, located through `OrgFilePath` (never `deleting` orgs or `quarantine/`);
    - only the blobs the snapshot references, each checked against its `<sha256>` name (a missing one fails the backup), and `certs/`;
    - a Markdown rendering of each page, made by the `backup` domain module through `doc` (see **Pages as Markdown** below);
    - a manifest with `manifest_version`, each file's size, SHA-256, kind and schema version, and the binary version. Its one-field-per-line layout, which the helpers read without a JSON parser, is part of the format.
  - **Backup rules:** it never takes `.lock` and never migrates or writes the live files. It runs as the data folder's owner, because a read-only open creates `-wal`/`-shm` side files that `serve` must be able to open. It refuses a folder holding `.restoring`, writes the set outside `data/`, and reports failure by its exit status and message. A set is consistent per file, not across files; startup and `access` accept cross-file skew. The commands live in `cmd/nucleus`, which wires `store/sqlite` directly. `deploy/backup.sh` and `deploy/backup.ps1` copy a set off the host.
  - **Pages as Markdown (BEN-104):** `internal/backup` writes `pages/<organization>/<workspace>/<folders>/<page>.md` and `pages/README.md` into the set. `store/sqlite` gives it the set's own snapshots to read (`backup.Source`) and a function that writes one file, so the pages match the databases beside them and the live files are not read again.
    - *Text:* the stored tree through `doc.ToMarkdown`, as `kb_read_page` returns it. `doc.RelinkFiles` first points images, links and attachments at the blobs in the set by relative path; a file the set lacks keeps its `nucleus://file/` address. Links to pages and issues stay.
    - *Scope:* every page that isn't in the trash, a switched-off knowledge base included; no organization or workspace in the trash, and no issues.
    - *Names:* one function makes a name safe for macOS, Linux and Windows. Names are compared ignoring case and Unicode form, folders and files of a folder together; those that clash get the end of their UUID, whatever the order. A path in the set has at most 200 bytes; folders past that move to `_deep`. The writer refuses any path outside `pages/`.
    - *Failures:* a page that can't be rendered is counted (`pages_missing` in the manifest, the command's error output, `/api/backup`) and named in `pages/README.md` only. A page whose name the file system refuses goes to `pages/_other/<id>.md`. A write that fails there too, such as on a full disk, fails the backup. Logs hold counts, never names: an error about a file in `pages/` leaves out its path.
    - *Format:* the manifest lists the files and is version 2. Restore checks them and doesn't copy them. An older binary refuses version 2 before it writes. Files that an app adds to `pages/` don't count as extra, nor do those of file managers anywhere (`.DS_Store`, `._*`, `desktop.ini`, `Thumbs.db`). Paths in `pages/` are compared in one Unicode form, since a copy to another disk can change it.
    - *Cost:* names of one workspace and the tree of one page are in memory at a time. Files are written first, then flushed several at a time.
  - **Root backup settings (BEN-75, FEN-135):** a root session can start one backup at a time and view its status through `/api/backup`. Writes require the session CSRF token and obey the data epoch. Both destinations use the same online snapshots. The optional S3 adapter uses a saved endpoint, region, bucket, prefix and credentials stored in a private file outside the live data and set. The API returns destination metadata and whether credentials are saved. Outbound requests use HTTPS with redirects disabled and dial validated public addresses. S3 uploads data first and the manifest last under a fresh prefix. To restore, download the entire set and use the local restore command.
  - **Restore:** restores the whole set into an empty data folder, matching it exactly, sessions, remembered browsers and access tokens included. `.lock` is an exclusive OS lock that `serve` and restore each hold for their whole run: `flock` on Unix, `LockFileEx` on Windows, on one byte past the end of the file so the pid it holds stays readable; the shared lock restore's pre-check takes works the same way. Restore refuses a set that does not match its manifest or has a schema its binary cannot open (newer, or inside a merged range). It writes `data/.restoring` first and removes it last; `serve` refuses to start while it exists. Older schemas migrate forward when opened.
  - **Data epoch:** restore writes a new data epoch (UUIDv7) and `restored_at` to `instance.db`. Every API response and SSE stream carries the epoch. A client that sees a different epoch discards its cache and outbox without replaying and reloads, and `events` answers a `Last-Event-ID` from another epoch with `resync`.
  - **Built (BEN-61, FEN-91).** Manifest versions 1 and 2 and legacy sets without a version receive the same registry, snapshot and blob checks. Restore syncs the marker and its directory before copying. It opens and migrates the instance database, replaces the singleton in `data_epoch` (migration 0012), then removes the marker after syncing the data. An interrupted copy requires a fresh empty destination. Backup checks for the marker after observing the instance file. An existing instance file rules out a new restore starting in that directory, and the marker identifies a restore already underway.
  - **Browser protocol.** `X-Nucleus-Data-Epoch` accompanies responses, including errors. Browser writes echo it. A mismatch returns 409 before dispatch, as does an unversioned tab write after restore. Only a never-restored instance advertises `X-Nucleus-Data-Restored: false` for adoption of pre-upgrade edits. SSE IDs take the form `epoch.instance.org`. The browser checks the first frame before retrying queued writes. Tabs share the epoch through local storage and stamp IndexedDB records and close-time backups to fence late writes. API reads capture the shared epoch before sending so delayed responses cannot reverse another tab’s update. Cleanup removes only the outgoing epoch and legacy edits, preserving drafts from subsequent restores.
  - **Upgrade:** a new binary never backs up by itself: the owner takes a backup before upgrading. Each file migrates when opened; an unmigrated org returns `unavailable`. There are no downgrade migrations: rollback is the previous binary plus that backup.
  - **Schema scripts (BEN-92).** Each kind of file has one v1 script (`0001_0014_v1.sql` for the instance, `0001_0022_v1.sql` for organizations), then one for each release. A sprint script has one number (`NNNN_name.sql`); a release merges its sprint scripts into one named with the inclusive range it replaces (`NNNN_NNNN_name.sql`) and keeps the last number, so a file already there skips it. The scripts of a kind cover every version from 1 exactly once; gaps and overlaps are refused. A file inside a merged range is refused `unavailable`, and a set that holds one is refused by restore before it writes, both naming the build that can upgrade it (for v1, commit `8a97b1f`). Every file must therefore be at the newest version before a merged release is deployed, trashed organizations included: those migrate only when opened. "Migration NNNN" elsewhere in this document names a script from before v1, which that commit still has.
  - **Built (BEN-53):** backup copies from `orgs/<id>/files/` only the blobs named by the org snapshot's `file` table, each verified against its sha256 name; a missing blob fails the backup naming the file, unless the hourly cleanup deleted it after the snapshot: when no `file` row of the live org file (read-only) names that sha256 any more, the blob is left out and its rows are deleted from the set's own snapshot (rollback journal, no side files), so the set restores as if the cleanup had run first; a blob still named is retried once (a re-upload may have written it again) and otherwise fails. Stray files in the folder are not copied.
  - **Installed shell (FEN-94, FR-81).** The production worker precaches only exact same-origin, content-hashed script and style URLs from the built entry HTML. Navigation and dynamic routes stay on the network. A new worker retires only earlier Nucleus shell caches after old clients close. The server derives `X-Nucleus-Build` and the HTML build marker from the binary version and entry HTML. Every signed-in route starts outbox adoption, including accounts without organizations. Reload waits for adoption, queued saves, durable deletions, conflict writes and direct writes. Only an untouched tab can reload automatically on a mismatch in its initial session read. Later mismatches offer Reload so a foreground draft, including a refused comment, stays intact. Sign-out immediately invalidates reload readiness. Failed entries or storage errors hold the reload. Restore takes precedence.
  - **Version skew:** every API response carries the build version. The service worker precaches the static shell only and never caches `/api`, `/events`, `/mcp` or `/files`. On a version mismatch the client waits for its outbox to drain and protects foreground edits as described above. Command payloads are versioned, and the server accepts the previous payload version.

### AD-22 — Time and Today

- **Binds:** `issues`, Today, MCP; FR-41, FR-50
- **Prevents:** server, browser and MCP disagreeing on what is due today
- **Rule:**
  - **Formats:** timestamps are UTC RFC 3339; a due date is a plain calendar date.
  - **Today and overdue** are computed on the server against the user's time-zone preference (AD-6), which is seeded from the browser at first sign-in. The UI and MCP use the same rule.
  - **First seed:** the validated IANA zone is stored once per user in instance.db; later sign-ins do not replace it. Before a preference exists, the server uses UTC and the UI labels that fallback. MCP reads the token owner's preference.
  - **Rollover:** Today responses include `rolloverInMs`, the server-calculated remaining time until the next local midnight. The screen refreshes by that boundary and when the window regains focus; failed queued creates remain recoverable if the read is unavailable.
  - **Today's scope** is `today(org, scope)`, where scope is the current workspace (default) or all workspaces in the org.
  - **Groups (BEN-109):** the Today read returns the due list and three more groups, each with its count, its page and its own cursor. An issue is in the first that fits:
    1. *due*: the user's own, due today or earlier (`items`, `dueCount`, `nextCursor`, as before);
    2. `needsYou`: open issues in a status that waits for a person (AD-6), for their assignee or, without one, for everyone who can edit the project; `since` is when the issue came into the status;
    3. `agentsAtWork`: open issues with a claim (AD-12), a person's claims too;
    4. `changed`: pages and issues with an activity row since the user last looked, one row per item with its newest change, without the changes the user made in person. A change by an agent that acts for them counts as someone else's. At most the newest 2,000 changes per workspace are read; `partial` says when there were more.

    Access is applied before counting. `history` owns the changes; the adapters pass its reader to `issues`, which does not import it. A page with a cursor has that cursor's group alone, and the others are `null`.
  - **Visits (BEN-109):** `today_visit` (org migration 0024) keeps, per user and workspace, when they last opened Today and the time that `changed` counts from. `issues.OpenToday {orgId, workspaceId?}` records an opening, in one workspace or in all the user can see. After more than 30 minutes since the last opening, `changed` counts from that opening; otherwise its start stays. Before the first visit it covers 24 hours. The web app sends it when the screen opens; no read, refresh or agent moves a visit. The screen reads Today again after it, because the first read may still count from the visit before.
  - **Done today (FEN-253):** `doneToday` counts the user's own issues finished on their calendar day, in the projects of the read; `lastDone` names the latest of them (key and title), null when there are none.
  - **On the screen (FEN-319):** the web app puts this tab's changes on top of the read with the same rule (`web/src/data/todayGroups.ts`), so an issue leaves or changes its group at once. While the screen is open a live change to an issue, a project or a page reads Today again; the number in the rail alone isn't read again for a page.
  - **The check screen (FEN-320):** the web read of one issue adds `intoStatus`: when the issue came into its status, by whom and with which client, read from the newest status change (or the creation) in `activity` through `history.Viewer.IntoStatus`. It is computed on read and not stored, and the MCP read doesn't have it. The order of the sections is only in the web app; the stored description doesn't change.
  - **Today creation:** `issues.CreateIssue` with `today: true` assigns an eligible creator and stores their server calendar date in the initial issue. In solo mode all creation paths assign an eligible creator; team-mode creation otherwise keeps its existing assignment behavior.
  - **Status-category changes** record `done_at` and `status_changed_at` on the issue.

### AD-23 — Folder purpose is a folder attribute [ADOPTED]

- **Binds:** `kb`, MCP; FR-35, FR-58
- **Prevents:** competing index-page and attribute conventions
- **Rule:** A folder has an optional short `purpose` text, a field-level attribute edited in folder settings and settable by agents. MCP folder listings return it. There is no index-page convention.

### AD-24 — Derived data is updated in the write transaction

- **Binds:** `kb`, `issues`, `links`, `search`; FR-34, FR-52, FR-53, NFR-1, NFR-4
- **Prevents:** backlinks, search results or titles disagreeing with stored data; whole-page reindexing on every autosave
- **Rule:**
  - **What is derived:** on every write that changes content or an indexed field, the owning module updates, inside the same `Dispatch` transaction, the content-derived link rows (through `links`, AD-29), the FTS rows and the attachment references.
  - **Only what changed:** derivation diffs block ids and touches only changed blocks' rows.
  - **Search:** runs per org against that file's FTS index behind the `search` port. Key lookup (`PREFIX-N`) uses an exact-match column, not FTS.
  - **The client title index** (titles and keys of accessible items in the current org, for Cmd-K) is built from a query, kept fresh by events and dropped on `access_changed`. Full-text search always runs on the server.
  - **Built (BEN-51):** search.
    - **Index:** `search_block` (migration 0018) holds a row per item title (`block_id` `''`) and per text block (`doc.BlockTexts`: a block's own inline text, nested blocks apart); `search_fts` is an FTS5 external-content table over it (`unicode61`, diacritics removed, prefix indexes 2 and 3), kept in step by triggers. Migration 18's Go step indexes what is already stored.
    - **Derived step:** `search` registers for `page` and `issue` like `links`. Every write affecting an item re-reads its title (rewritten only when it changed); a write of its tree (`ContentSource`) compares block texts by id and writes only the changed rows. Container purges delete their rows; trash leaves them and queries skip trashed items.
    - **Query:** `search.Reader` checks the org is visible, reads up to 200 candidate rows (`Store.Search`) and keeps the first 20 items whose KB or project the actor can read (access is granted on containers only, so one check per container). The store counts matches first: up to 20,000 it ranks them all with `bm25` (title weight 8, text 1), past that only the best 300 title matches and the newest 2,000 (a query still being typed), unless a filter leaves fewer than 20. Snippets are built only for the rows returned (`Store.Snippets`). Key lookup is an exact match on `project.key_prefix` and `issue.number`.
    - **Latency (NFR-4):** `TestSearchLatencyGuard` (1,000 pages, 5,000 issues; guard p95 300 ms) runs with the unit gate; `BenchmarkSearchBigOrg` (10,000 pages, 50,000 issues) measured p50 57 ms, p95 97 ms on an Apple M4. Not yet measured on the reference host.

### AD-25 — One background scheduler, idempotent jobs

- **Binds:** pruning (versions, outboxes, idempotency results), attachment cleanup
- **Prevents:** ad-hoc goroutine timers; cleanup jobs overlapping each other
- **Rule:** Periodic work is registered with the single in-process scheduler. It runs one job at a time. Every job is safe to run twice or after a crash. Only the pruning jobs and attachment cleanup write through ports directly. Any other job that changes data dispatches commands. Backup is triggered on request through the CLI or root’s Backup settings and runs outside the periodic scheduler from a consistent snapshot (AD-21).

### AD-26 — Verification is generated and enforced in CI

- **Binds:** tests, CI; NFR-5, NFR-10, NFR-15, NFR-16, FR-29, FR-81
- **Prevents:** new commands, block types, imports or screens escaping checks
- **Rule:**
  - **Permission matrix:** generated from the command and query registry and each entry's declared minimum role (AD-4). It covers every command and query × role (Admin, Editor, Read-only, none) × resource type × adapter (HTTP, MCP), plus foreign-org, KB-only grantee, Editor-on-child-of-Read-only and disabled-KB cases. Built in `internal/adapter/mcp/matrix_test.go` (BEN-31): every registered command (`pipeline.Commands`), every web API read (`httpadapter.ReadRoutes`) and every served MCP tool needs an entry, or the test fails; root, no role and Admin, Editor and Read-only at organization, workspace, project and KB level run each through a session and a token. BEN-48 added an Admin of another organization, a workspace Read-only who is Editor on its KB, and a second round of every KB operation with the KB off (`offOK` marks AD-4's exceptions).
  - **Latency:** every user-facing operation targets under 100 ms from input to visible result. A latency suite run on the reference host (Oracle VM, 1 CPU / 1 GB, big-org fixture) writes the **latency exceptions register** (`testdata/latency/register.md`): every operation above 100 ms, with p50/p95 and conditions. The register does not block release. On GitHub-hosted runners, latency tests are coarse regression guards only, never the register's source. `[ADOPTED]`
  - **Golden corpus:** `testdata/corpus` holds paired `.md` and tree `.json` files, checked in both directions, plus id-preservation cases and browser-produced TipTap fixtures run through the Go converter.
  - **Pipeline tests:** a replayed and a mismatched `command_id`, a stale `content_revision`, an attribute write racing a description autosave (both accepted), a Non-AI subtree trash, revocation reaching an open stream, and a stale IndexedDB replay.
  - **Playwright:** every story's acceptance tests run in a desktop project and a phone-touch project (Chromium). Firefox and WebKit run the key flows and the tests that exist because of a bug in that browser, chosen by tag. A test that passes only on retry fails the local gate and CI, unless `.flaky-quarantine.txt` lists it with its issue; a quarantined test runs and reports but fails nothing. A typing-latency test on a 10,000-word page and an axe accessibility check run on the key screens.
  - **Touch acceptance (FEN-93).** Each new web capability updates the [FR-81 inventory](../../ux-designs/ux-nucleus-2026-11-25/PHONE-PARITY.md) with its spec and observable result. Use Playwright taps or touch gestures for the phone route, including the web effects of agent writes. Shared `activate` uses the project’s touch capability even when a test resizes the viewport. Keep keyboard contracts and desktop clicks in their existing projects.
  - **Architecture conformance:** the import graph must match the dependency diagram. `database/sql` may be imported only under `store/sqlite`. oxlint bans global `fetch` outside `web/src/data`, and stylelint bans literal colors, spacing and type sizes outside `web/src/ui/tokens.css`. Styles are CSS Modules beside their components; only the sheets in `web/src/sheets.ts` are global. `web/src/boundaries.test.ts` checks the web folder boundaries (FEN-211) and names each import that crosses one; `web/src/styleNames.test.ts` checks that code and modules name the same classes (FEN-216).
  - **API types (BEN-86):** `dev api-types` generates `web/src/data/api.gen.ts` from the Go response structs (`tools/apitypes`, not part of the binary), so a field renamed or removed in Go breaks the web type check. Lint fails when the file is out of date. The `internal/adapter/http` tests check the types against real responses, including empty lists and absent values.
  - **Dependency licences (BEN-93):** `dev licences` (`tools/licences`, not part of the binary) writes `web/public/third-party-licences.txt`: the licences and notices of Go, of the Go modules compiled in for Linux, macOS or Windows, and of every runtime npm package in the lock file. The web build copies it into the binary; `nucleus licences` prints it, and `/third-party-licences.txt` serves it without a sign-in. Lint fails when the file is out of date, or when a licence is unknown or outside the allowed list in `tools/licences/policy.go`.
  - **Go lint:** a pinned golangci-lint checks new and changed Go code, on Linux, macOS and Windows: ignored errors, unclosed or unchecked rows, and functions over 100 lines or a cyclomatic complexity of 20. A function already over a limit fails only when it grows. `.golangci-full.txt` lists the folders checked in full.
  - **Coverage, races and vulnerabilities (AIO-82):** CI fails when Go or web statement coverage drops more than the tolerance below `.coverage.json`, when the race detector reports a race (the timing tests are left out), and when govulncheck finds a known vulnerability the code reaches. They run only in CI, not in `dev check`.
  - **Rollback:** an upgrade-then-rollback-by-restore test runs against the previous tagged release.
  - **Scoped gates:** a change that only touches docs or the dev tool doesn't run the e2e jobs: `dev changes` decides in CI, and `dev check` locally when CI on `origin/main` succeeded. Any other change runs every check above (AIO-33; ADR-013 in the AI Orchestration KB). Locally, a change inside one area (`tools/dev/narrow.go`) runs only that area's browser specs, in the desktop and phone-touch projects, and a gate that already passed on the files it reads isn't run again; CI still runs the whole suite on the pull request (key flows and engine-bug tests in Firefox and WebKit), and `main` reuses that run only for the identical git tree (AIO-75).
  - **Windows for development (BEN-77):** the dev tool runs every gate on Windows (`scripts\dev.ps1`), building `bin/nucleus.exe` and running Playwright against it in the desktop, phone-touch and Firefox projects (Playwright's Windows WebKit port reports SameSite cookies as None, lacks `scrollbar-color` and times out under the full run; CI keeps WebKit); `.gitattributes` checks every text file out with LF so gofmt and `go mod tidy -diff` pass with `core.autocrlf=true`. SQLite opens `file:///C:/...` URIs, still percent-escaped. Tests that check Unix permission bits, uid owners or symlinks skip on Windows with a reason; Windows tests check the access lists instead.
  - **Windows for users (BEN-79):** `serve`, `unlock-signin`, `backup` and `restore` run on Windows with the protections they have on Linux; CI tests them there. An installer and running as a Windows service are out of scope. Platform code sits behind build tags in two places:
    - `store/sqlite/private` creates every file and folder that Unix makes with an owner-only or group mode. On Unix it is the plain `os` calls. On Windows it writes a protected access list at creation (the running account, SYSTEM, Administrators), refuses a backup or restore on a drive without permissions, replaces a file that a reader has open (POSIX rename), follows junctions when it resolves a path, and flushes folders.
    - `cmd/nucleus` holds the lock (`platform_*.go`), the owner and access checks of the data folder and the folders above it (`control_unix.go`, `folder_windows.go`) and the control channel's transport (`control_unix.go`, `control_windows.go`). The protocol, limits and timeouts are shared (`control.go`).
  - **Windows control channel (BEN-79):** a named pipe, one per data folder, with a random name that `serve` writes to `data/.control/unlock.pipe` at each start, so no other account can take the name first. Its access list admits only the server's own account, it refuses remote clients, and it claims the first instance. The server reads the client's account from the connection's token before it reads the request; the client checks the pipe's owner before it sends one, and lets the server identify it but not act as it. SYSTEM and administrators aren't admitted, because `unlock-signin` must run as the server's account, as on Linux with `sudo -u`. As on Linux, an unsafe folder makes recovery unavailable with a warning and doesn't stop `serve`.

### AD-27 — Storage connection model

- **Binds:** `store/sqlite`, `pipeline`; NFR-1, NFR-12
- **Prevents:** lost confirmed writes on power loss; write contention; unbounded memory on 1 GB
- **Rule:**
  - **Pragmas:** every file uses `journal_mode=WAL`, `synchronous=FULL`, `foreign_keys=ON` and a `busy_timeout`.
  - **Connections:** each open file has exactly one write connection; `Dispatch` serializes writes on it with `BEGIN IMMEDIATE`. A small read pool serves queries.
  - **Order of names (BEN-103):** folders and pages are listed by `kb.CompareNames`: numbers by value, then leading zeros, then the folded name, then the id. `store/sqlite` registers it with the driver as the collation `nucleus_name`, so every connection has it. A paged list uses it in the `ORDER BY` and in the cursor's comparison. Only queries name it, never a table or an index, so the `sqlite3` tool and an older binary can still read the file. The price is that no index serves the order: a page of a list reads every name in the folder (about 15 ms for 10,000 pages in one folder on an Apple M4). The web app has the same order in `web/src/data/nameOrder.ts`; both are tested with `internal/kb/testdata/name-order.json`.
  - **Memory:** org files open on first use and close after an idle timeout, with `cache_size` capped per file. `GOMEMLIMIT` is set from configuration.

### AD-28 — Trash units are owned by `history`

- **Binds:** `history`, `kb`, `issues`, `org`, every query; FR-20, FR-21, FR-64, FR-69
- **Prevents:** three trash models; trashed items leaking into lists, search, Today, backlinks or access
- **Rule:**
  - **Trashing** creates one `trash_unit` row (root kind, root id, original parent, actor label, time) and stamps `trash_unit_id` on the root and every descendant row, in the same transaction.
  - **What counts as trashed:** an item is trashed exactly when `trash_unit_id` is set. `store/sqlite` exposes one `NotTrashed` predicate used by every list, search, Today, tree, backlink, row, title-index and `access` ancestor query. Direct reads of a trashed item return `trashed`, with `details.workspaceId` and `details.trashUnitId`, so a client can tell from the workspace's trash whether its user may restore it (FEN-291).
  - **Issues with sub-issues:** `issues.TrashIssue` takes `subIssues`: `trash` or `detach`, and is required when the issue has sub-issues (`validation` otherwise). `trash` stamps every descendant into the unit. `detach` clears the parent of each direct sub-issue in the same command (listed in `Affects()`), then trashes the issue alone. For a non-Admin, `trash` requires every descendant's `created_by` to be the actor.
  - **Nested units:** an item already in a unit when its ancestor is trashed keeps its own unit, and is refused for restore while its ancestor is trashed.
  - **Restore** takes the unit id. Pages and folders whose original parent is gone go to Home; a project whose workspace is gone is refused.
  - **Permanent delete** (users only) removes the unit's rows, versions, links and FTS rows, and leaves blobs to cleanup.
  - **Where units live:** workspace and project units live in the org file. Org units live in `instance.db` (AD-2). Comments are trashed as single-item units.
  - **Built (BEN-26):** one command, `history.TrashItem` (`itemKind` page, folder or issue; `subIssues` trash or detach), Admin-unless-own since BEN-29 (AD-4). Kinds register their stamp through `pipeline.RegisterTrashable`, so history never imports kb or issues; history writes the `trash_unit` row and a version of a page's or issue's state before the trash, labelled with the actor. Home is never trashed; an agent's folder trash is refused `non_ai` when anything inside is Non-AI. Direct reads of a trashed page, folder or issue return `trashed`. MCP: `kb_trash_page`, `kb_trash_folder`, `issue_trash`; no MCP tool deletes permanently.
  - **Built (BEN-39):** containers.
    - **Trash:** `history.TrashItem` takes `project` and `workspace` too (Admin on the item). Unlike the descendant stamping above, a container trash stamps only the container row: every read already joins on the project's and workspace's `trash_unit_id` (lists, rows, links, access ancestry), so what it holds is hidden through it and comes back with it untouched. An item trashed on its own before keeps its unit.
    - **Trash units:** migration 0014 widens `trash_unit.root_kind`, and triggers bump the linked-page epoch when a project's trash state changes. An organization keeps one live workspace (`conflict` `last`).
    - **Restore:** `history.RestoreItem` (`itemKind`, `itemId`, not the unit id). A trashed project answers to its workspace's admins, a trashed workspace to its organization's (AD-4: it resolves to nothing below the org). A project whose workspace is in the trash is refused (`parent_trashed`), and so is a workspace whose name a live one took (`name_taken`).
    - **Permanent delete:** `history.PurgeItem` (UserOnly) deletes the container and every row it holds, trashed ones included: links, versions, activity, settings and trash units. A test checks that no org-file column keeps one of its ids. After the commit, the grants on what was deleted are removed from `instance.db`.
    - **Org trash:** organizations use `org.TrashOrg` (Admin on the org), `org.RestoreOrg` and `org.PurgeOrg` (root; Purge is UserOnly) on `org_registry` (status, plus `trashed_by`, `trashed_label` and `trashed_at`, migration instance/0008). After the commit the org file moves to `data/trash/orgs/` and back, or is deleted. A move waits up to 10 s for open use. Startup `ReconcileTrash` finishes any file step that did not run. Backup reads a trashed org's file from the trash.
    - **Audit and reads:** audit kinds are `container_trashed`, `_restored` and `_purged`, and `org_trashed`, `_restored` and `_purged`. Reads: `GET /api/v1/o/{org}/trash` (what the actor administers) and `GET /api/v1/trash/orgs` (root; others `not_found`). MCP offers none of these.
  - **Built (BEN-43):** sub-issues. `issue.parent_id` (migration 0016). Without `subIssues`, an issue with live sub-issues is refused `validation` `sub_issues`. `trash` stamps every live descendant into the unit; a non-Admin needs every descendant's `created_by` to be the actor (`forbidden` `sub_issues`). `detach` clears each direct sub-issue's parent in the same command; the kind returns them in `Trashed.Changed`, so they are in `Affects()` and the result's `detached`. A page of the HTTP issue list names, in `parents`, the live parents of its sub-issues that are not on that page (FEN-108).
  - **Built (BEN-56, FEN-87):** `GET /api/v1/o/{org}/w/{workspace}/trash`, `history.RestoreWorkspaceItem` and `history.PurgeWorkspaceItem` operate on page, folder and issue trash units. Workspace admins manage all units. Editors can see and restore units they trashed where they still have edit access. Purge requires a browser session. Purge records `item_purged` and preserves separately trashed descendants, reparenting pages and folders to Home and detaching issues when their parent is deleted. A page or folder that was under a Non-AI folder gets the Non-AI tag itself then, so moving it to Home doesn't open it to agents.
  - **Built (BEN-29):** Editors and their agents trash what they created (AD-4).
    - **Refusals:** the item is someone else's: `forbidden` `created_by`. A folder holds others' items: `created_by` with `count`. A sub-issue is someone else's: `sub_issues`. Projects and workspaces still need an Admin.
    - **Agent restore:** `history.RestoreWorkspaceItem` accepts agents, for units whose `trashed_by` is the token's user (`forbidden` `trashed_by` otherwise, for an Admin's or root's agent too). `issues.RestoreComment` has the same limit for agents. Agents are refused every container trash and restore (`history.TrashItem` on a project or workspace, `org.TrashOrg`, `history.RestoreItem`, `org.RestoreOrg`) and every purge.
    - **MCP:** `trash_list` pages through the user's own page, folder and issue units, trashed here or in the web app; `trash_restore` takes the unit id. A unit the user can't see is `not_found`.

### AD-29 — `links` owns the link table

- **Binds:** `links`, `kb`, `issues`, `doc`; FR-34, FR-43, FR-58, FR-59
- **Prevents:** autosaves erasing explicit links; two representations of typed links
- **Rule:**
  - **Origins:** `links` owns the one `link` table. Each row has `origin` = `content` or `explicit`.
  - **Content links** are keyed by source item and block id, and replaced only via `links.ReplaceDerived(tx, source, set)`, called inside the content write.
  - **Explicit links** exist only for issue→issue (typed) and issue→page, created by link commands that list both ends in `Affects()`. A page's outgoing links are always content: the MCP page-link tool inserts an inline reference into the page.
  - **Typed links** are stored once in canonical direction (`blocks`, `duplicates`, and `relates` ordered by lower id), with the inverse label computed on read.
  - **Targets** are an item id plus an optional heading block id. Links to trashed items are hidden by `NotTrashed` and return on restore.
  - **Built (BEN-44):** typed links are `explicit` issue→issue rows with `link_type` (migration 0016 adds the column and puts it in the unique index). `links.LinkIssues` stores the canonical direction; `links.UnlinkIssues` takes the link id or the other issue and type. Both need Editor on both ends (the second through `MoreTargets`) and list both in `Affects()`; the activity hook writes a `links` entry on each issue. `IssueLinks.typed` gives each link with its word read from the issue (`blocks`, `is blocked by`, `duplicates`, `is duplicated by`, `relates to`).

### AD-30 — Read side effects go through one sink

- **Binds:** `sideeffect`, `access`, adapters; FR-12, FR-56, FR-71
- **Prevents:** reads opening write transactions; each unit inventing its own audit or last-used write
- **Rule:**
  - **The sink:** side effects of reads go through `sideeffect.Record`, and one background writer drains them into `instance.db`.
  - **Root-access audit** (AD-5) is not a sink write: it is a synchronous instance command, coalesced per (session or token, org, UTC day).
  - **Last-used timestamps** for tokens and sessions are best effort, at most once per minute each.
  - **Sign-in, sign-out and failed sign-in** are instance commands with an anonymous actor. Sign-ins pass the rate limiter first (AD-33), then `Dispatch`, and write their audit rows.
  - **Built (BEN-57, FEN-88):** browser sessions for root can read `GET /api/v1/audit` (cursor pagination by descending insertion ID). The query projects display fields from the instance audit log and exposes no raw audit details.

### AD-31 — Sections are resolved only by `doc`

- **Binds:** `doc`, MCP, links; FR-34, FR-58, FR-61
- **Prevents:** two units editing different blocks for the same section request
- **Rule:**
  - **Extent:** a section is a heading block plus every following block up to the next heading of the same or higher level.
  - **Section index:** page reads return `[{id, level, text, path}]`.
  - **Addressing:** section tools accept a heading block id, or heading text matched after removing inline marks, collapsing whitespace and ignoring case. Text may be a path (`Parent > Child`). An ambiguous or missing match returns `validation` with the candidates.
  - **Writes** check `content_revision` strictly and preserve the ids of every block outside the section.
  - **Section writes** (`kb.UpdatePageSection`, `issues.UpdateDescriptionSection`; BEN-23): the new Markdown is the heading and everything under it, spliced into the section's container by `doc`; blocks outside keep their ids and bytes, blocks inside keep ids by the AD-8 matching run on the section's blocks only. Empty Markdown deletes the section; otherwise it must start with a heading. A missing page section is refused with candidates unless `after` (a section, or `end`) is given; a missing issue section is inserted before the first standard section that follows it (Problem, Goal, Steps to reproduce, Expected behaviour, Acceptance criteria, Out of scope, Agent notes, Outcome), else at the end. A stale write's details carry `contentRevision`, the resolved `section` and its Markdown only (the whole Markdown when the section no longer resolves).
  - **Section links by heading:** a written `nucleus://page/<path or id>#<heading text, path or id>` resolves, through the writer's resolver and with read access to the target, to a section link holding the heading's block id; `#<heading>` links to a heading of the same page, resolved against the page's new tree after conversion (never from an issue). A link that resolves to nothing stays a plain link and the write returns the warning `unresolved_link:<href>`. Nothing is resolved later.

### AD-32 — Activity is the retained record; the outbox is transport

- **Binds:** `history`, `pipeline`; FR-48, FR-70
- **Prevents:** autosave noise; activity entries joined to versions by time; inconsistent retention
- **Rule:**
  - **Activity rows** are written once per command. Each holds `command_id`, actor label, action, item, changed fields, `version_id` (if any) and the affected ids.
  - **Coalescing:** autosaves by one (item, tab) within 10 minutes update one open activity row instead of appending.
  - **Retention:** activity is not pruned in v1; an entry whose version was pruned shows it as expired. The outbox is pruned and never shown.
  - **Comments** are append-only block trees. Adding or trashing one writes activity and bumps the issue's `revision`, but creates no issue version.
  - **Built (BEN-25):** `history.Activity` is the pipeline's activity hook. It writes one `activity` row per dispatched org command that changed a page, folder or issue (sub-commands are covered by their parent; Save and Keep write none). A row carries the action (`create`, `update`, `trash`, from the command name), the changed fields (a table keyed by command), the version the command recorded, the affected ids, and the item's name, workspace, project and folder at write time. Coalescing applies to the content and description writes of one (item, tab, actor). Reads check each entry against the viewer's current access to its item, so losing access hides that item's history; an entry carries the version its command recorded (`versionId`, the state after it) and, when the viewer may revert, `revertVersionId`: the item's version just before it, the state the command changed, which the History panel's Restore puts back (FEN-50, no AD-34 inverse). The entry reports `versionExpired` when either version was pruned, and `canRevert` when both are retained, the item is live and the viewer is an Editor. Coalescing rolls: each autosave moves the open row's `updated_at`, so an unbroken editing session from one tab stays one row. API `GET /api/v1/o/{orgId}/w/{wsId}/activity`, MCP `activity_list`, both with the FR-70 filters (folder = that folder and everything in it).
  - **Built (BEN-46):** comments live in the org file's `comment` table (migration 0017: body tree, author, actor label and kind, client, trash unit). `issues.AddComment` (Editor; tree, or Markdown converted through `internal/doc`; 256 KiB; a retry with the same `commentId`, issue and author returns the earlier result, trashed or not), `issues.TrashComment` (the author while an Editor, or an issue Admin; refused `forbidden` reason `comment_author`; a single-item `comment` trash unit), `issues.RestoreComment` and `issues.PurgeComment` (same rule; `conflict` `not_trashed` for a live comment; purge is user-only) target the issue. Add, trash and restore bump its revision and write an activity row with changed field `comments`; none records a version. Comment units are not on the container Trash lists: the issue view offers Undo right after trashing, MCP `issue_comment_restore` (only a comment the agent's user trashed, BEN-29). A command may name its own changed fields (`ActivityFields()`); `issues.SetAttribute` writes `custom:{name}`. The timeline merges two keyset-paged reads on (time, id): `issues` reads the live comments, and history's `Reader.ItemActivity` (the activity access rule: the viewer must read the item, which must be live) reads the issue's activity rows without the comment commands. `issues.Reader.Timeline` merges them through an `EventSource` that the HTTP and MCP adapters bind to `history.Reader.ItemEvents`, so `issues` never imports `history` nor reads its table. Pages of 50 (at most 200), oldest first, or newest first for the issue view; a cursor of the other order is refused `validation` reason `cursor`. API `GET /api/v1/o/{orgId}/issues/{issueId}/timeline[?order=newest]`, MCP `issue_timeline` (`limit`), `issue_comment_add`, `issue_comment_trash`, `issue_comment_restore`.
  - **Built (FEN-276):** the web app's read of one page (`kb.Reader.PageView`) adds `ai` when the page's effective tag is AI: `taggedBy`, the actor label of the newest tag command on the item that carries the tag (the page or the nearest tagged folder) when that command set it, and `lastEditAt`, when an agent last wrote the page's content. One statement reads both through `activity_item`, newest first. Lists, the tree and MCP answers don't carry it.
  - **Built (BEN-110):** a row also holds the old and new value of each changed field, in the nullable JSON column `changes` (org migration 0025): a list of `pipeline.FieldChange` `{field, from, to}`, with `added` and `removed` for labels. Handlers record them from the state before the write (`pipeline.FieldChanges`, embedded by the kb and issues commands), and the activity hook stores them in the same transaction.
    - **Fields:** an issue's status, priority, type, assignee, due date, title, labels, parent, claim and custom attributes (`custom:{name}`); a page's or folder's name and folder. Description and page text stay in versions only. A version restore keeps the changed field `version`, and its `changes` list every field it put back. A creation records none.
    - **Values are text** as it read then, so a renamed or deleted status leaves history as it was. `null` is no value. Text over 500 characters is cut (`cut`).
    - **Permissions:** a value that names an issue, folder or project keeps its `kind` and `id`. Each read looks up all such items of its page in one query, and returns `{text: "", kind, withheld: true}` when the viewer can't open the item now or it is in the trash or deleted. After a permanent delete, the name and id stay stored in other items' rows (and so in backups), and are never returned. The timeline, the feed and MCP go through this check; Today carries only `criteria` (below), and live events carry no values.
    - Rows from before the migration have no `changes`, and are read as before.
  - **Built (FEN-327):** the three commands that write an issue's description record the field `criteria`, the number of ticked acceptance criteria before and after, when their total stayed the same; never a criterion's text. The row's changed fields are then `criteria`, with `description` when the text changed too. Live events keep `description` for all of them. An autosave adds to its open row: the changed fields are joined, and a value goes from what it was before the burst to what it is now, or goes away when the two are equal. When someone else changed the value in between, the save starts a new row. The timeline keeps the order of `created_at` and gives `updatedAt` for a row that changed later. Of these values Today's changed items carry only `criteria`.

### AD-33 — HTTP security envelope

- **Binds:** `adapter/http`, `adapter/mcp`, `access`; FR-2, FR-3, FR-7, FR-56, FR-57, NFR-8, NFR-9
- **Prevents:** each endpoint choosing its own headers, session rules or token handling
- **Rule:**
  - **Sessions:** a fresh session id is issued at sign-in. Sessions last 30 days, sliding, with a 14-day idle expiry. When a user changes their own password, their other sessions are revoked and the current one stays; a reset by root or an admin revokes all of the user's sessions; deactivation revokes all, and every access token for good: activating the user brings neither back. Access tokens survive password changes and resets: they are revoked on their own (owner decision 2026-12-10).
  - **Sign-in limits (BEN-67):** 5 failures within 15 minutes lock a key for 15 minutes. Each attempt, a sign-in or the current password of a password change, counts on its client IP and on one username key: the browser's own when that browser is remembered for the username, otherwise the one all other browsers share. The limits are in memory, so a restart clears them.
    - *Distributed guessing:* without a remembered browser, every address together gets 5 failures per username and window. A remembered browser's sign-in neither uses nor clears that shared limit.
    - *Lockout:* wrong passwords from elsewhere lock only the shared limit, so the user still signs in from a browser they have used.
    - *Accepted risk (owner):* during an attack, a sign-in from a new browser is locked out until the lock ends or an administrator runs `unlock-signin`, and a repeated attack locks it again. An attacker on the user's own IP address can still lock that address. A remembered browser gets 5 guesses of its own, but it had the password once.
  - **Remembered browsers:** a successful sign-in, or root's setup, sets a cookie named `nucleus_browser_` and a hash of the username, holding a 256-bit random value (HttpOnly, SameSite=Lax, Secure over TLS, path `/api/v1/cmd`, 180 days). Each user of a shared browser has their own cookie, so an id remembered for one account never counts for another. `instance.db` stores only the value's SHA-256 with its user, written in the session's transaction. A value not remembered for that user is replaced, never adopted. Sign-out keeps it. It is never a credential: it only selects a limit. A browser is forgotten after 180 days without a sign-in or as the oldest of more than 20; the user's own password change forgets their other browsers, and a reset forgets all. Deactivating a user deletes theirs with the sessions, and a deactivated user's browsers never count.
  - **CSRF:** a synchronizer token is required on `/api/v1/cmd/*`.
  - **Headers:** HSTS whenever TLS is served. A Content-Security-Policy limits scripts, styles, fonts and connections to self; `img-src` allows self, `data:`, `blob:` and `https:`; `frame-src` allows same-origin preview shells and the video allowlist (AD-35); the main script policy stays restricted to self.
  - **`/mcp`** validates `Origin` whenever it's present.
  - **Credentials:** access tokens are 256-bit random values prefixed `nuc_`, and are rejected outside the Authorization header. Passwords need at least 12 characters. The setup token lives in memory until root's password is set, and every route except setup returns `unavailable` until then.

### AD-34 — Undo and revert dispatch the declared inverse

- **Binds:** `pipeline`, every command's `Inverse()`, the client undo toast; §1.1, FR-63, FR-67, FR-70
- **Prevents:** each feature inventing its own undo; undo overwriting newer changes to unrelated fields
- **Rule:**
  - **The inverse:** a command's `Inverse()` is computed from its pre-image and stored with its `command_id` result.
  - **Running it:** Undo (toast or ⌘Z) and "revert this write" from activity dispatch that inverse as a normal command through `Dispatch`.
  - **Common inverses:**
    - a field change restores only those fields
    - a content write restores its `pre_write` version
    - a create becomes a trash
    - a trash becomes a restore; a `detach` trash's restore also re-parents the detached sub-issues
  - **No inverse, no Undo:** commands without an inverse get no Undo affordance.
  - **Authorizing an inverse:** an inverse is authorized like any command. Undoing one's own trash works for Editors because restore is `admin_or_owner` on `trashed_by` (AD-4).

### AD-35 — No outbound calls; external content is constrained [ADOPTED]

- **Binds:** server, CSP, editor rendering; §1.1, §6, FR-25, FR-26, FR-73
- **Prevents:** a story quietly adding outbound calls; untrusted markup running in the app
- **Rule:**
  - **Outbound calls:** the server makes none except ACME.
  - **External images:** only `https` URLs, loaded directly with `referrerpolicy=no-referrer`.
  - **Video:** embeds only from YouTube, Vimeo and Loom, as iframes; any other link stays a plain link.
  - **Rendering:** content is rendered only from the tree through registered node views. No raw HTML from stored content reaches the application DOM. HTML blocks run automatically in live read mode and on explicit preview in edit mode, in an opaque-origin iframe sandbox with scripts but no same-origin, top-navigation, forms, or popup permission. A separate preview-shell CSP allows scripts and external HTTP(S) resources without changing the application script policy; opening a live page or issue may therefore make external requests. The shell contains no stored content; source arrives from an authorized editor. History previews and diffs display source without executing it, and opening history stops the live frame.
  - **Built (FEN-85), Mermaid rendering:** a Mermaid code block's Diagram view runs in the same `/html-preview` shell and sandbox, unchanged: the parent builds the whole frame document (the source in one JSON payload with `<`, `>`, `&` and line separators escaped), which loads the self-hosted `mermaid` script (an exact npm version, emitted under `assets/` and imported only as a URL, so it is fetched only when a diagram renders and is never in the main bundle) by absolute URL, renders with `securityLevel: 'strict'` and the `base` theme from the tokens, and posts `{type: 'nucleus-mermaid', ok}`, `{…, error}` (text, cut to 500 characters, shown as text) or `{…, unavailable}`. The parent reads only well-formed reports from that frame's window with origin `null`. History previews and diffs show the source only.
  - **Preview sizing:** the shell observes rendered content and reports its height across the frame boundary for live read previews. The parent accepts only bounded, well-formed reports from the matching opaque-origin frame and rate-limits updates. Navigation to a non-cooperating document retains the last height; it does not weaken the sandbox to measure that document.
  - **Assets:** fonts and theme assets are self-hosted.

## Consistency Conventions

| Concern | Convention |
|---|---|
| Module and file naming | Go packages are short lowercase nouns, exactly as named in the source tree. Commands are `VerbNoun` structs (`CreatePage`, `SetStatus`). MCP tools are `<module>_<verb>` in snake_case. |
| Glossary | Code and UI use PRD §3 terms exactly: Issue (never task), Label (never tag; tags are only AI and Non-AI), Instance (never server or host), Organization, Workspace, Project, Folder, Page. `tab_id` is a browser tab; "session" is a server-side login session. |
| IDs | UUIDv7 as lowercase strings, from Go's standard library and the npm `uuid` package. Issue keys use the form `PREFIX-N`. |
| JSON | camelCase fields. Dates are `YYYY-MM-DD`; timestamps are RFC 3339 UTC. |
| SQL | snake_case tables and columns. Every org-file table has `org_id`. SQLite-only features stay inside `store/sqlite` and the `search` port implementation. |
| Pagination | Every list query and every MCP list or read-many tool is cursor-paginated with a server maximum page size. |
| URLs | Routes are `/o/<orgId>/…`, and the current org comes from the URL only. Deep links: `/o/<orgId>/issue/<KEY>`, `/o/<orgId>/page/<pageId>`. TanStack Router typed search params hold view state (filters, sort, grouping), from which list cache keys are derived. |
| Client commands | Every user action is registered once in `web/src/ui/commands` (id, label, shortcut, scope, enabled predicate). Cmd-K, the `?` list and key handling read only that registry. Single-key shortcuts never fire while typing and honor the user's switch. Built (FEN-79): `catalog.ts` holds each command's id, title, screen group, keys or chord and whether the palette offers it; a screen binds handlers by id while mounted (`useCommands`; no handler means not allowed here, the enabled predicate), and run-time commands such as Switch to a workspace are added with `useDynamicCommands`. One document listener dispatches single keys to the newest binding. Built (FEN-80): `setSingleKeyShortcuts` follows the user's switch; off, character keys are not dispatched, while arrows and the palette are. |
| Live regions | One announcer service in `web/src/ui` serves every `aria-live` message. |
| Copy | The UI owns user-facing copy keyed by error `code`; the server's `message` is for logs and agents. |
| Logging | `log/slog` JSON to stdout. Every request carries a `request_id`. `Dispatch` logs one line per command: `cmd`, `actor_id`, `org_id`, `target_id`, `outcome`, `duration_ms`. Queries over 100 ms log at warn. Adapters and the scheduler recover panics and log a stack trace. Never log tokens, passwords, session ids or content. No metrics endpoint in v1. |
| Configuration | Startup configuration comes only from flags and environment variables: data dir, domain, root password, listen addresses, memory limit. Everything else is a setting (AD-6). |
| Rate limiting | Sign-in attempts are limited in memory per username and per client IP (NFR-9), returning `rate_limited`. A browser that has signed in as the user has its own limit in place of the username's (AD-33). |
| Hashing | Passwords use argon2id. Access tokens, session ids and the setup token are stored as SHA-256 hashes. |
| Themes | The client maps the resolved appearance to DESIGN.md CSS custom properties, deriving contrast-safe accent roles, using bundled fonts and loading images only from `/api/v1/theme-assets/{id}`. It removes previous overrides when context or appearance changes. Components use only tokens, built on `radix-ui` primitives, with animation from `motion` and reduce-motion honored. |
| Build and release | `make build` runs the Vite build into `internal/adapter/http/dist`, then `go build` with `CGO_ENABLED=0` and the version stamped from the git tag. Releases are semver tags with one artifact per target. The lockfile and `go.mod` (`go 1.27.5`) are committed. CI runs on GitHub Actions. |

## Stack

| Name | Version |
|---|---|
| Go | 1.27.5 (macOS 13+ on darwin/arm64) |
| modernc.org/sqlite (CGO_ENABLED=0, FTS5 built in) | v1.63.0 |
| github.com/modelcontextprotocol/go-sdk | v1.8.0 |
| github.com/yuin/goldmark (+ GFM extensions) | v1.8.7 |
| golang.org/x/crypto (argon2id, acme/autocert) | v0.60.0 |
| net/http ServeMux; stdlib UUIDv7 | stdlib (Go 1.27) |
| React | 19.3.1 |
| Vite (create-vite React-TS template) | 8.4.0 |
| TypeScript | 7.1.2 |
| oxlint | template default |
| @tiptap/core, @tiptap/react, @tiptap/pm, @tiptap/starter-kit | 3.35.0 |
| @tanstack/react-query | 5.108.4 |
| @tanstack/react-router (code-based routes) | 1.170.46 |
| idb | 8.0.4 |
| uuid | 14.0.3 |
| radix-ui | 1.8.1 |
| motion | 14.14.0 |
| Installable web shell | Vite build hook and browser service worker API |
| vitest | 5.1.2 |
| @playwright/test | 1.65.1 |
| Build targets | linux/amd64, linux/arm64, darwin/arm64, windows/amd64 (BEN-79) |

## Structural Seed

### Containers and deployment

```mermaid
flowchart LR
  subgraph Clients
    BR[Browser / PWA]
    AG[MCP clients: Claude, Claude Code, Cursor, Codex]
  end
  subgraph Host["Host: Linux amd64/arm64 (systemd) or macOS arm64 (foreground/launchd)"]
    BIN[nucleus serve<br/>:443 autocert · :80 ACME + redirect<br/>localhost HTTP when no domain]
    subgraph Data["data/"]
      IDB[(instance.db)]
      ODB[(orgs/&lt;org_id&gt;.db)]
      FIL[orgs/&lt;org_id&gt;/files/]
      CRT[certs/]
      LCK[.lock]
    end
    BK[backup set: PARENT/&lt;UTC timestamp&gt;/<br/>outside data/, written by nucleus backup]
  end
  BR -->|HTTPS: /api/v1 session, SSE /events, static UI| BIN
  AG -->|HTTPS: /mcp, Bearer nuc_ token| BIN
  BIN --> IDB
  BIN --> ODB
  BIN --> FIL
  BIN -.->|same binary: nucleus backup, on request| BK
  BIN --> CRT
  BIN --> LCK
```

| Environment | Shape |
|---|---|
| Dev | The Vite dev server, with hot reload, proxies `/api`, `/mcp` and `/events` to `nucleus serve` on localhost HTTP. |
| Prod (Linux) | One binary as a systemd service under a dedicated user with `CAP_NET_BIND_SERVICE`. Logs go to journald; health check at `GET /healthz`. |
| Prod (macOS arm64) | Run in the foreground or under launchd. |
| Staging | None. |
| Binary commands | `serve`, `backup [--data DIR] --out DIR`, `restore [--data DIR] SET`, `version`. |

### Core entities

```mermaid
erDiagram
  USER ||--o{ GRANT : holds
  USER ||--o{ ACCESS_TOKEN : owns
  USER ||--o{ SESSION : has
  USER ||--o{ USER_BROWSER : "signed in from"
  USER ||--o{ USER_PREF : sets
  ORG_REGISTRY ||--|| ORG_FILE : names
  ORG_FILE ||--o{ WORKSPACE : contains
  WORKSPACE ||--o{ PROJECT : contains
  WORKSPACE ||--|| KB : has
  KB ||--o{ FOLDER : "rooted at Home"
  FOLDER ||--o{ FOLDER : nests
  FOLDER ||--o{ PAGE : holds
  PROJECT ||--o{ ISSUE : holds
  PROJECT ||--o{ STATUS : defines
  PROJECT ||--o{ ISSUE_TYPE : defines
  PROJECT ||--o{ LABEL : defines
  ISSUE ||--o{ ISSUE : "parent of"
  ISSUE ||--o{ COMMENT : has
  LINK }o--o| PAGE : "source/target"
  LINK }o--o| ISSUE : "source/target"
  PAGE ||--o{ VERSION : snapshots
  ISSUE ||--o{ VERSION : snapshots
  ACTIVITY }o--o| VERSION : "points to"
  WORKSPACE ||--o{ ACTIVITY : records
  TRASH_UNIT ||--o{ PAGE : stamps
  TRASH_UNIT ||--o{ ISSUE : stamps
  PAGE }o--o{ ATTACHMENT : references
  ISSUE }o--o{ ATTACHMENT : references
```

`USER`, `USER_PREF`, `GRANT`, `ACCESS_TOKEN`, `SESSION`, `USER_BROWSER`, `ORG_REGISTRY`, the audit log and the instance outbox live in `instance.db`. Everything else, including each org's outbox and idempotency results, lives in the org's file (AD-3).

### Source tree

```text
cmd/nucleus/              # main: serve, backup, restore, version; blank-imports modules
internal/
  adapter/http/           # /api/v1, SSE /events, session auth, security headers, static UI (go:embed dist/; the build writes a Brotli and a gzip copy beside each text file, sent to clients that accept one, and API answers are never compressed)
  adapter/mcp/            # /mcp tools + prompts over commands and queries
  adapter/cli/
  pipeline/               # Dispatch, registry, step tables, guard interfaces
  access/  settings/      # policy (AD-4..AD-6)
  doc/                    # tree schema, type registry, converter, sections (AD-7..AD-9, AD-31)
  shared/                 # helpers with no domain knowledge: id checks, error constructors, canonical content
  org/ kb/ issues/ links/ history/ search/ files/ audit/ backup/   # backup: per-page Markdown for sets
  events/ jobs/ sideeffect/
  store/sqlite/           # ports, file manager, pragmas, migrations, NotTrashed
    private/              # owner-only files and folders on every platform (AD-26, BEN-79)
web/
  src/data/               # query client, command queue, IndexedDB outbox, invalidation map, SSE client
  src/editor/             # TipTap extensions mirroring internal/doc
  src/features/           # today/ issues/ kb/ search/ palette/ settings/ themes/ auth/ activity/ trash/
  src/ui/                 # tokens, radix-based components, commands registry, announcer
testdata/corpus/          # golden Markdown <-> tree pairs, id-preservation cases
```

## Capability → Architecture Map

| Capability / Area | Lives in | Governed by |
|---|---|---|
| 4.1 Install, setup token, first run (FR-1..FR-6) | `cmd/nucleus`, `adapter/http`, `org`, `access` | AD-2, AD-3, AD-6, AD-27, AD-33 |
| 4.2 Accounts, roles, permissions (FR-7..FR-13) | `access`, `audit`, `sideeffect` | AD-4, AD-5, AD-15, AD-19, AD-26, AD-30, AD-33 |
| 4.3 Hierarchy, cascade, templates copy, container trash (FR-14..FR-21) | `org`, `settings`, `issues`, `history` | AD-2, AD-4, AD-6, AD-14, AD-28 |
| 4.4 Editor (FR-22..FR-30) | `doc`, `web/src/editor` | AD-7, AD-8, AD-9, AD-20, AD-26, AD-35 |
| 4.5 KB, page templates, Skills, tags (FR-31..FR-38) | `kb`, `links`, `adapter/mcp` | AD-12, AD-14, AD-18, AD-23, AD-24, AD-29 |
| 4.6 Issues, comments, custom attributes (FR-39..FR-49) | `issues`, `links`, `web/src/features/issues` | AD-12, AD-13, AD-16, AD-29, AD-32 |
| 4.7 Today (FR-50, FR-51) | `issues` queries, `web/src/features/today` | AD-16, AD-22 |
| 4.8 Search and Cmd-K (FR-52..FR-55) | `search`, `web/src/data`, `web/src/ui/commands` | AD-4, AD-24, Conventions: Client commands |
| 4.9 MCP (FR-56..FR-65) | `adapter/mcp` | AD-1, AD-8, AD-10, AD-14, AD-18, AD-31 |
| 4.10 History, trash, activity, audit (FR-66..FR-71) | `history`, `audit`, `web/src/data` | AD-10, AD-11, AD-17, AD-28, AD-30, AD-32, AD-34 |
| 4.11 Themes and branding (FR-72..FR-77) | `settings`, `files`, `web/src/ui` | AD-6, AD-20, AD-35, Conventions: Themes |
| 4.12 Layout and mobile web (FR-78..FR-82) | `web/` | AD-16, AD-21, AD-26, Conventions: URLs |
| 4.13 Backup and restore (FR-83, FR-84) | `store/sqlite`, `cmd/nucleus`, `deploy/backup.sh`, `deploy/backup.ps1` | AD-21 |
| Live updates (NFR-7) | `events`, `web/src/data` | AD-15, AD-16, AD-17 |
| Footprint and durability (NFR-1, NFR-12) | `store/sqlite` | AD-27 |

Page templates (FR-36) are the `is_template` page field (AD-12). New pages copy a template's tree with fresh block ids.

- **Built (BEN-54, FEN-84, FEN-86):** `page.is_template` (migration 0020) is set by the field command `kb.SetPageTemplate {pageId, isTemplate}` (Editor on the page, last write wins; the same value is a no-op with no revision bump). `kb.CreatePage` takes `templateId` instead of `content`/`markdown` (both given: `validation` `template_content`); the actor needs Editor on the target folder and read on the template (else `not_found`, naming nothing); the template must be live, flagged (`validation` `not_template`) and in the folder's workspace (`validation` `template_workspace`). The name defaults to the template's; collisions are `conflict` `name_taken`. Inside the write transaction the handler copies the stored tree with `doc.CopyTree`: every block gets a fresh id, and page links, section links and link marks to the template point at the new page and its new heading ids; the template is never changed, and the copy is an ordinary page (no flag, no tag of its own). Copied `nucleus://file` references are served through the new page, because its current content references them (AD-20). Agents get `non_ai` for a template that is, or is under, a Non-AI item (the guard's `sourced` hook). `kb.Reader.Templates` lists a workspace's readable templates by folder path then name, leaving Non-AI ones out for agents: `GET /api/v1/o/{orgId}/w/{wsId}/templates` and MCP `kb_list_templates`; MCP `kb_set_template`, and `kb_create_page` with `templateId` (name optional). The web's "New page" on a folder or Home opens a picker (Blank page, then the templates) only when the workspace has templates; a template create goes through the command queue with no optimistic content, and the page read waits for the ack, then reads the server's copy (a refused create fails the read). Home's purpose (AD-23) shows under the Knowledge heading to every reader; editors edit it from Home's ⋯ menu with the folder purpose dialog, and the rail shows its refusals.

## PRD and UX Deltas

These spine decisions override or sharpen the PRD and UX. Story writers follow the spine. The PRD rows are reflected in the PRD as of its 2026-11-26 update; the EXPERIENCE row is still to be applied in UX.

| Source | Says | Spine decision |
|---|---|---|
| PRD §3 Instance | "one binary, one database" | One instance database plus one database per organization (AD-3). |
| PRD FR-60 | Every agent write names a revision and stale writes are rejected | Only content writes are rejected when stale; field writes are last-write-wins (AD-10, AD-12). |
| PRD FR-12 | An audit entry every time root opens a resource | One entry per root session or token, org and day (AD-5). |
| PRD FR-35 / OQ8 | Mechanism open | Folder `purpose` attribute (AD-23). |
| PRD FR-15 | Key prefix unique per org | Also immutable after creation, and issues don't move between projects in v1 (AD-13). |
| PRD FR-50 | Today covers the current organization | Defaults to the current workspace with an "All workspaces" toggle, per UX delta P1 (AD-22). |
| PRD FR-57 / FR-63 | Client name self-reported | Read per request from MCP `clientInfo`; stateless MCP (AD-18). |
| PRD FR-59 | "many in one call" | Atomic batch of up to 100 (AD-18). |
| EXPERIENCE: permission-denied copy | Names the item type and container | Generic "not found or no access", never naming what the user can't see (AD-4). |

## Implementation notes: batch 2 (2026-12-04)

- **Grants (AD-4).** `instance.db` table `grants` (migration 0005) keyed by user plus resource kind and id, with `org_id`; the same migration adds a nullable `users.created_by`. Sessions and tokens load the user's grants on every request in the same read snapshot; `access.RoleOn` takes the highest grant on the organization or on the target's workspace, KB or project, resolving those containers with one org-file query per target, memoized for the request (a failed lookup is never memoized). A grant counts only while its resource is live (the organization active; any other resource found and not trashed): for roles, visibility and account management alike. Visibility: a container is visible when the actor holds a live role on it or inside it; a visible but unreadable target is `forbidden`, anything else `not_found`. `MoveFolder` and `MovePage` also authorize the destination, and `LinkIssuePage`/`UnlinkIssuePage` the page as well as the issue (`pipeline.MultiTarget`); a malformed extra target is left to the handler's `validation`. Commands `org.CreateUser`, `org.GrantRole`, `org.RevokeRole` (Admin; a grantor grants only up to their own role, only inside their scope, and never to root or a deactivated account, whose roles can still be revoked); readers for users, members and the actor's own access. Readers filter by access before paginating. Account visibility (owner decision 2026-12-04): root sees every account; a non-root admin sees the people holding a live grant on a resource they administer and the accounts they created. Managing an account (owner decisions 2026-12-10 and 2027-01-01): `org.ResetPassword` and `org.SetUserActive` share one rule, which the users list returns as `canManage`: root for anyone else; an admin when every live role of the user lies where they administer, or the user has none and the admin created them; never root, a create-organization holder, oneself or through an agent. The account, role and token commands read their actor again inside the write transaction (`pipeline.ActorRefresher`): two people who deactivate each other leave one active, and a request under way can't leave a token or an account behind. Member reads return deactivated people apart from those who can be chosen: marked `deactivated` in an organization's members, as `deactivatedMembers` of a project, and as `assigneeDeactivated` on an issue. MCP lists leave them out of `members`, and name them on the issues they have. Grants on folders and pages are not built.
- **Trusted proxy (BEN-9).** Off unless `NUCLEUS_TRUSTED_PROXIES` / `--trusted-proxies` lists CIDRs. Then, and only for connections from those networks, `X-Forwarded-For` (right to left, skipping trusted hops), `X-Forwarded-Proto` (`https`/`http`) and `X-Forwarded-Host` (validated like a Host header) feed one per-request value used for the rate-limit IP, Secure cookies, HSTS and both Origin checks. Each header is judged on its own: a malformed one keeps the connection's value for what it carries and leaves the others. Addresses compare unmapped and without IPv6 zones.
- **Pre-write per item (BEN-13, AD-11).** A command declares every versioned item it will change before its handler runs (`pipeline.PreWriteDeclarer`); the history hook snapshots each one, and the agent or restore version after the write is recorded per item against its own pre-write state. The undo restores the primary item only. Items not declared get no pre-write. A folder move changes no page snapshot, so it adds no page versions. No production command changes more than one existing versioned item yet.
- **Work outside the writer (BEN-7).** JSON trees on `CreatePage`, `UpdatePageContent`, `CreateIssue` and `UpdateDescription` are validated and canonicalized before the transaction (`pipeline.Precomputer`), and only for a signed-in actor; the handler uses the result at the point it used to compute it, so error order is unchanged. Markdown conversion already runs in the preparation pass. Validating a tree over 256 KiB before the transaction also takes one of four slots, waiting cancellably (BEN-70): measured on 2 MiB trees of small nodes, 16 at once peaked at 318 to 516 MiB of heap without it and under 100 MiB with it. Smaller trees never wait. Markdown reads of pages and issue descriptions (BEN-99) share those four slots from parsing through rendering, including section reads and each page in a folder. Across three runs with a 600 MiB Go limit, 16 simultaneous MCP requests for a 2 MiB tree of empty paragraphs peaked at 463–484 MiB for pages and 476–478 MiB for issues. With the shared limit, peaks fell to 158–166 MiB and 163–178 MiB respectively. The slots bound tree conversion. Waiting requests still hold the stored JSON fetched from SQLite. A stored tree over 256 KiB that preparation takes is checked only there, under its permit, not in the writer. Still inside the writer, because they need the stored document read in the same transaction: the structure check of the stored document when it is larger than the preparation snapshot limit, `LinkPage` section edits, and the rendering of a stale write's kept version. Markdown emphasis repair (`fixFlanking`) records its corrections against the original string and writes the result once with a builder; Goldmark parsing time is bounded only heuristically by the input size limits, not by a hard wall-time limit.

## Deferred

| Item | Why it can wait |
|---|---|
| OAuth 2.1 for ChatGPT (PRD OQ7) | Not in v1. It's a new `adapter/mcp` authentication path producing the same `Actor`. |
| Optional adapters: SMTP, OIDC | Not in v1. Each becomes a port with a no-op default. |
| Off-host backup (OQ6) | Resolved for v1. Local remains the default. Root can configure an S3-compatible destination in Instance settings and explicitly select it for an on-request backup (AD-21). |
| Longer version retention (OQ5) | Fixed at 3 days through v1. It's an instance setting (AD-6, AD-11). |
| Cross-workspace project sharing | Stays within one org file. Needs a grant-shape change in `access` when added. |
| Moving issues between projects | Needs a key alias table and attribute mapping (AD-13). |
| PostgreSQL (v2) | Ports plus `org_id` on every row keep it an implementation swap with a data merge. |
| Real-time co-editing / CRDT | The block tree with stable ids (AD-7) is the prerequisite. |
| Offline editing | The IndexedDB command outbox (AD-16) is the starting point. |
| Search ranking, tokenizer, snippets | Behind the `search` port. A tokenizer change is an FTS rebuild migration. |
| Optimizing operations in the latency exceptions register (NFR-6) | The target and the register are fixed (AD-26). Fixes are scheduled from the register. |
| Tuning values: autosave debounce, outbox window, idle-close timeout, cache cap, read pool size, `busy_timeout` | AD-15, AD-16 and AD-27 fix the behavior, not the numbers. |
| Metrics endpoint | Logging only in v1 (Conventions: Logging). |
| Intel Mac, 32-bit and other platforms; a Windows installer and Windows service | Outside v1 targets. Pure Go keeps the platforms cheap to add. |
| Disclosure of root's hidden membership (OQ9) | A product decision before outside users join. AD-5 keeps root access a single switch. |
