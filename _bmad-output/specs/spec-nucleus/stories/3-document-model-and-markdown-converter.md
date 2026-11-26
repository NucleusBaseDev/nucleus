---
title: 'Document model and Markdown converter'
type: 'feature'
created: '2026-11-26'
status: 'done'
baseline_commit: 'c70734495dffbe1e02c10897639a3750a7efb6d0'
route: 'dispatch'
review_loop_iteration: 0
context:
  - '{project-root}/_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md'
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** Pages and issue descriptions need one storage format and one Markdown dialect that agents can read and write with no loss. Without it, the editor (story 4) and the MCP tools (story 11) would each invent their own.

**Approach:** Build `internal/doc` as a pure Go package (no I/O). It holds the versioned Nucleus block tree (ProseMirror-shaped JSON, a UUIDv7 id on every block), a registry where every block and inline type declares its Markdown projection, and the one converter between the tree and canonical Markdown (built on goldmark + GFM). A golden corpus in `testdata/corpus` proves both directions plus block-id preservation (CAP-6, AD-7..AD-9).

## Boundaries & Constraints

**Always:**
- Tree: `{schemaVersion, content:[block]}`; block `{type, attrs:{id,…}, content?}`; text `{type:"text", text, marks?}`. Every block has a canonical UUIDv7 `attrs.id`; inline nodes have none. `ParseJSON` validates against the registry and rejects unknown types, attrs or marks with a `validation`-shaped error.
- Blocks: paragraph, heading 1–6, bullet / ordered / task list (nested), blockquote, horizontal rule, table (header row, inline-only cells, `<br>` for line breaks), code block (language attr, content byte-exact), callout, toggle, image, attachment, video embed.
- Inline: text, hard break, page link, section link, issue reference. Marks: bold, italic, strike, code, highlight (`==x==`), link.
- Projections (AD-9): page link `[text](nucleus://page/<id>)`; section link `[text](nucleus://page/<id>#<blockId>)`; issue `[KEY](nucleus://issue/<id>)`. Image: `![alt](url)`; an uploaded image's url is `nucleus://file/<id>`. Attachment (reference type): `:::attachment{id=<fileId>}` plus a read-only preview line. Video embed: a paragraph holding only a YouTube, Vimeo or Loom URL becomes an embed and projects back to that bare URL; other bare URLs stay links.
- On write, `nucleus://issue/<KEY>` and `nucleus://page/<path>` targets resolve to ids through a `Resolver` interface that the caller passes in. An unresolvable target stays a plain link.
- `ToMarkdown` output is canonical: `FromMarkdown(ToMarkdown(t))` equals `t` apart from ids, and `ToMarkdown(FromMarkdown(m))` is a fixed point after one pass.
- `Replace(old, newMarkdown)` keeps block ids per AD-8: an LCS over (type, normalized text), plus a same-index same-type in-place edit, keeps the id; other blocks get new ids.
- A type registered with no projection, or with no corpus case, fails `go test`.
- Raw HTML from agents is never kept: it is dropped or escaped to text.

**Never:** No storage tables, HTTP endpoints, paste endpoint, TipTap code, section API (AD-31, story 11) or Mermaid rendering in this story. A Mermaid fence is a plain code block.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----------|--------------|---------------------------|----------------|
| Round trip | each corpus `.json` | `ToMarkdown` equals its paired `.md` byte for byte; parsing that back gives the tree minus ids | N/A |
| Agent Markdown | non-canonical `.md` (`*` bullets, setext headings, `__bold__`) | parses to the intended tree; re-renders canonically | N/A |
| Code exactness | code with tabs, trailing spaces, backticks, blank lines | content byte-identical both ways | N/A |
| Id kept | replace with one paragraph edited and one inserted | unchanged and edited-in-place blocks keep ids; inserted block gets a new id | N/A |
| Id moved | blocks reordered | LCS-matched blocks keep ids | N/A |
| Reference omitted | Markdown write without an existing `:::attachment` | block dropped from the tree; the entity is untouched (doc never deletes) | N/A |
| Key link | `[ENG-7](nucleus://issue/ENG-7)` | resolved to the issue id via `Resolver` | unresolved → plain link |
| Raw HTML | `<script>`, `<b>` in Markdown | not stored as HTML | N/A |
| Bad tree | unknown type, missing or bad id | — | `validation` error naming the node path |

**Decisions (owner, 2026-11-26):**
- Callout projects as a GitHub alert, `> [!TYPE]` with a `type` attr (NOTE, TIP, IMPORTANT, WARNING, CAUTION; default NOTE).
- Toggle projects as `<details><summary>Title</summary>` … `</details>`, the only raw HTML the dialect keeps. The summary is inline content, the body is blocks.
- A bare `PREFIX-N` in prose stays plain text; only an explicit `nucleus://issue/…` link becomes an issue reference.
- Empty paragraphs and empty list items are kept: an empty paragraph projects as a line holding only `&nbsp;`, and an empty list item as `- &nbsp;` (or its ordered or task form). Reading these back gives the empty block again (owner, 2026-11-26).

</frozen-after-approval>

## Code Map

- `internal/doc/` -- new package; must stay pure (no I/O), so the architecture test needs no new edge.
- `internal/archtest/arch_test.go` -- `doc` is already a node in the edge table; domain modules → `doc` is allowed.
- `go.mod` -- add `github.com/yuin/goldmark v1.8.7` (spine Stack).
- `testdata/corpus/` -- new: `<case>.json` + `<case>.md` pairs; `idpreserve/<case>/{old.json,new.md,want.json}`; `agent/<case>.md` + `<case>.json` for non-canonical input.

## Tasks & Acceptance

**Execution:**
- [x] `internal/doc/tree.go` -- node types, `schemaVersion`, `ParseJSON`/`MarshalJSON`, validation, id assignment -- AD-7.
- [x] `internal/doc/registry.go` -- block, inline and mark registry with its projection kind -- AD-9.
- [x] `internal/doc/markdown_out.go` -- `ToMarkdown`, canonical rules (escaping, `-` bullets, ATX headings, fence length longer than any backtick run in the code) -- AD-8.
- [x] `internal/doc/markdown_in.go` -- `FromMarkdown(md, Resolver)` on goldmark + GFM with highlight, directive, callout, toggle and embed handling -- AD-8.
- [x] `internal/doc/replace.go` -- `Replace` with LCS id preservation -- AD-8.
- [x] `internal/doc/corpus_test.go` -- walks `testdata/corpus`, checks both directions, idpreserve and agent cases, and fails on a registered type without a corpus case.
- [x] `testdata/corpus/**` -- at least one case per block, inline and mark, nesting (lists in quotes, callouts and toggles), every matrix row.

**Acceptance Criteria:**
- Given the corpus, when `go test ./internal/doc/...` runs, then every case passes in both directions.
- Given a new type registered with no corpus case, when tests run, then they fail naming the type.
- Given a 10,000-word tree, when `ToMarkdown` then `FromMarkdown` run, then each takes under 100 ms on a dev laptop (benchmark).

## Verification

**Commands:**
- `make lint && make test` -- clean; corpus and architecture tests pass
- `go test -bench . ./internal/doc/` -- 10k-word conversions each under 100 ms

## Implementation Notes

- **Type names** are ProseMirror-style camelCase: `paragraph`, `heading{level}`, `bulletList`, `orderedList{start}`, `taskList`, `listItem`, `taskItem{checked}`, `blockquote`, `horizontalRule`, `table` > `tableRow` > `tableHeader`/`tableCell`, `codeBlock{language}`, `callout{type}`, `toggle` (first child `toggleSummary`, inline), `image{src,alt,title}`, `attachment{fileId}`, `videoEmbed{url}`; inline `text`, `hardBreak`, `pageLink{pageId,text}`, `sectionLink{pageId,blockId,text}`, `issueRef{issueId,text}`; marks `link{href,title}`, `bold`, `italic`, `strike`, `highlight`, `code` (canonical mark order). Every non-inline node, including list items, table rows/cells and the toggle summary, is a block with an id.
- **Inline references keep a `text` attr** (the label last written). `ToMarkdown` is pure and cannot look up titles or keys, so without it `FromMarkdown(ToMarkdown(t)) == t` could not hold. Renderers still show the target's current row (AD-9); the label is only the Markdown text.
- **`doc` cannot import `pipeline`** (arch test), so validation failures are `*doc.ValidationError{Path, Message}` with `Code() == "validation"`; adapters map it to the AD-18 error. Paths look like `content[2].content[0].attrs.id`.
- **`Validate` canonicalizes in place:** defaults filled, numbers become int, marks sorted, NUL and invalid UTF-8 become U+FFFD, code line endings become `\n`, image alt/title collapse to one line, and every inline container is replaced by what its own Markdown reads back as (repeated until the Markdown is stable). So `FromMarkdown(ToMarkdown(t))` equals any valid `t` minus ids,. Known limit: a code span holding `]:` inside a link label at the very start of a paragraph reads as a link reference definition.
- **Signatures:** `FromMarkdown(md, Resolver) (*Doc, error)` and `Replace(old, newMarkdown, Resolver) (*Doc, error)`: `Replace` needs the resolver too, since it parses. `Resolver` has `ResolveIssue(key)` and `ResolvePage(path)`; a nil resolver resolves only literal UUIDs. A section-link fragment must be a block id; heading-text anchors stay plain links (sections are story 11).
- **Canonical dialect choices:** bold `**`, italic `*`; nested emphasis alternates with `_` (`**bold _italic_**`), as does an emphasis run right after a closing run of the same character, so runs never merge into ambiguous `*****`. A word character that would stop a delimiter run from opening or closing (`a**(b)**c`) is written as a numeric character reference. Links whose text equals their http(s) href render as `<url>`; bare URLs in text are escaped (`https\://`) so GFM linkify does not change them. Adjacent lists of the same type alternate markers (`-`/`*`, `.`/`)`). Hard breaks are `\` + newline (`<br>` in table cells). Table alignment is not stored.
- **Attachment preview line** is `[attachment](nucleus://file/<id>) (read-only)` inside `:::attachment{id=…}` … `:::`. `Replace` drops directives whose file is not already in the old tree (references are edited only through their own commands); plain `FromMarkdown` keeps them, so callers creating content from scratch must validate file ids.
- **Toggles and directives** are parsed as single-line marker blocks that the converter pairs among siblings of one container, so nesting follows Markdown containers. goldmark offers each line to the outermost open container first, which broke a container-parser approach.
- **Empty blocks** (owner decision): an empty paragraph renders as a line holding only `&nbsp;`, an empty list item as `- &nbsp;` / `1. &nbsp;` / `- [ ] &nbsp;`. A paragraph whose only content is one unmarked U+00A0 reads back as empty (and `Validate` makes it empty), and an empty list or task item is one holding a single empty paragraph (ProseMirror form). Every `listItem` and `taskItem` starts with a paragraph: `Validate` gives a content-less item an empty paragraph (with a new id) and rejects one starting with another block; `FromMarkdown` prepends an empty paragraph to an item that starts with another block (`- ```…`). Other NBSPs stay text.
- **Lossy by design:** leading/trailing hard breaks, whitespace at line edges, and whitespace-only text at a mark edge (it moves outside the mark); `Validate` canonicalizes these.
- **Id matching:** anchors are the common prefix and suffix plus an LCS over the middle. Unmatched blocks pair only inside the gap between two anchors: by position when the gap has the same length on both sides, otherwise by a word-overlap alignment (Jaccard >= 0.3, same type), so an inserted block never takes an edited block's id and a shifted container keeps its id and recurses into its children. Past 4M table cells there is no LCS; the whole middle is one gap. `Replace(nil, …)` treats old as empty.
- **Input cleanup:** CRLF and lone CR become LF; an unclosed `:::directive` is its own line only; `<details>`/`<summary>` may carry attributes (ignored); the content of inline raw-text elements (`<script>`, `<style>`, …) is dropped; a summary that reads as a block keeps its literal text.
- **Corpus layout:** `<case>.json` trees may omit ids (assigned on load); `idpreserve/*/want.json` uses `"new"` for a fresh id; `invalid/<case>.json` + `.err` cover the Bad-tree row. `DOC_CORPUS_UPDATE=1 go test ./internal/doc/` regenerates canonical and agent `.json` from the parser for review.
- **Extra tests:** every canonical case nested in each container type, every three-node combination of marks, and `FuzzFixedPoint` (seeded from the corpus; past failures kept as regressions in `internal/doc/testdata/fuzz`). The fuzz test asserts the spec's Markdown fixed point; a first pass over arbitrary input may still move whitespace out of a mark edge.

## Spec Change Log

## Review Triage Log
| # | Layer | Finding | Verdict | Evidence | Route |
|---|-------|---------|---------|----------|-------|
| 1 | edge | Unclosed `:::attachment` deletes everything after it | high | reviewer reproduced: the paragraph and heading after it were lost | patch |
| 2 | edge | Paragraph text with 4+ leading spaces or a tab renders as an indented code block | medium | reproduced; breaks the round-trip guarantee | patch (normalize in Validate) |
| 3 | edge, blind | Empty list items (and empty paragraphs) have no Markdown form and vanish on read-back | medium | `c.list` drops empty items; the editor creates empty blocks | intent gap resolved by the owner (`&nbsp;` marker); patch |
| 4 | edge, blind | Ordered `start` near 999999999 overflows the 9-digit marker | low | reproduced; a bound check in Validate is direct | patch |
| 5 | edge | `\|` in a table link title or autolink splits the cell | medium | reproduced; the table reads back as a paragraph | patch |
| 6 | edge, blind | CRLF input leaves `\r` in code blocks | medium | reproduced (`"x\r"`); the same doc with different line endings gives different trees | patch |
| 7 | edge | Toggle summary that parses as a block (`- a`) becomes empty | medium | reproduced | patch |
| 8 | edge, blind | `<details open>` and attributes are not recognized | medium | reproduced; goldmark's HTML block swallows the toggle | patch |
| 9 | edge | In-place pairing by absolute index gives an inserted block the edited block's id | medium | reproduced; AD-8 means same position relative to matches | patch |
| 10 | edge, blind | A container that both moves and has an edited child loses its own and its children's ids | medium | reproduced with an intro inserted above a list | patch |
| 11 | edge | `Replace(nil, …)` panics | low | one-line guard | patch |
| 12 | edge | `dropUnknownRefs` can leave an empty list item | low | follows from row 3 | with row 3 |
| 13 | edge, blind | `ParseJSON` accepts trailing `}`/`]` | low | `dec.More()` is false before a closing delimiter; direct | patch |
| 14 | edge | Protocol-relative and backslash hrefs pass `safeURL` | low | they are ordinary external links, which are allowed anyway; images on an HTTPS origin resolve to https | reject |
| 15 | edge | Image alt, link title and reference text whitespace collapses on read | low | Validate doesn't normalize what the parser normalizes | patch (with row 2) |
| 16 | edge | Adjacent same-mark text nodes and trailing spaces in stored trees differ from read-back | medium | spurious changes in Replace and diffs | patch (with row 2) |
| 17 | edge | Claim of lossless round trip is false for valid trees | high | rows 2, 3, 4, 5, 15, 16 together; spec requires `FromMarkdown(ToMarkdown(t)) == t` | patch via rows 2–16, plus fuzz (row 26) |
| 18 | blind | `go.sum` missing; bare `"uuid"` import | false | `go.sum` was left out of the review diff on purpose and has the entries; `uuid` is stdlib in Go 1.27 and builds | reject |
| 19 | blind | `NUL` accepted by Validate but rewritten on read | low | direct fix in Validate | patch |
| 20 | blind | Unhandled block type renders as empty | low | `renderBlock` default returns `""`; panicking is direct | patch |
| 21 | blind | Agents get no report of dropped content | low | needs a new API surface | defer |
| 22 | blind | `<script>`/`<style>` contents become visible text | medium | `raw-html.json` keeps `alert(1)` as text | patch |
| 23 | blind | Page autolink label is percent-encoded and keeps the fragment | low | direct decode and strip | patch |
| 24 | blind | No size or depth limits on agent input | medium (unverified) | recursion is unbounded; the MCP boundary (story 11) is where request size and depth limits belong | defer |
| 25 | blind | Table alignment lost | low | a documented canonical choice; alignment is not modeled | reject |
| 26 | blind | No tree → Markdown → tree fuzzer, and no `ParseJSON` fuzzer | medium | the strongest spec property is only fuzzed one way; rows 2–16 escaped | patch |
| 27 | blind | `markRank` is a linear search | low | at most 6 marks; no measurable cost | reject |
| 28 | blind | Test nits: ignored error, redundant condition, lenient fixture decode | low | direct corrections | patch |
| 29 | blind, vg | Benchmarks assert no time budget | low | budgets on shared CI runners are flaky; AD-26 says latency in CI is coarse only | reject |
| 30 | blind | Unrelated `Logo.tsx` change | false | already its own commit (`17318fc`) | reject |
| 31 | vg | Nil `Resolver` path never tested | medium | only benchmarks pass nil | patch |
| 32 | vg | Non-UUID section fragment staying a plain link is unpinned | low | no corpus case | patch |
| 33 | vg | Unsafe or empty image src being dropped is untested | low | no corpus case | patch |
| 34 | vg | LCS size-bound fallback is untested | low | a cheap test that guards a 1.6 GB allocation | patch |
