- source_spec: `_bmad-output/specs/spec-nucleus/stories/3-document-model-and-markdown-converter.md`
  summary: Report content that FromMarkdown/Replace drops (raw HTML, unsafe links, unknown attachment directives) back to the agent as warnings.
  evidence: Drops are silent today; an agent cannot tell its edit lost content. Needs an API surface, best designed with the MCP write tools (story 11).
- source_spec: `_bmad-output/specs/spec-nucleus/stories/3-document-model-and-markdown-converter.md`
  summary: Bound input size and nesting depth for agent Markdown and JSON trees at the MCP/HTTP boundary.
  evidence: Unverified medium. doc recursion and the Replace LCS are unbounded per call; 100k-level `>` nesting could exhaust memory. Settle it by fuzzing deep nesting once the adapters exist (story 10/11).
