# Polish change log: prd.md

Date: 2026-11-25. Run of `bmad-review` with lenses structure, then prose (reader: humans; style guide: Microsoft Writing Style Guide). Edits applied directly to `prd.md`.

Read of the document: this PRD exists to help the owner and the downstream UX, architecture and story work agree on v1 scope and requirements. Structure model: requirements/reference document.

## Structure lens (4 edits)

| Location | Change | Reason |
|---|---|---|
| §4.6, after FR-49 | "Out of Scope (feature):" -> "Out of Scope:" | Match the label used by every other feature. |
| §4.8 Description | Removed the repeated 100 ms / 500 ms figures; now "within the targets below" | The same targets are stated in the §4.8 Feature-specific NFRs and NFR-4. Numbers unchanged there. |
| §11 | Moved the FR-62 linking entry after FR-52 | Index is now in FR order. |
| §11 | Removed a duplicate blank line | Formatting. |

## Prose lens (15 edits)

| Location | Change |
|---|---|
| §0 | "Features (§4) each group their functional requirements, numbered..." -> "Each feature in §4 groups its functional requirements, which are numbered..." |
| §1 | "when they need detail" -> "when it needs detail" (agreement with "every to-do") |
| §1, §2.1, §2.2 | "server" -> "host" where it meant the machine (Glossary: Instance/host) |
| UJ-3 | "can see into it" -> "can see into Arjun's organization" (ambiguous antecedent) |
| FR-9 | Untangled "reset the password of, and deactivate, users who..." |
| FR-13 note | "you and Arjun" -> "the owner and Arjun" (consistent voice) |
| FR-54 | "Ctrl-K elsewhere" -> "Ctrl-K on other platforms" |
| §4.10 Description | Dropped redundant "always" in "Every agent write always creates a version" |
| FR-81 | Split a run-on; the exception list now attaches to "every web-UI feature" |
| FR-83 | Rewrote the run-on statement into two sentences; same schedule, retention, format and no-downtime requirements |
| FR-84 note, §7.1 table | "off-box" -> "off-host" (matches §7.2, §9, Open Question 6) |
| §9 Prompt injection | "It is weakened" -> "This mitigation is weakened" (ambiguous antecedent) |

## Deliberately not changed

- FR-71 note is about version retention (FR-68), not the audit log, but Open Question 5 cites "FR-71 note"; left in place to keep the cross-reference.
- §4.11, §4.12, §4.13 have no "Realizes UJ-n" line; adding one would invent traceability.
- FR-24's tag format `[ASSUMPTION for check lists]` differs from `[ASSUMPTION: ...]`; left as is (tags not to be altered).
- Mixed "refused" / "rejected" across Consequences; read as synonyms but left to avoid shifting meaning.
- §6 "scheduled or recurring issues" is ambiguous next to due dates; left because clarifying it would change scope wording.
- UJ-2 "app" means software being built, not an instance; left.

## Verification

All FR-1..FR-84, NFR-1..NFR-16, UJ-1..UJ-3, SM-1..SM-3, SM-C1..SM-C2 references, section numbers, Open Question numbers 1-9, and every `[ASSUMPTION]` and `[NOTE FOR PM]` tag have identical counts before and after. YAML frontmatter unchanged.
