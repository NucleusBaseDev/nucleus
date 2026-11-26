# Spine Pair Review — NUCLEUS (Nucleus)

Reviewer: rubric walker. Inputs: `DESIGN.md`, `EXPERIENCE.md`, `.memlog.md` (through entry at line 188), `../../prds/prd-nucleus-2026-11-24/prd.md`, `addendum.md`, `imports/*.png`, `.working/key-*.html` (the approved mocks; `.working/` links are treated as due to be rewritten to `mockups/`). Line numbers below are file lines.

## Overall verdict

The pair works as a contract. Every `{path.to.token}` reference resolves (DESIGN 447 refs / 198 unique, EXPERIENCE 9 / 8), all 199 colour tokens are valid hex, the three PRD journeys have full Key Flows, and the spines follow the latest memlog overrides (single-row rail footer, one light glow family, KB tree with no fill, whole-screen sign-in fade, no-timer Undo). Nothing is critical. The main risk for downstream use is the visual references: the surface inventory and most DESIGN component subsections still point at superseded explorations (`round3` / `round4`) or say "none" or "not mocked" for screens the approved `key-*.html` mocks now render. The second risk is changelog weight: retired values, "was X%" notes and memlog citations whose numbers drift run through both spines, so a consumer can pick up a dead value.

## 1. Flow coverage — strong

Checked: UJ-1, UJ-2 and UJ-3 from PRD §2.4. Each has a named protagonist, numbered steps, a **Climax** beat and a failure or edge path (EXPERIENCE 328–361). Install/first run, search and trash/audit/backup have no journey; the spine says so as closure gaps G1–G3 (line 82), following the owner's decision (memlog line 83).

### Findings
- **low** UJ-3 step 1 still tags root's create-user surface as "[surface: E2]", but E2 is partly closed: root uses Instance settings › Users (EXPERIENCE 354 vs 381; `.working/key-settings.html` §6). *Fix:* cite Instance settings › Users and the mock frame.
- **low** UJ-1 step 3 depends on E5 (which project gets a Today quick-add issue), and with All workspaces on (step 2) that is the hardest case. The assumption "lands in the Life project" has no rule a story can implement (EXPERIENCE 332, 384). *Fix:* decide E5 before stories, or state an interim rule (for example, the last-opened project in the workspace group the cursor is in).

## 2. Token completeness — adequate

Checked by script: every `{…}` reference in both spines against the DESIGN frontmatter (0 unresolved); every `colors.*` value against `#RRGGBB` / `#RRGGBBAA` (0 invalid); light/dark pairing (19 light-only, 20 dark-only). Also spot-checked contrast ratios against the stated values.

### Findings
- **high** The light focus ring has no contrast target and fails 3:1. `focus-ring` `#5FD3C1` on `box` `#FFFFFF` measures 1.81:1. It is the focus indicator for the whole product ("never removed", EXPERIENCE 213) and WCAG 1.4.11 calls for ≥ 3:1. Neither contrast table lists it (DESIGN 612, 641–692). *Fix:* add the focus ring as a contrast row, then darken it or pair it with a 2px `accent` inner ring that meets 3:1. Dark `focus-ring-dark` is 11.96:1 and fine.
- **medium** Some unpaired tokens are not covered by the declared exceptions. The Colors note (DESIGN 608) names the intentional gaps, but these are missing from it: light-only `button-primary-start/mid/end/edge`, `glow-special-bloom` and `app-icon-*`; dark-only `glow-special-{edge,field,field-ring,tick,pulse,pulse-ring}-dark`, `avatar-glow{,-ring}-dark`, `glow-mark-dark`, `login-hero-*-dark` and `login-right-*-dark`. *Fix:* extend the exception sentence, or give each its counterpart. App-icon tokens could be renamed theme-neutral, for example `app-icon-*` with a "(both themes)" note.
- **medium** The `button-*` pair names mean different things in each mode. Light `button-start/mid/end` is the workspace-logo tile and avatars gradient (DESIGN 65), but `button-start/mid/end-dark` is the primary CTA gradient (`components.button-primary.background-dark`, line 422). Code that mirrors `X` / `X-dark` will paint the dark workspace tile with the CTA mint, and the light CTA has no pair. *Fix:* rename to `button-primary-*` / `button-primary-*-dark` for CTAs and `tile-*` / `tile-*-dark` for the logo tile.
- **medium** Load-bearing values appear as literals instead of tokens. Examples: the pending-row stripe `#FAFBFB` / `#F4F6F6` (807); "jade 24%", "jade 26%", "jade 55%" and "ink 8%" in `glow-subtle` and the Elevation table (539–542, 737–739); "danger mixed 7% (dark 10%)" for overdue cards (812); "accent 11% → 2%" for the AI banner (830); `issue-chip.radius: 7px` (456); `login-container.radius: 30px` (547). *Fix:* tokenise any value that a theme override or `-dark` twin must reach.
- **medium** A prose hex disagrees with its token: "dark `#F4FBF8` → `#C4F2E2`" for the title gradient (DESIGN 616), but `title-start-dark` is `#F6F7F8` (line 147, changed with the neutral ramp). Line 612 says accent-dark is 11.6:1 on the dark box, while `kb-tree` and the script give 11.96. *Fix:* quote token names only, or regenerate the prose hexes from the frontmatter.
- **low** The toggle's on-state colour is unspecified ("accent on [ASSUMPTION: on-state colour not mocked]", DESIGN 792), yet Safe mode and the setting toggles are in approved mocks. *Fix:* read the value from `key-settings.html` §5 and give it a token reference.
- **low** The board header title size (44px) has no typography token. It borrows `display-issue` implicitly ("board header uses 44px", DESIGN 707). *Fix:* add `display-board` or point at `display-issue` explicitly.

## 3. Component coverage — adequate

Checked: every component named in DESIGN.Components against EXPERIENCE.Component Patterns, and every component in Component Patterns, State Patterns and Key Flows against DESIGN. Most have both a visual and a behavioural spec with real rules.

### Findings
- **medium** "Toggle" means two different components. DESIGN "Toggle" is a 30 × 18 switch (792). EXPERIENCE "Check list, callout, toggle" is the editor's collapsible **toggle block** (176, FR-24), which has no visual spec. *Fix:* rename them "Switch" and "Toggle block", and add a DESIGN entry for the toggle block (disclosure glyph, indent, collapsed state).
- **medium** Editor blocks required by FR-24 to FR-27 and FR-30 have no visual or behavioural spec: **image** (only its handle is named), **file attachment**, **video link embed** and **Mermaid** (Could). Headings and lists are covered only by typography. *Fix:* add Component rows for image, attachment card and video embed; mark Mermaid out of scope or specify it.
- **medium** Several behavioural components have no DESIGN visual: **Content box expand** arrow (EXPERIENCE 129, FR-79); **Filter / sort / group** menu and its active-filter state (136, FR-47); **Shortcut list** (`?`, inventory row 80); **No access yet** state (generic empty pattern only). *Fix:* add brief DESIGN entries, or explicitly bind each to an existing atom ("Filter menu = Menus + Chip").
- **low** Some visual components have no behavioural row: **Primary / Ghost button**, **Menus** (generic), **Drag** (behaviour lives in Interaction Primitives), **Done foot / Show all done** and **Instance settings › Users** (behaviour lives in Settings & Inheritance, not Component Patterns). *Fix:* add one-line rows or cross-references, so a "find by component name" lookup succeeds.

## 4. State coverage — adequate

Checked: every row of the EXPERIENCE surface inventory against empty, loading, error, focus, offline/reconnect, permission-denied and read-only. Today, board, list, issue, KB page, Cmd-K, search, activity, trash, settings and login are well covered.

### Findings
- **high** Phone navigation to Activity, Trash, Settings, the org/workspace switchers and the avatar menu is undecided (E1; EXPERIENCE 52, 260, 380). FR-81 requires full phone parity, and the avatar menu holds Safe mode, which FR-77 says must stay reachable. Phone stories for these surfaces cannot be written. *Fix:* decide E1 (for example, a "More" tab or a drawer from the workspace header) before story creation.
- **medium** Root setup (FR-3) and the wizard have no error states: wrong or already-used setup token, password confirmation mismatch, empty or duplicate organization name, and "every page except root setup is unavailable" before root exists (redirect behaviour). *Fix:* add State Pattern rows for root setup and the wizard.
- **medium** Failure states for optimistic moves are missing. A board drag or in-place status change rejected by the server (permission, conflict, network) has no rollback treatment; only optimistic create has one (E7). *Fix:* add a "Move/attribute change failed" row: snap back, inline message or toast, no Undo.
- **medium** Filtered-to-empty is missing. A board or list whose filters match nothing (FR-47) is covered by neither "Empty column / group" nor "No results". *Fix:* add a row with copy and a "Clear filters" action.
- **medium** Breakpoints and tablet layout are undecided (E14; EXPERIENCE 261). The phone ↔ desktop switch point for the rail, the tab bar and the issue sidebar cannot be implemented. *Fix:* commit at least the rail → tab-bar breakpoint.
- **low** These states are not specified: Instance settings › Users "username already taken" on Add user, a deactivated user trying to sign in (FR-9), and an expired history version (3-day retention, FR-68). *Fix:* add short rows or fold them into the existing sign-in error and History rows.

## 5. Visual reference coverage — thin

Files checked: `imports/login-sample-light.png`, `imports/login-sample-dark.png`; `.working/key-login`, `key-first-run`, `key-today`, `key-board`, `key-issue`, `key-kb-editor`, `key-settings` (the approved mocks, with frame captions read); plus 13 exploration files. Spines-win-on-conflict is stated (DESIGN 590, EXPERIENCE 16).

### Findings
- **high** The EXPERIENCE surface inventory's "Visual ref" column points at superseded explorations, or says "none", for surfaces the approved mocks render (EXPERIENCE 58–80):
  - Login → `imports/` only; should be `key-login` §1–3.
  - Root setup and First-run wizard → "none"; should be `key-first-run` §1–2b.
  - Today → round4/round3 "(toggle not mocked)"; should be `key-today` §1–5. §3 renders All workspaces.
  - Board → round4/round3; should be `key-board` §1–3.
  - Issue view → round3; should be `key-issue` §1, §4.
  - KB page and KB tree → round4; should be `key-kb-editor` §1–4.
  - Level settings → round4; should be `key-settings` §1–4b.
  - Avatar menu → round4; should be `key-settings` §5.

  A story-dev reading the inventory builds from the wrong frame. *Fix:* rewrite the column to `mockups/key-*.html §n`. Keep round3/round4 only where no key frame exists.
- **high** DESIGN Components subsections cite explorations as their reference: Desktop frame → round4 Part 1 / round3 (719); Phone → round3 §4, §7 (728); Issue view → round3 §3–4 (819); Editor & KB → round4 §4 (827); Settings → round4 §5 (846). Board & list and Today cite no mock. *Fix:* point each subsection at its key mock and frame. Move round3/round4/blend-v2/rail-variants into the "history only" list.
- **medium** The spine says some components are not mocked, but the approved mocks render them:
  - Feedback is "spine-only, no mock yet" (DESIGN 855), yet the Undo toast is in `key-issue` §2 and the Reconnecting banner is in `key-kb-editor` §2 (D12 at line 933 even says "Rendered since: toast, reconnecting banner…").
  - Today Scope toggle and Workspace group are "[ASSUMPTION: visual not mocked]" (804, 806), yet `key-today` §3 renders both.

  Because the spine wins on conflict, these stale flags tell a consumer to ignore approved visuals. *Fix:* replace the flags with frame citations and lift the rendered values into the spine.
- **medium** Orphan and unspecific references:
  - `.working/logo-n-options-2.html` is referenced nowhere.
  - `logo-n-options.html` appears only in a YAML comment (503).
  - `key-board.html` appears only in the header list.
  - "accepted as rendered in `.working/key-issue.html`" names no frame (861; the frames are §2–3).
  - `key-login` §1–3 (layout and error states) are never cited where login layout and errors are specified (873–878).

  *Fix:* cite frames inline, and list the logo explorations as history.
- **low** The promotion set is unstated. "Mocks will be promoted to `mockups/` at Finalize" (590) does not say whether explorations (`direction-*`, `round3/4`, `logo-n-options*`, `dark-bg-variants`) go to `mockups/`, an archive, or stay in `.working/`. *Fix:* state that only `key-*.html` (plus `dark-themes-v2.html` for the preset table) are promoted, and say where history goes.
- **low** DESIGN 590 calls `round4.html` "(latest — …)" in the same list that ranks `key-*` above it. *Fix:* drop "latest" from round4.

## 6. Bloat & overspecification — thin

### Findings
- **medium** Retired values sit beside live ones:
  - The "Contrast (measured, AA retune)" table keeps Core Glow dark rows (`faint-dark` `#6F8B83`, `hero-meta-dark` `#96AEA6`; DESIGN 686–690). Only a trailing sentence marks them as history (694).
  - "Unchanged and passing" quotes old dark ratios (692).
  - "Superseded login v6" ratios (663) are still there.
  - Footer `@handle` contrast (663) remains, though the footer no longer shows a handle (memlog line 179).

  A consumer copying the table gets dead values. *Fix:* delete history rows (the memlog keeps them) and leave one current contrast table per mode.
- **medium** Changelog narration runs through tokens and prose: "was 80%", "memlog 144: −30%", "supersedes the 18px capped gap", "retired …" (DESIGN 177–193, 524–528, 577–581, 742–749, 780, 787; EXPERIENCE 40, 167, 185). EXPERIENCE should carry no editorial or history voice, yet the Sign-in success row (185) is a single ~150-word cell of decision history. *Fix:* state current values only, and keep the history in `.memlog.md`.
- **low** The Elevation & Depth "Dark analysis" paragraph (742) is design reasoning that no consumer acts on. Keep the role recipes and drop the analysis, or move it to the memlog.
- **low** EXPERIENCE "Accounts and roles" (42–48) partly restates the PRD glossary (Root, Member) and FR-12. *Fix:* keep only the UX-specific lines (owner works as `@vipin`, which surfaces are drawn as root) and cite the PRD for the rest.
- **low** The Login component (DESIGN 874) is one ~400-word paragraph mixing layout, pixel values, fade stops and memlog history. *Fix:* split it into a small table (element · token · value).

## 7. Inheritance discipline — adequate

Checked: `sources` resolve (prd.md, addendum.md and the brainstorm-intent.md path in EXPERIENCE all exist). UJ names are verbatim from PRD §2.4. EXPERIENCE token references resolve to DESIGN by name. Glossary and component names were compared across both spines and the PRD. Every spine statement was checked against the latest memlog decision for its topic. No spine statement contradicts a latest memlog override.

### Findings
- **medium** Memlog citations do not resolve reliably. EXPERIENCE 374 says refs are "entry numbers (1-based, bullet order)", and that holds up to about entry 151. Later citations drift by 1–3 because duplicate "event" entries were inserted (memlog lines 150/151, 167/168, 173/174):
  - DESIGN "memlog 176" (one light glow) is entry 179.
  - "memlog 168" (KB tree override) is entry 171.
  - "memlog 161" (light primary = dark look) is entry 164.
  - "memlog 154" (multi-open tree) is entry 155.
  - "memlog 152" (root view) is entry 153.

  In P1, "supersedes #21, #26" should be #18, #21. bmad-correct-course and reviewers will follow these refs. *Fix:* renumber every memlog citation against the current memlog, or cite by quoted decision keyword instead of number.
- **medium** Component names differ between the spines:
  - DESIGN "Level bar" vs EXPERIENCE "Settings level picker".
  - DESIGN "Sidebar" vs "Attribute sidebar".
  - DESIGN "Inline issue chip" / `issue-chip` vs EXPERIENCE "Inline link chip … Issue chips".
  - DESIGN "Chip" (links) vs "Inline issue/page link".
  - The "Toggle" collision from §3.

  *Fix:* pick one name per component and use it in both files.
- **medium** The P2 delta wording conflicts with the latest KB-tree override. P2 says "only the folder holding the open page is **highlighted** (memlog 154)" (EXPERIENCE 370). The latest memlog decision (line 176, override) removes all highlight: the open-folder glyph turns accent and nothing else changes. *Fix:* reword P2 to "marked by an accent open-folder glyph only".
- **low** The product rename is missing from the PRD deltas. The PRD used the earlier working name throughout and holds the name as Open Question 3 / addendum A3; the spines adopt NUCLEUS (memlog line 17). The deltas table omits this, so correct-course will not carry it back. *Fix:* add a P5 row ("OQ3 resolved: NUCLEUS; availability unchecked").
- **low** Glossary drift: the PRD status name is "In-progress", the spines use "In progress"; the PRD term is "KB" and "Workspace activity", the rail labels are "Knowledge" and "Activity". UI labels may differ, but EXPERIENCE Voice line 96 demands exact terms. *Fix:* note in Voice and Tone that rail labels "Knowledge" / "Activity" are the UI names for KB / Workspace activity, and align "In-progress".

## 8. Shape fit — strong

DESIGN sections are in canonical order (Brand & Style → Colors → Typography → Layout & Spacing → Elevation & Depth → Shapes → Components → Do's and Don'ts), with two appendices after them. EXPERIENCE has every required default (Foundation, IA, Voice and Tone, Component Patterns, State Patterns, Interaction Primitives, Accessibility Floor, Key Flows). Two sections are required here and both are present: Inspiration & Anti-patterns (the PRD and memlog name reference products and rejects) and Responsive & Platform (desktop plus phone PWA).

### Findings
- **low** The invented sections (Editor, Settings & Inheritance, Theming, First-run wizard, Motion) earn their place, but some content is duplicated. The First-run wizard rules appear in three places (Component Patterns 169 → section 293–302, State Patterns 187–188), and Motion repeats the sign-in and loader timings given in State Patterns. *Fix:* keep timings in State Patterns only and have Motion reference them.
- **low** DESIGN's Login section still says the theme toggle form is "[ASSUMPTION: form]" (877), while the wizard section (881) and memlog (line 159) fix it as the login's three-segment Light / Dark / System control. *Fix:* drop the assumption.

## Mechanical notes

- **Token script.** 0 unresolved references, 0 invalid hex. Light-only: `backdrop-mid`, `backdrop-glow-2`, `box-shadow-tint`, `group-header-start/end`, `hero-mid`, `active-start/end`, `button-edge` (declared); `button-primary-start/mid/end/edge`, `glow-special-bloom`, `app-icon-tile-start/mid/end`, `app-icon-edge`, `app-icon-bloom` (undeclared). Dark-only: `frame-dark`, `box-glow-dark`, `group-header-dark`, `control-surface-dark`, `phone-surface-dark`, `active-dark` (declared); 14 glow/avatar/login tokens (undeclared, see §2).
- **Spot-checked contrast.** These match the spine: faint/box 4.83, label-ink/box 4.83, accent-text/box 4.54, on-accent/`button-primary-end` 6.62, danger/overdue-tint 4.53, hero-meta 5.00, chip-ink/chip 5.41, press-ink/press-end 4.98, faint-dark on overdue-tinted card 4.85, hero-meta-dark 6.06. Mismatches and gaps: accent-dark/box-dark 11.96 (prose says 11.6); focus-ring light 1.81 (not listed); control-ring 1.26 (D16, known).
- **Broken or stale cross-refs:**
  - DESIGN 590 "Known mock drift" covers only round4. `key-issue.html` §3's caption still says "form is an assumption, D8", but D8 is closed. Fine under spine-wins, but worth a note before promotion.
  - The no-org rail text differs between files. DESIGN 860: "Instance settings and the root avatar only". DESIGN 780 and EXPERIENCE 40: root's footer shows the theme button plus the avatar. Both are true but say it differently; align them.
  - The DESIGN 700 rule mentions "the FAB glyph use the same on-accent (5.05 on accent)". The FAB now sits on `button-primary-*` (≥ 6.62).
- **Frontmatter.** Both files are `status: draft` with `created`, `updated` and `sources`. DESIGN adds `title` and `description` (fine). DESIGN `sources` lists `.memlog.md`, but not the brainstorm-intent file that EXPERIENCE cites; harmless.
- **Mermaid.** None present.
