# BMAD skill map

The Nucleus skills call BMAD only through the roles below. When BMAD is
upgraded (v7: AIO-5), change this file and nothing else. If a skill named here
isn't installed, the Nucleus skill skips that step and says so in the issue's
Agent notes.

| Role | Skill (BMAD 6.12.4) | Used by `nucleus-fix` for |
| --- | --- | --- |
| build | `bmad-build` | Features and larger changes: UI, schema or data, several modules |
| spec | `bmad-spec` | Breaking a large feature into smaller specs |
| ux | `bmad-ux` | New screens or interaction changes (updates DESIGN.md and EXPERIENCE.md) |
| architecture | `bmad-architecture` | Changes to the module diagram or a cross-cutting decision |
| review | `bmad-review` | An extra review of documents, when the owner asks |
| code review | `bmad-code-review` | Review of a larger change that didn't go through `bmad-build` |
| correct course | `bmad-correct-course` | A bug or change that shows the planning documents are wrong |
