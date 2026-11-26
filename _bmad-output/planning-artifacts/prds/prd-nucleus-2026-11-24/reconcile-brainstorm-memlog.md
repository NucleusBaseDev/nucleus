# Reconciliation: brainstorm raw memlog vs PRD

- **Source:** `_bmad-output/brainstorming/brainstorm-selfhosted-lightweight-workspace-2026-11-22/.memlog.md` (raw log, 318 lines, cited as L<n>)
- **Compared against:** `brainstorm-intent.md`, `prd.md`, `addendum.md`, PRD `.memlog.md`
- **Excluded:** items the PRD memlog overrode with (change) or (decision) entries (built-in templates, staleness/archive, agent inbox, off-box backup, scoped/read-only tokens, folder/page grants, ai-readonly renamed to AI/Non-AI, and others); items the brainstorm itself rejected or superseded (Eisenhower view, seeded default org, editor modes, breadcrumbs, in-app AI triggers, auto-delete, OAuth in v1, offline in v1, Postgres in v1, OpenAPI viewer in v1).
- **Date:** 2026-11-25

**Total gaps: 26** (high 2, medium 12, low 12)

---

## High

### G1. Human-side write conflicts: "never lose data" is only half covered
- **Source (L84):** "No CRDT in v1: offline queue + per-page revision, 3-way text merge on conflict, never lose data (conflicting version kept in history)."
- **PRD:** FR-60 protects only *agent* writes from going stale. Nothing covers a human's continuous autosave (FR-66) landing after an agent write or another user's edit to the same page or issue. With no co-editing (§2.2) and 3-day versions, a stale human autosave could silently overwrite an agent write, or the reverse. Offline moved to v2, but the "never lose data, keep the conflicting version" rule was never re-applied to online concurrent edits.
- **Suggested placement:** §4.10 (new FR or a consequence on FR-66): a stale human save is never applied silently. It is merged, or the losing side is kept as a version, and the user is told. Also add it to the §9 Risks list.
- **Severity:** high

### G2. UI/UX craft as the #1 differentiator and the owner's top worry is flattened
- **Source (L20):** "Real concern/differentiator is UI/UX: customized, modern, classy, clean, very fast; main focus is UI." **(L249):** "most nervous about the UI, specifically the main work screen (projects and KB) and the admin settings screen." **(L250):** "design system + key screens designed before building ... mockup-first loop ... for Today, board, issue detail, KB page+sidebar, settings."
- **PRD:** §1 lists "fast, clean and modern, easy to use, AI" as equal peers. The priority order that intent §1 preserves (UI craft first) is lost, and so is the word "classy". The owner's named worry screens, and the list of key screens to mock up first, are absent. Addendum A2 says only "Design comes before build". §9 has "UI taste that agents may not reach" under review bandwidth, not as a risk of its own.
- **Suggested placement:** §1 Vision (state UI craft as the primary differentiator). §9 Risks (main work screen and settings screen as the top UX risk). Addendum A2 (mockup-first list: Today, board, issue detail, KB page + tree, settings).
- **Severity:** high

---

## Medium

### G3. Issue navigation details beyond Back
- **Source (L264):** "URL per issue so browser back works, board scroll/filter state restored on return, prev/next (J/K) through the current filtered set." (L268 later rejected only the breadcrumb.)
- **PRD:** FR-40 has Back and a URL per issue. It lacks restoring the board or list scroll position and filters on return, and J/K stepping through the filtered set.
- **Suggested placement:** §4.6 FR-40 consequences.
- **Severity:** medium

### G4. Single-key attribute shortcuts on the issue view
- **Source (L153):** "Attributes panel: inline edit plus single-key shortcuts (assign, label, priority) driven by Cmd-K."
- **PRD:** FR-41 says attributes are "edited in the sidebar". FR-55 is generic. There are no single-key attribute shortcuts.
- **Suggested placement:** §4.6 FR-41 or FR-55 consequences.
- **Severity:** medium

### G5. Wayfinding through accent and logo in the header
- **Source (L167):** "Wayfinding: project/workspace accent and logo show in header so you always know where you are."
- **PRD:** FR-74 lets admins set logos but never says where they appear or that they serve wayfinding.
- **Suggested placement:** §4.11 FR-74 or §4.12.
- **Severity:** medium

### G6. Main box visual composition and motion
- **Source (L256):** "Background/cover image knob shows through the main box margin and left area behind an elevated rounded content box; spring-animated contract/expand; ... left area content depends on context ... with org/workspace switcher at top." (L258 corrected only where the KB tree sits.)
- **PRD:** FR-73 has cover and background images but not where they show. FR-78 and FR-79 lack the elevated rounded content box, the background showing through the margin, the animated expand and contract, and the switcher at the top of the global area.
- **Suggested placement:** §4.12 description, or addendum as a UX handoff note for DESIGN.md.
- **Severity:** medium

### G7. KB tree visual craft
- **Source (L145):** "folders sorted first with chevron+folder glyph and medium weight, pages with doc glyph and regular weight, thin indent guides, spring-animated expand, drag with drop-line, arrow-key navigation." (L143: "buttery flow".)
- **PRD:** FR-31 to FR-33 keep the glyphs, order, drop line and keyboard. They drop the weight difference, the indent guides and the animated expand. The intent doc had already dropped these.
- **Suggested placement:** §4.5 FR-31 consequences, or a UX handoff note in the addendum.
- **Severity:** medium

### G8. Custom attributes defined at org and workspace level, typed and capped
- **Source (L157):** user decision: "custom attributes added by admin at project, workspace or org level (applied at project level)". **(L158):** "ride the same org>workspace>project cascade (inherit + lock); limit v1 types (text, number, select, date, user) and cap count per project."
- **PRD:** FR-49 says only "A project admin can add custom attributes". The user's org and workspace definition levels, the cascade, the type list and the cap are lost. The intent's "admin-defined" summary was lossy.
- **Suggested placement:** §4.6 FR-49.
- **Severity:** medium (feature is Could)

### G9. Project templates are priced but have no FR
- **Source (L286):** "project-start templates". **(L288):** "project templates copy statuses, folders, pages."
- **PRD:** §7.1 lists "Could | Project templates | 3" but no FR defines it. The PRD memlog (change) dropped only built-in *page* templates.
- **Suggested placement:** §4.3 (new Could FR), or remove the row from §7.1.
- **Severity:** medium

### G10. Agents attaching images and diagrams
- **Source (L283):** "everything done with AI documented with images or diagrams inside the app."
- **PRD:** FR-58 and FR-59 give agents no way to upload an image or attachment. Mermaid is Could and is user-facing only.
- **Suggested placement:** §4.9 FR-58 (attachment or image upload tool), or §7.2 if deliberately out.
- **Severity:** medium

### G11. Access token must never go in the URL
- **Source (L190):** "Claude custom connectors support ... a static credential (API key/bearer token in a header, beta, entered once by an org owner); token-in-URL discouraged."
- **PRD:** FR-57 uses a bearer header but does not forbid tokens in query strings, where they leak into logs and history. Addendum A1 also omits that Claude's static-header support is beta and set by an org owner, which matters if the owner relies on claude.ai.
- **Suggested placement:** §4.9 FR-57 consequence (a token in a URL is refused). Addendum A1 note.
- **Severity:** medium

### G12. Cannot delete the last done-category status
- **Source (L162):** "deleting a status requires reassigning its issues; cannot delete the last done-category status."
- **PRD:** FR-44 keeps the reassignment rule but not the last-done guard. Today (FR-50) depends on the done category.
- **Suggested placement:** §4.6 FR-44 consequences.
- **Severity:** medium

### G13. Release criterion and first milestone
- **Source (L292):** "first milestone = AI reading and writing pages reliably". **(L311):** "v1 not shippable unless both [KB and issues] are complete."
- **PRD:** Addendum A2 has the v0 slice but neither the first-milestone definition nor the v1 ship gate. §7 has no exit criterion.
- **Suggested placement:** §7.1 (ship gate), addendum A2 (milestone).
- **Severity:** medium

### G14. Login visual direction not recorded for design
- **Source (L136):** "split layout, mint/green accent, big bold tight sans headline 'PLAN IT TRACK IT KNOW IT', tagline 'Your work has a home', PLAN/TRACK/KNOW icon row, huge faded wordmark, rounded card, theme toggle. Direction only."
- **PRD:** FR-82 covers only the mismatches. The PRD memlog calls the mockups "visual samples", which is not a rejection. The theme toggle on the login page, the accent and the typography are not recorded anywhere for DESIGN.md. Addendum A3 keeps only the taglines.
- **Suggested placement:** Addendum (UX direction note), plus a theme toggle consequence on FR-82.
- **Severity:** medium

---

## Low

### G15. Theme reset to instance default; WebP; system font
- **Source (L174):** "Reset at two levels: 'inherit from parent' and 'app default'". **(L175):** "Resize/compress ... (WebP) ... curated self-hosted fonts plus system font."
- **PRD:** FR-75 resets only to inherited. FR-73 resizes images but does not compress them, and does not list the system font as an option.
- **Placement:** §4.11 FR-73 and FR-75. **Severity:** low

### G16. Theme as a shareable JSON file; org-branded login URL
- **Source (L169):** "Theme as a single JSON file that can be shared/copied; org-branded login via per-org URL path."
- **PRD:** absent. These were ideas, never decided.
- **Placement:** §7.2 or Open Questions. **Severity:** low

### G17. Nucleus ships curated presets
- **Source (L173):** user decision: "predefined pretty/clean/modern themes".
- **PRD:** FR-75 says "start from a preset" but never says Nucleus ships a curated preset set.
- **Placement:** §4.11 FR-75. **Severity:** low

### G18. Backup as documented data ownership
- **Source (L129):** "Backup is not export: ... keep a documented one-file backup for data ownership."
- **PRD:** FR-83 writes to a directory. It does not say a backup is one portable, documented artifact the owner can carry away.
- **Placement:** §4.13 FR-83. **Severity:** low

### G19. Agent entries marked in the issue timeline; links as chips
- **Source (L154):** "links ... as consistent chips; activity and comments in one timeline with AI-originated entries marked."
- **PRD:** FR-48's timeline does not say agent entries carry the "User (Client)" label, though FR-70 does for workspace activity. Chips are not mentioned.
- **Placement:** §4.6 FR-48. **Severity:** low

### G20. Inline editing everywhere; page-switch expectation
- **Source (L39):** "optimistic UI with instant page transitions, inline editing everywhere". **(L43):** user decision: "Page switching may wait if not in browser cache."
- **PRD:** NFR-6 defers the targets. The user's stated tolerance (an uncached page switch may wait) and inline editing as a rule are not recorded.
- **Placement:** §5 NFR-6 note. **Severity:** low

### G21. Migration path for current tools
- **Source (L245):** "Obsidian notes are plain Markdown, ingestible via MCP by an agent; Apple Notes has no good export path - migration for it is manual."
- **PRD:** SM-1 requires no tasks left in Apple Notes or Obsidian but does not note that Apple Notes must be migrated by hand. The intent had it in §9.
- **Placement:** §8 SM-1 note or §9. **Severity:** low

### G22. Unadopted sidebar and navigation ideas
- **Source (L106, L139):** "Pinned 'currently open' shelf", "pinned 'on my desk' + recents on top, ... hover-peek preview, tabs/split panes."
- **PRD:** absent. These were sparks, neither adopted nor rejected.
- **Placement:** Addendum (UX idea backlog for bmad-ux). **Severity:** low

### G23. Parked anti-clutter mechanics not listed as parked
- **Source (L208 to L214):** Today cap, "Done items fade/collapse automatically; satisfying completion micro-animation", day-rollover review, all parked.
- **PRD:** §7.2 and FR-51 name only day-rollover. The completion micro-animation and done-fade (feel items) are not recorded anywhere.
- **Placement:** §7.2. **Severity:** low

### G24. Host CPU caveat
- **Source (L243):** "Oracle Always Free E2.1.Micro ... spec figures (1/8 OCPU, 1GB) not confirmed."
- **PRD:** NFR-1 assumes 1 full CPU. The owner owns idle reclamation, but the possible fractional CPU bears on the speed targets.
- **Placement:** §5 NFR-1 note or addendum A2. **Severity:** low

### G25. Issues linking to page sections
- **Source (L274):** "issues link to endpoints/spec sections."
- **PRD:** links target whole pages. Section (heading) anchors exist for agent reads (FR-58) but not for links.
- **Placement:** §4.5 FR-34. **Severity:** low

### G26. Cmd-K marked "essential" but priced as Should
- **Source (L41):** user decision: "Keyboard-first + Cmd-K essential."
- **PRD:** FR-54 is Should, following the coach's MoSCoW (L313), which the user accepted at L316 inside the 127 cap. This is consistent, but if Should items are cut under scope pressure (§9), Cmd-K would contradict the earlier user decision.
- **Placement:** §7.1 note. **Severity:** low
