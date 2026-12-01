---
title: 'FEN-31: Full-height read-only HTML previews'
type: 'bugfix'
created: '2026-12-01'
status: 'done'
baseline_commit: 'c2f36b8452e87c01abde071805f626a94d4a0c5e'
route: 'dispatch'
review_loop_iteration: 0
context: []
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** In live read-only pages and issues, HTML previews are fixed at 320px tall and confine longer rendered content to an inner scroll area.

**Approach:** Make each read-only HTML preview expand and shrink to show its rendered content in the owning page's scroll flow, including content changed by scripts, late assets and responsive layout. Preserve interactive HTML and the established opaque-origin sandbox.

## Boundaries & Constraints

**Always:** Support short and tall content, independent previews, resize and async content changes, page and issue surfaces, both themes and narrow screens. Preserve edit-mode behavior, source, history policy, errors/retry, initialization layout, and security boundaries. Use a safe cross-frame communication protocol; treat messages from rendered HTML as untrusted and validate the source, shape and size to prevent one block controlling another or destabilizing the application. Do not impose a small viewport-sized maximum that clips ordinary long content. Preserve sensible behavior for intrinsically wide content without making the entire app horizontally scroll.

**Never:** Add same-origin sandbox permission, inject user HTML into the app DOM, relax application CSP, or run HTML in history. Do not change unrelated editor content or stored trees.

## I/O & Edge-Case Matrix

| Scenario | State | Expected behavior |
|---|---|---|
| Long content | Read-only HTML taller than 320px | Full content is visible through normal page scrolling without an inner vertical viewport. |
| Short content | Small HTML body | Preview fits content without a large 320px blank frame. |
| Dynamic content | Script grows and shrinks content or assets load later | Frame adapts to the current content and remains interactive. |
| Responsive | Viewport width changes, including phone | Height follows reflow and separate previews stay independently sized. |
| Isolation and recovery | Forged or invalid resize message, error or history open | Ignore unsafe messages and retain the sandbox, retry and inert history behavior. |

</frozen-after-approval>

## Code Map

- `web/src/editor/nodes/HTMLBlockView.tsx`: `Preview` owns iframe, ready/error/retry and explicit versus automatic modes. Preserve per-frame lifecycle and authenticated sandbox; only read-mode display needs expansion.
- `internal/adapter/http/server.go`: trusted `/html-preview` shell writes untrusted HTML into an opaque-origin frame. Height observation must operate inside that boundary and never expose application data.
- `web/src/editor/editor.css`: `.nb-html-preview` currently fixes height to 320px; respect application CSP and existing loading behavior.
- `web/e2e/editor.spec.ts`, `web/e2e/issues.spec.ts`, `web/e2e/history.spec.ts`: existing HTML, isolation, transitions and retry tests. Exercise page and issue previews with long, short, growing/shrinking and responsive content and malformed/cross-frame messages.
- `README.md`, `UX-CONTRACT.md`, `_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md`: document the durable behavior without changing established security contracts.

The opaque-origin frame cannot be inspected by its parent. Its trusted shell can observe content after `document.write` and report sizes to the parent. `documentElement.scrollHeight` alone bottoms out at the current viewport height, so shrink needs natural content geometry; verify margins and positioned overflow as well as growth. Content that navigates the frame to an unrelated, non-cooperating origin cannot be measured without that site's participation; retain safe, usable fallback behavior and report this limitation rather than weakening isolation.

## Tasks & Acceptance

**Execution:**
- [x] Implement read-only preview sizing and lifecycle safely across the sandbox boundary.
- [x] Add browser tests for the matrix, full content visibility, dynamic changes, resizing, and isolation on pages and issues.
- [x] Update maintained documentation and FEN-31 with the final behavior.

**Acceptance Criteria:**
- Given a live page or issue with long HTML, when read-only content renders, then the entire document is reachable via the outer page scroll without a 320px vertical preview window.
- Given an interactive preview, when its content grows or shrinks, then its frame adjusts and users can continue interacting with it.
- Given multiple previews or forged messages, when one reports a size, then unrelated frames and the app's security boundary remain unaffected.

## Implementation Notes

- The read-only shell reports visible content geometry from inside the opaque-origin frame; the parent validates the sending frame, opaque origin, message shape and a 1–1,000,000px range, and limits update frequency. Edit previews retain their fixed initial viewport. Longer previews retain internal scrolling beyond the bound.
- The last measured height remains if content navigates to a non-cooperating document. Intrinsically wide content scrolls within the frame. Authored body height is detected through CSS Typed OM where available, with inline and accessible stylesheet rules as a fallback where it is not.

## Spec Change Log

## Review Triage Log

- Fixed viewport-relative resize feedback, generated and fixed-position content, clipped descendants, missing animation and document-replacement updates, and repeated full-tree observer rebuilds. Added regressions, including invalid resize messages and tall fixed elements.
- Cross-origin navigation retains the last measured height. Without CSS Typed OM, stylesheet rules blocked by cross-origin restrictions cannot be inspected for body sizing; internal scrolling remains available if sizing cannot be inferred.

## Verification

- Run `make lint`, `make test`, `make build`, `make e2e`, and the frontend premium strict audit; exercise desktop and phone Chromium.
- `GOCACHE=/private/tmp/nucleus-go-cache make lint`, `make test`, and `make build` passed. Go emitted a non-fatal warning about its default module metadata cache being unwritable during build.
- `make e2e` passed 340 tests with 28 skips on desktop and phone Chromium before the final body-height adjustment. The focused read-only HTML suite passed all 6 desktop/phone cases after that adjustment, including explicit body height and a delayed image.
- The frontend premium strict audit reported no findings.
- Final full suite after review fixes: `make lint`, `make test`, `make build` and strict audit passed; `make e2e` passed 348 tests with 28 skips on desktop and phone Chromium.
