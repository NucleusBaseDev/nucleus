<p align="center">
  <img src="web/public/app-icon.svg" width="96" height="96" alt="Nucleus logo: the Core N">
</p>

<h1 align="center">NUCLEUS</h1>

<p align="center"><em>Your work has a home.</em></p>

Nucleus is a self-hosted workspace where every to-do is a first-class **issue**
(status, due date, full description) linked to a **knowledge base** of pages
that hold what lasts. The day starts on **Today**. AI agents (Claude, Claude
Code, Cursor, Codex) read and write pages and issues through Nucleus's **MCP
server**, and every change they make is versioned, attributed and reversible.

It is one small Go binary with the web app built in, SQLite storage, and zero
external services. It is designed to run on a 1 CPU / 1 GB host.

> **Status:** early development. The v0 dogfood slice is being built story by
> story (see [Roadmap](#roadmap)). Nothing here is ready for production use yet.

## Quick start

Requirements: Go 1.27.4 (with `GOTOOLCHAIN=auto`, an older Go downloads it
automatically) and Node 24 (`web/.nvmrc`).

```sh
make build                 # Vite build embedded into ./bin/nucleus
./bin/nucleus serve        # http://127.0.0.1:7070
./bin/nucleus version
```

`serve` is configured only through flags and environment variables:

| Flag | Environment | Default |
|---|---|---|
| `--data` | `NUCLEUS_DATA_DIR` | `./data` |
| `--listen` | `NUCLEUS_LISTEN` | `127.0.0.1:7070` |
| `--memory-limit` | `NUCLEUS_MEMORY_LIMIT` | unset |

Data lives in `data/instance.db` plus one SQLite file per organization in
`data/orgs/`. Health check: `GET /healthz`.

### Front-end development

```sh
./bin/nucleus serve        # API on :7070
cd web && npm run dev      # Vite with hot reload, proxies /api, /mcp, /events, /healthz
```

## Connect an agent

Agents reach Nucleus over [MCP](https://modelcontextprotocol.io) at `/mcp`
(streamable HTTP), on the same address as the web app. Each connection uses a
personal **access token** and acts as you. It is labelled with your name and
the client's, for example "root (claude-code)"; a client that does not name
itself on each request is labelled with the token's name instead.

1. Open the avatar menu (bottom of the rail), choose **Access tokens**, name a
   token (for example "Claude Code") and create it.
2. Copy the token. It is shown only once; Nucleus stores just its hash.
3. Add the server to Claude Code, with your token in place of `<token>`:

```sh
claude mcp add --transport http nucleus http://127.0.0.1:7070/mcp --header "Authorization: Bearer <token>"
```

This command leaves the token in your shell history, and the client keeps it as
plain text in its configuration.

Then ask Claude Code to call `org_list`. The screen from step 2 also shows this
command filled in with your server's address, and a JSON configuration for other
MCP clients. Clients that are not on the same machine (Claude custom
connectors, hosted agents) need Nucleus served over public HTTPS.

The token goes only in the `Authorization` header: a request with a token in its
URL is refused. Revoke a token on the same screen and its next request fails.

### Tools

| Tool | Does |
|---|---|
| `org_list` | Your organizations, workspaces and projects |
| `kb_list_folder` | A folder's folders (with purpose and tag) and pages |
| `kb_read_page` | A page as Markdown, with its revisions and section index |
| `kb_read_section` | One section of a page, by heading id, text or path (`Design > API`) |
| `kb_read_folder` | The Markdown of a folder's pages |
| `kb_create_folder`, `kb_create_page` | Create a folder, or a page from Markdown |
| `kb_update_page` | Replace a page's Markdown, based on its `contentRevision` |
| `kb_rename_folder`, `kb_rename_page` | Rename |
| `kb_move_folder`, `kb_move_page` | Move within the knowledge base |
| `kb_set_folder_purpose` | Say what a folder holds |
| `kb_set_ai_tag` | Tag a folder or page AI |
| `kb_link_page` | Append a link to a page, section or issue to a page |
| `issue_list` | A project's issues, statuses and types |
| `issue_get` | An issue by key, with its description and linked pages |
| `issue_create` | Create an issue |
| `issue_create_many` | Create up to 100 issues at once: all or none |
| `issue_set_title`, `issue_set_status` | Change a title or status |
| `issue_update_description` | Replace a description's Markdown, based on its `contentRevision` |
| `issue_link_page`, `issue_unlink_page` | Link an issue to a page, or remove the link |

Lists come in pages: pass `nextCursor` back as `cursor`. A content write based
on an old `contentRevision` is refused (`stale_revision`) with the latest
Markdown. In Markdown, `[BLD-3]` references an issue and
`[text](nucleus://page/Folder/Page%20name)` links a page. Each page or
description takes at most 1 MiB of Markdown. To retry `issue_create_many`
safely, give it a `batchId` (a new UUIDv7): the same call with the same
`batchId` creates nothing new.

Every change an agent makes is attributed to you and the client, and every
change to a page or an issue's text or fields is kept as a version (explicit
issue-to-page links are not versioned). In the tree's item menu you can mark a
folder or page **AI** or **Non-AI**: agents cannot change anything under a
Non-AI tag, though they may link an issue to such a page. There are no tools to
search, comment, delete or change settings.

## Checks

| Command | Runs |
|---|---|
| `make lint` | `go mod tidy -diff`, `go vet`, gofmt, oxlint, stylelint, TypeScript |
| `make test` | Go tests (including the architecture conformance test) and vitest |
| `make build` | web build, then a static `CGO_ENABLED=0` binary |
| `make e2e` | Playwright against the binary from `make build`, in `desktop` and `phone-touch` projects |

CI ([`.github/workflows/ci.yml`](.github/workflows/ci.yml)) runs all four on
every push to `main` and every pull request.

## Architecture in one paragraph

A hexagonal modular monolith with a single command pipeline. Adapters (HTTP,
MCP, CLI) are thin. Every write is a registered command that runs through
`pipeline.Dispatch` (permissions, guards, revisions, versions, events,
activity), and each command writes exactly one database file. Content is stored
as a Nucleus block tree, and one Go converter maps it to and from a canonical
Markdown dialect. An architecture test fails the build on any import edge the
design does not allow.

```text
cmd/nucleus/            serve, version (backup and restore come later)
internal/adapter/http/  HTTP adapter and the embedded web app
internal/adapter/mcp/   MCP server at /mcp (access tokens)
internal/pipeline/      Dispatch, command registry, step tables
internal/access/        permissions
internal/store/sqlite/  instance and per-org SQLite files, migrations
internal/archtest/      architecture conformance test
web/                    React + TypeScript app (Vite, TanStack, Radix, Motion)
```

## Design

The visual language is **Jade Precise** structure with **Core Glow** warmth:
the light theme is Nucleus Light (L1 Mist) and the dark default is Nucleus
Dark. The logo is the **Core N**, a rounded single-stroke N whose diagonal runs
through a glowing center dot. Every token, component and behavior is defined in
the UX spines, which win over mocks on any conflict:

- [`DESIGN.md`](_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md): how it looks (tokens, logo, components)
- [`EXPERIENCE.md`](_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md): how it behaves
- Approved key-screen mockups: [`mockups/`](_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/mockups)

Theme tokens live in [`web/src/ui/tokens.css`](web/src/ui/tokens.css), and
stylelint rejects literal colors in any other stylesheet under `web/src`. The
static icons in `web/public` carry their own copies of the app-icon colors.

## Planning documents

- [`SPEC.md`](_bmad-output/specs/spec-nucleus/SPEC.md): what to build, capability by capability
- [`ARCHITECTURE-SPINE.md`](_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md): decisions AD-1..AD-35, the stack and the source tree
- [`delivery-plan.md`](_bmad-output/specs/spec-nucleus/delivery-plan.md): gates and priorities
- [`stories.yaml`](_bmad-output/specs/spec-nucleus/stories.yaml): the v0 story order; each built story has a spec in `stories/`

## Roadmap

v0 is a single-user (root) vertical slice of the knowledge base and issues:

1. ✅ Project scaffold
2. ✅ CI on GitHub Actions
3. Document model and Markdown converter
4. Editor
5. Install and sign-in
6. KB folders and pages
7. Basic issues
8. Links and backlinks
9. Basic versions
10. Access tokens and MCP server
11. MCP tools for pages and issues
12. HTTPS and VM deploy
