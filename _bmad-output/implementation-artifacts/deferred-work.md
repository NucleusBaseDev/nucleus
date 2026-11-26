- source_spec: `_bmad-output/specs/spec-nucleus/stories/3-document-model-and-markdown-converter.md`
  summary: Report content that FromMarkdown/Replace drops (raw HTML, unsafe links, unknown attachment directives) back to the agent as warnings.
  evidence: Drops are silent today; an agent cannot tell its edit lost content. Needs an API surface, best designed with the MCP write tools (story 11).
- source_spec: `_bmad-output/specs/spec-nucleus/stories/3-document-model-and-markdown-converter.md`
  summary: Bound input size and nesting depth for agent Markdown and JSON trees at the MCP/HTTP boundary.
  evidence: Unverified medium. doc recursion and the Replace LCS are unbounded per call; 100k-level `>` nesting could exhaust memory. Settle it by fuzzing deep nesting once the adapters exist (story 10/11).
- source_spec: `_bmad-output/specs/spec-nucleus/stories/4-editor.md`
  summary: Test that edits made just before closing or reloading the tab are saved (pagehide/visibilitychange flush), on the real page save path.
  evidence: The /editor proof page flushes on pagehide, but no test reloads before the 400 ms debounce. Story 6 replaces the proof page with server-backed pages and autosave (FR-66: closing a tab loses no content), so the test belongs there.
