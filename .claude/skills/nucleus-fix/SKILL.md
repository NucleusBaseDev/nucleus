---
name: nucleus-fix
description: Work a batch of Nucleus issues (BEN, FEN, AIO) from selection to shipped - select, normalise, claim, clarify by size, build (the nucleus-builder subagent for features and larger changes), run dev check, review, and record through right-sized subagent roles, dev ship, and update statuses and Outcome. Use when the owner names issue keys or a filter to fix, or asks what to work on next.
---

# Nucleus fix

Runs the same way on Claude Code and Codex (Cursor later). Nucleus MCP tools
by bare name; scripted steps through `scripts/dev.sh` (Windows:
`scripts\dev.ps1`). Process: KB pages "03 Fix workflow", "04 Agent
interaction", "05 Test gates" and "06 Ship and deploy".

## Roles

Heavy steps go to subagent roles, each on a model sized for it (KB "09
Model and effort guide", ADR-011); the rest stays in this session. Roles are
defined in `.agents/agents/` and synced by `dev sync-skills`. Claude Code:
the Agent tool with that role as the agent type. Codex: ask it to spawn the
role by name.

| Step | Role |
| --- | --- |
| Wide code or KB search (step 3 or 5) | `nucleus-scout` |
| Build a feature or larger change (step 5) | `nucleus-builder` |
| A gate or CI failure (steps 6 and 7) | `nucleus-triage` (Sonnet) |
| A real failure that persists after triage's fix (step 6) | `nucleus-triage-deep` (Opus) |
| Review before the full gates (step 6) | `nucleus-reviewer`, one per area for a large batch |
| KB index rows and footers when there are several (`nucleus-kb`) | `nucleus-recorder` |

- A subagent starts without this conversation: its brief must hold
  everything it needs (issue keys, acceptance criteria, the owner's answers,
  file paths, the failure summary). It returns a short summary; act on that,
  don't reread what it read.
- Small steps stay here: delegating a two-file read costs more than it
  saves. Gates (`dev check`, `dev ship`, `dev ci`) always run here.
- Start no background agent (a review, a fork, a builder) while `dev check`
  or `dev ship` runs: the e2e timeouts assume an idle machine, and the load
  turns into failures that aren't real (AIO-16). Start roles before the
  gates or after them. `dev parallel` lists the gate runs in progress on
  this machine; never probe with `ps` or `lsof`.
- While a role runs, only wait for it (`AGENTS.md`, "Wait, don't watch"):
  don't read code, docs or diffs alongside it. Whatever this session reads,
  every later step rereads.
- Act on what a role returns. The gates and `nucleus-reviewer` check the
  code, so don't read a builder's code or diff again; read only what a gate
  failure or a review finding names. Records and screenshots are still
  checked where a step says so.

## 0. Who am I

`scripts/dev.sh whoami --agent <claude|codex>` gives your **attribution**
(`Claude:<machine>`), your **agent** name (`Claude Code on <machine>`), your
**place** (the branch) and both together as your **claimant** text
(`Claude Code on <machine>, <branch>`).

Before editing in the batch checkout, run
`git status --short --untracked-files=all`. Record each pre-existing edit,
including staged and untracked files and both sides of a rename. Leave them
alone. If the batch needs the same file, use a separate worktree or resolve
ownership with the owner before editing.

## 1. Select

- **Sent back first**: before anything else, `issue_list` the Todo issues of
  BEN and FEN, and `issue_read_section` the `Outcome` of each. One that has
  an Outcome was shipped and sent back by the owner: follow `issue_timeline`
  to its last page (`nextCursor`), read their latest comment, and fix it
  before new work. An error that the section is missing means it wasn't sent
  back.
- The owner named keys or a filter: work only those, after the ones sent back.
- Otherwise `issue_list` the Todo issues and propose a batch: highest
  priority first, then oldest; group issues in the same area. Wait for the
  owner to confirm.
- Either way, `issue_list` the open issues labelled `flaky` in BEN and FEN
  and recommend up to three for the batch, ranked by how many `Seen` lines
  their Agent notes hold (read them with `issue_read_section`), then by the latest date. Give each with its reason
  (`seen 4 times, last 2026-12-10`). Don't add one without the owner's yes.
- Skip issues whose `claim` is someone else's (its `holder` isn't your agent
  name), and tell the owner who holds them and since when. Read it from
  `issue_list`, or from `issue_get` when opening a named issue. A claim with `quiet` true (its holder hasn't written to the issue for
  12 hours) is still a claim: ask the owner before taking it over.

## 2. Normalise

Rewrite every issue in the batch to the standard with `nucleus-issue` (in
place, no confirmation needed for a rewrite). Set a priority if none is set.

## 3. Clarify, scaled to size

| Issue | Do |
| --- | --- |
| Small, clear bug or task, including one that needs doc changes | No questions: build |
| Feature, UI, data or schema change, security, several modules, or unclear | Numbered questions first, all at once, each with options and a **recommended** answer and why; wait |
| The owner answered this before | Use the recorded answer; don't ask again |

Record the answers in each issue's Agent notes with `issue_update_section`
(section `Agent notes`; it adds the section when it is missing).

## 4. Claim

1. `issue_claim` each issue with your place, and check that the `holder` it
   returns is your agent name. If it isn't, the client doesn't send the
   `Nucleus-Agent` header (README, "Name each agent"): `issue_release` it
   without `agent`, claim it again with your agent name as `agent`, pass that in
   every claim and release from then on, and tell the owner.
   - Refused, someone else holds it: skip the issue and tell the owner who
     holds it and since when.
   - Refused, with your own agent name: an earlier session of yours, or another
     one that still runs, holds it in the place it names. If that isn't this
     session, ask the owner before you `issue_release` it and claim it here.
   - Only when someone else's claim is quiet **and** the owner agrees, claim the
     issue with `takeOver` true.
2. `issue_set_status` → **In progress** for each issue you claimed.
3. Use `issue_list` in BEN, FEN and AIO with `claimed` `any`. Follow
   `nextCursor` when present. For each issue outside the batch, write
   `KEY holder, place` from its `claim` into the claims file. Run
   `scripts/dev.sh parallel --me "<claimant>" --claims <file>`.
   - `parallel: no` → solo mode: work on `main`.
   - `note: merged branch` or `note: stale branch` lines don't count; tell
     the owner they can delete those branches.
   - `parallel: yes` → parallel mode:
     `scripts/dev.sh worktree new <key>-<short-name> --agent <claude|codex>`
     makes `../nucleus-<key>-<short-name>` on a new branch from
     `origin/main` and prints its place and claimant; work, check and ship
     there with `--pr`. A claim stays in the place it was made, so
     `issue_release` each issue and `issue_claim` it with the new place.
     Never make worktrees or branches with raw git, and never push to `main`
     with raw git.
     `dev worktree list` shows each worktree's state and pull request.

## 5. Build

Route by size (names from `.agents/bmad-map.md`):

| Change | Build with |
| --- | --- |
| Small bug, chore or doc fix | Directly. Every bug fix gets a regression test that fails without it. |
| Feature or change in **one area**: one module in the architecture diagram, no schema or data change | `nucleus-builder` directly from the issue: its goal, acceptance criteria and the owner's answers in the brief. No BMAD skill, no plan file, no second agent. Say "direct" in the brief. |
| **Large or multi-module** feature: more than one module in the architecture diagram, or a schema or data change | `nucleus-builder` with **build auto** (`bmad-build-auto`), after step 3's answers. Say "large" in the brief. |
| New screens or interactions | Run **ux** here first, then build as above |
| A change to the module diagram, or planning documents out of date | **architecture** or **correct course** first, then build as above |
| A bug showing the documented design is wrong | **Stop and ask the owner.** With agreement, route it as a larger change, or run **correct course** first if planning documents need reworking. |

If a direct build turns out to touch a second module or need a schema
change, the builder stops and reports; brief it again as "large". If it stops
on something only the owner can decide, ask the owner, then brief it again.

Before writing code here, load the standard for each kind of code the change
touches; `nucleus-builder` loads its own:

| The change touches | Load |
| --- | --- |
| Go in `cmd/`, `internal/` or `tools/` | `nucleus-go` |
| SQL, a migration, `internal/store/sqlite` | `nucleus-db` and `nucleus-go` |
| Code or styles in `web/src` | `nucleus-web` |
| Any test, so every bug fix | `nucleus-test` |

Load each once per session, and none for a change to docs or skills only.

Give each `nucleus-builder` run one issue, or two closely related ones (a
backend issue and its UI, say), and start a new builder for the next: a
builder's cost grows with its context, which grows with the size of its brief's
work. Run builders one after another, never in parallel: they share the
checkout.

Always:

- Update docs in the same batch: README, tool descriptions,
  `DESIGN.md` and `EXPERIENCE.md` for UI, the architecture doc for structure,
  and KB process pages through `nucleus-kb`.
- UI work keeps the `DESIGN.md` tokens and gets a design pass on placement
  before shipping. Run `scripts/dev.sh shots --screens <names>` for the
  screens the batch changes. It builds the app when needed and prints the
  screenshot paths. Review desktop light by default. Add `--themes light,dark`
  for colour or theme changes and `--viewports desktop,tablet,phone` for layout,
  tablet or phone behaviour changes. Run `dev shots` to see the available screen names.
  When a screen fails, the others are still taken; `dev log shots` prints
  the failures.
  Never write a temporary spec for screenshots.
- Make every change in the batch before the review and the full gates.
- Something outside the batch: file it with `nucleus-issue` (Backlog). Don't
  fix it silently.
- The owner corrects how you work, or you find a repeated, redundant or
  missing step in the process: file an AIO Backlog issue with `nucleus-issue`
  (no confirmation) and say so. Memory is not a substitute.

## 6. Review and check

1. `issue_set_status` → **Review**.
2. **Review first**, before the full gates, so the gates run once and cover
   the review's fixes. Run `git add -N .` first so new files show in the
   diff, then count the batch diff's changed lines
   (`git diff HEAD --numstat`), leaving out lock files, generated files and
   snapshots; those stay out of every reviewer's diff too.
   - **800 lines or fewer**: brief one `nucleus-reviewer` with the issue keys
     and acceptance criteria.
   - **Over 800 lines**: group the issues by area (issues that change the
     same files in one group; a file changed by more than one group goes to
     the group that changes it most; a tie goes to the first group) and start one `nucleus-reviewer` per
     group, in parallel. Each brief holds that group's issue keys,
     acceptance criteria and file paths; the reviewer reads only those paths
     (`git diff -- <paths>`). No one reviewer sees how two groups interact:
     accepted.
   - Merge the findings into one list, then fix them. Make small fixes
     here: a new builder reads everything again. Brief `nucleus-builder` only
     for a finding that is a larger change by step 5's table. Where a finding
     doesn't apply, say why in Agent notes. Don't review again after the
     fixes, unless one was a larger change.
3. On a branch that predates fixes on `main` (a gate fails on something
   `main` already fixed, or `origin/main` has moved since the branch began),
   first `scripts/dev.sh update`: it fetches and rebases on `origin/main`
   without pushing. It needs a clean tree: `git stash -u` the uncommitted
   batch first and `git stash pop` after (a pop conflict: ask the owner).
   Exit 3 lists conflicting files with the rebase aborted: ask the owner.
   Then `scripts/dev.sh check`, once. Its first line says which gates run and
   why (docs only: the sync check; the dev tool only: Go lint and tests; a
   change inside one area: every gate, with only that area's browser specs;
   anything else, `origin/main` without green CI, or a branch behind it: every
   gate in full) and which are reused because they already passed on this
   code. Don't add `--all` or `--only` unless the owner asks: both run gates
   that already passed. A pass prints one line
   (`check: ok (gates: …)`). A failing gate prints its list of failures and the
   first failure in full, so most fixes need no further call. Don't read the
   gate logs whole:
   - `scripts/dev.sh log <gate>` is needed only beyond the first failure: it
     lists them, and `--failure N` prints one in full.
   - Rerun just what failed with `scripts/dev.sh e2e --failed`, or one test
     with `scripts/dev.sh e2e web/e2e/<spec>:<line> --project <p> --repeat 5`.
     Both build the app first when its code changed since the last build, so
     to verify a product fix, edit the code and run the repeats: no separate
     build step. Don't call `npx playwright` yourself: it tests whatever
     binary is there.
   - A failure whose cause isn't obvious from that output: brief
     `nucleus-triage` (Sonnet) with the failure summary, the issues and what
     changed; apply its fix plan here.
   - **Escalate** to `nucleus-triage-deep` (Opus) only when the failure is
     real (not a timeout, a flaky test, or a CI or infrastructure problem)
     and the gate still fails after the fix plan from `nucleus-triage` was
     applied. Put triage's findings in the brief. Timeouts and flaky tests
     never escalate: handle them as below.
   - **Is a failing or flaky e2e test the batch's?** Before fixing or filing
     it, ask main. `scripts/dev.sh ci history web/e2e/<spec>:<line>` shows
     the test in main's last 10 CI runs per project (`passed`, `flaky`,
     `failed`, `not run`) with `summary: failed F of N runs, flaky K`, and
     `scripts/dev.sh e2e --at origin/main web/e2e/<spec>:<line> --project <p>
     --repeat 5` runs it on `origin/main` in a temporary worktree beside your
     checkout (it leaves your build and `test-results/` alone). It fails on
     main too, or main's history shows it failing or flaky: not the batch's,
     so file or update its issue, quarantine it when it is flaky (below), and
     don't fix it in the batch. It passes
     there and fails only with the batch: the batch's, so fix it. Never
     compare with `git stash`, raw `gh` or a hand-made worktree.
   - Fix and run `scripts/dev.sh check` again until every gate passes. It
     repeats only the gates the fix touches and, for e2e, the failed specs
     and those of the area the fix touches. A fix after a gate failure isn't
     reviewed again, unless it is a larger change by step 5's table.
   - `WARN e2e: the machine was loaded …` means failures marked
     `(timeout under load)` may be timing, not the code: rerun them with
     `dev e2e --failed` on a quiet machine before fixing anything.
   - `(flaky: passed on retry, not quarantined)` fails the check, `dev ship`
     and CI. Ask main first (above). Flaky only with the batch: fix it. Flaky
     on `main` too: you may quarantine it yourself. Find its open issue (label
     `flaky`, BEN or FEN) or file one with `nucleus-issue`, quoting the
     history's summary line, and add the test to `.flaky-quarantine.txt` with
     that key (README, "Flaky tests"). Without evidence of either, fix it or
     ask the owner; never quarantine it to get past the gate, and don't just
     rerun until it passes.
   - `WARN … quarantined (<key>), flaky` or `…, failed` doesn't fail anything:
     add a line to that issue's Agent notes
     (`Seen <YYYY-MM-DD> in <keys or commit>, <gate>`) and mention it in
     Outcome. A batch that fixes the test removes its line from the list.
   - For both, the WARN line (and `dev log e2e`) gives the `evidence:` folder
     kept outside the checkout: quote the error from its `error.txt` in the
     issue and give the folder's path, so the trace and screenshots can be
     read later. Kept 14 days.

## 7. Ship

1. One call does the rest: `scripts/dev.sh ship -m "<message>"` (solo) or
   `scripts/dev.sh ship -m "<message>" --pr --footer "<attribution>"`
   (parallel). The message is one commit for the batch:

   ```
   KEY-1, KEY-2: short summary

   What changed and why, in a few lines.

   <attribution>
   ```

   The attribution line (`Claude:<machine>`) replaces `Co-Authored-By`.
   Never write it with `@`. Without both the keys and the attribution line,
   ship stops with nothing changed.
   Repeat `--exclude <path>` for each unrelated file from step 0 that still
   has edits. Give exact repository-relative paths, including both sides of
   a rename. Ship lists the files before committing. It restores the excluded
   files and their staging before pushing, also on a failed check or rebase.
   If upstream changed an excluded path, ship stops with the edits in place.
   If restoration stops, keep the reported recovery directory and resolve
   the overlap before retrying.
2. Ship commits the batch, rebases on `origin/main`, runs the gates (it
   reuses those that passed `dev check`, and says so, unless the rebase
   brought in more than docs or the dev tool), pushes (or opens the pull request), waits for
   CI, and reruns a stuck job once. It prints one line when it is done
   (`shipped <sha> on main, CI green (run <n>)`, or the PR URL) and only what
   needs fixing when it isn't. Act on the exit code:

   | Exit | Meaning | Do |
   | --- | --- | --- |
   | 0 | Shipped, CI green | Close (step 8) |
   | 1 | A gate failed after the rebase; the commit is kept, nothing pushed | Fix, use `git add -N` for new batch files and `git commit --amend --no-edit --only -- <batch paths>`, then repeat the ship command with the same exclusions |
   | 3 | Stopped, nothing changed: rebase conflict, dirty tree or bad message | Ask the owner for a conflict; fix the message |
   | 4 | CI failed on the pushed commit | Read the failures it lists with `scripts/dev.sh ci log --failure N` and, for an e2e test, `ci trace --failure N` (the failing step's log), and `ci history <spec:line>` to see whether `main` fails it too; never raw `gh`. Fix in a follow-up commit, as part of this batch (`nucleus-triage` if the cause isn't clear), and `dev ship -m` again with the same exclusions |
   | 5 | A CI job still stuck after the rerun | Tell the owner |
   | 1, "pushed, but CI could not be waited for" | Already pushed (a timeout, no run found, API errors) | `scripts/dev.sh ci --wait`; never ship again |

3. Without `-m`, `dev ship` pushes a commit you made yourself and doesn't
   wait; `--wait` waits for CI, and `scripts/dev.sh ci --wait` reports the run.
4. Parallel mode only: once CI is green, ask the owner to approve the
   merge. With approval, `scripts/dev.sh merge <n>`: it refuses unless CI is
   green and the pull request contains the current `origin/main`. When it
   refuses because the pull request is behind `main` (exit 3), reship on its
   branch with `dev ship --pr`. If excluded edits remain, repeat the original
   `dev ship --pr -m` with every exclusion. Merge after the new CI
   is green; never merge it another way. It rebase-merges as the repo's
   GitHub account, and lists the open pull requests that touch the same
   files (`rebase next:`). Merge pull requests one at a time. CI on `main` then reuses
   the pull request's run when the code is the same. `dev merge` switches to local `main` and
   fast-forwards it to `origin/main` when the checkout is clean and `main`
   can fast-forward. Test the combined code before the next merge. Each agent
   rebases its own listed branch (`dev ship --pr` again). Leave the issues
   in **Review** until their pull request is merged. After the merge, run
   `scripts/dev.sh worktree done <branch> --me "<claimant>" --claims <file>`
   from the main checkout: it removes the worktree and the branch here and on
   `origin`. Exit 3 means it is dirty, not merged, the main checkout, or in
   another agent's claim: fix the reason or ask the owner; never delete it
   with raw git.

## 8. Close

An issue closes in one of two statuses, once its change is on `main`:

| Status | When |
| --- | --- |
| **To check** (BEN, FEN) | The owner can see or feel the change in the app: a feature, a screen, a text, a visible bug fix. Also when you aren't sure |
| **Done** | Nothing visible changed: backend work, a bug with no visible effect, a task, documents. Always for AIO, which has no To check |

Only the owner moves an issue from To check to Done. To send it back, they
move it to Todo with a comment that says what is wrong (step 1 picks it up
first). Move an issue out of To check only when the owner tells you what is
wrong with it: to Todo, with their words as a comment, or to **In progress**
when you fix it right away.

For each issue:

1. Tick the met acceptance criteria with `issue_check_criterion` (no
   revision needed). Don't rewrite the description.
2. End your claim with `issue_release`. **Done** ends it by itself; **To
   check** doesn't. Release it too if you give up the issue. Write
   `## Outcome` with `issue_update_section` (it adds the section when it is
   missing), in this session, not through `nucleus-recorder`. Don't read the
   issue back unless a write returns a warning.
   - **All passed**: one line, `Shipped in <commit> with <other keys>. Not
     deployed.` (the PR instead of the commit in parallel mode). No test
     counts, gate list or CI run numbers.
   - **Extra lines only for exceptions**: a gate or CI failed and was fixed,
     a flaky test seen or quarantined (with its issue), a gate skipped with the owner's
     approval, an acceptance criterion changed or not met, a follow-up issue
     filed, anything unusual.
   - **How to check**, for an issue going to To check: `**How to check:**` and
     one to three short steps in the owner's words: where to look, what to do
     and what to expect. Name the device or theme when it matters. Say
     `Visible after the next deploy.` while it isn't on production.
   - **Sent back and fixed**: replace the old Outcome, so it describes only
     what the owner should check now.
   - **Usage**: one line, written once per batch on the first issue only;
     the others don't repeat it. The session's model and level and its token
     use (Claude `/cost`, Codex `/status`; if not shown, ask the owner),
     then one entry per subagent run with its role, model and tokens as the
     client reports them (say when it doesn't).
   - Only if `issue_update_section` can't add a missing section: say so in
     Agent notes, file a BEN issue, and fall back to
     `issue_update_description` for that issue.
3. `issue_set_status` → **To check** or **Done**, by the table above (in
   parallel mode, after the merge).
4. Lasting decisions: `nucleus-kb` (ADR). Process changes: update the KB
   pages.
5. A batch that changed a `nucleus-*` skill or a role in `.agents/agents/`
   doesn't reach Done until the matching step-by-step page under Dev tool
   is updated (every page that names the role, for a role change).

## 9. Report

Inside `nucleus-run`, skip this report: `nucleus-run` reports once for the
whole run, with these facts.

A short summary: each issue and its status, what the owner should check (the
issues in To check), the commit or PR, the Usage
line, the exact test
results, anything filed (including process issues), and anything the owner needs to do. Don't deploy:
that's `nucleus-deploy`, on request only.
