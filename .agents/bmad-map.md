# BMAD skill map

The Nucleus skills call BMAD only through the roles below. When BMAD is
upgraded, change this file and nothing else. If a skill named here isn't
installed, the Nucleus skill skips that step and says so in the issue's
Agent notes.

| Role | Skill (BMAD 7.2.1) | Used by `nucleus-fix` for |
| --- | --- | --- |
| build | `bmad-build` | Features and larger changes built in the main session, when the owner asks to stay in the loop instead of `nucleus-builder` |
| build auto | `bmad-build-auto` | Features and larger changes, run by the `nucleus-builder` subagent after the owner's answers |
| spec | `bmad-agent-po` (Sofia) | Breaking a large feature into smaller specs ("break this into stories") |
| ux | `bmad-agent-ux-designer` (Sally) | New screens or interaction changes (updates DESIGN.md and EXPERIENCE.md) |
| architecture | `bmad-agent-architect` (Winston) | Changes to the module diagram or a cross-cutting decision |
| review | `bmad-review` | An extra review of documents, when the owner asks |
| code review | `bmad-code-review` | A deeper, multi-reviewer review, when the owner asks (`nucleus-reviewer` reviews every batch) |
| correct course | `bmad-agent-po` (Sofia) | A bug or change that shows the planning documents are wrong ("this changed, what now") |

## Nucleus settings for BMAD v7

- Nucleus issues are the ticket system. Don't create a BMAD ticket tree or
  set an active initiative, and don't run `bmad migrate`: the planning
  documents stay in `_bmad-output/planning-artifacts/`. When calling an agent,
  name the issue key and the planning document it should read or update.
- Install and update with copies, not links, so Windows checkouts work:
  `npx bmad-method install -m method,toolsmith -t claude-code,codex -y --copy`,
  then `bmad setup` in an agent. `skills-lock.json` records the versions.
- BMAD scripts run through `uv run`; uv must be installed.
