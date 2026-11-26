# Intent: Self-hosted lightweight workspace — Nucleus

Source: brainstorming session 2026-11-22 to 2026-11-24. Input for product brief, PRD and spec. Items marked UNCONFIRMED or UNCHECKED are not decided facts.

## 1. Vision

A self-hosted, all-in-one workspace (knowledge base + project/issue tracking) that runs on a tiny server (1 CPU / 1GB RAM), feels instant, looks modern and classy, and is AI-native through MCP. Brand idea: your work has a home ("Your work has a home"; login tagline concept "PLAN IT TRACK IT KNOW IT").

Differentiator, in priority order:
1. UI/UX craft: clean, customised, modern, very fast. This is the main focus and the user's main worry (main work screen and admin settings screen).
2. Speed: instant issue creation, buttery typing, very fast search, keyboard-first, Cmd-K.
3. Tiny footprint: single binary, zero external dependencies in core. "All-in-one" alone is not a differentiator (Notion, ClickUp, Plane claim it); linked issues and pages are the real value.
4. AI-native: AI agents read and write the KB and issues over MCP.

## 2. Users and beachhead

- Primary user and beachhead: a solo person, the owner, managing personal tasks and personal information (currently Apple Notes + Obsidian, about 4-5 tasks).
- A second real user is confirmed, so team mode is real for v1.
- Solo mode converts to team mode (reversible while only one member). Permission and sharing UI stays hidden until needed.
- Target scale: about 50 users (soft), 100 at most. Must work on web and mobile web (no native app for now).
- Key jobs:
  - Morning: check today's scheduled tasks, add tasks, link KB pages to tasks.
  - During the day: look up key info in KB pages on mobile or web.
  - Ask AI (Claude Code, Cursor, Codex, ChatGPT, Claude hosted) to populate pages and create/update issues.
  - Default home for all documents of digital life (not photos/videos), rough ideas, PRDs and specs that agents build from.
  - Dogfood: plan and track building the app inside the app.

## 3. Principles

- Core works with zero external dependencies. SMTP, S3-compatible storage and OIDC are optional adapters, not v1 requirements.
- Personal-first, team-ready: the full permission model exists from day one; UI discloses it progressively.
- Every action is reversible: versions, trash, revert. This is what makes free capture and AI free-edit safe.
- AI only calls in. The app never triggers or calls AI; the only AI-related surface is the MCP server. No in-app AI (also keeps the server at 1GB).
- One settings cascade (app > org > workspace > project, inherit + lock) powers themes, branding, status templates, the AI tag, solo mode, KB-enabled and locks.
- The user is the primary initiator of resources; AI may also create them.
- No auto-deletion of stale content (rejected); staleness handled by badges and archive, not deletion.
- 1GB RAM is a floor target, not a ceiling. Language and time are not constraints; correctness and reviewability of AI-built code are.

## 4. Domain model and glossary

- Root user: created at install, controls the whole app, can create users. In v1 root can access everything; modelled as one instance setting (default on) so restricting to admin-only later is a flag; log root access and show a notice in team mode.
- Hierarchy: Organization > Workspace > Projects > issues. Each workspace has exactly one KB, disabled by default and enabled in workspace settings.
- KB: knowledge base. Root folder is called Home (a folder; pages may sit directly in it).
  - Folders nest and can hold folders and pages. Pages are leaves in exactly one folder, cannot have sub-pages, and may link to other pages (backlinks panel).
  - The personal dashboard is called Today, to avoid colliding with Home.
- Guest: an unauthenticated visitor to a public page (v2). Scoped user: an authenticated user with specific permissions, including write, on specific resources. Never call scoped users guests.
- Auth v1: username + password (argon2id, sessions); accounts are created by root/admins, no self-signup. Roles and permissions are per resource.
- First-run flow (web UI):
  1. Binary prints a one-time setup token on first start (or reads a root password env var); entered in the UI to set the root password. First-visitor-claims rejected as unsafe on a public host.
  2. Root can create users before any org exists.
  3. Root or a user creates the first org from the web UI. No seeded default org.
  4. Wizard asks "Just me" or "A team".
- Layout (desktop): the main box holds everything with a small margin from window edges; the content box inside it holds workspace/project/issue/page content.
  - Global navigation (settings; switching org, workspace, project) sits in the main box outside the content box, visible when the content box is contracted.
  - The KB tree sits inside the content box (also when contracted).
  - An expanded content box hides the global area; a top-left arrow toggles (keyboard toggle also).
  - Small screens: content box auto-expanded, no margin, navigation as drawer or slim rail.

## 5. Feature decisions

**KB and editor**
- Block-based editor, but must look continuous (no separate modes, no forced block chrome). Notion-like smoothness is the bar.
- Sidebar tree redesigned: folders and pages clearly distinct (folders first, chevron + folder glyph; pages doc glyph), cleaner nesting like Obsidian, keyboard type-ahead, drag with drop-line.
- Spec/PRD components in v1: tables, code blocks with language, callouts, toggles; page templates (PRD, ADR, API doc). Diagram support via Mermaid block is Could. Full OpenAPI viewer is v2.
- The issue description reuses the same editor.

**Issues**
- Opening an issue goes full screen in place of the board, with a Back button and shortcut; sub-issue navigation goes back step by step. No breadcrumb trail.
- Main area Linear-style (title, details, activity, links, comments); right sidebar Jira-style attributes: Status, Assignee, Priority, Tags, Due Date, Parent Issue, plus admin-defined custom attributes (Could).
- Default statuses: Backlog, Todo, In-progress, Review, Done; freely creatable, editable, deletable, orderable, with a default template copied into new projects. Each status maps to a category (todo/active/done); deleting a status requires reassigning its issues.
- Views: list and board. Today view (due dates; enough for appointments). No reminders or notifications in v1.
- Issues link to KB pages and to other issues.
- Instant creation: client-generated ids, optimistic insert, server-assigned human key (PROJ-123).
- Comments flat, activity = system events (no threads, reactions, mentions).

**Search and navigation**
- Cmd-K palette (jump, search, create, run commands; no extensibility); keyboard-first throughout.
- Search very fast: browser index of cached items plus server FTS5.

**Themes and branding**
- Themes at app (default), org, workspace, project levels; unset inherits from parent; a parent can lock children. Org and workspace have branding and logo; projects may have a logo if the parent allows.
- Knobs: colors, font, density, corner radius, cover image, background image. Design tokens via CSS variables; lock enforced server-side.
- Safeguards: revert to inherited/app default, predefined presets, preview before apply, contrast warning, per-user safe-mode escape hatch. Images resized in browser; curated self-hosted fonts, no external CDN.

**AI / MCP**
- MCP server over streamable HTTP; auth = user-generated bearer token (hashed, revocable) carrying that user's permissions. No OAuth flow in v1.
- AI may freely edit any page unless blocked by the reserved inheriting tag `ai-readonly` on a page or folder (lock badge in tree). No accept/reject suggestion mode.
- Every AI write creates a version snapshot, attributed in history with one-click revert. Write reliability: base-revision check (stale write rejected with latest content), section-level patch ops.
- AI can only move items to trash; permanent delete only from the browser UI. Deleting a folder trashes the subtree as one restorable unit.
- MCP tools cover both KB and issues from day one, including unsorted/inbox handling (user asks external AI to file).
- Skills (AI prompts/templates) stored in a KB Skills folder and exposed through MCP; client support varies.
- MCP doubles as the import path (agents write existing markdown, e.g. planning artifacts, into the KB); no import feature.

## 6. Scope (v1 cap 127 points; supersedes earlier tallies)

- Must 93: auth/root/users 8, permissions 10, hierarchy+cascade 8, editor+spec components 20, KB tree/backlinks 8, issues (list/board/sidebar) 14, MCP token 6, versions+trash+ai-readonly tag 5, search 8, automated off-box backup 3, Today view 3.
- Should 22: Cmd-K 6, themes/branding/presets 10, comments+activity 4, solo mode 2.
- Could 12: custom attributes 6, project templates 3, Mermaid block 3.
- v2 / won't in v1: offline editing and sync, public (guest) pages, notifications/reminders, milestones/cycles, import/export, PostgreSQL, OpenAPI viewer, in-app AI. Also parked: Today cap, day-rollover review, other anti-clutter mechanics.
- Points are rough relative prices, not estimates.

## 7. Build order

- First spike: the editor and Markdown round-trip (carries both "buttery typing" and "AI reliable").
- v0 dogfood core: vertical slice of both KB and issues (basic list, create, status, page links) with MCP covering both from day one, so building agents read the spec and track work inside the app.
- First milestone: AI reads and writes pages reliably. PM/issues are equally important; v1 is not shippable unless both are complete.
- Design before build: design system and key screens (Today, board, issue detail, KB page + sidebar, settings) mocked first (DESIGN.md/EXPERIENCE.md); one reusable settings layout at every cascade level showing inherited / overridden / locked.
- Themes and polish after v0.

## 8. Technical direction

- Backend Go; SQLite (WAL) default behind a storage interface boundary (search behind an interface, avoid SQLite-only features in core) so PostgreSQL can be added in v2.
- Frontend React + TypeScript; editor TipTap (ProseMirror), structured document model so CRDT/realtime could be adopted later. No CRDT in v1.
- SSE for sync; search FTS5 + browser index; PWA for mobile web (installable).
- Single binary with embedded UI. Direct HTTPS with automatic certificates (needs ports 80/443); DNS points at the app; no reverse proxy.
- Writes as idempotent commands with client-generated ids (keeps offline cheap to add later).
- Canonical Markdown dialect with golden round-trip tests. Attachment limits and revision compaction for bloat.
- Host: Oracle free-tier VM, 1 OCPU / 1GB RAM. Automated off-box backup is required.
- Cheap security mitigations: automated permission test matrix, hashed revocable tokens, login rate limiting, audit log.

## 9. Risks and open questions

- UNCONFIRMED: whether ChatGPT's MCP connector requires OAuth. Claude custom connectors accept a static header credential (beta). Check before committing; OAuth only if ChatGPT requires it.
- UNCONFIRMED: Oracle free-tier idle reclamation (reported 7 days of low CPU/network) and exact shape specs; sources dated 2023-2025. A lightly used app may look idle.
- Point estimates are rough; drift likely on the 127 cap.
- Markdown <-> block round-trip fidelity is the largest AI-reliability risk.
- Buttery typing in the editor is the hardest part and is agent-built.
- Permission bugs leaking data to scoped users or AI tokens on a public host.
- Prompt injection: default-allow AI with the user's full permissions plus hostile page content could edit or delete; mitigated by versions, trash-only deletes, `ai-readonly`; optional read-only/scoped tokens are an idea, not decided.
- Review bandwidth for AI-built code; UI taste may not be reached by agents.
- Customizable statuses/attributes may cause inconsistent filing and clutter; revisit if seen in real use.
- Apple Notes migration is manual (no good export); Obsidian notes are plain Markdown and can be ingested by an agent via MCP.
- Login mockup mismatches to fix: email login shown (decision is username), "Create an account" shown (no self-signup), team-oriented copy while the beachhead is solo.

## 10. Naming

Product name: Nucleus (decided later, during UX; replaces the earlier working name, which leaked the implementation language). Brand metaphor is a PLACE (Home, Stacks, main box, "Your work has a home"). All names UNCHECKED for domain, GitHub and trademark; the user selected none.

- Place family shortlist: Hearth, Nook, Atrium, Alcove, Cove, Harbor, Loft, Glade, Veranda, Atelier, Orchard.
- Abstract favourites from the log: Tavo, Orla, Kovi, Elund (coined); Sorrel, Meru, Fenn (soft real words); Fathom, Plume, Ferro (short abstract-real).
- KB terminology is fixed: "KB" and root folder "Home".
