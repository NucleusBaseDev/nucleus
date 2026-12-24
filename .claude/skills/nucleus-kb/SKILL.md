---
name: nucleus-kb
description: Write Nucleus knowledge-base records (ADRs, process pages, release notes) and keep folder index pages, footers and issue backlinks up to date. Use when a lasting decision is made, a process page changes, or nucleus-fix, nucleus-deploy or nucleus-run reaches its record step.
---

# Nucleus KB records

Runs the same way on Claude Code and Codex (Cursor later). Use the Nucleus
MCP tools by their bare names (`kb_list_folder`, `kb_read_page`,
`kb_create_page`, `kb_update_page`, `kb_create_folder`,
`kb_set_folder_purpose`, `issue_link_page`).

Rules: KB page "AI Orchestration / 08 Knowledge base rules". Index
rows, footers and backlinks when there are several can go to the
`nucleus-recorder` subagent with the facts in its brief. Write ADRs,
process pages, release notes and issue Outcomes in this session.
After a write that returned no warning, don't read the page back. The process
pages live in the **AI Orchestration** folder; Decisions and Release notes
are its subfolders; the dev tool has its own folder, **Dev tool**.

## What to record

| Record | Where | When |
| --- | --- | --- |
| Process change | AI Orchestration pages | In the same batch as the repo change |
| Decision (ADR) | Decisions | A choice that outlives the issue: architecture, process, conventions |
| Release notes | Release notes | After every production deploy (`nucleus-deploy`) |

Runbooks (deploy, backup, restore) stay in the repo README.

## Steps

1. Read before writing: `kb_read_page` gives the `contentRevision` to send
   with `kb_update_page`. On `stale_revision`, redo your change on the
   returned content.
2. Never edit a page tagged `non_ai`.
3. **ADR**: name `ADR-NNN <decision as a short statement>`, the next number
   in the ADR index, never renumbered. Content: `**Status:** Accepted,
   YYYY-MM-DD · **Issues:** [KEY]`, then `## Context`, `## Decision`,
   `## Consequences`, then the footer. A replaced ADR gets "Superseded by
   ADR-NNN"; never delete it.
4. **Index**: add every new page to its folder's index page (ADR index,
   Release notes index, Dev tool index, 00 Index for folders).
5. **Footer**: every page ends with `---` and links to its index and related
   pages, so every page has a backlink.
6. **Links**: write page links with the page id
   (`nucleus://page/<id>`). A path link to a page that doesn't exist yet
   stays unresolved: create pages first, then update links that point to
   pages created later.
7. **Issues**: For ADRs and process pages, use `issue_link_page` for related issues
   and mention the page in their References. Release notes link issues
   through their `[KEY]` mentions.
8. Don't put hosts, users, keys or personal details in pages.
9. **Step-by-step pages**: when a batch changes a `nucleus-*` skill or a role
   in `.agents/agents/`, update that skill's step-by-step page under Dev tool
   in the same batch. Run `dev skill-page nucleus-<skill>` and pass its full
   stdout directly into the page Markdown as the replacement HTML block: a
   line `:::html`, the HTML as it is, then a line `:::` (both with more colons
   when a line of the HTML starts with `:::`). Keep both lines: a block that
   isn't closed is refused.
   Update the Links table and remove interim "Changes from" sections once
   incorporated. A role change updates every page that names the role.
   Regenerate nucleus-run whenever nucleus-fix changes, as it embeds that flow.
10. The step-by-step pages are documentation for people. Don't read them while
    working; when you need one, read only its Links section
    (`kb_read_section`). Read the whole page only to update it.
