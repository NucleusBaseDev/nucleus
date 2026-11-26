# Addendum: Nucleus PRD

This addendum holds detail that belongs downstream (architecture, solution design) or that supports PRD decisions without fitting the PRD body. The PRD cites each section by its ID (for example, addendum A1).

## A1. MCP client authentication landscape (researched 2026-11-25)

| Client | Static bearer / header | OAuth | No auth (— = not checked) |
|---|---|---|---|
| ChatGPT (developer mode / Apps SDK) | **No** | Yes — OAuth 2.1, auth code + PKCE S256 | Yes (or "mixed": per-tool noauth/oauth2) |
| claude.ai custom connectors | Yes (static request headers) | Yes | Yes |
| Claude Code | Yes (`--header` / `headers`) | Yes | — |
| Cursor | Yes (`headers` in mcp.json) | Yes | — |
| Codex CLI | Yes (`bearer_token_env_var`, `http_headers`) | Yes (default) | — |

OAuth and ChatGPT are not in v1 (owner decision, 2026-11-26). This research is kept for a later version. ChatGPT OAuth requirements, if adopted: RFC 9728 protected-resource metadata at `/.well-known/oauth-protected-resource` with `WWW-Authenticate` on 401; RFC 8414 / OIDC discovery; PKCE S256 mandatory; client registration via CIMD (preferred), DCR (RFC 7591) or a predefined client; bind the `resource` parameter to token audience; validate issuer/audience/expiry/scopes per request.

ChatGPT plan notes (sources conflict): write-capable MCP is available on Business and Enterprise/Edu; Pro is reported as read/fetch only; Plus is unclear. Write tools (no `readOnlyHint`) always require user confirmation in ChatGPT.

Claude caveat: the static-header credential for custom connectors was reported as beta, set once by an organization owner. Re-check before relying on it.

Sources: developers.openai.com/apps-sdk/build/auth; developers.openai.com/api/docs/guides/developer-mode; help.openai.com/en/articles/12584461; claude.com/docs/connectors/building/authentication; learn.chatgpt.com/docs/extend/mcp. The Claude Code and Cursor rows come from prior knowledge and were not re-verified.

## A2. Technical direction (from brainstorm intent, for architecture)

*Superseded by `architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md`, which decides the binding versions of these points: one instance database plus one per organization, the version pins, and stale rejection for content writes only. It is kept here for history.*

- Backend Go; SQLite (WAL) by default behind a storage interface, with search behind its own interface. Avoid SQLite-only features in core so PostgreSQL can be added in v2.
- Frontend React + TypeScript. Editor TipTap (ProseMirror) with a structured document model, so CRDT/realtime could be adopted later. No CRDT in v1.
- SSE for live sync. Search uses SQLite FTS5 plus a browser-side index of cached items. PWA for mobile web.
- Single binary with embedded UI. Direct HTTPS with automatic certificates (ports 80/443), no reverse proxy.
- Writes are idempotent commands with client-generated ids, which keeps offline support cheap to add later.
- Canonical Markdown dialect with golden round-trip tests. Attachment limits and version compaction to control bloat.
- Passwords: argon2id. Sessions server-side.
- Intended host: Oracle free-tier VM, 1 OCPU / 1 GB RAM (unconfirmed; see A5). The owner accepts the idle-reclamation risk.
- Build order: the first spike is the editor and Markdown round trip. v0 is a dogfood vertical slice of KB and issues with MCP. Design (DESIGN.md / EXPERIENCE.md) comes before build. Themes and polish come after v0.

## A3. Naming (resolved: Nucleus)

Name: **Nucleus** (decided during UX, 2026-11-25; wordmark NUCLEUS, "Core N" logo mark). It replaces the earlier working name, which leaked the implementation language. The brand metaphor is a place ("Your work has a home"; login tagline concept "PLAN IT TRACK IT KNOW IT"). Earlier place shortlist: Hearth, Nook, Atrium, Alcove, Cove, Harbor, Loft, Glade, Veranda, Atelier, Orchard. Abstract favorites: Tavo, Orla, Kovi, Elund, Sorrel, Meru, Fenn, Fathom, Plume, Ferro. None of these names, Nucleus included, has been checked for domain, GitHub or trademark availability. The owner deferred that check (2026-11-26).

## A4. UX handoff notes (for bmad-ux; from the brainstorm log)

These visual and interaction details were decided or favored in brainstorming. They belong in DESIGN.md and EXPERIENCE.md, not in the PRD.

- **Quality references:** Linear for issues, Notion for editor smoothness, Obsidian for clean tree nesting. The bar is "classy": clean, customized, modern, very fast.
- **KB tree:** folders first, with a chevron, a folder glyph and medium weight. Pages have a document glyph and regular weight. Thin indent guides, spring-animated expand, a drop line while dragging, arrow-key navigation, and type-ahead.
- **Main box and content box:** the background or cover image shows through the main box's margin and left area, behind an elevated, rounded content box. Expand and contract use a spring animation. What the left area shows depends on context.
- **Wayfinding:** the project or workspace accent and logo appear in the header.
- **Issue view:** inline editing everywhere. Links appear as consistent chips. Comments and activity share one timeline, with agent entries marked. Returning restores scroll position and filters. J/K step through the filtered set. Single-key shortcuts set assignee, label and priority, driven by Cmd-K.
- **Page switching:** optimistic UI with instant transitions. Switching may wait when a page is not in the browser cache. This is input to the NFR-6 targets.
- **Login direction (sample mockups exist in light and dark):** split layout, a mint or green accent, and a big, bold, tight sans-serif headline ("PLAN IT TRACK IT KNOW IT"). Tagline "Your work has a home", a PLAN/TRACK/KNOW icon row, a huge faded wordmark, a rounded card and a theme toggle. Fixes from the mockup review: sign in by username, not email; no "Create an account"; copy that suits a solo owner as well as a team.
- **Themes:** two reset levels ("inherit from parent" and "instance default"). Images are compressed in the browser (WebP). Curated self-hosted fonts plus the system font. Curated presets that are pretty, clean and modern.
- **Idea backlog, not adopted for v1:** a pinned "on my desk" shelf with recents on top, hover-peek previews, tabs and split panes, shareable theme files (JSON), organization-branded login URLs, a cap on Today, done items fading automatically, and a day-rollover review. The completion micro-animation was later adopted in UX as a calm completion celebration (EXPERIENCE P4). The KB tree moved into the floating rail (EXPERIENCE P2).

## A5. Host note

The intended Oracle Always Free shape (reported as E2.1.Micro, 1/8 OCPU burstable, 1 GB) was not confirmed. NFR-1 is written against 1 CPU / 1 GB, the shape A2 assumes. A fractional OCPU would tighten every speed target.
