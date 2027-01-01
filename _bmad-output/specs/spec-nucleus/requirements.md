# Requirements — Nucleus v1

The rules behind each capability in SPEC.md, keyed by `CAP-N` and keeping the PRD's FR and NFR ids for traceability. Owner-confirmed architecture and UX deltas are already applied here; **Δ** marks a rule that differs from the PRD text. Priority is MoSCoW (see `delivery-plan.md` for points). The "how" is in `ARCHITECTURE-SPINE.md` (AD-n) and EXPERIENCE.md / DESIGN.md.

## CAP-1 Install and first run — Must (wizard: Should)

- **FR-1** One binary with embedded UI. A fresh host with only the binary serves the web UI, with no database server, cache, search engine or CDN. SMTP, S3 and OIDC are optional.
- **FR-2** With DNS pointing at the host and ports 80/443 open, Nucleus obtains a certificate on first start and renews it without restart. With no DNS name, it serves plain HTTP on localhost only and refuses plain HTTP from any other address.
- **FR-3** Root's password is set with a one-time setup token printed at start, or with an environment variable. Until it is set, every route except setup is unavailable. The token works once and is rejected after use or after the env password is set. No flow lets a first visitor claim root without the token.
- **FR-4** Root can create users before any organization exists.
- **FR-5** A user with the create-organization permission creates an org from the web UI. A new instance has none.
- **FR-6** After creating their first org, the user picks "Just me" (solo mode) or "A team". They can change it while the org has one listed member.
- Binary commands: `serve`, `backup`, `restore <backup>`, `version`. Build targets: linux/amd64, linux/arm64, darwin/arm64 (AD-21, Stack).

## CAP-2 Accounts and sign-in — Must

- **FR-7** Username and password sign-in with a server-side session, and sign-out. Failed sign-ins are rate-limited per username and per client; a browser that has signed in as the user before has its own limit in place of the username's. Passwords are stored as memory-hard one-way hashes. There is no email sign-in and no self-signup.
- **FR-8** Root and any admin (of an org, workspace or project) create accounts with a username and initial password. A new account has no roles. A roleless user sees a no-access empty state, never a blank screen.
- **FR-9** Users change their own password. Root and admins reset passwords for, and deactivate, users holding a role in their scope. A deactivated user cannot sign in, and their tokens fail. A password change or deactivation revokes every session (AD-33); deactivation also revokes every token for good, and activating brings neither back.

## CAP-3 Roles and permissions — Must

- **FR-10** An admin grants or revokes Admin, Editor or Read-only on their resource, or on any workspace, project or KB inside it.
  - Admin is full access, including settings and members. Read-only allows viewing and changes nothing.
  - **Δ** Editor (OQ4, owner decision) sits between them. An Editor creates, edits, links, moves and trashes content (folders, pages, issues, comments) inside the resource, and cannot change settings, members, roles or locks. Because grants add access, Editor can be granted on specific resources to a read-only authenticated user. Editors cannot grant roles, manage statuses, issue types or labels (they only view them), create projects, or delete permanently. They can restore from trash only the items they themselves trashed, including through their agents. They can trash only items they created (issues, pages, folders, comments); an Admin at any level containing an item can trash any item. Editors can add the Non-AI tag; removing it is Admin-only [ASSUMPTION].
  - A KB can be granted without its workspace's projects.
  - Granting above one's own role, or outside one's scope, is refused.
  - A revocation applies on the user's next request, including requests from their agents.
- **FR-11** Root holds the create-organization permission by default and grants or revokes it. Only holders can create orgs. Without it, "New organization" is hidden.
- **FR-12** Root is a hidden member of every org: it has full access but is absent from member lists, the assignee picker and sharing UI. Its access is an instance setting (`root_access`, on by default). Root's changes are attributed to root. **Δ** Root access to an org where it holds no grant writes one audit entry per (root session or token, org, UTC day), before the first response (AD-5).
- **FR-13** The UI, the API and MCP enforce the same permissions, and an agent never exceeds its token's user. A generated matrix covers every command and query × role × resource type × adapter, plus foreign-org, KB-only-grantee and disabled-KB cases (AD-26).
- **Δ** A user who cannot read an item gets `not_found`. One who can read it but cannot act gets `forbidden`. The denied state never names an item or container the user cannot see (AD-4).

## CAP-4 Hierarchy and settings cascade — Must

- **FR-14** Org admins create workspaces. Each workspace has one KB, disabled by default and toggled in workspace settings. Disabling hides the KB and keeps its content, and re-enabling restores it unchanged.
- **FR-15** Workspace admins create projects with a name and key prefix. The prefix is unique in the org, and keys are `PREFIX-N`. **Δ** The prefix is immutable after creation, and issues do not move between projects in v1 (AD-13).
- **FR-16** A new project copies statuses and issue types from the templates in effect. Defaults: Backlog, Todo, In-progress, Review, Done; Task, Bug, Feature. A template change affects only projects created later.
- **FR-17** Admins set cascading settings at their level. An unset level uses the nearest ancestor's value, then the instance default.
- **FR-18** Admins lock a setting for every level below. Overriding a lock is refused in the UI, the API and MCP, and the locked value is effective everywhere below.
- **FR-19** One settings layout at every level shows each setting's effective value, its state (inherited, overridden or locked) and its source level. An override reverts to inherited in one action.
- Org-only setting: `solo_mode`. Instance-only settings: `upload_limit`, `version_retention`, `root_access` (AD-6).

## CAP-5 Editor — Must (Mermaid: Could)

- **FR-22** One continuous surface for pages and issue descriptions, with no edit/view modes. No toolbar, border or handle shows while reading or typing. `/` opens an insert menu covering every FR-24 block. Issue descriptions use the same editor and blocks. **Δ** Text blocks get no hover handles and move with `Alt+↑/↓`. Handles appear only on tables, images, code blocks, attachments and embeds (UX P3).
- **FR-23** The caret animates to each new position (typing, arrow keys, clicking, line changes). It never delays input or lags the text, and it doesn't animate under reduce-motion.
- **FR-24** Blocks: paragraph, headings, bulleted, numbered and check lists, quote, divider, table (add, remove and reorder rows and columns), code block (language, highlighting, whitespace exact), callout, toggle, and links to URLs, pages and issues.
- **FR-25** Upload images, or paste an image URL that renders as an image (external images: `https` only, no referrer; AD-35).
- **FR-26** A pasted video link renders a player. **Δ** Players embed only from YouTube, Vimeo and Loom; other links stay plain links (AD-35). Video file uploads are refused with a message that only links work.
- **FR-27** File attachments on pages and issues, shown as download cards. An upload over the instance upload limit (a setting with a default) is refused before upload, with the limit shown.
- **FR-28** Pasted Markdown, and HTML copied from web pages, become formatted blocks with source styling dropped.
- **FR-30** *(Could)* A Mermaid block renders as a diagram and edits as source.
- **Targets:** each keystroke renders within one frame (about 16 ms) on a 10,000-word page on a mid-range laptop, and stays imperceptible on a mid-range phone. A 10,000-word page opens within the NFR-6 target.

## CAP-6 Markdown round trip — Must (first spike)

- **FR-29** Every page and issue description reads and writes as one canonical Markdown dialect. Converting editor → Markdown → editor changes nothing for every FR-24..FR-27 block, as proved by a golden round-trip corpus. Markdown an agent writes displays as the agent intended.
- Content is stored as a Nucleus block tree with stable block ids, and Markdown is never the source of truth (AD-7). One Go converter (AD-8). Every block and inline type registers a projection; reference types keep their entity when a Markdown write omits them (AD-9).

## CAP-7 KB tree — Must

- **FR-31** The tree is rooted at Home and nests to any depth. Subfolders come first, then pages, each sorted alphabetically without regard to case, with numbers in names compared by value (2 before 10). Folders and pages differ by glyph and type weight as well as position. **Δ** The tree lives in the floating rail. Several folders may be open at once, and the folder holding the open page is marked with an accent glyph (UX P2).
- **FR-32** KB admins and Editors create, rename and drag-move folders and pages, with a drop line while dragging. A keyboard "Move to…" alternative exists. Two pages in one folder cannot share a name. Moving a folder moves its subtree. Non-Admins trash only folders and pages they created. A non-Admin trashing a folder that holds others' items is refused, and the message names how many items block it [ASSUMPTION].
- **FR-33** Keyboard navigation: move, expand and collapse, open, and type-ahead jump.
- **FR-35** **Δ** A folder has an optional short `purpose` attribute (e.g. "API spec", "ADRs"), set by users or agents, returned in MCP listings. There is no index-page convention (AD-23; resolves OQ8).
- **FR-36** Any page can be marked as a template (`is_template`). A new page can start from any template in the workspace, copied with fresh block ids. Nucleus ships no built-in templates.
- **FR-37** Pages in the `Skills` folder directly under Home are offered to agents as skills.

## CAP-8 Links and backlinks — Must

- **FR-34** Pages link to pages and issues. Every page shows a backlinks panel. Linked issues show key, title, status and due date, sortable by date. An issue shows the pages it links to and the pages that link to it. Renaming or moving a page breaks no links, because links store ids. A link can target a page section by heading.
- **FR-43** Typed issue↔issue links: blocks / is blocked by, duplicates / is duplicated by, relates to. Each link shows at both ends with the inverse type.

## CAP-9 AI and Non-AI tags — Must

- **FR-38** Users tag pages and folders AI or Non-AI. A folder's tag applies beneath it, and the nearest tag wins. The tree badges tagged items, with a lock badge for Non-AI. Editing an AI-tagged page shows a banner saying it is meant to be written by AI, and the user can still edit. **Δ** Who changes tags:
  - **AI tag:** agents set it through MCP, and Editors and Admins set it in the web UI (owner decision, 2026-11-28). Only an Admin removes it, in the web UI. Agents cannot remove it.
  - **Non-AI tag:** Editors and Admins add it in the web UI. Only an Admin removes it [ASSUMPTION].
- **FR-62** Agents can see tags. Every agent create, update, move, trash, restore **and AI-tag set** touching Non-AI content is refused (`non_ai`), counting the target, its old and new parent chains, and its descendants. Moving into or out of a Non-AI folder is refused. Linking to a Non-AI page is allowed. The only tag tool in MCP sets the AI tag.

## CAP-10 Issues — Must (comments: Should; custom attributes: Could)

- **FR-39** Create from the list, board, Cmd-K or a shortcut with a title only. The issue appears immediately. The server-assigned key shows on confirmation. The same client-generated id twice yields one issue. A rejected create stays as a failed row offering Retry or Discard.
- **FR-40** Opening an issue replaces the list or board with a full-screen view that has its own shareable URL (`/o/<orgId>/issue/<KEY>`). Back (button or shortcut) returns one level per press, through sub-issues, and restores scroll, filters and grouping. J/K step through the current filtered list. There is no breadcrumb trail.
- Layout: the main area holds title, description, sub-issues, links, then comments and activity. The sidebar holds type, status, assignee, priority, labels, due date and parent.
- **FR-41** Attributes are type, status, at most one assignee (project members only, never root), priority (Urgent, High, Medium, Low or None), labels from the project set (no free typing), a date-only due date, and an optional parent. All are edited inline. Single-key shortcuts set assignee, labels and priority. Single-key shortcuts never fire while typing, and a personal switch turns them off.
- **Issue deletion:** an Admin of the issue's project, workspace or org can trash any issue. Any other user can trash only issues they created. Every issue records its creator; an agent's creations belong to its user. The same rule applies to pages, folders and comments.
- **Deleting an issue with sub-issues** asks whether to trash its sub-issues too:
  - **Yes:** the issue and all its sub-issues go to the trash as one unit.
  - **No:** its direct sub-issues become standalone issues, and then the issue alone is trashed.
  - Undo reverses either choice, including re-parenting.
  - Through MCP, the agent must state the choice (`trash` or `detach`); omitting it returns `validation`.
  - For a non-Admin, "Yes" is offered only when they created every issue in the subtree [ASSUMPTION].
- **FR-42** Sub-issues live in the same project and nest to any depth. A parent that would create a cycle is refused. An issue lists its sub-issues with status.
- **FR-44** Project admins create, rename, reorder and delete statuses, each mapped to a category. A status with issues can't be deleted until they move, and the last done-category status can't be deleted.
- **FR-45** Project admins create, rename and delete issue types and labels, defined per project. A type with issues can't be deleted until they move. Deleting a label removes it from every issue.
- **FR-48** *(Should)* Flat comments. Comments and activity (status, assignee and attribute changes) share one timeline, oldest first. Agent entries show user and client label. No threads, reactions or @mentions.
- **FR-49** *(Could)* Org or workspace admins define custom issue attributes, which apply to every project beneath and appear in the sidebar. Projects can't define their own.
- Field edits (title and every attribute) are last-write-wins per field, never rejected as stale; constraints still apply (AD-12).
- **Δ** Completing an issue plays a calm celebration, and reduce-motion shows the settled state (UX P4).

## CAP-11 List and board — Must

- **FR-46** List and board views. The board has one column per status by default, and dragging a card between columns changes status. A keyboard move alternative exists.
- **FR-47** Filter by status, type, assignee, priority, label, due date and title text; filters combine and update as you type. Sort by any attribute. Group by status, type, assignee, priority or label. Moving a card between groups sets the grouped attribute. View state lives in the URL.

## CAP-12 Today — Must

- **FR-50** Shows the user's assigned open issues that are due today or overdue. **Δ** Defaults to the current workspace, and the "All workspaces" toggle widens to every accessible project in the org, grouped workspace > project (UX P1, AD-22).
  - Overdue issues come first and are marked. Done-category issues are excluded.
  - In solo mode, new issues are assigned to their creator.
  - From Today, a user can change status, open an issue, or create one due today. Quick-add has a project chip defaulting to the last-opened project.
  - "Today" and "overdue" are computed on the server from the user's time-zone preference, the same in the UI and MCP.
- **FR-51** Today is the landing screen after sign-in, unless the user opened a deep link.

## CAP-13 Search, Cmd-K and keyboard-first — Must (Cmd-K: Should)

- **FR-52** Search matches titles and full content (page text, issue descriptions) across the current org, limited to accessible items and never other orgs. `PREFIX-N` finds its issue by exact match. Results show the item type, location (workspace, project or folder) and matching text.
- **FR-53** Filters: chosen workspaces or projects, and pages-only or issues-only.
- **FR-54** *(Should)* Cmd-K (Ctrl-K elsewhere), keyboard only: jump to any item, search, create a page or issue, and run commands (switch workspace, toggle content box, open settings). No plugins or user commands.
- **FR-55** Every frequent action has a shortcut. All shortcuts are listed from the palette or `?`.
- **NFR-4** Results within 100 ms of a keystroke in a typical org, and 500 ms in a big one.

## CAP-14 Access tokens and MCP server — Must

- **FR-56** Users create named tokens in the web UI and see each once. They list tokens with last-used times and revoke them. Only a hash is stored. A revoked token, or one belonging to a deactivated user, fails on its next request. A token carries exactly its user's current permissions.
- **FR-57** MCP over streamable HTTP at `/mcp`, stateless, with a bearer token in the Authorization header only. A token in a URL is refused. A request without a valid token is rejected and reveals nothing. Works with Claude custom connectors, Claude Code, Cursor and Codex.
- **Not in v1 (OQ7, owner decision): ChatGPT** needs OAuth 2.1, which v1 lacks. When it is added after v1, it needs:
  - RFC 9728 protected-resource metadata at `/.well-known/oauth-protected-resource`, plus `WWW-Authenticate` on 401
  - RFC 8414 / OIDC discovery
  - PKCE S256
  - client registration via CIMD (preferred), DCR (RFC 7591) or a predefined client
  - the `resource` bound to the token audience
  - per-request checks of issuer, audience, expiry and scopes

  ChatGPT write tools always require user confirmation, and write-capable MCP may be limited to Business and Enterprise plans. Claude connectors' static-header auth was reported as beta and set by an org owner; re-check it before relying on it.

## CAP-15 Agent content tools — Must

- **FR-58** KB tools:
  - list a folder, with each folder's `purpose`
  - read a page whole or one section by heading, which returns only that section plus the page's revision
  - read a whole folder of pages, paginated by byte budget with a cursor
  - search
  - create folders and pages, and update pages
  - upload images and attachments
  - move items, link to pages and issues, and trash

  All page content is canonical Markdown.
- **FR-59** Issue tools:
  - list, filter and search issues
  - read an issue with its comments, activity and links
  - create issues and sub-issues. **Δ** Bulk create is one atomic command of up to 100 items, which may reference earlier items by client id.
  - update any attribute, comment, create typed links to issues and pages, and trash
  - read a project's statuses, types and labels

  Server keys are returned to the agent. A nonexistent status, type or label is refused with the valid values.
- **FR-61** Replace, insert or delete one section (addressed by heading id, or by heading text or path matched ignoring marks, whitespace and case) without sending the page. An ambiguous or missing match returns candidates. Block ids outside the section are preserved.
- **FR-65** Agents list and use Skills pages as MCP prompts, plus a `kb_list_skills` tool for clients without prompt support.
- Agents cannot touch settings, members, roles, tokens, the Non-AI tag, AI-tag removal or permanent delete through MCP. They can set the AI tag (FR-38).

## CAP-16 Safe agent writes — Must

- **FR-60** **Δ** Every agent content write names its base `content_revision`. A stale one is rejected with the latest content, and the agent retries. Field writes are not rejected as stale (AD-10, AD-12).
- **FR-63** Every agent write, including attribute changes, creates a version labelled `User (Client)` (e.g. "Vipin (Claude Code)"). **Δ** The client name comes from MCP `clientInfo` on each call, falling back to the token name (AD-18). Client names are labels, not proof; the token identifies the user. One action reverts any agent write.
- **FR-64** Agents trash but never delete permanently. **Δ** Agents cannot restore from trash in v1 (AD-14).

## CAP-17 Versions and history — Must

- **FR-66** Edits autosave continuously, and each save advances the revision. Save (button or shortcut) creates a version. Closing the tab without Save loses no content but creates no version.
  - When another user or agent changes an open item, the browser shows a changed notice with a reload. The new content waits until the user reloads, and autosave never overwrites it in the meantime.
  - The user's unsaved edits are kept as a version before the reload.
  - Each version records its author label, time and content.
- **FR-67** View any retained version and restore it. A restore creates a new version, so it can itself be undone.
- **FR-68** Versions older than retention are pruned, never the current content. Retention is an instance setting, 3 days by default, and it stays 3 days through v1 (OQ5, owner decision). Risk: an agent mistake found on day 4 can only be recovered from trash or backup.

## CAP-18 Trash — Must

- **FR-20** Admins delete a project, workspace or org. It goes to the trash with everything inside it as one unit, and an admin can restore it intact. A deleted project goes to workspace trash, a workspace to org trash, and an org to instance trash (root only).
- **FR-21** Permanent delete is web-UI only, with a confirmation naming what will be lost. MCP offers none. Nothing in the trash is deleted automatically.
- **FR-69**
  - Workspace admins view, restore and permanently delete workspace trash. Editors restore only the items they trashed. Org admins do the same for org trash, and root for instance trash.
  - A trashed folder returns with its subtree. An item whose original folder is gone returns to Home.
  - Trash never expires, and trashed items are absent from the tree, search and Today.

## CAP-19 Workspace activity and audit log — Must

- **FR-70** The workspace feed lists every create, update and delete of pages and issues, newest first. It filters by actor, client, action, item type, project or folder, and time range. Any entry opens the item or reverts it to a specific version. Agent entries show the `User (Client)` label. The viewer sees only accessible items. Autosaves coalesce into one entry, and an entry whose version was pruned shows it as expired.
- **FR-71** Root views the audit log: sign-ins, failed sign-ins, token creation and revocation, role grants and revocations, root access to orgs, and permanent deletions.

## CAP-20 Themes and branding — Should

- **FR-72** Themes are set at instance, org, workspace or project level, inherited when unset, and lockable.
- **FR-73** A theme sets colors, font (from a curated self-hosted set or the system font), density, corner radius, cover image and background image, with light and dark variants. No theme loads fonts, images or styles from an external host. Images are resized and compressed (WebP) in the browser before upload.
- **FR-74** Admins set a name and logo for orgs and workspaces, and projects too if the parent allows. The header shows the current workspace's or project's logo and accent.
- **FR-75** Editing a theme starts from a curated preset, shows a preview before applying, and reverts in one action to inherited or to the instance default. A color pair below WCAG AA warns before the theme is applied.
- **FR-76** Each user picks light, dark or system.
- **FR-77** Per-user safe mode shows the built-in theme whatever the cascade sets, reachable from the keyboard and the user menu even when a theme makes the interface unreadable.

## CAP-21 Layout, navigation and mobile web — Must (login: Must)

- **FR-78** On desktop, a main box (global navigation: settings, org, workspace and project switching) holds the content box with the current item. **Δ** The KB tree sits in the floating rail (UX P2).
- **FR-79** The content box expands to hide the global area and contracts again, by the arrow at its top left or a keyboard shortcut.
- **FR-80** On small screens (below 600 px), the content box fills the screen with no margin, and navigation becomes the phone frame: bottom tab bar (Today, Projects, Knowledge, Search) and an avatar sheet.
- **FR-81** Every web-UI feature works in a mobile browser (all of v1 except FR-1, FR-2 and FR-84), installable as a PWA. Every web-UI capability has an acceptance test on a phone-sized touch viewport.
- **FR-82** The login page asks for username and password only, in light and dark, with no account creation and no email sign-in. Its copy suits a solo owner or a team, in the brand tone "Your work has a home".

## CAP-22 Backup and restore — Must

- **FR-83** **Δ** On request only (`nucleus backup`, never on a schedule, owner decision 2026-11-28), Nucleus writes a consistent backup of the whole instance (data, files and the certificate cache, with a manifest) to a host directory without stopping service. The format is documented and includes a Markdown rendering of each page. A backup taken during writes restores consistently. A failed backup exits with an error and its reason. A repo helper runs the backup on the host and copies it to a local folder passed as an argument (never stored in the repo), then removes it from the host; it runs on macOS and Windows.
- **FR-84** Root restores the whole instance from a chosen backup with a binary command that works without the web UI. Afterward, the instance matches the backup exactly: users, permissions, pages, issues, versions and files. **Δ** A new binary never backs up by itself (owner decision 2026-11-29): the owner takes a backup before upgrading, and rollback is the previous binary plus that backup (AD-21).
- Backups stay on the host in v1. The future off-host target is S3-compatible storage, configured through environment variables or instance settings (choice open, OQ6). Nothing in v1 may preclude it.

## CAP-23 Live updates — Must

- **NFR-7** Other users' and agents' changes appear without reload within about 2 s. For an open item, this is the FR-66 changed notice. A tab's own writes never trigger the notice. Access changes reach open streams, which resync or close (AD-15..AD-17).

## Cross-cutting NFRs

- **NFR-1** All targets met on 1 CPU / 1 GB with a big org (about 10,000 pages, 50,000 issues) and 50 users. 1 GB is a floor, not a ceiling. A fractional-OCPU host would tighten every target.
- **NFR-2** Up to 100 users, with about 10 users plus their agents active at once.
- **NFR-3** No external services in the core.
- **NFR-5** Keystroke within one frame on a 10,000-word page (see CAP-5).
- **NFR-6** **Δ** Every user-facing operation (app open, page switch, issue open, board drag, create, save, filter, navigation and the rest) has a default target of under 100 ms from input to visible result on the NFR-1 host (OQ1, owner decision). Any operation measured above 100 ms is listed in a **latency exceptions register**: a test-produced report naming the operation, the measured p50/p95, and the conditions. It is kept for later optimization and does not block release. Big-org search (≤ 500 ms) is a standing entry. Page switching is optimistic and may wait on a cache miss, which is itself a candidate entry.
- **NFR-8** HTTPS only, except localhost HTTP without DNS. Tokens only in the Authorization header. Memory-hard password hashing; hashed tokens.
- **NFR-9** Sign-in is rate-limited per username and per client. A browser that has signed in as the user before has its own limit; all others share the username's (AD-33).
- **NFR-10** The permission matrix proves every role on every resource type through the API and MCP, including that no data crosses orgs.
- **NFR-11** Security events go to the audit log.
- **NFR-12** A confirmed write survives a crash or power loss.
- **NFR-13** Every write is idempotent by client-generated id.
- **NFR-14** Current Chrome, Safari, Firefox and Edge on desktop, plus iOS Safari and Android Chrome.
- **NFR-15** Fully keyboard-usable. Default themes meet WCAG AA. Reduce-motion is honored. Hit areas are 44 px (EXPERIENCE.md Accessibility Floor).
- **NFR-16** The five key screens match their approved designs, and the owner signs off before release.

## Out of scope for v1

- ChatGPT and OAuth for agents (later version).
- Off-host backups, including S3 (later), and restoring a single item or org from a backup.
- Sharing projects across workspaces (later; must remain possible).
- Custom roles beyond Admin, Editor and Read-only, and grants on a folder or page.
- Scoped or read-only access tokens.
- An agent inbox.
- Public pages for guests, the OpenAPI viewer, milestones and cycles, PostgreSQL, and offline editing and sync (all v2).
- Built-in templates, project templates, staleness handling, recurring issues and due times.
- Shareable theme files and organization-branded login URLs.
- Moving issues between projects.
- A polished install and upgrade experience for outside self-hosters (must remain possible).
- Idea backlog, not adopted:
  - a pinned "on my desk" shelf
  - hover-peek previews
  - tabs and split panes
  - a Today cap
  - auto-fading done items
  - a day-rollover review

## Assumptions (accepted defaults, owner-deferred)

Each default stands until real use contradicts it or the phase that uses it reopens it:

- Grants only add access.
- Admins reset passwords and deactivate users within their scope.
- A KB can be granted on its own.
- Disabling a KB keeps its content.
- The default statuses and issue types listed in FR-16.
- Permanent delete asks for a confirmation.
- Trash never expires.
- `/` opens the insert menu.
- Check lists are a block type.
- The upload limit is an instance setting.
- HTML paste is supported.
- Page names are unique within a folder.
- Any page can be a template.
- Only an Admin removes the Non-AI tag.
- A non-Admin's folder trash is refused when the folder holds others' items.
- The FR-43 link types.
- Labels are per project.
- Search covers full text.
- Agents may link to Non-AI pages.
- The client label falls back to the token name.
- Version retention is a setting.
- About 10 users are active concurrently.
- The 16 ms keystroke target.
- The browser matrix.
- Counter-metrics SM-C1 and SM-C2.
