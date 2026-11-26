# Delivery Plan — Nucleus v1

## Gates (in order)

1. **Design before build.** DESIGN.md and EXPERIENCE.md exist, and the five key screens are approved before they are built: Today, board and list, issue detail, KB page with tree, and settings (one reusable layout for every cascade level, showing inherited, overridden and locked values). The approved mockups are `mockups/key-*.html` in the UX folder. *Status: met (UX spines final 2026-11-26).*
2. **First spike: the editor and the Markdown round trip** (CAP-5, CAP-6). It proves smooth typing on a 10,000-word page and passes the golden corpus. Both buttery typing and reliable agent writes depend on it.
3. **v0, the dogfood slice.** A single-user (root) vertical slice of the KB and issues:
   - install, root setup and sign-in (no role-granting UI)
   - folders and pages
   - a basic issue list, issue creation and statuses
   - links between issues and pages
   - basic version history, plus rejection of agent content writes against an outdated revision
   - access tokens, and MCP tools covering both
   - direct HTTPS, as the last step, for running on the Oracle VM with a domain (development runs on localhost HTTP)

   Stories keep the phone-viewport test run (AD-26), so layouts don't break at phone width. From v0 on, Nucleus's own development is tracked in Nucleus (SM-3).

   **After v0, in proposed order:**
   1. Agent reliability: section edits, revert, activity.
   2. Multi-user: accounts, the three roles, grant UI, permission matrix.
   3. The remaining Must features: Today, board, search, settings cascade, trash, audit, backup.
   4. Phone frame: tab bar, avatar sheet, bottom sheets.
   5. Themes and branding.
   6. Polish and key-screen sign-off, then v1.
4. **First milestone: agents read and write pages reliably.** The corpus passes, stale-write protection and section edits work, and every agent write is versioned and revertible (CAP-6, CAP-15, CAP-16).
5. **v1 release rule.** v1 ships only with both the KB and the issues features complete, and with the five key screens signed off (NFR-16). Themes and polish come after v0.

## Priorities and points

Points are rough relative sizes, not estimates. The 127-point cap is not binding: going over budget is allowed (OQ2, owner decision). The Editor role adds unpriced scope to Permissions.

| Priority | Area | Capabilities | Points |
|---|---|---|---|
| Must | Install, root and users | CAP-1, CAP-2 | 8 |
| Must | Permissions | CAP-3 | 10 |
| Must | Hierarchy and settings cascade, container trash | CAP-4, CAP-18 | 8 |
| Must | Editor and spec blocks | CAP-5, CAP-6 | 20 |
| Must | KB tree and backlinks | CAP-7, CAP-8 | 8 |
| Must | Issues: list, board, sidebar | CAP-10, CAP-11 | 14 |
| Must | MCP and access tokens | CAP-14, CAP-15, CAP-16 | 6 |
| Must | Versions, trash, AI and Non-AI tags, activity, audit | CAP-9, CAP-17, CAP-18, CAP-19 | 5 |
| Must | Search | CAP-13 | 8 |
| Must | Backup | CAP-22 | 3 |
| Must | Today | CAP-12 | 3 |
| Must | Mobile web for every feature | CAP-21 | unpriced |
| Must | Live updates | CAP-23 | unpriced |
| Should | Cmd-K (candidate for promotion to Must) | CAP-13 | 6 |
| Should | Themes, branding, presets | CAP-20 | 10 |
| Should | Comments and activity timeline | CAP-10 | 4 |
| Should | Solo mode | CAP-1 | 2 |
| Could | Custom attributes (org and workspace level only) | CAP-10 | 6 |
| Could | Mermaid block | CAP-5 | 3 |

## Risks to watch

| Risk | Mitigation / trigger |
|---|---|
| Markdown round-trip fidelity breaks agent writes | Golden corpus, built in the first spike |
| Typing feel and the smooth caret are hard to get right, and agents write the code | First spike, plus the Playwright typing-latency test |
| Permission bugs leak data on a public host | Generated permission matrix (NFR-10) |
| Prompt injection: an agent holds its user's full permissions | Versions, trash-only deletes, Non-AI tag, UI-only Non-AI changes and AI-tag removal. An agent can add the AI tag, which grants it no extra power. The 3-day history weakens this (OQ5) |
| Host loss destroys the data and every on-host backup | Copy backups off the host manually until OQ6 lands |
| Owner review bandwidth, for agent-written code and for UI taste | Design before build, plus owner sign-off |
| Scope growth (budget no longer caps it) | Gate order and the v1 release rule still decide what ships first |
| Latency over 100 ms accumulates silently | The latency exceptions register (NFR-6) makes every miss visible |
| Clutter from custom statuses, types and labels | Revisit if it shows up in real use |
| UI craft not reached on the main work screen and settings | Gate 1 and NFR-16 |
| Apple Notes has no good export, which delays SM-1 | Manual move. Obsidian Markdown comes in through MCP |
| Root's hidden membership is invisible to other orgs | Decide on disclosure before outside users join (OQ9) |
| Intended host (Oracle free tier) may be 1/8 OCPU and can be reclaimed when idle | NFR-1 is written for 1 CPU; the owner accepts the reclamation risk |
