# BMAD skill map

The Nucleus skills call BMAD only through the roles below. When BMAD is
upgraded, change this file and nothing else. If a skill named here isn't
installed, the Nucleus skill skips that step and says so in the issue's
Agent notes.

| Role | Skill (BMAD 7.2.1) | Used by `nucleus-fix` for |
| --- | --- | --- |
| build | `bmad-build` | Features and larger changes built in the main session, when the owner asks to stay in the loop instead of `nucleus-builder` |
| build auto | `bmad-build-auto` | Large or multi-module features (more than one module in the architecture diagram, or a schema or data change), run by the `nucleus-builder` subagent after the owner's answers. Not used for a change in one area: the builder works directly from the issue |
| spec | `bmad-agent-po` (Sofia) | Breaking a large feature into smaller specs ("break this into stories") |
| ux | `bmad-agent-ux-designer` (Sally) | New screens or interaction changes (updates DESIGN.md and EXPERIENCE.md) |
| architecture | `bmad-agent-architect` (Winston) | Changes to the module diagram or a cross-cutting decision |
| review | `bmad-review` | An extra review of documents, when the owner asks |
| code review | `bmad-code-review` | A deeper, multi-reviewer review, when the owner asks (`nucleus-reviewer` reviews every batch) |
| correct course | `bmad-agent-po` (Sofia) | A bug or change that shows the planning documents are wrong ("this changed, what now") |

## Which skills load

Only the skills in `.agents/skills-on.txt` load: the roles above, what they
call (`bmad-facilitate`, `bmad-advanced-elicitation`, the `bmod-*` metadata
skills) and the `nucleus-*` skills. `dev sync-skills` turns every other
installed skill off in `.claude/settings.json`; they stay installed. To use
one, add its name to the list and run `dev sync-skills`. After a BMAD upgrade
that adds skills, run it again (`make lint` fails until you do).

## Nucleus settings for BMAD v7

- Nucleus issues are the ticket system. Don't create a BMAD ticket tree or
  set an active initiative, and don't run `bmad migrate`: the planning
  documents stay in `_bmad-output/planning-artifacts/`. When calling an agent,
  name the issue key and the planning document it should read or update.
- Install and update with copies, not links, so Windows checkouts work:
  `npx bmad-method install -m method,toolsmith -t claude-code,codex -y --copy`,
  then `bmad setup` in an agent. `skills-lock.json` records the versions.
- BMAD scripts run through `uv run`; uv must be installed.
