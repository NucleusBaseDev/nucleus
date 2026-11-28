---
title: 'MCP tools for pages and issues'
type: 'feature'
created: '2026-11-28'
status: 'done'
baseline_commit: '5545cb96051c4471282f69edba26509e3c9b621e'
route: 'dispatch'
review_loop_iteration: 0
context:
  - '{project-root}/_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md'
  - '{project-root}/_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md'
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** Agents can connect to `/mcp` (story 10) but can only list organizations. SM-2 needs them to read and write the KB and issues through Nucleus, as Markdown, safely (CAP-15, CAP-16, FR-58..FR-63).

**Approach:** Add MCP tools that wrap the existing kb, issues and links commands and queries, plus the few domain pieces they need: folder purpose, the AI and Non-AI tags with the Non-AI guard, section reads (AD-31), Markdown in and out on the domain side (AD-8), and one atomic bulk issue create (AD-18).

## Boundaries & Constraints

**Always:**
- **Tools** (`<module>_<verb>`, each wrapping registered commands and queries, cursor-paginated with a byte budget where they list or read many):
  - KB: `kb_list_folder` (child folders with purpose and tag, pages with name, revision and tag), `kb_read_page` (canonical Markdown, `revision`, `contentRevision`, section index `[{id, level, text, path}]`), `kb_read_section` (heading block id or text path; only that section plus `contentRevision`), `kb_read_folder` (its pages' Markdown up to the budget, plus cursor), `kb_create_folder`, `kb_create_page` (Markdown), `kb_update_page` (whole-page Markdown plus `baseContentRevision`), `kb_rename_folder`, `kb_rename_page`, `kb_move_folder`, `kb_move_page`, `kb_set_folder_purpose`, `kb_set_ai_tag`, `kb_link_page` (inserts an inline page, section or issue reference into a page's content, AD-29).
  - Issues: `issue_list` (one project, with its statuses and types), `issue_get` (by `PREFIX-N`: Markdown description, counters, linked pages), `issue_create`, `issue_create_many` (up to 100, atomic, returns server keys in order, per-item details on refusal), `issue_set_title`, `issue_set_status`, `issue_update_description` (Markdown plus `baseContentRevision`).
  - Links: `issue_link_page`, `issue_unlink_page`.
- **Markdown** (AD-8, AD-9): the domain modules convert, never the adapter. Writes on existing content use `doc.Replace`, so unchanged blocks keep their ids. A written `PREFIX-N` or page path resolves to an id. Reads always return canonical Markdown.
- **Stale writes** (FR-60): a content write on an old `contentRevision` is `stale_revision`, with the latest `contentRevision` and its Markdown in details. Title, status, rename, move, purpose and tag writes are last-write-wins.
- **Validation** (FR-59): an unknown status or type is `validation` with the valid values.
- **Attribution and versions** (FR-63): every write goes through `Dispatch` as the token's agent actor, so it is labelled `User (Client)` and versioned by the story 9 hook.
- **Folder purpose** (FR-35): a short text on the folder (`kb.SetFolderPurpose`), settable by users and agents, returned by folder listings.
- **Tags** (FR-38, FR-62, AD-14):
  - A page or folder carries AI, Non-AI or no tag. The nearest tag up the folder chain wins.
  - `kb.SetAITag` is agent-only, and the only MCP tag tool. Users set the AI tag in the web UI with their own user-only command. Adding or removing Non-AI and removing AI are user-only commands, never offered over MCP.
  - The **Non-AI guard** runs in the pipeline (a `pipeline.Guard` backed by a kb interface). It refuses, with `non_ai`, every agent create, update, rename, move, purpose or tag write whose target, old or new parent chain, or any descendant has an effective Non-AI tag. Linking an issue to a Non-AI page is allowed.
  - Tools report each page's and folder's effective tag.
  - Anything under a Non-AI folder, at any depth, is refused to agents; an AI mark there only shows a badge (owner decision, 2026-11-28).
  - Home takes no tag, from users or agents (owner decision, 2026-11-28).
- **Bulk retry:** `issue_create_many` takes an optional `batchId` (UUIDv7); repeating the call with it creates nothing new (owner decision, 2026-11-28).
- **Limits:** Markdown input over 1 MiB is `too_large`. Nesting deeper than a fixed limit is `validation`. Both are checked before parsing.

- **Decisions (owner, 2026-11-28):**
  - **Tag and purpose UI in this story:** the KB tree's item menu gets "Mark AI", "Mark Non-AI" and "Remove tag" (user-only commands), and folders get "Set purpose…" (a small dialog). Tagged items show a badge, with a lock for Non-AI (FR-38). The AI-page banner comes later. Desktop and phone-touch.
  - **Bulk create without references:** `issue_create_many` items are independent; client ids only map results and errors to items.
  - **One story:** kept whole despite its size.

**Never:** No search, comments, sub-issues, issue→issue links, priority, assignee or label tools. No section edits (after v0, delivery plan). No trash, restore or permanent-delete tools, and no Skills or prompts (v0). No new HTTP endpoints, except what the tag and purpose UI needs.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----------|--------------|---------------------------|----------------|
| Read page | `kb_read_page` | canonical Markdown, counters, section index | unreadable or missing → `not_found` |
| Read section | heading `Design > API` | only that section's Markdown and `contentRevision` | ambiguous or missing → `validation` with candidates |
| Update page | Markdown, current base | new `contentRevision`; agent version labelled `User (Client)`; ids of unchanged blocks kept | old base → `stale_revision` with latest Markdown |
| Create page | Markdown with `[BLD-3]` and a page path | stored with `issueRef` and `pageLink` to the resolved ids | unknown key stays plain text; unknown page path stays an ordinary link |
| Folder listing | folder with purpose "ADRs" | children with purpose and effective tag | N/A |
| Bulk create | 100 items, one with an unknown status | nothing created | `validation`, details name the item index and the valid statuses |
| Bulk create OK | 3 items | 3 issues, keys in order, one command | 101 items → `too_large` |
| Non-AI guard | page in a Non-AI folder | agent update, rename, move or tag | `non_ai`; nothing written |
| Move across | agent moves a page into or out of a Non-AI folder | refused | `non_ai` |
| AI tag | agent `kb_set_ai_tag` on a page | effective tag AI | a user actor → `forbidden` |
| Link to Non-AI | `issue_link_page` to a Non-AI page | linked | N/A |
| Oversized | 2 MiB Markdown | refused before parsing | `too_large` |

</frozen-after-approval>

## Code Map

- `internal/adapter/mcp/` -- `mcp.go` (`New`, `Config`, `observe`, `toolResult`/`toolError`), `orglist.go` (tool shape, strict args, byte budget, opaque cursor: copy these patterns), `auth.go` (`tokenFrom`; actor is `org.TokenInfo.Actor(clientName(req))`). Config gains a `Dispatcher` (same interface as `adapter/http/api.go:31`), `KB`, `Links`. New `CommandID` per tool call (`uuid.NewV7`); client-generated entity ids for creates.
- `internal/archtest/arch_test.go` -- `mcp` imports only `pipeline` and domain modules: no `doc`, `access`. Markdown conversion therefore lives in kb and issues.
- `internal/kb/` -- commands `commands.go` (all Editor, `HistoryContent`; `UpdatePageContent` has `ContentBase()` and the stale details at :601-624), `reader.go` (`Tree`, `Page` only), `kb.go` (`Folder` lacks `Purpose`). `folder.purpose` column exists (`migrations/org/0002_org.sql:39`), unused. No tag storage anywhere. `kb/versions.go` registers only pages as versioned.
- `internal/issues/` -- `CreateIssue`, `SetStatus`, `SetTitle`, `UpdateDescription` (`commands.go`); `pickStatus`/`pickType`/`validStatuses` give FR-59 details; `CreateIssue` is idempotent by `issueId`; `derivedID` (:177) derives deterministic ids. Reader: `Projects`, `Issues`, `IssueByKey`. Issues are versioned (`issues/versions.go`).
- `internal/links/` -- `LinkIssuePage`/`UnlinkIssuePage` commands; `Reader.IssueLinks`, `Titles` (page paths `workspace / folders…` for the resolver).
- `internal/doc/` -- `FromMarkdown`, `ToMarkdown`, `Replace(old, md, Resolver)` with id-preserving LCS, `Resolver{ResolveIssue, ResolvePage}`. AD-31 sections are missing: add section index, extent (heading to next heading of same or higher level), resolve by id or text path (marks stripped, whitespace collapsed, case-insensitive), with golden tests.
- `internal/pipeline/` -- `Guard` (steps.go:78) and `Hooks.Guards`, called in Dispatch and in `Sub` (versions.go:199); `Sub` gives atomic multi-item writes with per-sub authorization; `CodeNonAI` exists, unused.
- `internal/store/sqlite/` -- new org migration `0007_*` for tags; kb store for purpose and tags.
- `cmd/nucleus/main.go` -- wire the Non-AI guard into `pipeline.Hooks` and the new readers and dispatcher into `mcpadapter.Config`.
- `internal/adapter/mcp/mcp_test.go` -- `newEnv`, SDK client helpers; extend.

## Tasks & Acceptance

**Execution:**
- [x] `internal/doc/sections.go` (+ tests) -- section index, extent, resolve by id or path; depth limit check.
- [x] `internal/store/sqlite/migrations/org/0007_tags.sql`, `internal/store/sqlite/kb.go` -- tag column on folder and page, purpose read and write, effective-tag query.
- [x] `internal/kb/` -- `Purpose` and tag on `Folder`/`PageMeta`; `SetFolderPurpose`, `SetAITag` (agent-only), user-only Non-AI and tag-removal commands; Non-AI guard; Markdown variants of create and update (`markdown` payload, converted in the handler with a resolver); stale details as Markdown; reader `Folder`, `PageMarkdown`, `Section`, `FolderPages`; `kb_link_page` insertion.
- [x] `internal/issues/` -- `CreateIssues` (≤100, `Sub` per item, deterministic ids from command id and index, per-item error details); Markdown description create and update; reader with Markdown description.
- [x] `internal/adapter/mcp/kb.go`, `issues.go`, `mcp.go`, `cmd/nucleus/main.go` -- the tools, schemas, wiring.
- [x] Tests -- every matrix row through the SDK client; agent versions labelled `User (Client)`; ids outside an edited region preserved; replay of a tool call with the same entity ids creates nothing new.
- [x] Web -- tree menu items, purpose dialog, badges, vitest, Playwright desktop and phone-touch.
- [x] `README.md` -- list the tools under "Connect an agent".

**Acceptance Criteria:**
- Given Claude Code connected with a token, when it is asked to write a spec page with headings and an issue reference and then create three issues from it, then the page and issues appear in the UI, attributed `User (claude-code)`, each with an agent version (manual check, recorded in Implementation Notes).
- Given an agent edit of one paragraph via `kb_update_page`, when the page is read back, then every other block keeps its id.

## Design Notes

- Tool results use `toolResult`/`toolError`, so errors are AD-18 structured content.
- `kb_link_page` takes `pageId`, `baseContentRevision`, a target (page, section or issue) and optional link text, and appends a paragraph holding the reference at the end of the page; it is a content write like any other.
- Effective tag is computed by walking the folder chain in the org file; the guard reads it inside the write transaction.

## Verification

**Commands:**
- `make lint && make test` -- expected: clean
- `make build && make e2e` -- expected: all specs pass on desktop and phone-touch

**Manual checks:**
- Claude Code with a temporary MCP config (owner's settings untouched) runs the acceptance scenario against a throwaway data dir.

## Implementation Notes

Built 2026-11-28.

**Interpretations** (the spec was silent or pulled two ways; confirm in review):

- **"Mark AI" by a user.** The owner decision puts it in the tree menu, but AD-14, PRD FR-38 and the glossary say only agents set the AI tag. The decision was followed with a separate user-only command, `kb.SetUserAITag`; `kb.SetAITag` stays agent-only. The spine and PRD need aligning.
- **Tag commands.** `kb.SetUserAITag` and `kb.SetNonAITag` (Editor) tag only an untagged item; replacing a tag is `conflict` `tagged`, so only `kb.RemoveTag` (Admin, user-only) removes one. The menu offers "Mark AI" and "Mark Non-AI" on an item without its own tag, else "Remove tag".
- **Non-AI guard** (`kb.NonAIGuard`). Refused when the item or any folder above it, the destination folder or any folder above it, or anything inside the item is tagged Non-AI. An AI mark below a Non-AI folder lifts nothing, at any depth: it changes only the reported (nearest-wins) tag. It judges by command target, so agent `history.*` commands on such pages are refused too.
- **Badges** show the effective tag; an inherited one is fainter and described "(from a folder above)".
- **References.** An unescaped `[PREFIX-N]` that resolves becomes an issue reference (a bare `PREFIX-N` stays text, as in story 3). Page paths use `nucleus://page/<path>`, from Home or starting with a workspace name. `kb` and `issues` may not import `links`, so resolution is a port on each, sharing one store query (`store/sqlite/refs.go`), not `links.Titles`.
- **Explicit issue-page links stay unversioned** (`HistoryNone`, story 8): they change neither a tree nor an attribute. Folder writes are unversioned too (folders have no versions).
- **Bulk create** takes one `projectId` per call. Every item is tried, so a refusal lists all refused items.
- **Stale Markdown writes** are strict: even Markdown equal to the current content is `stale_revision` on an old base.
- **Limits.** Nesting is capped at 64 for quotes, lists, toggles and directives; open `[` or `(` in one block at 256. The `/mcp` body cap rose from 1 MiB to 8 MiB so oversized Markdown answers `too_large`.
- Two quadratic paths found while measuring limits were fixed: inline text merging (`doc/markdown_in.go`) and the LCS suffix in `doc/replace.go`.

**Known gaps:**

- Adversarial Markdown under both limits (about 1 MiB of unmatched emphasis, `[a](<) ` repeated, or many flanking repairs) still takes over 25 s, inside the org's write transaction. Ordinary 1 MiB documents convert in about 1 s.
- A bulk call whose JSON passes 8 MiB gets a transport 413, not an AD-18 error.
- Dropped content (raw HTML, unsafe links) is still not reported to the agent (deferred from story 3).

**Verification:** `make lint`, `make test`, `make build` and `make e2e` (174 passed, 14 desktop-only skips) pass; `FuzzFixedPoint` and `FuzzTreeRoundTrip` ran 90 s each.

**Manual acceptance check:** passed with Claude Code 2.1.332 (headless, temporary `--mcp-config` with `--strict-mcp-config`, no built-in tools, throwaway data dir). It created the folder with purpose "ADRs", the spec page with headings and a `BLD-1` reference, three issues in one `issue_create_many` call (BLD-2..4) each linking the page, linked BLD-2, read the API section and edited one paragraph, with no tool errors. In the UI the page and issues show with chips and agent versions labelled `root (claude-code)` (the throwaway instance's user is root).

**After the review fixes (2026-11-28):** `make lint`, `make test`, `make build` and `make e2e` (176 passed, 14 skipped) pass, and both fuzz targets ran 60 s. The manual Claude Code check above predates the fixes; the served tools and the Non-AI refusal are now covered by `web/e2e/tokens.spec.ts`.

## Spec Change Log

- **2026-11-28, owner decisions before review** (frozen block renegotiated by the owner):
  - "Mark AI" stays: users set the AI tag in the web UI. PRD, `requirements.md`, `glossary.md`, `SPEC.md` and the architecture spine (AD-4, AD-14) now say so. The conflict came from the planning question, which offered "Mark AI" against FR-38 as then written.
  - An unknown page path stays an ordinary link (matrix row "Create page" reworded). Known-bad state avoided: dropping a written link's address.
- **2026-11-28, owner decisions during review** (frozen block renegotiated by the owner; fixed as patches in place, with the owner's agreement, instead of a loopback):
  - Non-AI anywhere up the folder chain blocks agents (findings BH1, BH2). Known-bad state avoided: an AI mark reopening Non-AI content.
  - `issue_create_many` takes an optional `batchId` (BH6, EC5). Known-bad state avoided: a retried batch duplicating issues.
  - Home takes no tag (BH3). Known-bad state avoided: a tag nobody can see or remove.

## Review Triage Log

| # | Finding | Verdict | Route | Evidence |
|---|---|---|---|---|
| BH1 | Editor can lift Non-AI protection by marking AI below it | high | patch | Confirmed: the guard looks only at the immediate folder. Same defect as BH2; owner chose that Non-AI above always blocks. |
| BH2 | Guard does not check the whole parent chain | high | patch | Confirmed in `NonAIGuard.Check`; the frozen intent names the old or new parent chain. |
| BH3 | Tag or purpose on Home cannot be seen or removed | medium | patch | Confirmed: Home is not a tree row. Owner: Home takes no tag; hidden purpose is deferred. |
| BH4 | Tag menu ignores roles | low | reject | v0 is root only; role-aware UI is already deferred work. Fix adds role checks. |
| BH5 | Tag rollback across command names can show an unheld tag | low | reject | Needs two queued tag changes both refused; fix adds cross-command matching. |
| BH6 | issue_create_many cannot be retried safely | medium | patch | Confirmed: a fresh command id per call. Owner: add an optional batchId. |
| BH7 | Folder cursor skips or repeats after a rename between pages | low | reject | Needs a rename of the last item mid-walk; fix changes the cursor and queries. |
| BH8 | Reference lookups unbounded in the write transaction | low | reject | Needs a body made of thousands of keys; fix adds a cache and cap. |
| BH9 | Size limit is per item; README says per write | low | patch | Confirmed in README; the limit itself matches the intent. |
| BH10 | Some stored pages exceed the write limits | low | reject | Needs over 1 MiB of text or 64 levels in the editor; the limits are the stated intent. |
| BH11 | Markdown pre-check refuses some valid text with a depth message | low | reject | Needs over 256 unmatched brackets in one block; fix adds block resets and messages. |
| BH12 | Literal id targets skip existence and access checks | low | reject | Converter behaviour from story 3; unresolved references render nothing and reads stay access-filtered. |
| BH13 | kb_read_folder renders more than it returns | low | reject | Confirmed; bounded by 20 pages. Fix restructures the reader. |
| BH14 | kb_read_section and issue_unlink_page omit the tag | low | reject | Writes are refused by the server regardless; kb_read_page reports it. Fix adds result fields. |
| BH15 | SPEC.md CAP-9 intent line still agents-only | low | patch | Confirmed. Its note about the story file is rejected: it edits this build's spec. |
| BH16 | Purpose length counted differently in the browser | low | patch | Confirmed: no NFC before counting; direct correction. |
| VG1 | Guard wiring in main is unverified | medium | patch | Pre-verified: removing the Guards line passes all tests. |
| VG2 | Tool dependency wiring in main is unverified | medium | patch | Pre-verified: removing three config fields passes all tests. |
| VG3 | Nested Non-AI folder branch untested | medium | patch | Pre-verified: disabling the branch passes all tests. |
| VG4 | Menu of an inheriting item untested | low | reject | Pre-verified; needs new browser steps. |
| VG5 | issue_get linked-page tags unasserted | low | reject | Pre-verified; needs new setup and assertions. |
| VG6 | Cursor whose item left the folder untested | low | reject | Pre-verified; needs a new pagination case. |
| VG7 | `][KEY]` stays text untested | low | reject | Pre-verified; needs new corpus cases and golden output. |
| VG8 | Destructive annotations unasserted | low | reject | Pre-verified; client hint only. |
| VG9 | Two input refusals untested | low | reject | Pre-verified; needs new cases. |
| VG10 | Linked-page truncation untested | low | reject | Pre-verified; filed as defer but low. |
| VG11 | Tag rollback across command names (other finding) | low | reject | As BH5. |
| EC1 | Fence inside a list item hides deep nesting from the pre-check | medium | patch | Reproduced: 1.8 KB accepted, tree 1804 deep. |
| EC2 | Indented or commented fence disables the bracket limit | medium | patch | Reproduced: 80 KB inside the pre-check took 2.3 s; grows quadratically in the write transaction. |
| EC3 | Converter limits only toggles and directives | medium | patch | Confirmed: quotes and lists recurse without a depth check. |
| EC4 | Brackets accumulate across list items and table rows | low | reject | As BH11. |
| EC5 | Retried issue_create_many duplicates issues | medium | patch | As BH6. |
| EC6 | Cursorless call can fail when a child moves between batches | low | reject | Needs a concurrent move within one call; fix adds restart logic. |
| EC7 | read_folder cursor accepted by list_folder | low | reject | Needs a cursor passed to the wrong tool; fix adds a cursor field. |
| EC8 | RemoveTag removes a tag changed since it was seen | low | reject | The intent makes tag writes last-write-wins. |
| EC9 | Refused tag command leaves the tree stale | medium | patch | Confirmed: no refetch, so after an agent tags an item the user is told to remove a tag that is not shown. |
| EC10 | Queued tag changes both refused show a wrong tag | low | reject | As BH5. |
| EC11 | Purpose accepts U+2028 | low | reject | Unlikely input; fix adds a check. |
| EC12 | Claim: depth limit check is incomplete | medium | patch | Same defect as EC1 and EC3. |
