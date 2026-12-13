---
title: 'FEN-83, BEN-55, FEN-85: paste Markdown and web HTML as blocks; Mermaid blocks'
type: feature
ticket: ''
created: '2026-12-13'
status: built
baseline_revision: '5a58e377beda76eb424eef60d63112fe842b043a'
route: full
route_source: auto
risk: medium
review: quick
review_source: pinned
lenses_ran: [quick]
review_loop_iteration: 0
followup_review_recommended: true
context:
  - AGENTS.md
  - _bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md
  - _bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md
warnings: [multiple-goals, oversized]
deferred: []
---

<intent-contract>

## Intent

**Traces:** FEN-83 (FR-28), BEN-55 (FR-30, AD-9), FEN-85 (FR-30); AD-8, AD-33, AD-35

**Problem:** Pasting Markdown text into the editor gives raw paragraphs, and pasted web HTML is not explicitly sanitized or tested. A ```mermaid fence is stored and round-trips, but shows only as a code block: users cannot insert, see or fix a diagram.

**Approach:** Plain-text Markdown on paste is converted by a new session+CSRF server endpoint that runs internal/doc's canonical parser (through a domain module); clipboard HTML is cleaned in an inert document and parsed by the editor schema. Mermaid stays a `codeBlock` with `language: "mermaid"` (no new doc type, AD-9 already says so); its node view adds Source and Diagram views and renders the diagram with the self-hosted `mermaid` package (securityLevel strict) inside the existing opaque-origin `/html-preview` sandbox frame.

## Boundaries & Constraints

**Always:**
- The working tree holds other finished, uncommitted work (uploads, templates). Edit on top of it; never stash, revert, reset, check out or reformat unrelated files. Do not commit, push, deploy or change issue statuses.
- `internal/adapter/http` may not import `internal/doc` (internal/archtest): reach the parser through a domain module (put a small exported function in `internal/kb`, documented as serving page, issue and comment editors).
- No outbound calls from the server; mermaid is self-hosted (npm, exact pinned version, emitted under `assets/`), loaded only when a diagram renders, never in the main bundle. Do not change the app CSP or the `/html-preview` CSP; if mermaid cannot run under them, stop and report.
- Untrusted diagram source runs only inside the sandboxed frame (`sandbox="allow-scripts"`, no same-origin); the parent accepts only well-formed, bounded messages from that frame's window with origin `null`; error text renders as text.
- History previews and diffs (`HTMLPreviewContext` false) show Mermaid source only; no frame.
- Keep current paste behaviour: file/image paste and drop (editor/files.ts), lone https image URL and video links (schema/media.ts), code blocks take pasted text literally, internal editor copy/paste (`data-pm-slice`), fresh block ids (schema/blockId.ts transformPasted).
- UI uses DESIGN.md tokens only (no new colour values); copy follows EXPERIENCE.md voice.
- Run only one e2e run at a time in this checkout; `make build` before `scripts/dev.sh e2e <spec>`. Run only nearby tests (`go test ./<pkg>/...`, single vitest files, single e2e specs); no full `dev check`.

**Never:** a new doc block type or SQL schema change for Mermaid; a CDN; server-side HTML parsing; resolving issue keys or page paths in pasted Markdown (nil resolver: unresolved targets stay plain links/text); weakening either CSP or the frame sandbox; touching templates/uploads features beyond what wiring requires.

## I/O & Edge-Case Matrix

| ID | Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----|----------|--------------|---------------------------|----------------|
| P1 | Markdown text paste | text/plain `# T\n\n- a\n- b\n\n\`\`\`go\nx\n\`\`\`\n\n\| a \| b \|\n\|---\|---\|\n\| 1 \| 2 \|\n\n[x](https://e.com)`, no HTML, caret in empty paragraph | heading, bullet list, code block (go), table, paragraph with link; fresh unique UUIDv7 ids; same after save+reload | none |
| P2 | Plain text paste | `hello\nworld` | default ProseMirror plain-text paste (no server call) | none |
| P3 | Server unavailable | Markdown text, endpoint fails/times out | text pasted as plain text at the paste position | no error shown |
| P4 | Web HTML paste | `<h2 style="color:red" class="x">T</h2><p><span style="font-family:Comic">a <b>b</b> <a href="javascript:alert(1)">bad</a> <a href="https://e.com">ok</a></span></p><ul><li>i</li></ul><script>window.__pwned=1</script><img src="x" onerror="window.__pwned=1">` | heading 2, paragraph with bold and only the https link, bullet list; no style/class/font kept; script never runs (`__pwned` unset) | unsafe parts dropped silently |
| P5 | Editor-styled HTML (VS Code) | text/html only div/span/br with styles; text/plain is Markdown | Markdown path (P1 result) | — |
| P6 | Code block target | caret in code block, Markdown or HTML | literal text inserted, no conversion | — |
| P7 | Internal copy/paste | HTML with `data-pm-slice` | unchanged existing behaviour, fresh ids | — |
| M1 | Markdown round trip | ```mermaid fence with flowchart, `%%` comment, blank lines, trailing spaces, `-->>`, quotes, a ``` run inside | codeBlock{language:mermaid} with exact source; ToMarkdown gives canonical fence (longer fence when needed); fixed point | — |
| M2 | Agent input | `~~~mermaid` fence | canonical ```mermaid output | — |
| M3 | Id preserved | Replace with edited Mermaid source at same index | block keeps its id | — |
| M4 | MCP and save | kb_update_page / issue_update_description with Mermaid, then read; page version read | source byte-exact in Markdown and tree | — |
| M5 | Insert and render | `/` → Mermaid diagram, type `flowchart TD\n A-->B`, choose Diagram | SVG renders inside the sandbox frame; source preserved after save+reload; read mode shows diagram | — |
| M6 | Invalid source | `flowchart TD\n A-->` | inline `role="alert"` error with mermaid's message and (edit mode) an "Edit source" button that shows Source and focuses it; fixing source then Diagram renders | — |
| M7 | Sandbox | rendered diagram frame | iframe `sandbox="allow-scripts"`, src `/html-preview`, no same-origin; source `<script>`/`</script>` cannot escape the generated document | — |

</intent-contract>

## Code Map

- `internal/doc/markdown_in.go`, `markdown_out.go` -- `FromMarkdown(md, nil)` / `ToMarkdown`; fenced code already keeps `language` and exact text (see `testdata/corpus/code.md`, which already has one mermaid fence). Expect no parser change; add tests.
- `internal/doc/corpus_test.go` -- golden corpus layout: `testdata/corpus/<case>.{md,json}`, `agent/`, `idpreserve/<case>/{old.json,new.md,want.json}`; `DOC_CORPUS_UPDATE=1` regenerates json.
- `internal/doc/browser_test.go` + `web/e2e/editor-fixtures.spec.ts` -- browser fixtures written to `testdata/corpus/browser/<name>.json` by the e2e spec; add a `mermaid` fixture built through the `/` menu.
- `internal/kb/markdown.go` -- kb's Markdown helpers; add the exported paste conversion (tree JSON with fresh ids via `doc.FromMarkdown(md, nil)` + `doc.MarshalJSON`).
- `internal/adapter/http/files.go:52` `uploadFile` -- pattern for a POST with session + CSRF outside `/cmd`; `api.go` `routes`, `maxBody`. Add `POST /api/v1/paste/markdown` (raw body = Markdown, `MaxBytesReader`), answer `{"doc": <tree>}`; tests in `internal/adapter/http/*_test.go` (401 without session, 403 without CSRF, 200 shape, too large).
- `internal/adapter/http/server.go:95` -- `/html-preview` shell and its CSP: receives `{source, automatic}` by postMessage, `document.write`s source, reports height when `automatic`. Reuse unchanged.
- `internal/adapter/mcp/kb.go:271` `markdownHelp` -- add one sentence: a ```mermaid fenced block is a Mermaid diagram, kept as written. MCP round-trip tests live in `internal/adapter/mcp/*_test.go`.
- `web/src/data/client.ts` `postRaw` -- use it for a new `markdownToDoc(markdown, signal)` data function (vitest beside it).
- `web/src/editor/Editor.tsx` -- add prop `pasteMarkdown?: (markdown: string, signal: AbortSignal) => Promise<Doc>`; hosts `features/kb/PageScreen.tsx`, `features/issues/IssueScreen.tsx`, `features/issues/Timeline.tsx` (comment editors) pass the data function. Register the new paste extension after `FileUploads`.
- `web/src/editor/files.ts` (paste/drop, in-flight mapping via plugin state), `schema/media.ts` (lone URL pastes), `schema/blockId.ts` (fresh ids), `schema/marks.ts` Link (`safeURL` on parse), `schema/table.ts` fixPasted -- existing paste pieces to keep working.
- `web/src/editor/nodes/HTMLBlockView.tsx` `Preview` -- frame handshake, 5 s ready timeout, height validation; extract into a shared preview-frame component used by HTML and Mermaid.
- `web/src/editor/nodes/CodeBlockView.tsx`, `schema/codeBlock.ts` `LANGUAGES`, `slash.ts` `SLASH_ITEMS` -- Mermaid view branch, `Mermaid` language option, `/` item.
- `web/src/editor/editable.ts` -- `useEditable`, `useHTMLPreviewAllowed` (false in history/diff).
- `web/src/ui/tokens.css`, `ui/theme.ts` -- `data-theme` on `<html>`; read token values with `getComputedStyle` for mermaid `theme: 'base'` themeVariables.
- `web/vite.config.ts` -- dev proxy already includes `/html-preview`.
- Docs: `README.md` (editor features), `ARCHITECTURE-SPINE.md` AD-8 (paste route), AD-9 (Mermaid), AD-35 (Mermaid rendering), `DESIGN.md:1013`, `EXPERIENCE.md:488-489` and its copy table (~line 122), `prds/.../prd.md` FR-28/FR-30 and §7.1 row ("Could" → in v1 per owner decision 2026-12-13).

## Tasks & Acceptance

**Execution:**
- [x] Before any dependency change, record `ls -l bin/nucleus` and `du -sk internal/adapter/http/dist` after a `make build` of the current tree, for the size report.
- [x] `internal/kb/markdown.go` (or new `internal/kb/paste.go`) -- exported `PasteMarkdown(md string) (json.RawMessage, error)`: canonical tree, fresh ids, nil resolver -- AD-8 single parser.
- [x] `internal/adapter/http/api.go` + new handler -- `POST /api/v1/paste/markdown`, session + CSRF like `uploadFile`, body limit, AD-18 errors; tests.
- [x] `testdata/corpus/mermaid.{md,json}`, `testdata/corpus/agent/mermaid-tilde.{md,json}`, `testdata/corpus/idpreserve/mermaid-edit/` -- M1-M3.
- [x] MCP tests -- M4: page write/read, issue description write/read, and a page version read keep Mermaid source exactly; `markdownHelp` sentence.
- [x] `web/package.json`/lockfile -- add `mermaid` (exact version) as a dependency; import only `mermaid/dist/mermaid.min.js?url` (an asset URL), never the module.
- [x] `web/src/editor/mermaid.ts` -- `isMermaid(language)` and `mermaidDocument(source, opts)`: a full HTML document that loads the script by absolute URL, initializes `{startOnLoad:false, securityLevel:'strict', theme:'base', themeVariables from tokens}`, renders, and posts `{type:'nucleus-mermaid', ok:true}` or `{type:'nucleus-mermaid', error}` (string, truncated) to the parent; payload JSON with `<` escaped; vitest.
- [x] `web/src/editor/nodes/PreviewFrame.tsx` (new) + `HTMLBlockView.tsx` -- shared frame; HTML block behaviour unchanged (existing editor.spec HTML tests must pass).
- [x] `web/src/editor/nodes/CodeBlockView.tsx` (+ `editor.css`) -- Mermaid branch: header keeps language picker and Copy, adds a Source/Diagram toggle (buttons with `aria-pressed`, in a labelled group); Diagram hides the source `<pre>` (kept in DOM for ProseMirror) and shows the frame (`title="Mermaid diagram"`, sized by height reports); status "Rendering diagram…", ready-timeout "Diagram could not load." with Retry, empty source "Empty diagram" note, error alert per M6. Edit mode: starts in Diagram when source is non-empty, Source when empty; caret entering the block switches to Source. Read mode: Diagram by default, toggle available. History: source only.
- [x] `web/src/editor/schema/codeBlock.ts`, `slash.ts` -- `Mermaid` language option; `/` item "Mermaid diagram" (Blocks group) inserting `codeBlock{language:'mermaid'}` like the Code block item.
- [x] `web/src/editor/paste.ts` (new) + `Editor.tsx` -- extension with `transformPastedHTML` (inert `DOMParser` document; remove script/style/link/meta/noscript/template/iframe/frame/object/embed/svg/math/canvas/audio/video/form controls/comments; `style` reduced to font-weight/font-style/text-decoration only; `class` kept only for `language-*`) and `handlePaste` (editable, has clipboardData, not in a code node, not `data-pm-slice`/structured HTML, text looks like Markdown, host gave `pasteMarkdown` → prevent default, map the selection range through later transactions in plugin state, call the converter with a 5 s timeout, then restore the mapped selection and insert via `view.pasteHTML(serialized converted fragment)`; on failure `view.pasteText(text)`); also an `img[src]` parse rule for https-only sources in `schema/media.ts` if it fits cleanly. Vitest for the Markdown detector, the structure check and the cleaner.
- [x] `web/src/data/*` -- `markdownToDoc`; hosts pass it.
- [x] E2E: new `web/e2e/paste.spec.ts` (P1, P2, P4, P5, P6 in a page; P1 in an issue description; save and reload) and `web/e2e/mermaid.spec.ts` (M5, M6, M7, read mode render, history shows source), plus the `mermaid` browser fixture in `editor-fixtures.spec.ts`. Follow existing helpers (`editor-helpers.ts`, `kb-helpers.ts`, `skipIn(page, 'firefox', …)` for synthetic paste).
- [x] Docs listed in the Code Map; record the build size delta in Implementation Notes.

**Acceptance Criteria:**
- FEN-83: WHEN a user pastes Markdown text into a page, issue description or comment editor, the editor shall insert the blocks internal/doc's parser produces, with fresh ids, kept through save and reopen.
- FEN-83: WHEN a user pastes web HTML, the editor shall keep supported blocks and marks and drop styles, classes, fonts, unsafe links and scripts without executing anything.
- FEN-83: WHEN the clipboard holds neither Markdown nor structured HTML, or conversion fails, the editor shall paste plain text.
- BEN-55: WHEN Mermaid content is written through the editor, MCP or Markdown, the system shall store and return it as a fenced `mermaid` block with byte-exact source, including in versions.
- FEN-85: WHEN a Mermaid block shows its Diagram view, the system shall render it inside the sandboxed opaque-origin preview frame with securityLevel strict, loading mermaid from the app's own assets only then.
- FEN-85: IF the source is invalid, THEN the block shall show an accessible inline error the user can act on to correct the source.

## Implementation Notes

- Build size, `make build` before and after adding mermaid 12.4.1: `bin/nucleus` 20,675,282 → 26,504,034 bytes (+5,828,752, +28%); `internal/adapter/http/dist` 1,736 → 7,372 KB. The main bundle grew by about 11 kB (1,590.5 → 1,601.8 kB) and does not contain mermaid; mermaid is one separate asset, `assets/mermaid.min-<hash>.js` (5,757,583 bytes), fetched only by a frame that draws a diagram.
- Clipboard HTML: inline `style` attributes are renamed inside tags before the inert parse, because browsers check them against the app CSP even in inert documents (WebKit for DOMParser, Chromium for ProseMirror's detached document) and report a violation each. Bold, italic and strike-through styles become `strong`/`em`/`s` elements; no style attribute reaches the editor.
- Mermaid view state: edit mode starts on Diagram for a non-empty block and on Source for an empty one (also when switching from read to edit mode).

## Plan Change Log

## Review Triage Log

### 2026-12-13 — Review pass
- verdicts: 11 findings — high 0, medium 5, low 6, false 0, maybe-false 0
- findings:
  - `[medium]` `[patch]` Theme change did not redraw a drawn diagram (frame posts source once; keyed on source only) — MermaidDiagram now keyed on theme key + source.
  - `[medium]` `[patch]` Non-numeric or element-implied font-weight (inherit, var(), Chrome's inline 600 on h1-h6/th) added spurious bold marks — isBold accepts only bold/bolder/>=600, no wrapper on h1-h6, th, b, strong; vitest added.
  - `[medium]` `[patch]` `data-pm-slice` substring skipped all cleaning for other ProseMirror apps' copies — cleaner always runs (keeps data-* and language-* classes the parse rules read); editor.spec internal copy/paste passes.
  - `[medium]` `[patch]` https `<img>` rule turned 1x1 tracking pixels and spacers into image blocks — width/height <= 2 refused; vitest added.
  - `[medium]` `[patch]` Select-all (AllSelection) then paste Markdown skipped conversion — AllSelection accepted and restored; vitest added.
  - `[low]` `[reject]` Pending paste dropped when the editor leaves edit mode within 5 s — dropping is the right outcome once the editor is read-only; window is under a local round trip in practice.
  - `[low]` `[reject]` MAX_MARKDOWN compares UTF-16 length with a byte limit — non-ASCII text over 4 MiB still falls back to plain text after the server's 413; rare and graceful.
  - `[low]` `[patch]` README and EXPERIENCE claimed Word lists survive paste — "Word" removed from both.
  - `[low]` `[patch]` DESIGN said 12.5px for "Rendering diagram…" while the shared status style is 12px — DESIGN now names the shared HTML-block status style.
  - `[low]` `[patch]` AD-18 named only cmd POSTs and GET reads — one sentence added naming the upload and paste POSTs.
  - `[low]` `[patch]` A non-empty Mermaid block mounting with the caret inside started on Diagram, hiding typed text — starts on Source when editable and the caret is inside.
- extra (main session): the style-attribute rename also rewrote "style" inside attribute values (title, alt) — restored after parse; vitest added.

## Auto Run Result

Status: built

- Summary: Markdown paste converts through `POST /api/v1/paste/markdown` (kb.PasteMarkdown, internal/doc parser, nil resolver); clipboard HTML is cleaned in an inert document and parsed by the schema; Mermaid stays `codeBlock{language:"mermaid"}`, rendered by self-hosted mermaid 12.4.1 (securityLevel strict) inside the `/html-preview` opaque-origin sandbox, with Source/Diagram views and an inline error.
- Review: 9 patches (5 medium, 4 low) plus 1 main-session patch; 0 deferred; 2 low rejected (reasons above).
- Follow-up review recommended: true — five medium findings were patched; the unverified risk is the paste cleaner's interaction with real-world clipboard HTML (Google Docs, Chrome inline styles) beyond the synthetic e2e cases.
- Verification: go test doc/kb/adapter/http/adapter/mcp/archtest ok; vitest src/editor + data/paste 100 passed; typecheck, oxlint, stylelint clean; e2e after make build: mermaid 16 passed, paste 24 passed/8 skipped (Firefox synthetic paste), editor 140 passed/8 skipped, editor-fixtures 32 passed/12 skipped (pre-patch run; fixture unchanged).
- Size: bin/nucleus 20,675,282 -> 26,504,034 bytes (+5.8 MB); dist 1,736 -> 7,372 KB; main JS +11 kB.
- Residual risks: binary +28%; first diagram fetches 5.8 MB; Firefox paste not covered by e2e; not committed (orchestrator commits).

## Design Notes

- Why codeBlock+language: AD-9 already defines Mermaid as a fenced `mermaid` code block, the corpus already round-trips it, and switching the language picker to/from Mermaid is free. The node view branches on `isMermaid(node.attrs.language)` (case-insensitive).
- Why `pasteHTML` for converted Markdown: it reuses ProseMirror's context-aware fitting, `transformPasted` (fresh ids, table fixes) and undo grouping; serialize with `DOMSerializer.fromSchema(schema)` into a `document.implementation.createHTMLDocument('')` container. The synthetic event carries no clipboardData, so the paste handlers (ours, files, image URL, video) decline it.
- Structured HTML: any of `h1-h6, ul, ol, table, pre, blockquote, a[href], img, hr, strong, b, em, i, code, s, del, mark` (ignoring a Google Docs `b[style*="font-weight:normal"]` wrapper). Markdown-looking text: a line that is an ATX heading, list or task item, fence, table separator row, blockquote, or contains `[text](url)`.
- The Mermaid frame document is built in the parent and sent as `source` to the existing shell with `automatic: true` (height reports); nothing in the shell changes.

## Verification

**Commands:**
- `go test ./internal/doc/... ./internal/kb/... ./internal/adapter/http/... ./internal/adapter/mcp/... ./internal/archtest/...` -- expected: pass
- `cd web && npx vitest run <each new or changed test file>` -- expected: pass
- `cd web && npm run typecheck && npx oxlint --deny-warnings && npx stylelint "src/**/*.css"` -- expected: clean
- `make build` then, one at a time: `scripts/dev.sh e2e paste.spec.ts`, `scripts/dev.sh e2e mermaid.spec.ts`, `scripts/dev.sh e2e editor-fixtures.spec.ts`, `scripts/dev.sh e2e editor.spec.ts` -- expected: pass (firefox synthetic-paste skips allowed as in existing specs)
- `go test ./internal/doc/ -run TestBrowserFixtures` after the fixtures run -- expected: pass
