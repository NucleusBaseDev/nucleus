# Spine Pair Review — Nucleus

## Overall verdict
The spines provide detailed visual and behavioral guidance, and all three source journeys have named, numbered flows with climaxes and failure or edge paths. They are not yet a fully consistent implementation contract: the editor mode rules conflict internally and with the PRD, required administration and failure states remain undecided, and the dense hit-area geometry cannot meet its stated dimensions. The Core N lockup is explicitly specified as a single SVG, but its loader gap conflicts with the logo's own clear-space rule.

## 1. Flow coverage — strong

The PRD's UJ-1 “Vipin plans the day before work starts”, UJ-2 “Vipin plans a new app with an AI agent”, and UJ-3 “Arjun gets an account” each have a matching named protagonist, numbered sequence, climax and failure or edge path (PRD §2.4; EXPERIENCE.md:423–458). G1–G3 are disclosed as FR-only surfaces rather than named source journeys (EXPERIENCE.md:80–81).

## 2. Token completeness — adequate

Parsed the DESIGN YAML: all 235 color values are six- or eight-digit hex strings; 241 unique brace-wrapped DESIGN token references resolve. Contrast targets and measured light/dark combinations are stated (DESIGN.md:717–777). No missing color hex was found.

### Findings

- **[medium]** The 36px loader mark uses `{spacing.3}` (12px) as its lockup gap, while the logo's general rule requires 0.4 × mark size (14.4px) between mark and wordmark (DESIGN.md:570–575, 592–595; spacing value at :417). *Fix:* choose the loader-specific gap or amend the general clear-space rule, then align the SVG reference.

## 3. Component coverage — adequate

Compared visual and behavioral inventories by component and by equivalent grouped specifications. Most major components have substantive rules in both spines, including the loader, quick-add chip, tree, settings, editor and navigation (DESIGN.md:910–1041; EXPERIENCE.md:133–255).

### Findings

- **[medium]** Some named components lack an equivalent explicit contract on the other side: the visual “Confirmation dialog” has no Component Patterns behavior for focus entry, containment, cancel and return (DESIGN.md:1041; EXPERIENCE.md:224–255, 367–388); the behavior-only “Knowledge section” has no separately named visual component row, although its header is described within Rail (EXPERIENCE.md:213; DESIGN.md:910). *Fix:* add shared-name entries or explicit cross-references, including dialog behavior.

## 4. State coverage — thin

Walked the surface inventory against cold load, empty, failure, offline, focus and permission states. The global loader, empty/search states, access denial and reconnect patterns cover many surfaces (EXPERIENCE.md:52–81, 288–328), but some required experiences remain open.

### Findings

- **[high]** Non-root account administration and root's failed-backup notice have no decided destinations, despite required admin account management and a visible failed-backup state (EXPERIENCE.md:72–78, 562–563; PRD FR-8/9 and FR-83). *Fix:* commit reachable surfaces, permission rules, and failure/empty behavior for each before implementation.
- **[high]** The reconnect state says “Your changes are kept” while the handling of edits during disconnection remains open, and the v1 offline state is otherwise unsupported (EXPERIENCE.md:105, 314, 327, 568). This promises preservation without a save and recovery contract. *Fix:* decide local retention, save failure, reconnect/retry and focus/announcement behavior, then make the copy match.
- **[high]** Dense 28px tree rows and 36px menu rows are said to have non-overlapping 44px hit areas while neighboring rows split shared space at the midpoint (DESIGN.md:445–449, 856–857). At those pitches, midpoint splitting yields at most 28px or 36px per row, not 44px. *Fix:* increase row pitch or explicitly specify a smaller accepted target and the applicable spacing behavior.

## 5. Visual reference coverage — adequate

Inventoried nine files in `mockups/` and two in `imports/`; no `wireframes/` directory exists. All nine mockups are named in DESIGN's header and key screens are referenced at relevant sections; the header states that both spines win on conflict (DESIGN.md:703). The logo reference demonstrates single-SVG lockups with a single accessible name and the spine specifies Core N geometry, theme colors and reduced-motion loader behavior (DESIGN.md:570–595, 711–713; EXPERIENCE.md:243, 522–523; mockups/logo-n-options.html).

### Findings

- **[low]** `imports/login-sample-light.png` and `imports/login-sample-dark.png` are not named or linked in either spine. EXPERIENCE references “the owner's login sample” without identifying either file (EXPERIENCE.md:541). *Fix:* link both imports at Login or Inspiration and state the aspect each illustrates.
- **[low]** The selected Core N reference is identified in the header and YAML comment, but the Logo subsection points only to the key-screen mockups, not directly to N3 in `mockups/logo-n-options.html` (DESIGN.md:584, 703, 713). *Fix:* link the specific reference inline in the Logo subsection and name the selected option.

## 6. Bloat & overspecification — adequate

Detailed recipes are appropriate to a custom visual system. EXPERIENCE generally uses tables, though decision summaries and historical material duplicate active contracts.

### Findings

- **[low]** Three appended owner-decision sections restate current layout and history rules already carried in the active component and interaction sections (EXPERIENCE.md:630–645). The duplicated summaries increase the chance that later edits leave competing instructions. *Fix:* retain provenance in the memlog and link to the active rules, or keep a short decision index.

## 7. Inheritance discipline — thin

All seven listed frontmatter source entries resolve relative to their documents, and all eight unique brace-wrapped EXPERIENCE token references resolve to DESIGN YAML. PRD journey names match verbatim. Several substantive inherited and internal decisions conflict.

### Findings

- **[high]** The active Read and edit mode rule requires explicit Edit/Done, but the Editor section still states “no edit/view modes”; the source PRD also requires no mode switch. The PRD-deltas table does not identify this owner override (EXPERIENCE.md:194, 470–477, 544–556; PRD.md:292–297; .memlog.md, FEN-10 decision). *Fix:* remove the stale Editor sentence and record the approved FR-22 divergence in the PRD-deltas table for source reconciliation.
- **[medium]** The general changed-item rule says newer content never appears until Reload, while the reopened-issue rule replaces cached text automatically in read mode when there are no unsaved edits (EXPERIENCE.md:315, 321). *Fix:* state the conditions and precedence of automatic refresh versus the reload notice in one shared rule.
- **[medium]** `[ / ]` are assigned to panel toggles, but the shortcuts table also says the content-box shortcut is “not set” and E4 remains open (EXPERIENCE.md:31, 340, 358, 564). *Fix:* close E4 and remove the stale row.
- **[medium]** The PRD's Editor role is missing from the Members component's grant options, which list only Admin / Read-only (EXPERIENCE.md:234; PRD.md:176, FR-10). *Fix:* include Editor and the grantor's role ceiling, or document an approved deviation.

## 8. Shape fit — strong

DESIGN's canonical sections appear in order from Brand & Style through Do's and Don'ts (DESIGN.md:705–1076). EXPERIENCE includes Foundation, IA, Voice and Tone, Component Patterns, State Patterns, Interaction Primitives, Accessibility Floor and Key Flows, plus justified Responsive and Inspiration sections (EXPERIENCE.md:18–27, 83–133, 288–423, 460–468, 535–542). Appendices hold theme details, assumptions and decisions.

## Mechanical notes

- Sources resolve; no malformed color values or unresolved brace-wrapped token references were found in the parsed checks above. Alpha colors are intentional eight-digit hex.
- All source journey names are verbatim. The selected logo is N3; its single-SVG rendering, theme values, one-name/decorative accessibility rule and loader pulse/reduce-motion instruction are present in the spine and reference. This is a document/reference review, not a runtime or browser accessibility test.
- Mockups: `dark-themes-v2.html`, `key-board.html`, `key-first-run.html`, `key-issue.html`, `key-kb-editor.html`, `key-login.html`, `key-settings.html`, `key-today.html`, `logo-n-options.html`. Imports: `login-sample-dark.png`, `login-sample-light.png`. No wireframes directory.
- No Mermaid diagrams are present in the spines to validate.
