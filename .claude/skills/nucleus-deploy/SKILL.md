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

Run `scripts/dev.sh deploy --plan`; it checks the commit and CI. It
fetches `origin` and picks `origin/main`'s commit (`--ref <commit>` for an
older one on `origin/main`), whatever the checkout holds, so another
agent's uncommitted work never ships. It stops with exit 3, changing
nothing, when CI on that commit is missing, running or not green (`--no-ci`
only when the owner accepts deploying without it), or when production
already runs that commit or a newer one (`plan: DOWNGRADE`; `--force`
only with the owner's consent). Otherwise it prints the
plan: `deploying <running>..<new>: N commit(s)`, the issue keys and the CI
run. Show the plan to the owner when they asked for a go-ahead before the
backup. If the work isn't on `origin/main` yet, ship first (`nucleus-fix`).

## 2. Deploy

`scripts/dev.sh deploy` (with the same `--ref`, `--no-ci` or `--force`). It
builds the commit in a temporary clean worktree, so the version never ends
in `-dirty`, and reuses the web build kept for that exact commit (from a
clean `dev ship` or an earlier deploy) instead of building it again. The
target comes from the local dev config, never from the repo; a missing
setting exits 2. Ask the owner for it, never guess it. Never install
anything on the VM.

| Result | Do |
| --- | --- |
| `==> ok: … serving with a valid certificate` | Go on |
| `deploy failed and was rolled back` | Production runs the previous binary. File an Urgent bug with the output, tell the owner, and stop: no release notes |
| Exit 3 (CI, ref, already running, downgrade, SSH) | Nothing was done. Report the reason; rerun with a flag only with the owner's consent |
| Backup or build failed | Nothing was deployed. Fix the cause or report it |
| The rollback failed too | Tell the owner at once, with the journal command the tool printed |

## 3. Record

1. Read the version, previous version, backup set and CI run from the last
   lines of the deploy output (`deployed:`, `previous:`, `backup:`,
   `ci run:`), and the issue keys from its plan (or
   `scripts/dev.sh release-notes <previous>..<new>`).
2. With `nucleus-kb` (brief `nucleus-recorder` with the version, date,
   previous version, backup set, CI run, health check and keys; don't read
   the page back after writes that returned no warning), create
   `YYYY-MM-DD <version>` in **Release notes**: the
   version, previous version, date, backup set name and CI run (no hosts); the issues grouped as
   Features, Fixes and Tasks (`[KEY] title`); the health-check result and
   any rollback. Add its row to the Release notes index, update "Latest" on
   the AI Orchestration 00 Index, and link each issue to the page.
3. For each issue: add only the line `Deployed <version> on YYYY-MM-DD` to
   Outcome (`issue_read_section`, then `issue_update_section`; no other
   change, no read-back after a write without a warning). Move
   it to **Deployed** once that status exists (AIO-6).

## 4. Report

The version, the backup set, the health check, the release-notes page and
the issues updated.
