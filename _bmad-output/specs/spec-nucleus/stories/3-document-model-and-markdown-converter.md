---
title: 'Document model and Markdown converter'
type: 'feature'
created: '2026-11-26'
status: 'draft'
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

</frozen-after-approval>

## Code Map

- `internal/doc/` -- new package; must stay pure (no I/O), so the architecture test needs no new edge.
- `internal/archtest/arch_test.go` -- `doc` is already a node in the edge table; domain modules → `doc` is allowed.
- `go.mod` -- add `github.com/yuin/goldmark v1.8.7` (spine Stack).
- `testdata/corpus/` -- new: `<case>.json` + `<case>.md` pairs; `idpreserve/<case>/{old.json,new.md,want.json}`; `agent/<case>.md` + `<case>.json` for non-canonical input.

## Tasks & Acceptance

**Execution:**
- [ ] `internal/doc/tree.go` -- node types, `schemaVersion`, `ParseJSON`/`MarshalJSON`, validation, id assignment -- AD-7.
- [ ] `internal/doc/registry.go` -- block, inline and mark registry with its projection kind -- AD-9.
- [ ] `internal/doc/markdown_out.go` -- `ToMarkdown`, canonical rules (escaping, `-` bullets, ATX headings, fence length longer than any backtick run in the code) -- AD-8.
- [ ] `internal/doc/markdown_in.go` -- `FromMarkdown(md, Resolver)` on goldmark + GFM with highlight, directive, callout, toggle and embed handling -- AD-8.
- [ ] `internal/doc/replace.go` -- `Replace` with LCS id preservation -- AD-8.
- [ ] `internal/doc/corpus_test.go` -- walks `testdata/corpus`, checks both directions, idpreserve and agent cases, and fails on a registered type without a corpus case.
- [ ] `testdata/corpus/**` -- at least one case per block, inline and mark, nesting (lists in quotes, callouts and toggles), every matrix row.

**Acceptance Criteria:**
- Given the corpus, when `go test ./internal/doc/...` runs, then every case passes in both directions.
- Given a new type registered with no corpus case, when tests run, then they fail naming the type.
- Given a 10,000-word tree, when `ToMarkdown` then `FromMarkdown` run, then each takes under 100 ms on a dev laptop (benchmark).

## Verification

**Commands:**
- `make lint && make test` -- clean; corpus and architecture tests pass
- `go test -bench . ./internal/doc/` -- 10k-word conversions each under 100 ms

## Implementation Notes

## Spec Change Log

## Review Triage Log
