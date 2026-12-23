---
name: nucleus-deploy
description: Deploy Nucleus to production with dev deploy (backup, build, install, health check, rollback), then write the release-notes page and update the shipped issues. Use only when the owner explicitly asks to deploy or release to production.
---

# Nucleus deploy

Runs the same way on Claude Code and Codex (Cursor later). **Only on the
owner's explicit request**, for this deploy; an earlier approval doesn't
carry over. Process: KB pages "06 Ship and deploy" and "Dev tool / 03 Deploy,
rollback and backup".

## 1. Before

Run `scripts/dev.sh deploy --plan` only when the owner asks to approve the
plan before backup. Show the printed plan and wait for their go-ahead.
Pass the approved target commit from the plan as `--ref` to the deploy.
If the work is still awaiting shipment to `origin/main`, ship first
(`nucleus-fix`).

## 2. Deploy

Run `scripts/dev.sh deploy --issues -` with stdin open. Use `--ref` for an
older commit on `origin/main`. Use `--no-ci` or `--force` only with the
owner's consent. The command verifies the target and CI and prints its plan
before building. When it prompts, use `issue_get` for the printed keys and
send one JSON array of objects with `key`, `title` and `type` (Feature, Bug
or Task), followed by a newline. Omit unavailable issues to keep their
commit summaries. If the client cannot send stdin during a
run, use `issue_list` across BEN, FEN and AIO (follow pagination) to prepare
the same array in a temporary file and pass `--issues <file>`.

The command builds the commit in a temporary clean worktree, so the version never ends
in `-dirty`, and reuses the web build kept for that exact commit (from a
clean `dev ship` or an earlier deploy) instead of building it again. The
target comes from the local dev config, never from the repo; a missing
setting exits 2. Ask the owner for it, never guess it. Never install
anything on the VM.

| Result | Do |
| --- | --- |
| `==> release notes (Markdown)` | Go on |
| `nothing to deploy: no app changes` | Report the skip and stop |
| `deploy failed and was rolled back` | Production runs the previous binary. File an Urgent bug with the output, tell the owner, and stop: no release notes |
| Exit 3, CI not finished for the target | Run the `scripts/dev.sh ci --wait --commit <sha>` it names (it works from a dirty or older checkout), then rerun the deploy once CI is green |
| Exit 3 (other CI results, ref, already running, downgrade, SSH) | Nothing was done. Report the reason; rerun with a flag only with the owner's consent |
| Backup or build failed | Nothing was deployed. Fix the cause or report it |
| The rollback failed too | Tell the owner at once, with the journal command the tool printed |

## 3. Record

1. In this session, pass the printed release-notes Markdown to one
   `kb_create_page` call as `YYYY-MM-DD <version>` under **Release notes**.
   Use `nucleus-kb` to add the row to the Release notes index and update
   "Latest" on the AI Orchestration 00 Index. Read the created page back only
   if the write returns a warning. The `[KEY]` mentions link the issues.
2. For each issue in Features, Fixes or Tasks, append
   `Deployed <version> on YYYY-MM-DD` to Outcome with `issue_read_section`
   and `issue_update_section`. Set BEN and FEN issues to **Deployed**
   with `issue_set_status` after the healthy deploy. AIO process issues
   stay **Done** and retain their ship dates.

## 4. Report

The version, the backup set, the health check, the release-notes page and
the issues updated.
