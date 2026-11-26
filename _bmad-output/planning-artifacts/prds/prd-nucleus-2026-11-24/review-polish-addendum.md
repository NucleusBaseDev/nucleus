# Review polish: addendum.md (2026-11-25)

Lenses: structure, then prose (bmad-review). Reader: humans. Style guide: Microsoft Writing Style Guide. Baseline: 900 words.

Read: the addendum exists to give architecture and UX authors (and the PRD owner) the research and decided-but-downstream detail that the PRD cites by ID.
Structure model: reference document / appendix (independent sections cited by ID).

## Applied (10 edits)

| Pass | Where | Change |
|---|---|---|
| structure | Intro | Fragment became a full sentence; added that the PRD cites sections by ID (A1-A5). |
| structure | A2 host bullet | Added "(unconfirmed; see A5)" so the 1 OCPU figure links to the A5 caveat. |
| structure | A5 | Added "the shape A2 assumes" to close the A2 and A5 loop. |
| structure | A1 | Changed the "Note:" label to "Claude caveat:" so the paragraph says what it covers. |
| prose | A1 plan notes | Added missing verbs ("is available", "is reported as", "is unclear"). |
| prose | A1 sources | Fragment became a sentence: "The Claude Code and Cursor rows come from prior knowledge and were not re-verified." |
| prose | A2 | "Idle-reclamation risk is owned by the owner" became "The owner accepts the idle-reclamation risk." |
| prose | A2 | "keeps offline cheap" became "keeps offline support cheap". |
| prose | A3 | "None has been checked" became "None of these names has been checked". |
| prose | A4 | "set assign, label and priority" became "set assignee, label and priority"; Themes: "Images compressed" became "Images are compressed". |

## Considered, not applied

- PRESERVE: the A3 and A4 overlap (tagline, "Your work has a home"). It reinforces the point and serves different readers (naming vs UX).
- QUESTION: in the A1 table, does "—" in the No auth column mean "not supported" or "not checked"? A legend would help, but the meaning is a fact for the author to supply.
- QUESTION: A2 says "revision compaction". In the Glossary, a revision is the current-state marker and a version is a retained snapshot. Did you mean "version compaction"? Left unchanged because it may be a decision.

## Integrity

Section IDs A1-A5 and their headings are unchanged. All five source URLs, the research date, the table and every fact and decision are unchanged. No content moved into or out of prd.md. Glossary terms (instance, host, issue, label, KB) are kept.
