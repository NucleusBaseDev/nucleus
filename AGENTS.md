# Agent rules for Nucleus

These rules apply to every coding agent working in this repository: Claude Code
and Codex today, Cursor later. Claude Code reads them through `CLAUDE.md`.
Codex reads this file directly. The reasons behind each rule are in the
Nucleus knowledge base, under **AI Orchestration** (start at "00 Index").

## Work through the skills

| Skill | Use it to |
| --- | --- |
| `nucleus-run` | Run the whole flow in order: issues, fix, ship, deploy (only on request), records |
| `nucleus-issue` | File a new issue, or rewrite a rough one to the standard |
| `nucleus-fix` | Work a batch of issues from selection to shipped |
| `nucleus-deploy` | Deploy to production when the owner asks, then write release notes |
| `nucleus-kb` | Record decisions (ADRs) and keep the KB indexes and backlinks up to date |

Four more hold the code standards. Load each one the change touches before
you write or review code, whether or not you came through `nucleus-fix`:

| Skill | Load it for |
| --- | --- |
| `nucleus-go` | Go in `cmd/`, `internal/` or `tools/` |
| `nucleus-db` | SQL, migrations, `internal/store/sqlite` (with `nucleus-go`) |
| `nucleus-web` | Code and styles in `web/src` |
| `nucleus-test` | Any test: Go, Vitest or Playwright |

They are the source of truth for the standards; a rule that isn't enforced
yet says so. The commit that starts enforcing a rule updates its skill.

The skills live in `.agents/skills/nucleus-*`. Edit them only there; run
`scripts/dev.sh sync-skills` to copy them to `.claude/skills/` (`make lint`
fails when the copies drift).

The skills hand heavy steps to subagent roles, each with its own model and
reasoning level: `nucleus-scout` (search), `nucleus-builder` (features),
`nucleus-triage` (gate failures), `nucleus-triage-deep` (real failures that persist), `nucleus-reviewer` (review before ship)
and `nucleus-recorder` (Outcome, release notes, KB records). Edit them only
in `.agents/agents/`; `sync-skills` writes `.claude/agents/` and
`.codex/agents/`. The KB page "09 Model and effort guide" says which model
and level to start a session on for each kind of task.

BMAD skills are called only through the names in `.agents/bmad-map.md`.

Skills load only from `.agents/skills-on.txt`: `dev sync-skills` sets every
other installed skill to `"off"` in `.claude/settings.json` (and your own
`~/.claude/skills` ones in the untracked `.claude/settings.local.json`).
For Codex, the command generates `.codex/skills.generated.toml` and merges
the rules and personal skill paths into the ignored `.codex/config.toml`.
Run `dev sync-skills` in each trusted checkout and restart Codex. To load
a skill, add its name to the list and sync again. `make lint` checks the
committed settings and template.

## Rules

- **Issues and the KB live in production Nucleus**, reached through its MCP
  tools (`issue_*`, `kb_*`, `org_list`). Use their bare names; the namespace
  differs per client.
- **Scripted steps go through the dev tool**: `scripts/dev.sh <command>`
  (Windows: `powershell -ExecutionPolicy Bypass -File scripts\dev.ps1 <command>`).
  Use `dev check` for the gates, `dev ship` to push, `dev ci` for CI, and
  `dev deploy` and `dev backup` for production. Don't retype what a command
  already does. A missing command is a gap: file an AIO issue.
- **Read only what needs action**: the dev tool prints counts and failures,
  never passing tests. Use `dev log`, `dev e2e` and `dev shots` instead of
  reading whole logs, rerunning whole gates or writing temporary specs.
- **Wait, don't watch**: `dev check`, `dev ship`, `dev e2e` and `dev ci --wait`
  take minutes and end with a summary. Start one and wait for that summary
  without other commands (`ps`, `lsof`, log reads) in between. Claude Code:
  run it in the background and wait for the notice. Codex: the owner asks
  you to wait through completion, so don't wake every 60 seconds; each wake
  rereads the whole session. Poll with `write_stdin` and `yield_time_ms`
  300000, in an `exec` cell whose first line is
  `// @exec: {"yield_time_ms": 300000}`; if the cell yields anyway, call
  `wait` with `yield_time_ms` 300000. Wait for subagents with `wait_agent`
  and `timeout_ms` 600000; it returns as soon as there is news. Each e2e run
  picks its own free port, so parallel checkouts don't collide.
- **Identity**: `scripts/dev.sh whoami --agent claude|codex` prints your
  attribution line (`Claude:<machine>`), and the agent name
  (`Claude Code on <machine>`) and place (the branch) for your claims.
- **Commits**: one per batch. The message starts with the issue keys
  (`FEN-40, FEN-41: keep panels hidden across items`) and ends with your
  attribution line. It replaces `Co-Authored-By`. Never write it with `@`.
  Pull request descriptions end with the same line (`dev ship --pr --footer`).
- **Autonomy scales with size**: build small, clear bugs without stopping. Ask
  numbered questions first for features, UI, data or schema changes, security,
  or anything unclear. Always stop before a production deploy, a destructive
  action, or a conflict with another agent.
- **The owner's check**: a change the owner can see ends in **To check** (BEN
  and FEN), with a short "How to check" in its Outcome; so does an unclear
  case. Everything else ends in Done. Only the owner moves an issue from To
  check to Done. One they sent back is in Todo with their comment: fix it
  before new work.
- **Production**: deploy only when the owner asks, and only with `dev deploy`.
  Never install packages on the VM. Never put hosts, users, keys, domains or
  personal details in the repository or in skills.
- **Tests**: run `dev check` before shipping. It runs the gates the change
  can affect (only the sync and private-details checks for docs, Go lint and tests for the dev
  tool, every gate otherwise, with only its own browser specs for a change
  inside one area; every gate in full when CI on `origin/main` didn't succeed
  or the branch is behind it), reuses gates that already passed on this code,
  and says why; `--all` runs every gate. Skip a gate beyond that
  only with the owner's consent, and say so in the issue's Outcome. A flaky
  browser test fails the gates: fix it, or list it in `.flaky-quarantine.txt`
  with its issue, only when it is flaky on `main` too (README, "Flaky tests").
  Report results exactly as they are. Concurrent runs need separate worktrees to isolate
  test data and results.
- **Go lint**: new and changed Go code must pass the rules in `.golangci.yml`
  (README, "Go lint"). When a rule looks wrong for a piece of code, ask the
  owner once and record the answer with its reason: in the code
  (`//nolint:<rule> // <reason>`), or in `.golangci.yml` when it holds
  everywhere. Check both before asking, and never add an exception unasked.
- **Git**: ship to `main` with `dev ship` from the main checkout when working
  alone. When `dev parallel` reports other agents, start with
  `dev worktree new <branch>`, ship with `dev ship --pr`, merge with
  `dev merge`, and end with `dev worktree done`. Never push to `main` with
  raw git, and never force-push `main`.
- **Out-of-batch findings**: file them as new issues with `nucleus-issue`
  (Backlog). Don't fix them silently.
- **Process corrections**: when the owner corrects how you work, or you find a
  repeated, redundant or missing step in the process, file an AIO Backlog
  issue with `nucleus-issue` (no confirmation needed; quote the correction and
  name the skill or role it affects) and say so in your reply. Agent memory
  is not a substitute: other agents and clients never see it.

## Project facts

- Go backend (`cmd/`, `internal/`), React and TypeScript web app (`web/`), one
  static binary with the web app embedded. The architecture test
  (`internal/archtest`) enforces the module dependency diagram.
- Planning documents (PRD, architecture, UX: `DESIGN.md` and `EXPERIENCE.md`)
  are under `_bmad-output/planning-artifacts/`. Keep them in step with the code
  in the same commit. UI work keeps the `DESIGN.md` tokens.
- Issue projects: BEN (backend), FEN (frontend), AIO (agent process).
