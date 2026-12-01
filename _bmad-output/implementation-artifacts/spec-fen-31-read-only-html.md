---
title: 'FEN-31: Render HTML blocks while reading'
type: 'feature'
created: '2026-11-30'
status: 'done'
baseline_commit: '1bd515e746a221e62b1483a68335da3e55d4c7fd'
route: 'dispatch'
review_loop_iteration: 0
context: []
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** HTML blocks in read-only pages and issues show source and require a button to display their rendered content.

**Approach:** Show the rendered interactive HTML automatically in read-only page and issue editors, without displaying source. Keep source editing and explicit preview controls in edit mode. Run the preview inside the existing opaque-origin sandbox, allowing scripts and external resources as previously requested.

## Boundaries & Constraints

**Always:** Preserve source, undo, save, block IDs, and focus across edit/read transitions. Keep source out of the visible and accessibility tree in normal read-only mode while maintaining ProseMirror's mounted content DOM. Render updates from the current source and remove obsolete frames when modes or documents change. Preserve the existing sandbox and application CSP. Document automatic execution and external network behavior.

**Never:** Execute HTML in the application document or weaken isolation. Do not automatically run a live preview hidden behind history. Saved-version previews and diffs continue to show inert source and never execute HTML.

## I/O & Edge-Case Matrix

| Scenario | State | Expected behavior |
|---|---|---|
| Read | Live read-only page or issue with HTML | Rendered HTML is visible automatically; source and editing controls are not visible. |
| Edit transition | Switch from read to edit, change source, then finish | Source remains editable and saved; read view renders latest source. |
| Isolation | HTML tries parent/session/top access | Existing sandbox boundary remains effective while scripts and external resources work. |
| History | Open a saved version while live preview is running | Hidden live preview stops; the saved version shows inert source. |

</frozen-after-approval>

## Code Map

- `web/src/editor/nodes/HTMLBlockView.tsx`, `web/src/editor/editable.ts`, `web/src/editor/Editor.tsx` — shared node view, sandbox, edit state and history preview policy. Keep NodeViewContent mounted across mode changes.
- `web/src/editor/editor.css` — shared editor surface styling and hidden-source presentation.
- `web/src/features/kb/PageScreen.tsx`, `web/src/features/issues/IssueScreen.tsx`, `web/src/features/history/VersionPreview.tsx` — live and historical mode lifecycle.
- `web/e2e/editor.spec.ts`, `web/e2e/issues.spec.ts`, `web/e2e/history.spec.ts` — test both surfaces, edit transitions, isolation and history.
- `README.md`, `UX-CONTRACT.md`, architecture AD-35 — update documented interaction and automatic script execution.

## Tasks & Acceptance

**Execution:**
- [x] Implement shared mode-specific HTML block display and lifecycle without detaching the ProseMirror content DOM.
- [x] Cover read-only rendering, hidden source, edit/read transitions, isolation, persistence, and history in browser tests on both surfaces.
- [x] Update documentation and FEN-31 to match the new behavior.

**Acceptance Criteria:**
- Given a page or issue with an HTML block, when opened in read-only mode, then the rendered HTML appears without revealing source or requiring a Run action.
- Given an edited HTML block, when switching to read-only mode and reopening it, then the most recently saved source is rendered and remains editable on return.
- Given an interactive HTML block, when read-only content renders, then the existing sandbox keeps it isolated from the parent and session while allowing user-requested scripts and external requests.

## Implementation Notes

Live read-only views start the existing sandbox automatically. Empty blocks show a compact label, and unavailable preview shells offer a retry. History remains source-only and inert as confirmed by the user.

## Spec Change Log

## Review Triage Log

- Fixed a possible preview-key collision, empty/error states, and viewport layout during script initialization; browser checks cover each.
- Verified undo across mode transitions and session-cookie isolation for the automatically rendered frame.
- Automatic frames retain the existing fixed-height preview and sandbox; multiple frames use the existing accessible preview label.

## Verification

- Run `make lint`, `make test`, `make build`, `make e2e`, and frontend premium strict audit; verify desktop and phone Chromium.
- Passed build, lint, Go and frontend tests (255 frontend), strict audit, and browser suite (338 passed, 28 skipped) on desktop and phone Chromium.
