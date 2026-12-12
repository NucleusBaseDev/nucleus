---
name: nucleus-fix
description: Work a batch of Nucleus issues (BEN, FEN, AIO) from selection to shipped - select, normalise, claim, clarify by size, build (bmad-build for features and larger changes), run dev check, dev ship, and update statuses and Outcome. Use when the owner names issue keys or a filter to fix, or asks what to work on next.
---

# Nucleus fix

Runs the same way on Claude Code and Codex (Cursor later). Nucleus MCP tools
by bare name; scripted steps through `scripts/dev.sh` (Windows:
`scripts\dev.ps1`). Process: KB pages "03 Fix workflow", "04 Agent
interaction", "05 Test gates" and "06 Ship and deploy".

## 0. Who am I

`scripts/dev.sh whoami --agent <claude|codex>` gives your **attribution**
(`Claude:<machine>`) and **claimant** (`Claude Code on <machine>, <branch>`).

## 1. Select

- The owner named keys or a filter: work only those.
- Otherwise `issue_list` the Todo issues and propose a batch: highest
  priority first, then oldest; group issues in the same area. Wait for the
  owner to confirm.
- Skip issues another agent has claimed (a `Claimed by` line in Agent notes).

## 2. Normalise

Rewrite every issue in the batch to the standard with `nucleus-issue` (in
place, no confirmation needed for a rewrite). Set a priority if none is set.

## 3. Clarify, scaled to size

| Issue | Do |
| --- | --- |
| Small, clear bug or task, including one that needs doc changes | No questions: build |
| Feature, UI, data or schema change, security, several modules, or unclear | Numbered questions first, all at once, each with options and a **recommended** answer and why; wait |
| The owner answered this before | Use the recorded answer; don't ask again |

Record the answers in each issue's Agent notes.

## 4. Claim

1. `issue_set_status` → **In progress** for each issue.
2. Add to Agent notes: `Claimed by <claimant>, <UTC time>`.
3. List the other In progress issues' claim lines into a file, one
   `KEY claimant` per line, and run
   `scripts/dev.sh parallel --me "<claimant>" --claims <file>`.
   - `parallel: no` → solo mode: work on `main`.
   - `note: merged branch` or `note: stale branch` lines don't count; tell
     the owner they can delete those branches.
   - `parallel: yes` → parallel mode: create a branch (`<key>-<short-name>`,
     in its own worktree if another agent shares this checkout) and ship with
     `--pr`.

## 5. Build

Route by size (names from `.agents/bmad-map.md`):

| Change | Build with |
| --- | --- |
| Small bug, chore or doc fix | Directly. Every bug fix gets a regression test that fails without it. |
| Feature or larger change (UI, schema or data, several modules) | The **build** skill (`bmad-build`), with the Nucleus issue as the intent: its acceptance criteria seed the spec, and the questions already answered in step 3 are passed in so the owner isn't asked twice. Add **ux** for new screens or interactions. |
| A bug showing the documented design is wrong | **Stop and ask the owner.** With agreement, treat it as a larger change (`bmad-build`), or run **correct course** first if planning documents need reworking. |

Always:

- Update docs in the same batch: README, tool descriptions,
  `DESIGN.md` and `EXPERIENCE.md` for UI, the architecture doc for structure,
  and KB process pages through `nucleus-kb`.
- UI work keeps the `DESIGN.md` tokens and gets a design pass on placement
  before shipping: `scripts/dev.sh check --only build`, then
  `scripts/dev.sh shots` (options `--screens`, `--themes`, `--viewports`)
  prints screenshot paths. Screens: `home`, `list`, `issue`, `page`,
  `activity`, `activity-panel`, and the settings screens `users`, `members`,
  `password`, `tokens`, `accessibility`, `settings`, `project-settings`, `trash`, `search`, `palette`, `shortcuts` (`users` and `members` also as a
  non-root admin, suffixed `-admin`). View only the ones the change affects.
  Never write a temporary spec for screenshots.
- Make every change in the batch before running the full gates.
- Something outside the batch: file it with `nucleus-issue` (Backlog). Don't
  fix it silently.

## 6. Check

1. `issue_set_status` → **Review**.
2. `scripts/dev.sh check`. It prints one line per gate with counts, and for
   a failing gate only its failures. Don't read the gate logs whole:
   - `scripts/dev.sh log <gate>` lists the failures; `--failure N` prints
     one in full.
   - Rerun just what failed with `scripts/dev.sh e2e --failed`, or one test
     with `scripts/dev.sh e2e web/e2e/<spec>:<line> --project <p> --repeat 5`.
   - Fix and rerun until every gate passes.
   - `WARN … flaky (passed on retry)` doesn't fail the check: file a bug
     for each flaky test with `nucleus-issue`, or update its existing issue,
     and mention it in Outcome. The WARN line (and `dev log e2e`) gives the
     `evidence:` folder kept outside the checkout: quote the error from its
     `error.txt` in the issue and give the folder's path, so the trace and
     screenshots can be read later. Kept 14 days.
3. Review your own diff once for correctness before shipping; for a larger
   change that skipped `bmad-build`, use the **code review** skill.

## 7. Ship

1. One commit for the batch:

   ```
   KEY-1, KEY-2: short summary

   What changed and why, in a few lines.

   <attribution>
   ```

   The attribution line (`Claude:<machine>`) replaces `Co-Authored-By`.
   Never write it with `@`.
2. `scripts/dev.sh ship` (solo) or
   `scripts/dev.sh ship --pr --footer "<attribution>"` (parallel).
   - Exit 3 on a rebase conflict: nothing was changed. Ask the owner.
   - Exit 1: a gate failed after the rebase; fix and ship again.
3. `scripts/dev.sh ci --wait` reports the CI run for the pushed commit. A
   job cancelled far beyond its usual time is a stuck runner:
   `scripts/dev.sh ci --rerun-failed --wait`. A real failure: fix it in a
   follow-up commit, as part of this batch.
4. Parallel mode only: once CI is green, ask the owner to approve the
   merge. With approval, `scripts/dev.sh merge <n>`: it refuses unless CI is
   green, rebase-merges as the repo's GitHub account, and lists the open
   pull requests that touch the same files (`rebase next:`). Merge pull
   requests one at a time; after each, pull main, test the combined code,
   and rebase each listed one (`dev ship --pr` again). Leave the issues
   in **Review** until their pull request is merged.

## 8. Close

For each issue:

1. Tick the acceptance criteria that are met (`issue_update_description`).
2. Remove the claim line. Write `## Outcome`: the commit or PR, the counts
   from `dev check`, the CI result, flaky tests and anything skipped and
   why, and "Not deployed".
3. `issue_set_status` → **Done** (in parallel mode, after the merge).
4. Lasting decisions: `nucleus-kb` (ADR). Process changes: update the KB
   pages.

## 9. Report

A short summary: each issue and its status, the commit or PR, the exact test
results, anything filed, and anything the owner needs to do. Don't deploy:
that's `nucleus-deploy`, on request only.
