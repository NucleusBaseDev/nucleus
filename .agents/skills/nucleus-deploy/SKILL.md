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

1. The work is shipped: `git status` is clean and `HEAD` equals
   `origin/main` (`git fetch` first). If not, ship first (`nucleus-fix`).
2. CI on that commit is green (`scripts/dev.sh ci`), or the owner accepts
   deploying without it.
3. The previous deploy's version is in the newest page of the KB
   **Release notes** folder.

## 2. Deploy

`scripts/dev.sh deploy`. The target comes from the local dev config, never
from the repo; a missing setting exits 2. Ask the owner for it, never guess
it. Never install anything on the VM.

| Result | Do |
| --- | --- |
| `==> ok: … serving with a valid certificate` | Go on |
| `deploy failed and was rolled back` | Production runs the previous binary. File an Urgent bug with the output, tell the owner, and stop: no release notes |
| Backup or build failed | Nothing was deployed. Fix the cause or report it |
| The rollback failed too | Tell the owner at once, with the journal command the tool printed |

## 3. Record

1. `scripts/dev.sh release-notes <previous version>..<new version>` lists the
   shipped issue keys.
2. With `nucleus-kb` (brief `nucleus-recorder` with the version, date,
   backup set, health check and keys, then read the page it wrote), create
   `YYYY-MM-DD <version>` in **Release notes**: the
   version, date and backup set name (no hosts); the issues grouped as
   Features, Fixes and Tasks (`[KEY] title`); the health-check result and
   any rollback. Add its row to the Release notes index, update "Latest" on
   the AI Orchestration 00 Index, and link each issue to the page.
3. For each issue: add `Deployed <version> on YYYY-MM-DD` to Outcome. Move
   it to **Deployed** once that status exists (AIO-6).

## 4. Report

The version, the backup set, the health check, the release-notes page and
the issues updated.
