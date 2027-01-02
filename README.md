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

Requirements: Go 1.27.5 (with `GOTOOLCHAIN=auto`, an older Go downloads it
automatically) and Node 24 (`web/.nvmrc`).

```sh
make build                 # Vite build embedded into ./bin/nucleus, text files also as Brotli and gzip
./bin/nucleus serve        # http://127.0.0.1:7070
./bin/nucleus version
./bin/nucleus licences     # Nucleus's licence and those of the software in the binary
```

On Windows, without `make` (to run it for real, see
[Run on Windows](#run-on-windows)):

```powershell
powershell -ExecutionPolicy Bypass -File scripts\dev.ps1 check --only build   # builds bin\nucleus.exe
bin\nucleus.exe serve
```

`serve` is configured only through flags and environment variables:

| Flag | Environment | Default |
|---|---|---|
| `--data` | `NUCLEUS_DATA_DIR` | `./data` |
| `--listen` | `NUCLEUS_LISTEN` | `127.0.0.1:7070` |
| `--domain` | `NUCLEUS_DOMAIN` | unset |
| `--https-listen` | `NUCLEUS_HTTPS_LISTEN` | `:443` (with a domain) |
| `--http-listen` | `NUCLEUS_HTTP_LISTEN` | `:80` (with a domain) |
| `--memory-limit` | `NUCLEUS_MEMORY_LIMIT` | unset |

Without a domain, `serve` speaks plain HTTP on `--listen`, which must be a
loopback address. With `--domain`, it serves HTTPS itself (see
[Run in production](#run-in-production)) and `--listen` is not used.

Data lives in `data/instance.db` plus one SQLite file per organization in
`data/orgs/`. Health check: `GET /healthz`.

### Front-end development

```sh
./bin/nucleus serve        # API on :7070
cd web && npm run dev      # Vite with hot reload and API/preview proxies
```

### Storybook

```sh
cd web && npm run storybook    # http://localhost:6006 (after npm ci)
```

[Storybook](https://storybook.js.org) shows every shared component
(`web/src/ui`) in each of its states. Look there before you build a new one.
**Theme** in the toolbar switches between dark and light. It needs no Nucleus
server and sends nothing to an outside service. It is a development tool: the
binary doesn't contain it.

- A component's stories are in the file beside it: `Confirm.tsx` has
  `Confirm.stories.tsx`. A change to a component's look or props updates its
  story in the same commit.
- **Docs** under each component is a page with a table of its props, read from
  their TypeScript types, and all its stories. A story file names its component
  as `component`, and the file's other components in `subcomponents`. The
  stories that open in a frame there (menus, dialogs, whole frames) are always
  dark.
- The **Accessibility** panel lists the problems
  [axe](https://github.com/dequelabs/axe-core) finds in the open story.
- **Run tests** in the sidebar opens every story in Chromium, in dark only.
- `make lint` fails when a component in `web/src/ui` has no story or no props
  table (`web/scripts/check-stories.ts`). The few that draw nothing are listed there,
  each with its reason.
- Vitest opens every story in Chromium, in light and dark, after the unit
  tests (`web/vitest.config.ts`). A story fails when it throws, logs an error,
  has an accessibility problem, asks a real server for something or loads
  anything from another site. To run only the stories:
  `cd web && npx vitest run --project 'stories-*'`; only the unit tests:
  `--project unit`. Chromium comes from `npx playwright install chromium`, which
  `make test`, `make coverage` and `dev check` run first.
- `web/.storybook/a11yExceptions.ts` lists the accessibility problems that fail
  nothing, each with its issue.
- The browser tests check whole screens with real content the same way
  (`web/e2e/accessibility.spec.ts`), in light and dark, on the computer and the
  phone. `web/e2e/a11yKnown.ts` lists the known problems, each with its issue; an
  entry that is no longer needed fails too. Add a new main screen to the spec.
- A component that needs a signed-in user or a router gets them from the
  decorators in `web/.storybook/decorators.tsx`; `web/.storybook/server.ts`
  answers its requests.
- `make storybook` builds it into `web/storybook-static`, which git ignores.

### HTML blocks and content limits

In a page or issue description, insert an **HTML block** from the `/` menu and
enter its source. In edit mode, choose **Run preview** to execute it; Refresh
reruns the latest source and Close stops the preview. In read mode, the saved
HTML renders automatically and expands with its content in the page's scroll
flow, including when content changes or the window is resized. Wide content can
scroll within its preview. If HTML navigates to a different site, automatic
height updates depend on that site cooperating; the last height remains in use.
Both kinds of preview can run JavaScript and load
external resources, so opening a page or issue can contact external services.
They run in an isolated sandbox without access to the Nucleus page or session,
top-level navigation, forms, or popups. Use HTML you trust. Saved-version
previews and diffs show source without running it.

Each page or issue description can contain up to **2 MiB** of stored document
data, including HTML block source and structured formatting. This is a byte
limit, not a fixed character count; the available number of characters varies
with the content and its encoding. HTML source is stored with the document,
so its versions remain self-contained. One HTML block holds up to **512 KB**
(524,288 bytes) of HTML, however it is written. A write that adds or changes a
block over that is refused (`too_large`, reason `html_block`). A larger block
stored before this limit stays as it is while you edit around it, and its saved
versions can still be restored.

To limit peak memory, Markdown reads of pages and issue descriptions share
four slots with write validation for document trees over 256 KiB. Each page
in a folder uses its own turn. Waiting ends if the request is cancelled.
Smaller trees can proceed immediately.

### Mermaid diagrams and paste

A code block whose language is **Mermaid** (`/` **Mermaid diagram**, or a
```` ```mermaid ```` fence typed, pasted or written by an agent) draws as a
diagram. Read mode shows the diagram; in edit mode the **Source / Diagram**
buttons switch between the text and the drawing. Mermaid (pinned in
`web/package.json`) is served by Nucleus itself and loaded only when a diagram
is shown. It runs inside the same isolated sandbox as HTML previews, with
Mermaid's strict security level, so a diagram can't reach the Nucleus page or
session. A source error is shown as text under the block. The source is stored
exactly as written, so agents read and edit it as Markdown. Saved-version
previews and diffs show the source only.

Pasting copied web pages or Google Docs keeps headings, lists, tables,
links and code, and drops scripts, styles and frames. Plain text that looks like
Markdown is converted by the server's Markdown reader
(`POST /api/v1/paste/markdown`, which converts only and stores nothing) and
inserted where the caret was. If the conversion fails or takes more than five
seconds, the text is pasted as plain text.

## Install on a phone

Open your Nucleus site over HTTPS. Use the browser’s own installation menu.

- In [Chrome on Android](https://support.google.com/chrome/answer/9658361?co=GENIE.Platform%3DAndroid&hl=en), tap **More → Install and create shortcut → Install**. Some versions call this **Add to Home screen**.
- In [Safari on iPhone](https://support.apple.com/guide/iphone/open-as-web-app-iphea86e5236/27/ios/27), tap **Share → Add to Home Screen**, enable **Open as Web App** and tap **Add**.

The icon opens Nucleus in its own window at the usual landing page. Sign in
if prompted. You still need a connection to read or edit content. The app
caches only its versioned scripts and styles. If installation is unavailable,
keep using your browser. An update can reload the app automatically at
startup. Once you start working, save your drafts and choose **Reload** in
the update notice. The button waits for pending writes and queued saves.

## Connect an agent

Agents reach Nucleus over [MCP](https://modelcontextprotocol.io) at `/mcp`
(streamable HTTP), on the same address as the web app. Each connection uses a
personal **access token** and acts as you. It is labelled with your name and
the client's, for example "root (claude-code)"; a client that does not name
itself on each request is labelled with the token's name instead.

1. Open **Settings** (bottom of the rail), choose **Access tokens**, name a
   token (for example "Claude Code") and create it.
2. Copy the token. It is shown only once; Nucleus stores just its hash.
3. Add the server to Claude Code, with your token in place of `<token>`:

```sh
claude mcp add --transport http nucleus http://127.0.0.1:7070/mcp --header "Authorization: Bearer <token>"
```

On a server run with a domain, use `https://<domain>/mcp` instead.

This command leaves the token in your shell history, and the client keeps it as
plain text in its configuration.

Then ask Claude Code to call `org_list`. The screen from step 2 also shows this
command filled in with your server's address, and a JSON configuration for other
MCP clients. Clients that are not on the same machine (Claude custom
connectors, hosted agents) need Nucleus served over public HTTPS
([Run in production](#run-in-production)).

The token goes only in the `Authorization` header: a request with a token in its
URL is refused. Revoke a token on the same screen and its next request fails.

### Name each agent

Agents on several computers may share one token and report the same client
name. So that Nucleus can tell their claims apart, each sends its own
identifier, its client and computer, in the `Nucleus-Agent` header:

```sh
claude mcp add --transport http nucleus http://127.0.0.1:7070/mcp \
  --header "Authorization: Bearer <token>" \
  --header "Nucleus-Agent: Claude Code on MACHINE-A"
```

In a JSON configuration, add it to `headers`, next to `Authorization`. A client
that can't set headers passes `agent` to `issue_claim`, `issue_release`,
`kb_set_choices_done` and `issue_set_choices_done`; it wins over the header.

The identifier is a label that the agent reports about itself. It isn't a
secret, nobody checks it, and it gives no rights: those come only from the
token. Control characters are removed and it is cut to 200 characters.

### Owner-run client checks

Claude Code is covered by the automated MCP tests. Two clients need a person
and a real account, so the owner runs these by hand against the production
server after a deploy that touches `/mcp`, and records the date and result on
the tracking issue (BEN-14):

- **Claude custom connector (claude.ai).** Add a custom connector with URL
  `https://<domain>/mcp` and the token as a Bearer header (or the connector's
  token field). In a chat: call `org_list`; read a page with `kb_read_page`;
  create a page in a test folder with `kb_create_page`; check in the web app
  that the page's version reads "<you> (claude-ai)" or the token's name. Then
  revoke the token and check that the next tool call fails.
- **Cursor desktop.** Add the server to `~/.cursor/mcp.json` with the JSON
  configuration from the token screen. In the agent chat: call `org_list`;
  `issue_get` an issue; `issue_set_status` on a test issue; check the attributed
  version in the web app. Then revoke the token and check that the next call
  fails.

### Point an agent at something

**Copy for agent**, beside an issue's key, a page's path and each heading (also
in the command palette for the open item), copies one line to paste into Claude
Code, Codex or another client:

```
FEN-260: Use the full width (nucleus://issue/<issue id>)
Build order (nucleus://page/<page id>)
Build order, section "Start now" (nucleus://page/<page id>#<heading id>)
FEN-260: Use the full width, section "Goal" (nucleus://issue/<issue id>#<heading id>)
```

An agent opens them with `issue_get` (the key), `kb_read_page` (the page id),
`kb_read_section` and `issue_read_section` (the heading id as `section`), in
the organization that `org_list` gives. The ids stay when something is renamed.
Where two organizations have the same key, the issue id says which one is meant.

### Tools

| Tool | Does |
|---|---|
| `org_list` | Your organizations, workspaces and projects |
| `kb_list_folder` | A folder's folders (with purpose and tag) and pages |
| `kb_read_page` | A page as Markdown, with its revisions, section index and `choicesDone`: who finished choosing in its choice lists, and whether that is still `current` |
| `kb_read_section` | One section of a page, by heading id, text or path (`Design > API`) |
| `kb_read_folder` | The Markdown of a folder's pages |
| `kb_create_folder`, `kb_create_page` | Create a folder, or a page from Markdown or as a copy of a template (`templateId`; the name defaults to the template's) |
| `kb_list_templates` | A workspace's page templates, with their folder path |
| `kb_set_template` | Mark a page as a template, or no longer one |
| `kb_set_choices_done` | Mark the choices on a page as done (`done` true), or take the mark away; optional `agent` |
| `kb_update_page` | Replace a page's Markdown, based on its `contentRevision` |
| `kb_update_section` | Replace, rename, delete or add (`after` a section, or `end`) one section of a page, based on its `contentRevision` |
| `kb_rename_folder`, `kb_rename_page` | Rename |
| `kb_move_folder`, `kb_move_page` | Move within the knowledge base |
| `kb_set_folder_purpose` | Say what a folder holds |
| `kb_set_ai_tag` | Tag a folder or page AI |
| `kb_link_page` | Append a link to a page, section or issue to a page |
| `file_upload` | Upload a file (base64) into a page (`pageId`) or an issue (`key`); returns its `id` and `ref` to reference as `![alt](nucleus://file/<id>)` or `:::attachment{id=<id>}`. Videos are refused; the instance upload limit applies (`too_large` with `details.limit` in bytes) |
| `issue_list` | A project's issues, statuses, types, labels and members (who issues may be assigned to). Filters (each a list, any value matches; all filters apply): `status`, `type`, `assignee` (`none`: unassigned), `priority`, `label` (`none`: no label), `due` (`overdue`, `today`, `week`, `none`, `any`), and `text` in the title; `claimed` (`any`, `none`) is a single value. `sort` (`number`, `title`, `status`, `type`, `priority`, `assignee`, `due`, `created`, `updated`, or `manual`: the order people give the issues by hand) with `dir` (`asc`, `desc`); `group` returns counts per value over the filtered set |
| `issue_today` | What waits for the token owner, in accessible projects, in four groups: `items` (their open issues due today or overdue), `needsYou` (issues in a status that waits for a person, theirs or unassigned), `agentsAtWork` (claimed issues, with the claim) and `changed` (pages and issues that someone else or an agent changed since the owner last looked at Today; reading this doesn't count as looking). An issue is in the first group that fits. Optionally name `workspaceId`; otherwise it covers accessible workspaces in the organization. Each group has its count (`dueCount` for `items`) and its own `nextCursor`: pass it as `cursor` with the same scope to go on with that group alone. `doneToday` counts what the owner finished today, and `lastDone` names the latest |
| `issue_get` | An issue by key, with its description, claim, `choicesDone` (as for a page), parent, sub-issues, typed links and linked pages |
| `issue_create` | Create an issue, optionally under a parent (`parent`: key) |
| `issue_create_many` | Create up to 100 issues at once: all or none; each may name a parent |
| `issue_set_parent` | Make an issue a sub-issue of another in the same project, or clear its parent; cycles are refused |
| `issue_link`, `issue_unlink` | Link two issues as `blocks`, `duplicates` or `relates`, or remove the link (by `linkId`, or by type and other issue) |
| `issue_set_title`, `issue_set_status` | Change a title or status |
| `issue_set_type`, `issue_set_priority` | Change a type, or set the priority (`none`, `low`, `medium`, `high`, `urgent`) |
| `issue_set_assignee` | Assign an issue to a project member by username, or unassign it |
| `issue_change_labels` | Add and remove an issue's labels (by name or id) in one change |
| `issue_set_due_date` | Set a due date (`YYYY-MM-DD`, no time) or clear it |
| `issue_claim` | Say that you are working on an issue: optional `place` (such as the branch), `agent` (your identifier, instead of the header) and `takeOver`. Refused with the holder and since when if someone else holds it, or you do in another place; claiming again renews it. `takeOver` takes a claim that is quiet: its holder hasn't written to the issue for 12 hours. A person can take any claim. Moving the issue to a done status ends the claim |
| `issue_release` | End your claim on an issue, wherever you made it; optional `agent` |
| `issue_set_choices_done` | Mark the choices in an issue's description as done (`done` true), or take the mark away; optional `agent` |
| `issue_reorder` | Move an issue in its project's manual order: directly `after` one issue, directly `before` another, or between the two (keys) |
| `issue_update_description` | Replace a description's Markdown, based on its `contentRevision` |
| `issue_read_section` | One section of a description, by heading id, text or path |
| `issue_update_section` | Replace or delete one section of a description, or add it in the standard order, based on its `contentRevision` |
| `issue_check_criterion` | Tick or untick task items (by number or text) of `Acceptance criteria`; no revision, the last write wins. In a choose-one list the ticked item takes the place of the one ticked before |
| `issue_link_page`, `issue_unlink_page` | Link an issue to a page, or remove the link |
| `issue_list_linked_pages` | Page through an issue's incoming or outgoing linked pages |
| `issue_timeline` | An issue's comments (as Markdown) and activity in one stream, oldest first, `limit` per page (default 50, at most 200); agent entries carry their client. An event's `changes` give each changed field's value before and after (`{field, from, to}`, `null` for no value; labels have `added` and `removed`; `criteria` is how many acceptance criteria were ticked), as it read then. `withheld` marks a value whose item you can't open or that is gone. Older events have no `changes` |
| `issue_comment_add` | Comment on an issue in Markdown; it bumps the issue's revision but makes no version |
| `issue_comment_trash`, `issue_comment_restore` | Move a comment to the trash, or bring it back; its author or an issue admin. An agent brings back only what its user trashed |
| `issue_set_attribute` | Set or clear a custom attribute's value (by attribute name or id); the value is checked against its type. Values are sent as strings, numbers too, as a plain decimal (`"8"`, `"-2.5"`, `"1e3"`) |
| `attribute_list` | The custom issue attributes of an organization, or those that apply in a workspace, with how many of the 20 are used |
| `attribute_define` | Add a custom issue attribute (`text`, `number`, `select` with options, `date`, `user`) to an organization or workspace; Admin on that level |
| `attribute_rename`, `attribute_set_options`, `attribute_delete` | Rename an attribute, change a select's options (values no longer offered are cleared), or delete it with its values; Admin on its level |
| `kb_trash_page`, `kb_trash_folder`, `issue_trash` | Move a page, a folder (with everything in it) or an issue to the trash (`subIssues`: `trash` or `detach` for an issue with sub-issues). An Editor trashes only what they created, inside included; an Admin anything. Never under Non-AI |
| `trash_list`, `trash_restore` | List the pages, folders and issues you trashed in a workspace (here or in the web app), and bring one back with everything trashed with it; never under Non-AI |
| `project_status_set_waits` | Turn a status's switch `waitsForPerson` on or off: `issue_today` lists the issues in it under `needsYou`. Off until a project admin turns it on, and never on for a done status. `issue_list` returns it with the statuses |
| `project_status_create`, `_rename`, `_reorder`, `_delete` | Manage a project's statuses (name and category). Deleting one that issues use needs `moveTo`, the id of another status of the project: all its issues, trashed ones too, move there in the same step, each with a normal status change in its history. Without it the refusal says how many use it. The last done status stays; project admins |
| `project_type_create`, `_rename`, `_reorder`, `_delete` | Manage a project's issue types. Deleting one that issues use needs `moveTo`, as for statuses; project admins |
| `project_label_create`, `_rename`, `_delete` | Manage a project's labels, each with one of eight colours; project admins |
| `settings_read` | The effective settings at the instance, an organization, a workspace or a project: each value, its state (inherited, overridden, locked) and source level |
| `settings_set`, `settings_clear`, `settings_lock` | Set a setting at a level, revert it to inherited, or lock or unlock it for the levels below; Admin on that level |
| `activity_list` | What people and agents created, updated and trashed in a workspace, newest first, with filters. Each entry has `changes`, as in `issue_timeline` |
| `search` | Search an organization's pages and issues you can read: titles and full text, an issue key first, filters for workspaces, projects and kind; up to 20 results with their location and matching text |
| `skill_list`, `skill_get` | The pages under a workspace's Skills folder (any depth), offered as reusable prompts |

Folders and pages are listed by name, folders first, in the same order as in
the web app: case and accents don't count, and numbers compare by value, so
"2 Plan" comes before "10 Release".

Lists come in pages: pass `nextCursor` back as `cursor`. For `issue_list_linked_pages`,
link changes or page/workspace visibility changes anywhere in the organization
invalidate new cursors; restart traversal if a cursor is refused. Cursors issued
before the indexed format instead invalidate when their grouped results change.
A content write based
on an old `contentRevision` is refused (`stale_revision`) with the latest
Markdown. In Markdown, `[BLD-3]` references an issue and
`[text](nucleus://page/Folder/Page%20name)` links a page. Each page or
description accepts up to 4 MiB of Markdown per write, subject to the 2 MiB
stored-document limit. The descriptions of one bulk creation may hold 8 MiB of
Markdown together: more returns `too_large` with reason `batch_markdown` and
`details.limit` in bytes, and creates nothing. An MCP request over 48 MiB is
rejected by the transport with a plain HTTP error before any tool runs, so it
has no `too_large` details. A separate 1 Gi-unit conversion work budget limits
delimiter-heavy paragraphs and large numbers of lines; bulk creation shares
one budget across its descriptions. Confidently recognized fenced code is
excluded from the delimiter and line estimate. A write over the budget returns
`too_large` with reason `markdown_complexity` and makes no changes. Matching
old and new block IDs has a separate 64 Mi-unit cumulative work budget; an
overly expensive match returns `too_large` with reason
`block_matching_complexity` without changing the document. The matching
budget also caps dynamic-programming allocations across nested blocks at
8 Mi cells. An HTML block reads and is written as its HTML, unchanged,
between a line `:::html` and a line `:::`:

```
:::html
<h1>Hello</h1>
:::
```

When a line of the HTML starts with `:::`, use longer fences (`::::html` then
`::::`), as reads do. A block that is never closed, or that holds a line opening
another directive with as many colons, is refused, so that it can't take in the
content after it. HTML that text can't hold exactly (such as carriage returns),
and some blocks inside quotes or lists, read as `:::html{base64=…}` then `:::`;
that form is always accepted. Raw HTML anywhere else is dropped, and ordinary
fenced HTML code remains a code block. Uploaded files read back as
`![alt](nucleus://file/<id>)` (images) and `:::attachment{id=<id>}` then
`:::` (attachments); keep those lines when writing content back.

A checklist (`- [ ]`, `- [x]`) is a list of things to do. To let the reader
choose instead, put it between a line `:::choose-one` or `:::choose-any` and a
line `:::`:

```
:::choose-one
- [ ] Red
- [x] Blue
:::
```

A choose-one list has at most one ticked item: a write with two is refused, and
ticking an item clears the one ticked before. The lines hold one checklist and
nothing else, and must be closed, or the write is refused. Longer lines
(`::::choose-one` then `::::`) are read too. A checklist nested in an item is a
list of its own: things to do, unless it has its own lines.

When the choices are final, a person or an agent marks them as done, one mark
per page or issue for all its choice lists. `kb_read_page` and `issue_get`
return it as `choicesDone`: `by`, `userId`, `user`, `kind` (`user` or `agent`),
`client`, `agent`, `at` and `current`, or `null`. `current` is false once an
option, a tick or a list's kind differs from what was marked; other edits don't
count. Marking again replaces the mark, and it is an entry in the activity.

### History, trash and live updates

Page and issue history keeps versions for three days through v1. Root can see
the policy in **Settings › Instance › General**. An hourly job prunes expired
versions while preserving current content. If a startup configuration still
includes `--version-retention` or `NUCLEUS_VERSION_RETENTION`, use `72h`
or remove the override before upgrading.

Open **Settings › Trash** to recover pages,
folders and issues. Workspace admins can permanently delete items after
confirming the name. Editors can trash what they created, and restore their
own deletions where they still have edit access. A restored page or folder
returns to Home if its original folder has been deleted. Items in trash stay
there until restored or permanently deleted.

Other tabs and agents' edits refresh open views. An open editor shows a
Reload action when its content changes elsewhere. Reload saves any local
draft as a version before opening the newer content. If the version save
fails, the editor keeps the draft open with a Retry action.

Root can open **Settings › Audit log** to review instance-wide
security and administration events. The log includes sign-ins, token and
role changes, root organization access, and permanent deletions.

### Files

Images and attachments are uploaded into a page or an issue (the editor's
`/` menu, paste or drop; `file_upload` for agents). The upload limit is an
instance setting, 25 MB by default (Settings, instance level, 1 to 1024 MB);
`file_upload` requests are also capped at 48 MiB, so through MCP the limit
is at most about 35 MB. Videos can't be uploaded: link them instead. A file
is served at `/files/<org>/<file>?page=<id>` (or `?issue=<id>`) only to a
signed-in user who can read that item, while the item still references it.
A write that adds a reference to a file you can't otherwise reach (you can
read neither the item it was uploaded into nor another item that refers to
it) is refused (`validation`, reason `file_ref`); in Markdown such an
attachment is dropped as unknown.
Only PNG, JPEG, GIF, WebP and AVIF show inline; everything else, SVG
included, downloads. Files no content, comment or retained version
references are deleted after 24 hours.

Markdown write results include a `warnings` array when conversion loses or
replaces input; a write can succeed even when it has warnings. In a bulk
issue create, warnings belong to each individual issue. Read the resulting
Markdown back and check the warnings before relying on a lossy write. The
codes describe what happened:

| Warning codes | Meaning |
| --- | --- |
| `raw_html_dropped`, `html_attributes_dropped` | Unsupported raw HTML or toggle attributes were omitted. |
| `unsafe_url_dropped`, `inline_image_converted` | An unsafe URL was omitted, or an inline image became a link. |
| `unknown_attachment_dropped`, `attachment_attributes_dropped` | An attachment or unsupported attachment attributes were omitted. |
| `unknown_directive_dropped`, `malformed_html_directive_dropped`, `directive_body_dropped`, `choice_attributes_dropped`, `stray_marker_dropped` | An unsupported directive, its body or attributes, or an unmatched marker was omitted. |
| `reference_formatting_dropped`, `reference_title_dropped` | An internal reference retained its plain label but lost label formatting or its title. |
| `table_alignment_dropped`, `table_cells_dropped` | Table alignment or cells beyond the header width were omitted. |
| `code_info_dropped`, `task_checkbox_dropped`, `hard_break_dropped` | Unsupported code-fence metadata, a task check box or a hard break was omitted. |
| `invalid_text_replaced` | NUL or invalid UTF-8 was replaced with the Unicode replacement character. |

To retry `issue_create_many`
safely, give it a `batchId` (a new UUIDv7): the same call with the same
`batchId` creates nothing new.

Every change an agent makes is attributed to you and the client, and every
change to a page or an issue's text or fields is kept as a version (explicit
issue-to-page links are not versioned). In the tree's item menu you can mark a
folder or page **AI** or **Non-AI**: agents cannot change anything under a
Non-AI tag, though they may link an issue to such a page. In the web app, a
page tagged AI, itself or through a folder, says "Only AI is expected to change
this page."; you can still edit it. Agents can move to the trash what you
may trash, and restore only what you trashed yourself, even if you are an
Admin. No tool deletes anything permanently, or trashes a project, workspace
or organization.

## Run in production

`nucleus serve --domain nucleus.example.com` serves HTTPS on :443 with a Let's
Encrypt certificate for that one name, obtained on the first HTTPS request and
renewed in the background without a restart. Certificates are cached in
`data/certs/`. Port 80 answers ACME challenges and redirects everything else
to `https://<domain>`. TLS 1.2 is the minimum, every response carries a
Content-Security-Policy, and HSTS is sent over HTTPS. No email address is
registered with Let's Encrypt, and ACME is the only outbound call Nucleus
makes. By default Nucleus terminates TLS itself and trusts no forwarded
headers.

### Behind a reverse proxy (optional, off by default)

Set `NUCLEUS_TRUSTED_PROXIES` (or `--trusted-proxies`, which wins over the
variable) to a comma-separated list of the proxies' addresses or CIDRs, for
example `NUCLEUS_TRUSTED_PROXIES=127.0.0.1/32`. With it unset, nothing changes:
forwarded headers are ignored, as above.

With it set, `X-Forwarded-For`, `X-Forwarded-Proto` and `X-Forwarded-Host` are
read only on connections from those networks; from any other peer they are
ignored. Each header is judged on its own, and a malformed one is ignored
without affecting the others:

- **Client IP** (sign-in rate limits): the rightmost `X-Forwarded-For` address
  that is not a trusted proxy, or the leftmost one when every hop is trusted.
- **Scheme** (Secure cookies, HSTS, `Origin` checks): only `https` or `http`.
- **Host** (`Origin` checks of `/api` and `/mcp`): a host name, IPv4 address or
  bracketed IPv6 address, with an optional port from 1 to 65535.

Without `--domain`, Nucleus serves plain HTTP on loopback only, so a
TLS-terminating proxy in front of it runs on the same host and the list is
`127.0.0.1/32` (or `::1`). The proxy must send the backend's own `Host`
(for example `127.0.0.1:7070`, nginx `proxy_set_header Host $proxy_host`) and
pass the public host in `X-Forwarded-Host`: `/mcp` keeps the MCP SDK's
DNS-rebinding protection, which refuses a public `Host` on a loopback
listener. The proxy must overwrite, not append to, client-supplied forwarding
headers, and nothing else on the host may reach the
backend port. `dev deploy` keeps any extra lines, such as this one, that
you add to `/etc/nucleus/nucleus.env`.

A failed renewal is silent (no email is registered), so check the expiry from
time to time:

```sh
echo | openssl s_client -connect nucleus.example.com:443 -servername nucleus.example.com 2>/dev/null | openssl x509 -noout -enddate
```

### Before the first deploy (owner)

1. Point the domain's DNS record at the VM. On Cloudflare, set it to
   **DNS only** (grey cloud), not proxied.
2. Open TCP 80 and 443 to the VM in the cloud provider's network rules.

### Deploy or update

`dev deploy` ([the dev tool](#dev-tool)) deploys one commit on `origin/main`,
never the checkout: it cross-compiles a static `linux/amd64` binary locally,
takes a backup, copies the binary over SSH, and installs or updates it. The
target needs systemd and passwordless sudo; the install step was written for
Oracle Linux 9 with firewalld. The target comes from your local dev-tool
configuration, never from the repository:

```sh
scripts/dev.sh deploy                                         # macOS, Linux
powershell -ExecutionPolicy Bypass -File scripts\dev.ps1 deploy   # Windows
```

Before it changes anything, it:

- fetches `origin/main` and takes its commit (`--ref` names another commit,
  which must be on `origin/main`; a commit only on a branch is refused);
- requires a completed, successful CI run for that commit (`--no-ci` skips
  this with a warning line);
- reads the version production runs and prints the plan: the running and new
  versions, the number of commits, their issue keys and the CI run. It stops
  when production already runs that commit, or a newer one the commit isn't
  built on (a `plan: DOWNGRADE` line); `--force` deploys it anyway, and
  `--plan` stops after the plan.

It then builds that commit in a temporary clean `git worktree` under
`nucleus/deploy/` in the user cache folder, so uncommitted work and other
branches never reach production and the version has no `-dirty`; the
worktree is removed afterwards, also on failure or Ctrl-C. The web app is
built once per commit: `dev check`'s build gate (kept for the tree hash of the
code, and also for HEAD when the tree is clean), `dev ship` (which keeps the
build that passed the build gate for the commit) and the deploy's own web
build keep the result under `nucleus/web-build/` in the user cache folder (or
`NUCLEUS_WEB_CACHE_DIR`; the 6 newest), and a deploy of that exact commit prints `reusing web build from <commit>` and skips
`npm ci` and the web build. The last lines give the deployed version, the
previous one, the backup set and the CI run.

It is safe to run again for every update. On the VM it:

- adds a 1 GB swap file at `/swapfile` if the host has none;
- creates the `nucleus` system user, installs `/usr/local/bin/nucleus` and
  [`deploy/nucleus.service`](deploy/nucleus.service), and writes the domain to
  `/etc/nucleus/nucleus.env`;
- opens the `http` and `https` services in firewalld;
- keeps the previous binary as `/usr/local/bin/nucleus.prev`;
- enables and restarts the service, then checks `/healthz` over HTTPS. If the
  new binary does not come up, it puts the previous one back, restarts, and
  reports the deploy as failed.

It installs no packages on the VM.

The service runs as `nucleus` with only `CAP_NET_BIND_SERVICE`, a read-only
system (`ProtectSystem=strict`), data in `/var/lib/nucleus`, a 600 MiB Go
memory limit and logs in the journal. It restarts on failure and starts at boot.

### Claim root

The first start prints a one-time setup token to the journal:

```sh
sudo journalctl -u nucleus | grep NUCLEUS_SETUP_TOKEN | tail -1
```

Open `https://<domain>`, paste the token and choose root's password. The token
is kept in memory only: after a restart before setup, look up the new one.

### Users and roles

Root, and any admin of an organization, workspace, project or knowledge base,
adds users in **Settings › Users** (Settings is at the bottom of the rail;
on a phone, of the header menu) with a username and an initial
password. A new user has no access and sees "You don't have access to anything
yet." until someone grants them a role.

In **Settings › Members** an admin grants or revokes **Admin**, **Editor** or
**Read-only** on the organization, a workspace, a project or a knowledge base
they administer, never above their own role. A role covers everything inside
its resource, and grants only add access. Editors change content; settings,
members and new projects need Admin. Read-only users see no editing controls,
and the server refuses their writes. A revoked role stops working on the user's
next request, their agents' included. Root is never listed as a member; while
root access is on, Settings tells every member that root can see and change
everything in the organization.

Root sees every account. Any other admin sees only the people who hold a role
somewhere they administer, plus the accounts they created themselves.

Behind the screens, the web API serves `GET /api/v1/users`,
`GET /api/v1/orgs/{orgId}/members?kind=org|workspace|project|kb&id=…` and
`GET /api/v1/orgs/{orgId}/access` (the caller's own roles), and the commands
`org.CreateUser`, `org.SetUserActive`, `org.GrantRole` and `org.RevokeRole`.
None of them is an MCP tool: agents cannot manage users or roles.

### Deactivate a user

When someone leaves, choose **Deactivate** on their row in **Settings › Users**.
Who can: whoever may reset that person's password. Root can for everyone else;
an admin only for people whose every role is somewhere they administer. Nobody
can deactivate themselves, so a root user always remains.

After one confirmation the person is signed out everywhere at once, their open
pages and agents included, and can't sign in. Their access tokens are revoked
for good and their remembered browsers forgotten. Their name, roles and
assigned issues stay: they show as deactivated where they still appear, and are
no longer offered when you assign an issue or add a member. An issue claim one
of their agents holds goes quiet; anyone who may edit the issue can clear it.

**Activate** on the same row lets them sign in again with their password and
their roles. Sessions and tokens don't come back: they make new access tokens.
The audit log records both.

### Unlock a sign-in

Five wrong passwords within 15 minutes lock sign-in for 15 minutes. The
failures count per client address and per username, with one exception: a
browser that has signed in as the user before has its own limit for that
username. Someone who only knows a username can therefore not lock its user out
of a browser they already use, while guesses from every other browser and
address share one limit.

Nucleus remembers a browser with a `nucleus_browser_…` cookie for each user who
signs in from it: a random value of which `instance.db` holds only the hash.
Sign-out keeps it. A browser is
forgotten after 180 days without a sign-in, when 20 others have been used more
recently, or when its cookies are cleared. Changing your password forgets your
other browsers; a password reset or deactivating the account forgets them all. A forgotten browser can
still sign in, under the shared limit, and is then remembered again. A browser
that was already signed in when this was added is remembered from its next
sign-in: sign out and in again to have it at once.

**Accepted risk:** during an attack on a username, its user can still be locked
out of a browser they haven't signed in from before.

When that happens, a local administrator can clear every lock of the username,
those of remembered browsers included, while the server is running. On the
deployed host:

```sh
sudo -u nucleus /usr/local/bin/nucleus unlock-signin --data /var/lib/nucleus USERNAME
```

Use the service account, the same data directory as `serve`, and the affected
username. For a root-run service, run the command as root. For a non-root
service, root should use `sudo -u` as shown: the command refuses to trust a
non-root-owned socket as root. Root-run services use a root-only socket under
`/var/run/nucleus-control`, including when the data directory belongs to a
non-root account. The action is audited for a verified account.

CI checks recovery with a second account on disposable Linux, macOS and
Windows runners. On Windows, a temporary standard user tries to open the
service's named pipe, then owns a substitute pipe that the CLI can open.
The checks require access denied for the first attempt and an owner refusal
with zero request bytes received for the second. Linux and macOS exercise
the same two directions over Unix sockets.

On Windows, run the command as shown in [Run on Windows](#run-on-windows).

Recovery requires a secure control directory and, on Linux and macOS, an
available Unix socket.
Unix socket paths are length-limited by the operating system (typically 104
bytes on macOS and 108 on Linux, including the terminator); a long data path
can make recovery unavailable. The server logs a warning if the control channel
cannot start or its listener fails, while ordinary service continues. If the
command reports an unknown outcome after a lost or invalid response, it prints
a request ID. To inspect that exact request, install the `sqlite3` command if
needed, substitute the printed UUID below, and run this read-only query as the
service account (as root for a root-run service):

```sh
REQUEST_ID='paste-the-printed-request-id'
sudo -u nucleus sqlite3 -readonly /var/lib/nucleus/instance.db \
  "SELECT at, command_id, json_extract(details, '$.username') FROM audit_log WHERE kind = 'sign_in_local_unlock' AND command_id = '$REQUEST_ID';"

# For a root-run service, use its data directory and run as root:
sudo sqlite3 -readonly /var/lib/nucleus/instance.db \
  "SELECT at, command_id, json_extract(details, '$.username') FROM audit_log WHERE kind = 'sign_in_local_unlock' AND command_id = '$REQUEST_ID';"
```

The audit entry records an authenticated local request for a verified account;
it does not prove that the lock was cleared. No row may mean the request did
not reach the audit, failed, or is still completing. Consider the current
sign-in state and that uncertainty before retrying. An IP address can remain
locked independently, so sign-in from that IP may still fail until its lock
expires. Further failed attempts can lock the username again for new browsers:
once unlocked, sign in from the browser you want to keep using, and later
attacks won't lock it out.

### Back up

Backups are taken on request while Nucleus keeps serving. Sign in as root
and open **Settings › Backups**. Select **Local** to write a set to
the host. The directory defaults to the data directory's sibling with
`-backups` appended. A self-managed server can set
`NUCLEUS_LOCAL_BACKUP_DIR` to a writable directory outside the data
directory.

To send a set off-host, enter the S3-compatible HTTPS endpoint, region,
bucket, optional prefix, access key, and secret key in **S3 settings**.
Save the destination, choose **S3**, and start the backup. The endpoint
must resolve to a public address. Credentials are stored in a private
file on the host, outside backup sets, and are never returned to the
browser. Use a private bucket with permission to upload objects and
manage multipart uploads under the chosen prefix.

A completed S3 backup displays the object prefix of its set. Download
every object beneath that prefix into a local folder, preserving relative
paths. Use that folder with `nucleus restore` as described below. The
manifest is uploaded last. If a run fails before publishing the manifest,
any objects already uploaded can be removed from that run's prefix. You
manage retention for both destinations.

From your own machine, run the dev tool with a local folder (or set
`NUCLEUS_BACKUP_DIR`):

```sh
scripts/dev.sh backup [<backup-folder>]                                         # macOS, Linux
powershell -ExecutionPolicy Bypass -File scripts\dev.ps1 backup [<backup-folder>]   # Windows
```

It runs `nucleus backup` on the VM as the `nucleus` user into a fresh
temporary folder, copies the set to `<backup-folder>/<YYYY-MM-DD_HH-MM-SS>/`
(UTC), checks every file's SHA-256 against the manifest, and always deletes
the VM copy. It installs nothing on the VM and uses only `ssh`, `scp` and
tools already there. `dev deploy` takes one first, every time.

On the host itself, `nucleus backup --data /var/lib/nucleus --out <folder>`
(run as `sudo -u nucleus`, the data folder's owner) writes the same set and
prints its path. It says on the error output when pages have no Markdown copy
(see below). Backup flushes the set's folders from the bottom up, including
new output folders and their existing parent. A flush error removes the partial
set and fails the backup. On Windows, a file system that reports directory
flushes as unsupported provides no directory durability guarantee.

A set is one folder (folders 0700, files 0600; on Windows, open to the account
that took it, SYSTEM and Administrators only):

| Path | Holds |
|---|---|
| `instance.db` | users, sessions, remembered browsers, tokens, the org registry: an online SQLite snapshot (`VACUUM INTO`) |
| `orgs/<id>.db` | each org in that snapshot's registry, active or trashed, snapshotted after it |
| `orgs/<id>/files/` | the org's uploaded files that its snapshot names (by SHA-256); a named file that is missing fails the backup, unless the cleanup job deleted it meanwhile (then it is left out of the set, its row too) |
| `certs/` | the Let's Encrypt account and certificates |
| `pages/` | a Markdown copy of each page, for reading without Nucleus (see [Read the pages in a backup](#read-the-pages-in-a-backup)) |
| `manifest.json` | format version 2 (`manifest_version`; 1 before `pages/` was added), the binary version, the creation time, and each file's path, size, SHA-256 and, for SQLite files, kind and schema version (`user_version`) |

The set holds all data, in `pages/` as plain text, and the certificate private keys: keep it readable by
you only. `nucleus backup` does that itself on every platform. `dev backup`,
which copies a set to your machine, removes group and other access on macOS
and Linux; on Windows, give it a folder in your own profile.

### Read the pages in a backup

Open `pages/` in any text editor or Markdown app. It has the folders of
Nucleus, and one file for each page that isn't in the trash:

```text
<set>/pages/<organization>/<workspace>/<folder>/<page>.md
<set>/pages/README.md
```

- **Text:** what an agent gets from `kb_read_page`. Only the addresses of
  images and files differ: they are links to the files stored in the set,
  `orgs/<id>/files/<SHA-256>`. Those have no name or ending, so many don't open
  with a double-click; an attachment's own name stands beside its link. Keep
  `pages/` in the set, or the links break.
- **What is there:** templates and the pages of a knowledge base that is switched
  off too. Pages in the trash, in a workspace or organization in the trash, and
  issues are only in the databases.
- **Names:** characters a file name can't have on macOS or Windows become `_`,
  long names are cut, and names that would be the same get `~` and the end of
  the page's id, the same in every backup. Paths in the set stay within 200
  bytes: a folder nested too deep moves to `_deep` in its workspace's folder.
  `pages/README.md` lists every changed name with the real one.
- **A page that can't be turned into Markdown** doesn't fail the backup. The
  Backup tab, `nucleus backup` and `dev backup` say how many there are,
  `pages_missing` in the manifest too, and `pages/README.md` names them.
- **Restore** checks these files like the others, then uses the databases only:
  a change in `pages/` never reaches Nucleus, and a set with a changed file is
  refused. Read or copy them, don't edit them. Files that an app adds to
  `pages/` are ignored, and so are those that macOS and Windows leave anywhere
  (`.DS_Store`, `._*`, `desktop.ini`, `Thumbs.db`).

The copies cost time and space. With 10,000 pages of 3 KB and 50,000 issues, a
backup on a Mac with an Apple M4 went from 1 to 22 seconds and the set from 187
to 217 MB; most of the time is flushing each file to the disk. Measure it with
`go test -run '^$' -bench BackupPages -benchtime 3x ./internal/store/sqlite`.
Copying many small files adds to that, not measured: S3 gets eight files at a
time, `dev backup` copies one after another.

### Restore

`nucleus restore` refuses while `serve` holds the data folder's `.lock`, refuses
a data folder that holds anything else, a set whose files do not match its
manifest, and a schema the binary can't open: a newer one, or one
[from before v1](#restore-a-backup-from-before-v1). A version of Nucleus from
before `pages/` was added refuses a set that has it, before it writes anything
(`unsupported manifest_version 2`): restore with this version or a newer one.
It accepts version 1 and older unversioned sets after checking their files, registry and blob references. Restore migrates
the instance database to record the new data epoch and UTC restore time.
Organization databases migrate when opened.

If copying stops partway through, `.restoring` keeps the folder offline.
Both `serve` and `backup` refuse it. Leave the marker in place, move the
incomplete folder aside and repeat the restore into an empty folder.

Restoring preserves the sessions, remembered browsers and access tokens in the
set. A browser first used after the backup counts as new until its next
sign-in. Open browser
tabs discard cached data and pending edits from before the restore and reload
when they reconnect. Save any drafts you need separately before restoring.

From your own machine, copy the set to the VM:

```sh
scp -rp <backup-folder>/<set> <user>@<host>:/tmp/<set>
```

Then on the VM, hand it to `nucleus` and restore it:

```sh
sudo chown -R nucleus:nucleus /tmp/<set>
sudo chmod 0700 /tmp/<set>
sudo systemctl stop nucleus
sudo mv /var/lib/nucleus /var/lib/nucleus.old
sudo install -d -o nucleus -g nucleus -m 0750 /var/lib/nucleus
sudo -u nucleus /usr/local/bin/nucleus restore --data /var/lib/nucleus /tmp/<set>
sudo systemctl start nucleus
```

Once the site checks out, remove both with `sudo rm -rf /var/lib/nucleus.old /tmp/<set>`.

### Restore a backup from before v1

v1 starts the schema again from one script for each kind of database, which
makes instance version 14 and organization version 22. A set whose databases
are all at those versions (`user_version` in its `manifest.json`) restores as
above, whichever build took it. With any older database, `nucleus restore`
refuses the set and names the build that can upgrade it: commit `8a97b1f`, the
last one on `main` with every script from before v1. No release came before
v1, so there is no version number to use instead.

1. Build that commit in its own folder:

   ```sh
   git worktree add ../nucleus-before-v1 8a97b1f
   cd ../nucleus-before-v1 && make build
   ```

2. With its `bin/nucleus`, restore the set into an empty folder and start
   `serve` on that folder. The start upgrades the instance and every active
   organization. An organization in the trash upgrades only when it is opened:
   restore it from the trash, open it, and move it back.
3. Take a new backup with the same binary (`nucleus backup`), and check that
   its `manifest.json` says 14 for `instance.db` and 22 for every file in
   `orgs/`.
4. Restore the new set with the current binary, as above.

## Run on Windows

The server runs on 64-bit Windows 10, Windows 11 and Windows Server 2019 or
later. There is no installer, and Nucleus doesn't register itself as a Windows
service. Build `bin\nucleus.exe` as in [Quick start](#quick-start) and copy it
to a folder that only administrators can change, such as
`C:\Program Files\Nucleus`.

### Account and data folder

Choose the account that will run Nucleus, sign in or open a terminal as it
(`runas /user:nucleus powershell`), and let the first `serve` create the data
folder:

```powershell
$env:NUCLEUS_DATA_DIR = 'C:\ProgramData\Nucleus'
$env:NUCLEUS_DOMAIN = 'nucleus.example.com'    # leave out to serve this machine only
& 'C:\Program Files\Nucleus\nucleus.exe' serve
```

Check first that the folder doesn't exist yet: in `C:\ProgramData` any user can
create one, and whoever does owns it and can always open it. Treat a
`local sign-in recovery unavailable` warning at the first start as a reason to
stop and fix the folder before you add data.

With a domain, allow TCP 80 and 443 in Windows Firewall. The first start prints
the setup token to the terminal.

A folder that `serve` creates is open to its account, SYSTEM and
Administrators only, and so is all that is written in it. Keep the data on a
local NTFS or ReFS drive: FAT32 and exFAT can't hold permissions.

If you made the folder yourself, it takes its permissions from the folder
above, which often lets every user in. `serve` still starts, as on Linux, but
when another account can change the folder or replace one above it, it logs
`local sign-in recovery unavailable` with the folder and the account, and
`unlock-signin` refuses to run. It doesn't warn about accounts that can only
read. To fix the folder, in a terminal opened with **Run as administrator**:

```powershell
$data = 'C:\ProgramData\Nucleus'
$account = 'nucleus'                           # the account that runs serve
icacls $data /reset
icacls $data /inheritance:r /grant:r "${account}:(OI)(CI)F" '*S-1-5-18:(OI)(CI)F' '*S-1-5-32-544:(OI)(CI)F'
icacls $data /setowner $account
```

The two numbers are SYSTEM and Administrators, whose names depend on the
language of Windows.

| `serve` runs as | Works |
|---|---|
| A local or domain user | Yes. Run the other commands as the same user |
| An administrator, elevated | Yes. A folder that belongs to the Administrators group counts as yours, but only in a terminal opened with **Run as administrator** |
| SYSTEM, a virtual account (`NT SERVICE\…`) or a group managed service account | `serve` works the same way, but `unlock-signin`, `backup` and `restore` must run as that account too, for example from a scheduled task. Not tried with real accounts |
| LocalService or NetworkService | As above, but other services share these accounts and could read the data: use an account of its own |

### Commands

Run these as the account that runs `serve`, with the same data folder:

```powershell
$nucleus = 'C:\Program Files\Nucleus\nucleus.exe'

# Clear a username's sign-in lock while the server runs
& $nucleus unlock-signin --data 'C:\ProgramData\Nucleus' USERNAME

# Back up, while the server runs or not. Prints the set's folder
& $nucleus backup --data 'C:\ProgramData\Nucleus' --out 'D:\nucleus-backups'

# Restore: stop serve first, then use a new folder
& $nucleus restore --data 'C:\ProgramData\Nucleus-restored' 'D:\nucleus-backups\<set>'
```

A backup set is private wherever you put it. A restore into an empty folder you
made also closes that folder to other accounts. Both refuse a drive that can't
hold permissions.

### Stop the server

Press Ctrl+C or Ctrl+Break. Closing the terminal window also stops it cleanly,
but Windows then allows about five seconds before it ends the process, less than
the 15 seconds Nucleus gives open requests. Ending the process (Task Manager, a
stopped scheduled task) is safe for the data: every saved change is already on
disk, and only requests in progress are lost.

### Differences from Linux

| On Linux | On Windows |
|---|---|
| `unlock-signin` uses a Unix socket and checks the user ID at the other end | A named pipe that only the server's account can open, never from another machine. The server checks the account in the connection's own token, and the command checks who owns the pipe |
| A server run as root puts its socket in a root-only folder | Not needed: the pipe's owner proves which account runs the server |
| Folders 0700 or 0750, files 0600 | An access list with the account, SYSTEM and Administrators, inherited by what is created inside |
| `deploy/nucleus.service` limits what the server may do: a read-only system, one privilege, a memory ceiling | **No equivalent.** The server has all the rights of its account, so use a separate, ordinary user, not an administrator |
| An organization is moved to the trash even while a file of it is being downloaded | Windows doesn't move a folder with an open file, so the organization's files stay where they were. The move is finished at the next start |


## Checks

| Command | Runs |
|---|---|
| `make lint` | `go mod tidy -diff`, `go vet`, [Go lint](#go-lint) on new and changed code, gofmt, the skills sync check, that the web app's API types match the Go structs (`dev api-types --check`), that every [dependency's licence](#dependency-licences) is known, allowed and listed (`dev licences --check`), the [private-details check](#dev-tool), oxlint, stylelint, that every shared component has a [story](#storybook) and a props table, TypeScript |
| `make test` | Go tests (including the architecture conformance test) and vitest (including the web app's folder boundaries, `web/src/boundaries.test.ts`, that code and CSS Modules name the same classes, and every [story](#storybook) in Chromium, in light and dark, with its accessibility) |
| `make coverage` | The Go tests (without the dev tool's) and vitest with statement coverage: fails when Go or web drops below [`.coverage.json`](.coverage.json) |
| `make race` | The Go tests with the race detector, without the timing tests (`-short`). Needs a C compiler |
| `make vuln` | [govulncheck](https://go.dev/doc/security/vuln/), at the version pinned in the `Makefile`: fails when the code reaches a known vulnerability |
| `make build` | web build, then a static `CGO_ENABLED=0` binary |
| `make storybook` | [Storybook](#storybook) as static files, in `web/storybook-static`: fails when a story or its setup doesn't compile. `dev check` runs it in the build gate |
| `make e2e` | Playwright against the binary from `make build`, in `desktop`, `phone-touch`, `firefox` and `webkit` projects ([Browser tests](#browser-tests); `E2E_PROJECTS="firefox" E2E_BROWSERS=firefox` picks some; CI runs one engine per job). It ends by judging [flaky tests](#flaky-tests) |

CI ([`.github/workflows/ci.yml`](.github/workflows/ci.yml)) runs lint,
coverage, build, Storybook, e2e, the race detector and govulncheck on every push to
`main` and every pull request (Storybook, e2e, the race detector and govulncheck only when
the change needs them), the tests of the server and its store on Windows (when
the app changed), and the dev tool's tests and Go lint on Linux, macOS and
Windows. `make coverage`, `make race` and `make vuln` run only in CI, not
in `dev check`.

- **Coverage** may drop by the `tolerance` in `.coverage.json` (percentage
  points) before it fails. When a change raises it by more than that, the run
  says so: raise the recorded value in the same change. Ask the owner before
  lowering one.
- **govulncheck** can fail with no change to the code, when a vulnerability is
  published. Raise the dependency or Go version it names.

### Go lint

`dev go-lint` (part of `make lint`, `dev check` and CI) runs
[golangci-lint](https://golangci-lint.run) with the rules in
[`.golangci.yml`](.golangci.yml). `go run` builds the version pinned in
`tools/dev/golint.go`, so there is nothing to install; the first run takes a
minute or two.

- **Only new and changed code fails**, compared with where the branch left
  `origin/main` (or the commit in `NUCLEUS_LINT_BASE`). Uncommitted and new
  files count.
- **Size limits**: 100 lines and a cyclomatic complexity of 20 per function,
  tests included. A function that was over a limit before fails only when it
  got longer (or more complex). Moving it to another file is fine.
- **Refactored modules**: every finding in the folders listed in
  [`.golangci-full.txt`](.golangci-full.txt) fails.
- **Exceptions** need the rule and a reason in the code:
  `//nolint:gocyclo // one case per block type`. An exception that holds
  everywhere goes in `.golangci.yml`, with its reason.

Keep the [phone acceptance inventory](_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/PHONE-PARITY.md) current with each new web feature. Use real taps in the existing `phone-touch` project and check the result. Run a focused check with `scripts/dev.sh e2e web/e2e/phone-frame.spec.ts --project phone-touch --repeat 1` (Windows: `powershell -ExecutionPolicy Bypass -File scripts\dev.ps1 e2e web/e2e/phone-frame.spec.ts --project phone-touch --repeat 1`).

### Database schema

The schema is in `internal/store/sqlite/migrations`: `instance/` for
`instance.db` and `org/` for each organization's file. A script's name says
which versions it covers, and a file's version is its `user_version`:

| Name | Is |
|---|---|
| `0001_0022_v1.sql` | a merged script: versions 1 to 22 as one, both included |
| `0023_issue_claim.sql` | a sprint script: version 23 |
| `0024_today.sql` | a sprint script: version 24 |
| `0025_activity_changes.sql` | a sprint script: version 25 |
| `0026_choices_done.sql` | a sprint script: version 26 |

Together the scripts of a folder cover every version from 1 once: a gap or an
overlap stops the server and fails the tests. A file runs the scripts above
its version when it is opened. One inside a merged script's range is refused,
with the build that can upgrade it.

#### Add a sprint script

1. Add `NNNN_name.sql` with the next number. The name starts with a letter.
2. Put work that SQL can't do in `goSteps` in `migrate.go`, under that number.
   It runs in the script's transaction.
3. Never change a script that production has run. Correct it with a new one.

#### Merge the scripts at a release

A release turns its sprint scripts into one, for each folder that has any. The
v1 scripts, and those of earlier releases, stay as they are.

1. Deploy the last commit with the sprint scripts, so that production runs
   them all. Starting the server upgrades the instance and the active
   organizations; one in the trash upgrades only when it is restored and
   opened.
2. Write `FFFF_LLLL_vX_Y.sql`, from the first to the last number it replaces.
   It takes a file from the release before to the same schema and data as the
   sprint scripts did. Move their `goSteps` to the number `LLLL`.
3. In `lastBefore` in `migrate.go`, name the commit from step 1 under
   `vX_Y`. Refusals show it.
4. While both exist, test that the merged script and the sprint scripts make
   the same schema (`schemaLines` in `schema_test.go`), from a new file and
   from one with data. Keep the result as a file in `testdata`, as v1 does,
   then delete the sprint scripts.
5. Check a private copy of the production data, below. Then deploy, and take a
   new backup straight after.

#### Check a copy of production data

This shows that every database is at the newest version, and that opening it
changes no row and no part of its schema. It prints only counts, versions and
results. Run it from the checkout with the merged scripts, on a copy nobody
else can read:

```sh
scripts/dev.sh backup <private-folder>
mkdir <private-folder>/copy
go run ./cmd/nucleus restore --data <private-folder>/copy <private-folder>/<set>
NUCLEUS_COPY_CHECK_DIR=<private-folder>/copy \
  go test ./internal/store/sqlite -run '^TestCopyOpensUnchanged$' -count=1 -v
rm -rf <private-folder>/copy
```

Use absolute paths. In PowerShell, set the variable first with
`$env:NUCLEUS_COPY_CHECK_DIR = '<private-folder>\copy'`. Without it the test
is skipped. The restore refuses only versions inside a merged script's
range, and upgrades an instance database that later sprint scripts can
finish. So read each `user_version` in the set's `manifest.json` first. The
test reports each version, and stops before opening anything when one isn't
the newest. It opens the copy in place, so never name live data; it refuses a
backup set.

### Dependency licences

A Nucleus binary holds the licences and notices of everything compiled into
it. `nucleus licences` prints them, and a running server gives them to anyone
at `/third-party-licences.txt`. They come from
`web/public/third-party-licences.txt`, a generated file: never edit it.

When updating web dependencies, use npm 11.21.3 to keep optional packages
for other platforms in the lock file. To regenerate it, start with the lock
file from `main` and run `npx npm@11.21.3 install --package-lock-only` in
`web/`. When `web/package.json` or `web/package-lock.json` changes, the
`dev check` lint gate runs `npm ci --dry-run` even if the installed packages
are up to date.

After you add, update or remove a Go module or an npm package:

1. Run `npm ci` in `web/` if the npm packages changed.
2. Run `scripts/dev.sh licences`, and commit the file with your change.
   `make lint` fails when it is out of date.

The file lists the Go modules that the binary for Linux, macOS or Windows
uses, and every npm package in `web/package-lock.json` that isn't only for
development. Tools for building and testing aren't in it, except Vite and
Rolldown, which write small helpers of their own into the web app. The app may
import only packages that `web/package.json` has in `dependencies`; a unit test
checks it (`web/src/boundaries.test.ts`).

The command stops when a licence isn't allowed or can't be recognised, and
names the package and the version. The allowed licences are MIT, ISC,
BSD-2-Clause, BSD-3-Clause, 0BSD, Apache-2.0, Unlicense, public domain and
OFL-1.1, and EPL-2.0 for `elkjs` only. Then:

- Use another package, or ask the owner. Don't add a licence to the list
  yourself.
- When only the package's own details are incomplete, such as a missing licence
  file, record the answer and its reason in
  [`tools/licences/policy.go`](tools/licences/policy.go). An answer holds only
  for the version or the text it records: when that changes, the check fails
  until someone has read the new one.

### Browser tests

Every browser test runs in the `desktop` and `phone-touch` projects. `firefox`
and `webkit` run only the tests with these tags:

- `@key-flow`: the main flows (sign in; create and edit a page; create and edit
  an issue; move a card on the board; search).
- `@firefox` or `@webkit`: a test that exists because of a bug in that browser.

Tag a test in its details: `test('…', { tag: '@key-flow' }, async …)`. To run an
untagged test in Firefox or WebKit, name both the test and the browser:
`scripts/dev.sh e2e web/e2e/<spec>:<line> --project firefox`. `--failed` also
runs tests whatever their tags.

### Flaky tests

A browser test that fails and then passes on retry is flaky, and fails
`dev check`, `dev ship`, `make e2e` and CI. It is listed as
`… (flaky: passed on retry, not quarantined)`. Fix it, or quarantine it when it
is flaky on `main` too: `dev ci history` or `dev e2e --at origin/main --retries 1`
shows that, and an issue labelled `flaky` must be open for it. A test that is
flaky only with your change must be fixed.

[`.flaky-quarantine.txt`](.flaky-quarantine.txt) holds one quarantined test per
line: its issue key, optionally the Playwright project, the spec and the full
title as the gate prints it, without the line number:

```
FEN-220 [firefox] web/e2e/tags.spec.ts tags and folder purpose › a page is marked AI
```

A quarantined test still runs. It is reported as `quarantined (FEN-220), flaky`
or `quarantined (FEN-220), failed` and fails nothing, even when every attempt
failed. Remove the line in the commit that fixes the test.

`dev quarantine`, part of lint, rejects a line without a BEN, FEN or AIO issue
key and one whose spec or title doesn't exist. It can't check that the issue is
open. `dev e2e` ignores the list, so it always shows how a test really does; it
retries only with `--retries N`.

### Dev tool

Agent rules are in [`AGENTS.md`](AGENTS.md); the shared skills are in
`.agents/skills/nucleus-*` (four of them, `nucleus-go`, `nucleus-db`,
`nucleus-web` and `nucleus-test`, are the code standards), and the subagent roles they hand heavy steps to
(scout, builder, triage, reviewer, recorder), each with a model and
reasoning level for Claude Code and for Codex, are in
`.agents/agents/nucleus-*.md`. Codex reads the synced `.codex/agents/` only
when the project is trusted.


`tools/dev` is one Go program that people and coding agents (Claude Code,
Codex) run the same way on every platform, through `scripts/dev.sh` or
`scripts/dev.ps1`. Its output is short: one line per step, and only the tail
of a failure, with full logs in `test-results/dev/`.

```sh
scripts/dev.sh check                                          # macOS, Linux
powershell -ExecutionPolicy Bypass -File scripts\dev.ps1 check   # Windows
```

The commands below are written `dev <command>`: run them through either
launcher. On Windows, `make` isn't needed: the build gate writes
`bin/nucleus.exe` and the e2e gate runs Playwright against it, in the
`desktop`, `phone-touch` and `firefox` projects (Playwright's Windows WebKit
is its own port, not Safari; CI runs WebKit, and `dev e2e --project webkit`
runs it on Windows too). There Playwright also runs at most six workers, as
more of them make Firefox miss its timeouts. On Windows, the unit gate also
covers the server's own Windows code ([Run on Windows](#run-on-windows)).
`.gitattributes` checks every text file out with LF line
endings, so a checkout with `core.autocrlf=true` passes the format and
module checks. A Windows checkout made before that rule still has CRLF
files: clone again to get LF.

Gate runs on one machine share it (AIO-16, AIO-22). Each `dev check`,
`dev ship` and `dev e2e` is recorded under `nucleus/gates/` in the user cache
folder (or `NUCLEUS_GATES_DIR`) while it runs, and `dev parallel` lists them.
A full e2e run (`dev check` and `dev ship` with more than ten spec files,
`dev e2e` with no spec and no `--failed`) takes the machine-wide e2e lock there, which names its checkout,
command and pid; a second full run prints
`waiting for e2e in <path> (<command>, pid <n>, since <time>)` once and starts
when the first ends, a lock whose process is gone (or older than three hours)
is taken over, and `--no-wait` exits 3 naming the holder instead. A
`dev e2e <spec>` or `--failed` run doesn't wait, but runs two workers while
another run holds the lock. Playwright's workers are half the cores (at most
six on Windows), lowered to half of what the 1-minute load average leaves
free, never below two. The load is sampled during e2e: when it passes the
core count, check prints `WARN e2e: the machine was loaded (load N on C cores);
failures may be timing` and marks the timeouts that ran then
`(timeout under load)`. Windows has no load average, so there is no warning
or mark there. Each Playwright run writes its traces, server data and session
to its own `test-results/runs/<pid>-<time>/` folder, so two runs from one
checkout (or a `dev shots` run) never clear each other's files; the folders
of runs that ended are removed when the next run starts.

What already passed isn't run again (AIO-75). Each gate that passes in
`dev check` or `dev ship` is recorded on its own under `nucleus/gate-passes/`
in the user cache folder (or `NUCLEUS_PASSES_DIR`; kept 14 days), keyed by a
hash of the files that gate reads plus the platform, Go and Node versions:

- A pass is reused while that key is the same and what ran covers what is
  needed: a run of some specs never stands for the whole suite, nor Go lint
  for the web's. Docs are in no gate's key (skills and roles are in lint's; the private-details check always runs), dev tool
  files that don't run gates only by lint and unit, a spec's content not by
  unit. Any path without a rule counts for every gate. A result is recorded
  only when none of the gate's files changed while it ran (for e2e: since the
  check began), and a failure drops the passes recorded for the same code.
- `.flaky-quarantine.txt` counts for lint, unit and e2e: after a change to it,
  an earlier e2e pass isn't reused.
- After an e2e failure (a flaky test included), the next `dev check` or `dev ship` in that checkout
  runs only the spec files that failed and those of the area changed since; a
  change to shared code runs the whole selection again.
- Passes survive a rebase that brings in only docs or dev tool files that
  don't run gates, when CI on the new `origin/main` is green, but not one that
  brings in a change to `.flaky-quarantine.txt`. (Lint and unit
  do run again when both sides changed the dev tool or the skills.)
- A change inside one area runs every other gate but only that area's specs,
  in `desktop` and `phone-touch`, when the branch contains `origin/main` and
  CI there is green: `web/src/features/` `activity`, `audit`, `files`, `meta`,
  `palette`, `search`, `settings`, `today` and `trash` (with the specs of the
  features that import them), `internal/history`, `internal/links`,
  `internal/search`, or a single spec. Anything else runs the whole suite. The
  map is `tools/dev/narrow.go`; a Go test fails when a new spec, feature
  folder or import is missing from it.

CI runs every job the change needs on every pull request: all of them, less
e2e for docs or the dev tool. A push to `main` whose code (the git
tree) such a run already passed on skips the other jobs and
succeeds; any doubt, a manual run or a rerun of the whole run tests in full.

| Command | Does |
|---|---|
| `dev check [--all] [--only …] [--skip …] [--no-wait]` | The gates the change against `origin/main` needs, in order (lint, unit, build, e2e): only the skills and roles sync check and the private-details check for docs (`*.md` outside the code, `.agents/`, `.claude/`, `.codex/`), Go lint and `go test` for the dev tool (not its gate-running files) and `.flaky-quarantine.txt`, and every gate for anything else, with fewer specs for a change inside one area; every gate in full when CI on `origin/main` didn't succeed or the branch is behind it (it fetches first, and a failed fetch counts as behind). Gates that already passed on this code are reused (above); when all did, it runs nothing. The first line says what runs, what is reused and why. `--all` runs every gate in full and reuses nothing; `--only` runs the gates it names in full, also when they passed; `--skip` leaves gates out. A pass is one line, `check: ok (gates: …)` (counts with `-v`); a failing gate lists its failures and prints the first in full (capped; `dev log` has the rest); a test that passes on retry fails the gate unless it is [quarantined](#flaky-tests), then it is a warning; either way its failed attempt's error, trace and screenshots are kept for 14 days (at most 50 sets) under `nucleus/flaky/` in the user cache folder, or `NUCLEUS_FLAKY_DIR`. The build gate reuses an intact app build from `dev shots` or an earlier check for the same tracked and untracked tree and prints `reusing build from <time>` |
| `dev e2e [spec[:line] …] [--project …] [--repeat N] [--failed] [--no-wait]` | Run several browser specs in each named project. Repeat `--project` or use `--project desktop,phone-touch`. Duplicate names run once. The summary counts distinct files run per project. Each named file or line must run at least one test in every named project, or in at least one project when using defaults. A selection with only skipped tests fails. It first builds the app when the binary is missing or older than the app's code (`bin/nucleus is missing or may be older than the code: bringing it up to date`); a change to only specs, docs or the dev tool keeps the binary. The build replaces `bin/nucleus` in place, so don't edit app code and start a second run while one is going; use another worktree. Each run picks a free port (set `NUCLEUS_E2E_PORT` to choose one) and its own output folder. `--failed` reruns the tests that failed, were flaky or didn't get their turn in this checkout's last run (`dev check` included). `--retries N` retries a failing test; one that then passes is flaky and still fails the run. The quarantine list isn't used. With neither a spec nor `--failed` it is a full run and waits for the e2e lock (`--no-wait`: exit 3) |
| `dev e2e --at <ref> [--project …] [--repeat N] spec[:line] …` | The same specs against another commit (`main`, `origin/main`, a sha, `HEAD~1`; an `origin/` ref is fetched first), to see whether a failure was there before the batch. It checks the commit out into a temporary worktree under `nucleus/e2e-at/trees/` in the user cache folder, installs the web dependencies and builds the app there (reusing a web build kept for that commit), and runs Playwright with its own port and output folder, so it runs beside your own checkout and never touches its build or `test-results/`; two `--at` runs at once don't collide, and `dev parallel` doesn't count the worktree as another agent's. The summary is labelled `e2e at <ref> <sha>: ok` (or the failures). The worktree is removed after a pass, a failure or Ctrl-C (a killed run's is removed by the next one); the gate log is kept under `nucleus/e2e-at/logs/` (the last 10) for `dev log e2e --at`. With no spec, or with `--failed`, it refuses (exit 2): whole-suite runs belong to `dev check` |
| `dev log <gate\|shots> [--failure N] [--at]` | The last run's failures of a gate or of `dev shots`, or one in full (a Go package that didn't build shows the build error), then its flaky and quarantined tests with their kept evidence; `--at` reads the last `dev e2e --at` run's instead |
| `dev ci [--commit REF] [--wait] [--rerun-failed]` | The CI run for HEAD, or for `--commit` (a sha or `origin/main`, which is fetched first; it needn't be checked out, so a dirty or older checkout can wait for a deploy's target): one line, plus the jobs that didn't pass. Under a failed job it numbers the failing tests across the run, each with its first error line: an e2e test as `[project] spec:line title (N attempts)`, from the Playwright JSON report CI uploads as `playwright-json-<engine>`, with `(flaky: passed on retry, not quarantined)` when that is why it failed; a Go test with its `_test.go:line` assertion, from the job's log. A job with no test failure to read shows the log lines that say what failed (an e2e job first says its JSON report was not available). A passing run is one line |
| `dev ci log [--run ID] [--failure N]` | The failing tests of HEAD's run, or of any run (another branch's, `main`'s) with `--run`; `--failure N` prints one in full: each attempt's error with its expected and received values and call log, or a Go test's output |
| `dev ci trace --failure N [--run ID]` | Downloads the e2e test's error contexts and trace from the run's `playwright-report-<engine>` artifact into `test-results/ci/<run>/attempt-<n>/<artifact>/` (once per run attempt; later calls reuse it), prints their paths, and prints the failing step from the trace: the action, the log Playwright wrote while waiting (such as `element is not stable`) and its error |
| `dev ci history <spec[:line] \| title> [--branch main] [--runs 10]` | How one e2e test did in the branch's last N completed CI runs, newest first: one row per run (id, short sha, date) with, per Playwright project, `passed`, `flaky` (passed on retry), `failed`, `not run` (the e2e jobs were skipped, or the test isn't in that run; a run on `main` that reused its pull request's, shown as `<run>=<pull request's run>`, gives that run's results) or `?` (a cancelled job), then `summary: failed F of N runs, flaky K`. The test is a spec path (`web/e2e/comments.spec.ts:55`; without a line, every test of the file) or part of its title. It reads each e2e job's `playwright-json-<engine>` artifact (uploaded for every run that wasn't cancelled; kept under `test-results/ci/` like `dev ci trace`); a run without one is marked `*`: a green job counts as passed, and a failed job's log is read for the test in Playwright's failed and flaky summary. Through `NUCLEUS_GH_USER` like `dev ci` |
| `dev shots --screens <names\|all> [--themes ?] [--viewports ?]` | Design-pass screenshots of the selected screens, into `test-results/dev/shots/`. Builds the app when the current tree has no reusable build. Named screens default to light and desktop. `--screens all` captures the full screen, theme and viewport matrix unless themes or viewports are supplied. Run `dev shots` to list the screen names, including `today` and `ai-page` (a page tagged for AI, with its banner). Viewports are `desktop`, `tablet` (834 x 1112, with touch) and `phone`; `rail`, `issue-side` and `page-side` show the side columns open. A screen that isn't ready within 15 seconds fails by name while the others are still taken; `dev log shots` prints the failures again |
| `dev ship [-m MESSAGE [--exclude PATH …]] [--pr] [--wait] [--all] [--no-wait]` | Rebase on `origin/main`, run the gates the change needs (or `--all`), then push to `main` or open a pull request; stops on a conflict with nothing changed. It reuses the gates that passed in `dev check`, and says so, like `dev check` itself (`gates: none to run - lint, unit, build, e2e already passed on this code (14:02); …`). With `-m` (issue keys first, an attribution line last, else it stops with nothing changed) it lists the files it will commit, commits them, and after the push waits for CI on the pushed commit; a job cancelled or timed out far beyond its usual time (a stuck runner, as `dev ci` reports) is rerun once. `--wait` waits for CI without `-m`; `--pr` stops after CI (merging needs the owner). Success is one line: `shipped <sha> on main, CI green (run <n>)`. Exit codes: 1 a gate failed (the commit is kept, nothing pushed), or CI could not be waited for after the push (the message says so; `dev ci --wait` reports it), 3 stopped with nothing changed (a rebase conflict, a dirty tree, a bad message, or `--no-wait` meeting the e2e lock), 4 CI failed, 5 a job still stuck after the rerun |
| `dev update` | Bring the current branch up to date before running the gates: fetch `origin/main` and rebase on it, without pushing, deploying or opening a pull request. Prints `up to date: …` or `updated: <branch> is on origin/main (<sha>) with N commit(s) of its own; nothing pushed`. Exit 3 with nothing changed for a dirty tree (commit or stash first), a detached HEAD, a rebase that can't start (an untracked file in the way), or a conflict: the rebase is aborted, the checkout is as it was, and the conflicting files are listed for the owner |
| `dev merge <n>` | Rebase-merge an approved pull request as `NUCLEUS_GH_USER`, only when its CI is green and its head contains the current `origin/main`; a pull request behind `main` stops with exit 3: check out its branch, run `dev ship --pr` (rebase, check, new CI), then `dev merge` again, so two changes never land untested together. It fetches only `origin/main` and, when the head commit isn't local, the pull request's `pull/<n>/head`; a head it can't get also stops with exit 3. The merge names the checked head commit, so GitHub refuses it if the branch moved since; a change landing on `main` between the check and the merge is the one race left. Switches to local `main` and fast-forwards it to `origin/main` if the checkout is clean and `main` can fast-forward. Reports any local update failure and lists the open pull requests that share files with the merged request |
| `dev worktree new <branch> [--dir D] [--agent A]` | Fetch `origin` and add a worktree beside the main checkout at `../nucleus-<branch in lower case>` (or `--dir`) on a new branch from `origin/main`, with no upstream; prints its path and, with `--agent`, the agent name, place and claimant text for the branch. Exit 3 with nothing changed when the branch exists here or on `origin`, or the folder exists. `dev check` there installs the web dependencies itself |
| `dev worktree list` | One line per worktree: path, branch, `clean` or `dirty`, commits ahead and behind `origin/main`, the branch's pull request and its state (through `NUCLEUS_GH_USER`), and `merged` (the pull request was merged, so a rebase-merge counts), `merged (by patch)` (no merged pull request, but every commit is on `origin/main` by patch id), `no commits` or `not merged`. The main checkout and `dev deploy` build worktrees are marked |
| `dev worktree done [<branch>] [--me <claimant> --claims FILE]` | Remove the worktree of the branch (default: the one it runs in) and delete the branch here and on `origin`, only when the tree is clean (no untracked files either) and the work is merged as `list` judges it (a branch left on `origin` must be merged too). Otherwise exit 3 with the reason and nothing changed; it never removes the main checkout, nor a worktree whose branch a claim by another agent names (claims as for `dev parallel`) |
| `dev parallel --me <claimant> [--claims FILE] [--stale-days N]` | Whether another agent is working (other claims, one `KEY holder, place` per line, worktrees, branches with recent work not on main); merged branches, and branches with no commit for 2 days, are listed as notes. First it lists the gate runs in progress on this machine (`gate run: <path> (<command>, pid <n>, since <time>)`, `, running e2e` for the lock holder); they don't change the verdict |
| `dev deploy [--ref …] [--no-ci] [--force] [--plan] [--issues FILE]` | Deploy a commit on `origin/main` (default its tip) whose CI succeeded; when its run hasn't finished, stop (exit 3) and print the `dev ci --wait --commit <sha>` that waits for it. Print the plan, build in a clean temporary worktree, back up, install and check health. Roll back on failure. Print release notes as Markdown after success. |
| `dev backup [FOLDER]` | Online production backup, verified against its manifest |
| `dev release-notes <from>..<to>` | The issue keys the commit subjects in a range start with, in the BEN, FEN and AIO projects |
| `dev coverage [go] [web]` | Run the Go tests (without the dev tool's) and vitest with coverage, and fail when either side's statements drop more than the tolerance below `.coverage.json`. `make coverage` runs it in CI |
| `dev changes --base <ref> [--reuse]` | Which gates the commits since `<ref>` need (`docs`, `devtool` or `all`); CI runs e2e only for `all`. With `--reuse`, in CI on `main`, also whether the pull request's run tested this exact code |
| `dev sync-skills [--check]` | Copy Nucleus skills and roles to client folders and apply `.agents/skills-on.txt`. Claude Code uses `.claude/settings.json` and local `.claude/settings.local.json`. Codex uses the generated template and project settings described below. `make lint` checks the committed copies, roles and settings. |
| `dev api-types [--check]` | Write the TypeScript types of the API's responses, `web/src/data/api.gen.ts`, from the Go structs that `tools/apitypes/config.go` lists. Run it after changing a response struct; never edit the file. `--check` (part of lint) writes nothing and fails when the file is out of date |
| `dev licences [--check]` | Write the licences and notices of the Go modules and npm packages in the binary, `web/public/third-party-licences.txt` ([Dependency licences](#dependency-licences)). It fails, and writes nothing, when a licence is unknown or not allowed. `--check` (part of lint) also fails when the file is out of date |
| `dev go-lint` | Run the pinned golangci-lint and fail on what the change since `origin/main` is responsible for, and on every finding in the folders of `.golangci-full.txt` ([Go lint](#go-lint)). Part of lint |
| `dev quarantine [--report FILE --exit N]` | Check `.flaky-quarantine.txt` ([Flaky tests](#flaky-tests)). Part of lint. With `--report`, judge a Playwright JSON report by it: `make e2e` passes the report and Playwright's exit code, and fails on what this command fails on |
| `dev private-details` | Fail on private details in the tracked and new files, as this repository is public: home paths with a real user name (`/home/me` and a few other sample names are fine), and the values of `NUCLEUS_DOMAIN`, the host in `NUCLEUS_SSH`, the key file's name and `NUCLEUS_BACKUP_DIR` when they are set locally (see below). It prints the file, line and kind, never the text. CI has no production values, so only a local run catches those. Part of lint; `dev check` and `dev ship` also run it when lint isn't among the gates to run |
| `dev skill-page nucleus-<skill>` | Print a complete HTML block (`:::html`, the readable HTML, `:::`) for a step-by-step KB page from the skill and role files. Replace the existing block with stdout, then update the Links table. The run page also embeds the fix workflow. |
| `dev whoami --agent claude\|codex` | The agent's attribution line (`Claude:<machine>`), its agent name and place for `issue_claim`, and both as the claimant text for `dev parallel` |

When the checkout already holds unrelated edits, use
`dev ship -m MESSAGE --exclude path/to/file --exclude another/file`.
Each path names one changed file relative to the repository root. Supply both
paths of a rename. Directories and patterns are refused. Ship keeps the
excluded working copies under this worktree’s Git directory and records their
staged versions separately. It restores both before pushing, including when
a check fails or a rebase conflicts. If upstream changed an excluded path,
ship stops before moving your files. If a new edit prevents restoration, ship
stops and prints the recovery directory, which contains the original files
and a `saved.json` record of their paths and staged Git tree.

Run `dev sync-skills` in each trusted checkout and restart Codex. The command
generates `.codex/skills.generated.toml` from repository skill names and
merges its rules and personal skill paths from `$CODEX_HOME/skills` (default
`~/.codex/skills`) into an ignored `.codex/config.toml`. Existing manual skill rules must use the array-of-tables form (`[[skills.config]]`). If the merged TOML is invalid, sync reports the conflict and preserves the original config. Only the marked
block is managed. Existing MCP settings and other manual settings stay in
place. Add the skill's name to the allowlist and sync again to remove its
generated disable rule. Plugin skills are managed separately. See the
[Codex skills guide](https://developers.openai.com/codex/skills).

Both deploy modes print `nothing to deploy: no app changes` and stop
successfully when the commits touch only non-app files. Use `--force` to
deploy anyway. Use `--plan` for a preview before backup. The release notes
group issues as Features, Fixes, Tasks and Process (AIO), with ship dates
for AIO. Supply exact issue titles and types with `--issues FILE` (a JSON
array with `key`, `title` and `type`), or use `--issues -` to send that
array on stdin when prompted. Without metadata, the tool uses commit
summaries and infers the groups.

`deploy` and `backup` read `NUCLEUS_SSH` (`user@host`), `NUCLEUS_DOMAIN`,
`NUCLEUS_SSH_KEY`, `NUCLEUS_SSH_OPTS` and `NUCLEUS_BACKUP_DIR` from the
environment or from a local file of `KEY=value` lines: `NUCLEUS_DEV_CONFIG`,
else `nucleus/dev.env` in the user configuration folder
(`~/Library/Application Support` on macOS, `~/.config` on Linux,
`%AppData%` on Windows). `NUCLEUS_SSH_OPTS` is split on spaces; give a port
as `-o Port=N`. Exit codes: 0 done, 1 failed, 2 bad usage, 3 stopped with
nothing changed, 4 CI failed, 5 a CI job still stuck after its rerun (`dev ship`).

## Architecture in one paragraph

A hexagonal modular monolith with a single command pipeline. Adapters (HTTP,
MCP, CLI) are thin. Every write is a registered command that runs through
`pipeline.Dispatch` (permissions, guards, revisions, versions, events,
activity), and each command writes exactly one database file. Content is stored
as a Nucleus block tree, and one Go converter maps it to and from a canonical
Markdown dialect. An architecture test fails the build on any import edge the
design does not allow.

```text
cmd/nucleus/            serve, backup, restore, version
internal/adapter/http/  HTTP adapter and the embedded web app
internal/adapter/mcp/   MCP server at /mcp (access tokens)
internal/pipeline/      Dispatch, command registry, step tables
internal/access/        permissions
internal/backup/        the Markdown copy of each page in a backup
internal/shared/        helpers used by several modules (ids, errors, content)
internal/store/sqlite/  instance and per-org SQLite files, migrations
internal/archtest/      architecture conformance test
web/                    React + TypeScript app (Vite, TanStack, Radix, Motion)
deploy/                 systemd unit
tools/dev/              dev tool: checks, ship, deploy, backup (scripts/dev.sh, dev.ps1)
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
stylelint rejects literal colors, spacing (margin, padding and gap) and type
sizes in any other stylesheet under `web/src`. The static icons in
`web/public` carry their own copies of the app-icon colors.

Each component's styles are in a CSS Module beside it (`X.module.css`). Only
the sheets that [`web/src/sheets.ts`](web/src/sheets.ts) lists are global: the
tokens, the page's base styles and the document in the editor.
`web/src/styleNames.test.ts` fails when code names a class its module doesn't
have, or a module has a class that no code uses.

### Project board and list

Use **Fold column** to make room on the board. Drop a card on a folded strip
to move it, or click the strip to open the column. In a grouped list, click
a heading to toggle its rows or use **Collapse all** and
**Expand all** in the **Group** menu.
Done starts collapsed. This browser remembers your choices for each project
and grouping separately in List and Board.

### Phone navigation

Below 600 CSS pixels, use the bottom bar to open Today, Projects, Knowledge
or Search. Projects returns to the last project you opened in this workspace.
The **+** button opens that project's New issue field when you can edit it. It
isn't shown on an issue, a knowledge page or in Settings. On the board and the
list, **Filter** also holds the title search, Sort, Group and Collapse all.
Open the header menu to choose another project, browse the Knowledge tree or
open **Settings**, with your account, Trash and the rest. Tap your avatar to
switch organizations (each opens at the workspace you used last there) or workspaces, open Activity or sign out. Choose **Command
palette** from the avatar sheet to find a page or issue or run a command.
Type `>` to see commands only, including **Show shortcuts**.

### Personal appearance

In **Settings › Appearance**, choose **Light**, **Dark**, or **System**. System follows your device and is
the default. The rail button switches directly between light and dark.
Your choice follows your account across browsers and devices. A first-run
wizard choice is saved for root. The login switch only affects this browser’s
login screen.

If a theme is hard to read, press **Ctrl+Shift+L** (**⌘⇧L** on Mac) or open
the palette, type `>safe mode` and press Enter. The same **Safe mode** switch
is in **Settings › Appearance**. It follows your account and keeps your
light, dark or system choice. Turn it off to restore the current theme, covers,
backgrounds and header logos. The **Single-key shortcuts** switch in
**Settings › Accessibility** turns off C, S, J, K and the other shortcuts that use no modifier.

Tab, Shift+Tab and the arrow keys show a thin line around the focused control
or row. A click, tap or other key clears the line. In an issue, J and K briefly
highlight the next or previous arrow as you move through the list.

### Branding

In Settings, choose an organization or workspace to edit its name and logo as
an administrator. Names are trimmed and limited to 80 characters. Organization
names are unique across the instance and workspace names within an organization,
ignoring case. Turn on **Allow project logos** at the organization or workspace
to let project administrators upload a logo. The switch starts off. Turning it
off hides existing project logos until enabled again.

The shared header shows the current workspace or project logo with its theme
accent, or its initial when no image is available. Choose a PNG, JPEG, WebP,
GIF or AVIF. The browser converts it to a still WebP or falls back to PNG
when WebP encoding is unavailable. It resizes without enlarging and limits the
longest side to 512 pixels for logos, 1920 for covers and 2560 for backgrounds.
Uploads respect the instance limit and a 2 MiB cap.

### Contextual themes

Open Settings, choose a level, then select **Theme**. Administrators can
choose a preset and adjust each appearance separately. Choosing a preset
resets both appearances. **Preview** shows Today and a board in light or
dark. If an accent falls below 4.5:1, use the suggested color or confirm
that you want to keep yours. **Apply** uploads selected images and saves
both appearances at the chosen level. **Discard** restores the saved theme.

Images belong to the level that uploaded them. When overriding an inherited
theme, choose new images for that level. **Reset** removes
the override and its lock. At the instance level this restores the built-in
default. A lock prevents lower levels from changing the theme.

An administrator can use `settings_set` with key `theme` at the instance,
organization, workspace or project level. For example, this value pairs
Nucleus Light with Slate and customizes the dark appearance.

```json
{"preset":"slate","dark":{"accent":"#7FF5D2","font":"inter","density":"compact","radius":16}}
```

The nearest setting replaces the whole theme. A higher lock wins.
`settings_read` reports the source and lock state. Use `settings_clear` to
inherit again or `{}` to explicitly use the built-ins. All fields are optional.

- `preset` accepts `nucleus`, `deeper`, `graphite`, `ink`, `obsidian`, `slate` or `warm-charcoal`.
- Each of `light` and `dark` accepts `accent` (`#RRGGBB`), `density` (`airy` or
  `compact`), `radius` (0–32 whole pixels) and `font` (`system`, `inter`,
  `source-sans-3` or `ibm-plex-mono` for code). Fonts ship with the app.
- `cover` and `background` in either appearance accept uploaded theme asset
  IDs. Covers appear on workspace cards and project headers. Backgrounds
  appear in the room around the panels. External URLs are rejected.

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
13. Backup and restore commands

## Contributing

See [`CONTRIBUTING.md`](CONTRIBUTING.md) for setup, checks and pull requests,
and [`SECURITY.md`](SECURITY.md) to report a vulnerability privately.

## Licence

Copyright 2026 The Nucleus Authors. Nucleus is licensed under the
[Apache License, Version 2.0](LICENSE). Third-party material in this repository
keeps its own licence: see [`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md).
The Go modules and npm packages in a Nucleus binary keep theirs too:
`nucleus licences` prints them ([Dependency licences](#dependency-licences)).
