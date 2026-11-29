---
id: SPEC-nucleus
companions:
  - requirements.md
  - glossary.md
  - delivery-plan.md
  - ../../planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md
  - ../../planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md
  - ../../planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md
sources:
  - ../../planning-artifacts/prds/prd-nucleus-2026-11-24/prd.md
  - ../../planning-artifacts/prds/prd-nucleus-2026-11-24/addendum.md
---

> **Canonical contract.** This SPEC and the files in `companions:` are the complete, preservation-validated contract for what to build, test, and validate. Source documents listed in frontmatter are for traceability — consult them only if you need narrative rationale or prose color this contract intentionally omits.

# Nucleus v1

## Why

**Vision plus pain.** People who keep their lives in Apple Notes or Obsidian have no proper home for to-dos: they aren't first-class in those tools. Nucleus is a self-hosted workspace where every to-do is a first-class issue (status, due date, full description) linked to a knowledge base of pages that hold what lasts. A *Squats* page is the reference, and the workout issues linked to it are its history. The day starts in Nucleus on Today. The same workspace is where software gets planned: AI agents (Claude, Claude Code, Cursor, Codex) read and write pages and issues through MCP instead of local Markdown files, and every change they make is versioned, attributed and reversible. It is built for its owner first (Vipin), then for a few trusted developer peers on the same instance. It competes, in order, on interface craft (Linear's bar for issues, Notion and Obsidian's for writing and the tree), speed, a tiny footprint, and deep AI integration. Linked issues and pages are the differentiator; being all-in-one is not. Terms are fixed in `glossary.md`. Per-capability rules are in `requirements.md`.

## Capabilities

- **CAP-1** Install and first run
  - **intent:** The owner installs Nucleus on a small host as one binary that serves HTTPS itself, claims root with a one-time setup token, creates users and a first organization, and chooses solo or team mode.
  - **success:** On a fresh host holding only the binary, Nucleus obtains a certificate, accepts the setup token exactly once, lets root create users before any org exists, and shows the "Just me / A team" choice after the first org is created (requirements.md §CAP-1).
- **CAP-2** Accounts and sign-in
  - **intent:** Users sign in with a username and password to accounts that root or an admin created, and manage their passwords. There is no self-signup.
  - **success:** A new account has no roles and sees a no-access empty state. Repeated failed sign-ins are rate-limited. A deactivated user cannot sign in, and their tokens fail on the next request.
- **CAP-3** Roles and permissions
  - **intent:** Admins grant Admin, Editor or Read-only on an org, workspace, project or KB, covering everything inside it, and one permission model governs the UI, the API and MCP.
  - **success:** The generated matrix (every command and query × role × resource type × adapter, plus foreign-org cases) passes. Revocation applies on the next request. Root never appears in member lists, and its access is audited.
- **CAP-4** Hierarchy and settings cascade
  - **intent:** Admins organize work as org > workspace > project, with one KB per workspace, and configure each level through one inheriting, lockable settings cascade shown in one layout.
  - **success:** An unset setting resolves to the nearest ancestor's value. Writing below a lock is refused in every adapter. Each setting shows its value, whether it is inherited, overridden or locked, and where it comes from, and can revert to inherited in one action. Changing a template affects only projects created afterward.
- **CAP-5** Editor
  - **intent:** Users write pages and issue descriptions in one continuous, mode-less editor with spec-ready blocks, media and effortless typing.
  - **success:** Every FR-24 block type can be inserted from `/`. No chrome shows while reading or typing. Keystrokes render within one frame on a 10,000-word page. The caret animates, unless reduce-motion is on. Video uploads are refused.
- **CAP-6** Markdown round trip
  - **intent:** Every page and issue description converts to and from one canonical Markdown dialect without loss, so agents can read and write it reliably.
  - **success:** The golden corpus passes in both directions for every registered block and inline type, including the block-id preservation cases. A type with no registered projection fails CI.
- **CAP-7** KB tree
  - **intent:** Users browse and organize a workspace's KB as a Home-rooted tree of folders and pages, from the mouse or the keyboard, with folder purposes, user templates and a Skills folder.
  - **success:** Folders sort before pages, each group alphabetically without regard to case. Dragging shows a drop line. Moving a folder moves its subtree. Two pages in one folder cannot share a name. Agents see each folder's `purpose` in listings.
- **CAP-8** Links and backlinks
  - **intent:** Users and agents link pages and issues to each other, and every item shows what links to it, so a page displays its issue history.
  - **success:** A link appears at both ends. A page's backlinks list linked issues with key, title, status and due date, sortable by date. Renaming or moving a page breaks no links. Section links resolve to a heading. Typed issue links show the inverse type at the other end.
- **CAP-9** AI and Non-AI tags
  - **intent:** Agents and users mark pages and folders as written by agents (AI). Users mark them off-limits to agents (Non-AI). Both tags are inherited.
  - **success:** The nearest tag wins. The server refuses every agent create, update, move, trash, restore or AI-tag set that touches Non-AI content. Agents and users (Editor or Admin) can set the AI tag, and only an Admin can remove it. Only users (Editor or Admin) can add the Non-AI tag. AI-tagged pages show a banner, and Non-AI items show a lock badge.
- **CAP-10** Issues
  - **intent:** Users create issues instantly and work them in a full-screen, inline-edited view with attributes, sub-issues, comments and activity, under each project's own statuses, types and labels.
  - **success:** A new issue appears before the server responds and gets a `PREFIX-N` key once confirmed. Creating twice with the same client id yields one issue. Back returns one level at a time and restores scroll, filters and grouping. J/K step through the filtered list. A parent that would make a cycle is refused.
- **CAP-11** List and board
  - **intent:** Users view a project's issues as a list or board, then filter, sort and group them by any attribute.
  - **success:** Filters combine and update as the user types. Dragging a card between groups changes the attribute being grouped by.
- **CAP-12** Today
  - **intent:** Each user starts the day on Today, which shows their assigned open issues due today or overdue, and acts on them in place.
  - **success:** Overdue issues are listed first and marked. Done-category issues are excluded. Scope defaults to the current workspace, with an "All workspaces" toggle. Today is the landing screen unless the user opened a deep link. Status changes and creating an issue due today both work from Today.
- **CAP-13** Search, Cmd-K and keyboard-first
  - **intent:** Users find any accessible page or issue in the current org in moments, and drive frequent actions from the keyboard.
  - **success:** Results never include another org's items or anything the user cannot access. A `PREFIX-N` query finds its issue. Results appear within 100 ms (typical org) or 500 ms (big org). Cmd-K reaches every item and command. `?` lists all shortcuts.
- **CAP-14** Access tokens and MCP server
  - **intent:** A user creates named access tokens and connects Claude, Claude Code, Cursor or Codex to Nucleus's MCP server, which acts with exactly that user's permissions.
  - **success:** Each token is shown once and stored as a hash. A revoked token is rejected on its next request. A token sent anywhere but the Authorization header is refused. An unauthenticated request reveals nothing about content. All four named clients connect.
- **CAP-15** Agent content tools
  - **intent:** Agents do everything a user does with content (read, create, update, link and trash folders, pages, issues and comments), reading and editing whole pages, sections or folders, and using Skills.
  - **success:** A section read returns only that section and its revision. A section edit preserves the ids of every block outside the section. A bulk create of up to 100 issues commits atomically and returns server keys. An invalid status, type or label is refused with the valid values. Skills appear as MCP prompts.
- **CAP-16** Safe agent writes
  - **intent:** Every agent write is protected against stale content, attributed to its user and client, versioned, and revertible in one action. Agents can never delete permanently.
  - **success:** A content write against an old `content_revision` is rejected with the latest content. Every agent write creates a version labelled `User (Client)`. One action reverts it. MCP has no permanent-delete or restore-from-trash path.
- **CAP-17** Versions and history
  - **intent:** Edits autosave continuously. Users create versions with Save, are told when someone else changed an open item, and can view and restore any retained version.
  - **success:** Closing a tab loses no content. When another actor changes an open item, a notice appears, autosave pauses, and the user's unsaved edits are kept as a version before reload. Restoring creates a new version. Versions older than retention (3 days by default) are pruned; current content never is.
- **CAP-18** Trash
  - **intent:** Deleted items and containers go to the trash at the right level and come back intact, and permanent deletion happens only in the web UI.
  - **success:** Workspace trash holds folders, pages, issues and projects, org trash holds workspaces, and the instance trash (root only) holds orgs. A folder is restored with its subtree, or to Home if its original folder is gone. Trashed items are absent from the tree, search and Today. Nothing in the trash expires.
- **CAP-19** Workspace activity and audit log
  - **intent:** Users review every create, update and delete of pages and issues by users and agents in one feed, and root reviews security events.
  - **success:** The feed is filterable by actor, client, action, item type, project or folder, and time, and shows only accessible items. Any entry opens or reverts its item. The audit log records sign-ins, failed sign-ins, token and role changes, root access and permanent deletes.
- **CAP-20** Themes and branding
  - **intent:** Admins theme and brand each level through the cascade, with no risk of breaking the interface. Each user picks light, dark or system, and can always fall back to safe mode.
  - **success:** Every theme has light and dark variants. A color pair below WCAG AA warns before the theme is applied. Revert goes to the inherited theme or to the instance default. Safe mode is reachable from the keyboard on any theme. No theme loads anything from an external host.
- **CAP-21** Layout, navigation and mobile web
  - **intent:** Users work in a main box and content box on desktop, and with full feature parity on a phone, installable as a PWA. The login page follows light or dark.
  - **success:** The content box expands and contracts by arrow or shortcut. Below 600 px, navigation becomes the phone frame. Every web-UI capability has an acceptance test on a phone-sized touch viewport. Login offers no sign-up and no email sign-in.
- **CAP-22** Backup and restore
  - **intent:** Root backs up the whole instance on request, without downtime, and restores it from any backup with a binary command. Backups never run on a schedule.
  - **success:** A backup taken during writes restores to a consistent state, matching the backup exactly (users, permissions, pages, issues, versions, files). A failed backup exits with an error and its reason. Restore works when the web UI does not. A helper copies a backup from the host to the owner's machine on macOS or Windows.
- **CAP-23** Live updates
  - **intent:** Changes made by other users and agents appear in every open tab without a reload.
  - **success:** A change appears within about 2 s. A tab's own writes never trigger the changed notice. A stream whose access was revoked is resynced or closed.

## Constraints

- Meets every target on a 1 CPU / 1 GB host holding a big org (about 10,000 pages and 50,000 issues) with 50 users. 100 users is the hard limit.
- The core uses zero external services and no CDN. SMTP, S3 and OIDC are optional adapters only. The server makes no outbound calls except ACME.
- Nucleus never calls AI. The MCP server is its only AI surface.
- One permission model is enforced in the UI, the API and MCP. An agent never exceeds its user. No data crosses organizations, ever.
- Every action is reversible through versions and trash. MCP never deletes permanently.
- Every write is idempotent by client-generated id, and a confirmed write survives a crash or power loss.
- HTTPS only, except plain HTTP on localhost when no DNS name is set. Access tokens are accepted only in the Authorization header. Passwords use argon2id, tokens are stored hashed, and sign-in is rate-limited.
- Every user-facing operation completes in under 100 ms by default. Any operation that exceeds 100 ms is recorded in the latency exceptions register (`requirements.md` NFR-6) for later optimization. Stricter targets still apply: a keystroke renders within one frame on a 10,000-word page. Big-org search may take up to 500 ms and is a standing entry in the register.
- Fully usable from the keyboard. Default themes meet WCAG AA. Reduce-motion is honored. Supported browsers: current Chrome, Safari, Firefox and Edge, plus iOS Safari and Android Chrome.
- Design before build: the five key screens (Today, board and list, issue detail, KB page with tree, settings) match the approved mockups in EXPERIENCE.md, and the owner signs off before release.
- Correctness and reviewability outrank speed of delivery, because agents write most of the code.
- Delivery order and the v1 release rule are fixed in `delivery-plan.md`.
- Nothing in v1 may rule out a polished install and upgrade path for outside self-hosters, cross-workspace project sharing, PostgreSQL, real-time co-editing (CRDT) or offline use.
- Build follows `ARCHITECTURE-SPINE.md` (AD-1..AD-35). Where it differs from the PRD, the spine wins.

## Non-goals

- A hosted SaaS.
- Any AI inside Nucleus, or Nucleus calling an AI.
- Real-time co-editing of a page, and offline use.
- Sharing across organizations.
- Automatic content deletion: staleness badges, archiving, trash expiry.
- Import or export features (agents bring Markdown in through MCP).
- Notifications, reminders, due times, and scheduled or recurring issues.
- Anti-clutter mechanics: a cap on Today, auto-fading done items, a day-rollover review.
- Instances above about 100 users.
- Everything listed under "Out of scope for v1" in `requirements.md`.

## Success signal

- **SM-1:** Within three months of v1, every one of the owner's to-dos is an issue in Nucleus, and none remain in Apple Notes, Obsidian or elsewhere.
- **SM-2:** The owner's agents create and read all planning documents (PRDs, specs, docs) and development issues in Nucleus, with no local Markdown planning files.
- **SM-3:** From v0 onward, Nucleus's own development is planned and tracked in Nucleus.
- **Counter-metrics:** a new feature never justifies missing a speed target (SM-C1). A rising share of agent writes that the owner reverts signals a problem (SM-C2).

## Assumptions

- The PRD's `[ASSUMPTION]` defaults stand as accepted, non-blocking defaults (listed in `requirements.md` §Assumptions).
- The spine's security defaults stand: 30-day sliding sessions with a 14-day idle expiry, a 12-character minimum password, and 256-bit `nuc_` tokens. Revisit before outside users join.
- Grants and revocations reach open tabs live through `access_changed` events (AD-15/AD-16). This replaces the UX assumption that grants apply only on the next sign-in.
- The 100 ms latency target is measured from user input to visible result, on the NFR-1 reference host (1 CPU / 1 GB) holding a big org.
- The Editor-role boundary in `requirements.md` FR-10 (no managing statuses, types or labels; no creating projects; no restoring from trash) applies to the Editor *role*, not the page editor. The owner's answer is pending confirmation on this.
- Backups run on request, so the command keeps no backups itself (no keep-7) and reports failure by its exit status and message instead of showing it to root.

## Open Questions
- **OQ6:** When to add off-host backups? v1 keeps backups on the host only. The future target is S3-compatible storage, configured through environment variables or instance settings; which one is not yet decided. Until then, losing the host loses every backup.
- **OQ9:** Should members of other organizations be told that root can read their content? Stays open for v1.
- UX and visual open questions (E2–E19, D3–D23) stay in EXPERIENCE.md and DESIGN.md.

## Owner updates — content names and layout

- FEN-2: Page titles, folder names and issue titles are limited to 50 characters. Existing longer names are shortened to their first 50 characters. When sibling names collide, append `1`, `2`, and so on, shortening the prefix by the number of digits and skipping occupied names.
- FEN-3: Page headings wrap within their available width. A truncated folder name reveals its full text on hover and remains accessible from the keyboard and to screen readers.
- FEN-4: Independent buttons and shortcuts toggle the left navigation and right panel. Use Cmd+Option+Shift+L/R on macOS and Ctrl+Alt+Shift+L/R elsewhere; retain Cmd/Ctrl+B for bold.
- FEN-5: Page and issue tables can expand beyond the normal text width to use the available main-content area, with local horizontal scrolling when necessary. Ordinary text keeps its readable width.
- FEN-6: The page and issue history view shows differences between a selected version and the current version by default, with an option to compare against another historical version.
- FEN-7: Do not surround the page or issue title or main editing area with a green box while typing; keep the caret and a usable keyboard-focus indication.
