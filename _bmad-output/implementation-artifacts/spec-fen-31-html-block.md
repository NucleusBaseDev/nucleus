---
title: 'FEN-31: Interactive HTML block'
type: 'feature'
created: '2026-11-30'
status: 'done'
baseline_commit: '5dc791dabbb74fc18bbd4fcbdb93b34415a9a70e'
route: 'dispatch'
review_loop_iteration: 0
context: []
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** Page and issue editors cannot host a block that renders user-supplied HTML.

**Approach:** Add a dedicated HTML block with editable source and an interactive preview in both editors. The user explicitly requests support for scripts and external network resources.

## Boundaries & Constraints

**Always:** Persist source exactly as a structured document block, preserve old content and ordinary HTML code blocks, and provide a distinct, lossless canonical Markdown projection. Isolate previews from the application origin, session, parent DOM and top-level navigation; do not inject stored HTML into the application document. Source edits must follow existing autosave, history, and undo behavior. Preview access must respect existing content authorization. Support scripts and external resources in the isolated preview; make that behavior clear to users.

**Never:** Grant the preview same-origin privileges, top-level navigation, unrestricted popups, or access to application credentials. Do not weaken the main document's script policy. Do not execute HTML in Markdown converters, search, exports or history diffs.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected behavior |
|---|---|---|
| Insert and edit | HTML block in either editor | Source is editable, preview renders HTML and scripts, and block can be managed like other blocks. |
| Persistence | Save and reopen, history, Markdown/MCP | Source and block type survive without changing an existing HTML code fence. |
| Untrusted source | Script attempts parent/origin access or top navigation | Preview remains sandboxed; application content and session remain inaccessible. |
| Long or malformed source | Empty, malformed HTML, embedded fences and trailing newlines | Source is preserved and the editor remains usable. |
| External access | Script fetches an external resource or includes external assets | Network behavior is allowed within browser CORS and isolation restrictions. |

</frozen-after-approval>

## Code Map

- `internal/doc/registry.go`, `tree.go`, `markdown_in.go`, `markdown_out.go`, corpus/tests: structured blocks, validation and canonical Markdown; existing code fences must stay code blocks.
- `web/src/editor/schema/codeBlock.ts`, `schema/model.ts`, `schema/index.ts`, `schema/blockId.ts`, `slash.ts`, `views.ts`, `nodes/CodeBlockView.tsx`: shared editor block, insertion, IDs, handles, source editing and node views.
- `web/src/editor/Editor.tsx`, `web/src/features/history/docDiff.ts`: shared page/issue and version flows.
- `internal/adapter/http/server.go`, `api.go`: security headers, routes and session gate. The current main-document CSP allows only video frames; isolate any additional preview policy and retain the main script policy.
- `_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md`: AD-7, AD-9 and AD-35 must record the deliberate block and isolation decision.
- `web/e2e/editor.spec.ts`, `web/e2e/issues.spec.ts`, `internal/doc/*test.go`: verify editor and server round trips, compatibility and isolation.

## Tasks & Acceptance

**Execution:**
- [x] `internal/doc/` — add and validate the block and a distinct canonical Markdown projection; test old and new content round trips and IDs.
- [x] `web/src/editor/` — implement shared insertion, source editing, preview and block handling in both themes and modes.
- [x] `internal/adapter/http/` — provide a tightly isolated preview origin boundary and policy without exposing application credentials or weakening main scripts.
- [x] `web/src/features/history/` — preserve usable history and diffs for the new block.
- [x] Architecture and UX documentation — record the new deliberate security and content behavior.
- [x] Tests — cover edge cases, both editor surfaces, permissions and browser security.

**Acceptance Criteria:**
- Given a page or issue editor, when the user inserts an HTML block, edits its source and previews it, then its HTML and JavaScript render in an isolated preview and persist through save and reload.
- Given an existing HTML code block, when it is saved and reopened, then it remains a code block with unchanged source.
- Given a version or Markdown round trip, when an HTML block is read and written back, then its source and block type survive.
- Given malicious block code, when it runs in preview, then it cannot access the parent document, application origin/session or navigate the top-level page.

## Implementation Notes

The stored tree remains limited to 2 MiB. Markdown writes allow 4 MiB to accommodate the block's base64 projection; regular HTTP and MCP request bounds are 4 MiB and 8 MiB respectively. HTML source remains in the tree so versions are self-contained. A running preview is stopped when a saved version is opened.

## Spec Change Log

- Follow-up FEN-31 read-only behavior: live page and issue views automatically render HTML in the existing sandbox; edit mode retains explicit preview controls. Saved-version previews and diffs remain inert source.

## Review Triage Log

- **Fixed:** Preserve the bodies of malformed or unrecognized HTML directives; cover large HTML Markdown and MCP round trips; preserve HTML-block type and fresh IDs on clipboard paste.
- **Fixed:** Stop a live preview while viewing history; verify inert historical views, read-only previews, and browser-produced block fixtures.
- **Fixed:** Proxy the preview shell in the Vite development server. Preview-only policy also supports blob-backed scripts and workers.
- **Residual limit:** A highly expanded non-HTML Markdown projection of an otherwise valid 2 MiB tree can still exceed the 4 MiB write limit; HTML-heavy cases are covered by an MCP round-trip test.

## Verification

- `make lint`, `make test`, `make build`, `make e2e` and frontend premium strict audit must pass; exercise previews in both editor contexts and verify isolation in a real browser.
- Passed: build, lint, Go and frontend tests (255 frontend), strict audit, and end-to-end suite (332 passed, 28 skipped). Browser isolation checks used Chromium.
