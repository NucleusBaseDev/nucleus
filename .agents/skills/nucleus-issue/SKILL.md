---
name: nucleus-issue
description: File a new Nucleus issue, or rewrite an existing rough one, to the Nucleus issue standard (title, type, priority, sections, status). Use when the owner asks to create, file, normalise or clean up an issue in BEN, FEN or AIO, or when nucleus-fix needs a batch normalised (nucleus-run only files new issues).
---

# Nucleus issue

Runs the same way on Claude Code and Codex (Cursor later). Use the Nucleus
MCP tools by their bare names (`org_list`, `issue_list`, `issue_get`,
`issue_create`, `issue_update_description`, `issue_update_section`,
`issue_check_criterion`, `issue_comment_add`, `issue_set_title`,
`issue_set_type`, `issue_set_priority`, `issue_set_status`); the namespace
differs per client. If they aren't available, say what's missing and stop.
Never ask for a token in chat.

Standard: KB page "AI Orchestration / 02 Issue standard".

## 1. Find the place

1. `org_list` (follow `nextCursor`) for the organization and projects.
   BEN is backend, FEN is frontend, AIO is the agent process. If the owner
   named a project, use it; if two could fit, ask.
2. `issue_list` on the project for its types and statuses, and to look for
   duplicates (`issue_get` the likely ones). A likely duplicate: ask before
   filing.
   When the owner says something is wrong with a change that is still in
   **To check**, don't file a new issue: move that one to Todo and add their
   words with `issue_comment_add`. Your own finding about it is a new issue.
3. Read what the issue is about: the relevant code, docs and KB pages.
   Separate facts from proposals. Never invent repro steps, evidence or
   results; write *Unknown* and ask.

## 2. Write it

- **Title**: imperative verb first (Fix, Add, Show, Keep, Stop), at most 50
  characters, the outcome not the code, no prefixes or keys.
- **Type**: Bug (existing behaviour is wrong), Feature (new user-visible
  capability), Task (verification, docs, refactors, process, chores).
- **Priority**, if not set (never lower one the owner chose): Urgent
  (production broken, data at risk, security), High (a main workflow blocked
  or wrong), Medium (a noticeable problem with a workaround, or a planned
  feature), Low (polish).
- **Body**, the sections that apply, in this order:
  1. `## Problem` (bug) or `## Goal` (task), in user terms.
  2. `## Expected behaviour`
  3. `## Acceptance criteria`: unchecked `- [ ]` items, each testable.
  4. `## Out of scope`: link follow-ups by key, as `[KEY]`.
  5. `## Agent notes`: assumptions, `Depends on [KEY]`, BMAD
     skills used.
  6. `## Outcome`: only when the issue reaches To check or Done. In To check
     it holds **How to check** (`nucleus-fix`, step 8).
- **Flaky tests**: a bug for a flaky test gets the `flaky` label
  (`issue_change_labels`; BEN or FEN). When the test fails again, add a line
  to the existing issue's Agent notes instead of filing another:
  `Seen <YYYY-MM-DD> in <keys or commit>, <gate>`. `nucleus-fix` ranks open
  flaky issues by these lines. When `.flaky-quarantine.txt` lists the test, an
  acceptance criterion says that the fix removes its line.
- Link pages as `[text](nucleus://page/<page id>)`; keep the owner's links.

## 3. Create or rewrite

- **New issue**: show the owner the title, type, priority, status and body,
  and the project. Create it only after they confirm, unless the owner asked
  you (or `nucleus-fix`) to file out-of-batch findings: those go straight to
  Backlog. So do process corrections: when the owner corrects how an agent
  works, or an agent finds a repeated, redundant or missing step, file an AIO
  issue without asking, quote the correction in the body and name the skill
  or role it affects. Pass a fresh UUIDv7 `issueId` so a retry creates nothing new.
  Default status: Backlog for findings, Todo when the owner wants it worked.
- **Rough existing issue**: rewrite it in place. Don't keep the original
  wording; Nucleus history has it. Use `issue_set_title`, `issue_set_type`,
  `issue_set_priority` and `issue_update_description` (send the
  `contentRevision` you read). Use the last only for this full rewrite: a
  partial change (a section, a ticked criterion) is `issue_update_section`
  or `issue_check_criterion`. Don't change its status unless asked, and never
  move one from To check to Done: only the owner does.

## 4. Report

The key, title, type, priority, status and project. On failure, say so and
keep the draft; never claim success.
