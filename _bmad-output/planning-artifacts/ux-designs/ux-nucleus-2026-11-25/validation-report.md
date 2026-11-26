# Validation Report — NUCLEUS (Nucleus)

- **DESIGN.md:** `/Users/vkarade/work/nucleus-claude/_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md`
- **EXPERIENCE.md:** `/Users/vkarade/work/nucleus-claude/_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md`
- **Run at:** 2026-11-26T04:06:31+05:30

## Overall verdict

The pair works as a contract. Every `{path.to.token}` reference resolves (DESIGN 447 refs / 198 unique, EXPERIENCE 9 / 8), all 199 colour tokens are valid hex, the three PRD journeys have full Key Flows, and the spines follow the latest memlog overrides (single-row rail footer, one light glow family, KB tree with no fill, whole-screen sign-in fade, no-timer Undo). Nothing is critical. The main risk for downstream use is the visual references: the surface inventory and most DESIGN component subsections still point at superseded explorations (`round3` / `round4`) or say "none" or "not mocked" for screens the approved `key-*.html` mocks now render. The second risk is changelog weight: retired values, "was X%" notes and memlog citations whose numbers drift run through both spines, so a consumer can pick up a dead value.

The accessibility reviewer shifts that picture. Against the WCAG 2.2 AA floor it recomputed 505 colour pairs (80 fail) and inspected the mocks, and it raises one critical issue: the light focus ring (`#5FD3C1`, 1.81:1 on box, 1.29–1.39 on the primary button) is nearly invisible, and no component specifies the ring's width, offset or forced-colors-safe implementation. The rubric caught the same contrast failure at high; it is merged here at critical, so the report is no longer critical-free. Eight high findings follow, on control borders and toggles below 3:1 (D16), the N1–N6 presets failing AA, missing focus management, unnamed icon-only controls, a toast with no live region or keyboard route, unscoped single-key shortcuts, drag with no single-pointer alternative and phone targets well under 44px. Token completeness and State coverage read as adequate on the rubric, but for keyboard, screen-reader and low-vision users they are not yet build-ready.

**Counts after dedupe:** Critical 1 · High 11 · Medium 28 · Low 23 · Total 63. The light focus-ring finding appeared in both reviews (rubric: high; accessibility: critical) and is counted once, at critical.

## Category verdicts
- Flow coverage — strong
- Token completeness — adequate
- Component coverage — adequate
- State coverage — adequate
- Visual reference coverage — thin
- Bloat & overspecification — thin
- Inheritance discipline — adequate
- Shape fit — strong
- Accessibility review (extra reviewer) — 1 critical, 8 high, 10 medium, 8 low

## Findings by severity

### Critical (1)

**[Accessibility (A11Y-01) + Rubric · Token completeness §2]** — The focus ring is nearly invisible in light mode and on primary buttons, and no component specifies it (A11Y-01)
Where:
- DESIGN.md frontmatter `focus-ring` / `focus-ring-dark`
- DESIGN.md § Colors (Jade accent)
- EXPERIENCE.md § State Patterns (Focus)
- All key-*.html: no focus rules

`focus-ring` `#5FD3C1` measures:

| Against | Ratio |
|---|---|
| box | **1.81:1** |
| Mist room | **1.66** |
| board column | **1.69** |
| light primary button (start / end stop) | **1.29 / 1.39** |
| its own 24% halo | **1.15** |

The dark `#3BE8B5` passes on the dark box (11.96) but measures **1.12 to 1.61** against the dark mint primary button it surrounds.

No component gives the ring's width, offset, shape or presence. The mocks implement rings with `box-shadow`, which disappears in Windows forced-colors mode. Keyboard-first is the product's first promise (FR-55, NFR-15), and in the default light theme sighted keyboard users cannot see where they are (1.4.11, 2.4.7).

Also raised by the rubric walker (Token completeness, §2, rated high): "The light focus ring has no contrast target and fails 3:1. `focus-ring` `#5FD3C1` on `box` `#FFFFFF` measures 1.81:1. It is the focus indicator for the whole product ("never removed", EXPERIENCE 213) and WCAG 1.4.11 calls for ≥ 3:1. Neither contrast table lists it (DESIGN 612, 641–692)." Merged here at the higher severity (critical).

Fix:
- Light: `focus-ring: '#0A6F62'` (6.06 on box, 5.56 on the room, 5.65 on the board column, 4.31 on the mint button).
- Keep `#5FD3C1` only as the decorative quick-add ring, under the name `focus-halo`.
- Add a component token:
  `focus-indicator: { outline: '2px solid {colors.focus-ring}', offset: '2px', offset-fill: '{colors.box}', radius: 'element radius + 2px', implementation: 'CSS outline (forced-colors safe), never box-shadow alone', applies: 'every focusable element incl. rows, cards, tree nodes, chips, segments, menu items, editor blocks with handles' }`
- Dark: keep `#3BE8B5`. The 2px offset gap in `{colors.box-dark}` separates the ring from the mint buttons.
- Add focused-state frames for the rail, a Today row, a board card, a tree node, the primary button and a segmented control to one mock before build.


### High (11)

**[State coverage]** — Phone navigation to Activity, Trash, Settings, the org/workspace switchers and the avatar menu is undecided (E1; EXPERIENCE 52, 260, 380) (§4 · EXPERIENCE 52, 260, 380)
FR-81 requires full phone parity, and the avatar menu holds Safe mode, which FR-77 says must stay reachable. Phone stories for these surfaces cannot be written.
Fix: decide E1 (for example, a "More" tab or a drawer from the workspace header) before story creation.

**[Visual reference coverage]** — The EXPERIENCE surface inventory's "Visual ref" column points at superseded explorations, or says "none", for surfaces the approved mocks render (EXPERIENCE 58–80) (§5 · EXPERIENCE 58–80)
- Login → `imports/` only; should be `key-login` §1–3.
  - Root setup and First-run wizard → "none"; should be `key-first-run` §1–2b.
  - Today → round4/round3 "(toggle not mocked)"; should be `key-today` §1–5. §3 renders All workspaces.
  - Board → round4/round3; should be `key-board` §1–3.
  - Issue view → round3; should be `key-issue` §1, §4.
  - KB page and KB tree → round4; should be `key-kb-editor` §1–4.
  - Level settings → round4; should be `key-settings` §1–4b.
  - Avatar menu → round4; should be `key-settings` §5.

  A story-dev reading the inventory builds from the wrong frame.
Fix: rewrite the column to `mockups/key-*.html §n`. Keep round3/round4 only where no key frame exists.

**[Visual reference coverage]** — DESIGN Components subsections cite explorations as their reference (§5)
Desktop frame → round4 Part 1 / round3 (719); Phone → round3 §4, §7 (728); Issue view → round3 §3–4 (819); Editor & KB → round4 §4 (827); Settings → round4 §5 (846). Board & list and Today cite no mock.
Fix: point each subsection at its key mock and frame. Move round3/round4/blend-v2/rail-variants into the "history only" list.

**[Accessibility · A11Y-02]** — Input borders, toggles and unchecked checkboxes are below 3:1 (D16 still open) (A11Y-02)
Where:
- DESIGN.md § Colors (Contrast, the "Not retuned" rule)
- DESIGN.md § Components (Toggle, Ghost button, Quick-add, Check list)
- Appendix D16
- Mocks: `.tgl`, `.ck .cbx`, `--ctl-ring`

These boundaries identify a control or its state. Users with low vision cannot find the input or tell whether a toggle is on, which affects Safe mode and every setting (1.4.11).

| Token | Use | Light | Dark |
|---|---|---|---|
| `control-ring` `#DFE7E5` / `#FFFFFF14` | input and ghost borders | **1.26** | **1.22** |
| `hairline-strong` `#D4DEDB` / `#30333A` | toggle-off track, unchecked check-list box (`.ck .cbx`) | **1.38** | **1.48** |
| White thumb on the toggle-off track | toggle state | **1.38** | n/a |
| White thumb on the toggle-on track (accent-dark) | toggle state | n/a (3.3, passes) | **1.57** |
| `glow-special-field-border` `#3FC4AE` | quick-add border | **2.16** | n/a |
| N1–N6 `hairline-strong` / control ring | same | **1.43–1.66 / 1.20–1.27** | |

Fix:
Close D16 as "darken to 3:1". Keep hairlines that only decorate as they are. Add new tokens for boundaries that identify a control:
- `control-border: '#7A9B93'` (3.03) and `control-border-dark: '#FFFFFF60'` (3.53 over box-dark). Use them for input, select, ghost-button and comment-composer borders.
- `toggle-off: '#76968C'` (3.23 on box, 3.01 on the column) and `toggle-off-dark: '#5F6572'` (3.20).
- Toggle-on thumb in dark: `{colors.on-accent-dark}` `#03231A` (10.64) instead of `#FFFFFF`.
- Unchecked box border: `{colors.toggle-off}` / `{colors.toggle-off-dark}`.
- `glow-special-field-border: '#33A592'` (3.03). The glow stays.
- Presets need a per-preset `hairline-strong` for control use: N1 `#5F6572`, N2 `#6F707B`, N3 `#54648D`, N4 `#64646F`, N5 `#677487`, N6 `#757069`. Each is at least 3.0 on box and card.

**[Accessibility · A11Y-03]** — The shipped dark presets N1–N6 fail AA and would trip their own AA warning (A11Y-03)
Where:
- DESIGN.md § Colors (Theme presets): the "follow-up check" note
- EXPERIENCE.md § Theming (Presets)
- FR-75

In every preset, the mock ramp's `faint` on the overdue tint over a card fails, at **4.07 to 4.28** (N1 4.25, N2 4.07, N3 4.28, N4 4.22, N5 4.07, N6 4.09).

The neutral Nucleus Dark ramp also fails on N5: `faint-dark` measures **4.42** on the card, **4.48** on the menu and **4.42** on the kbd. `status-todo-dark` measures **2.99** on the N2 card and **2.89** on the N5 card.

The table's "Min text" column (4.61 to 4.78) was measured on box only. Because these are curated presets, a user who picks one gets the FR-75 "below AA" warning on a theme the product shipped.
Fix: Before the presets ship, give each one its own text ramp. Faint (mock ramp): N1 `#749088`, N2 `#859E96`, N3 `#728F87`, N4 `#749088`, N5 `#88A099`, N6 `#859E96`, each at least 4.51 on the overdue card and at least 4.97 elsewhere. If the neutral ramp is adopted instead: N5 `faint-dark: '#969BA2'` (minimum 4.50). Set `status-todo` / `status-backlog` to `#747B82` on N2 and `#767D84` on N5. Replace the "Min text" column with the worst case across all surfaces, including the overdue card.

**[Accessibility · A11Y-04]** — Focus order, trap and restore are specified only for the avatar menu (A11Y-04)
Where:
- EXPERIENCE.md § Component Patterns (Avatar menu: "[ASSUMPTION]"; Command palette; Theme editor; Attribute chips; Issue view)
- EXPERIENCE.md § Accessibility Floor ("focus never trapped except inside modal surfaces")

Missing or unspecified:
- **Rail:** no full tab order is given, and there is no skip link.
- **Issue view:** the order between the main column and the sidebar, and where focus lands on open, are not given.
- **Palette:** no focus rule (input focus, combobox with `aria-activedescendant`).
- **Popovers:** the theme Preview popover, attribute pickers, slash menu, Link-to-issue picker, org, workspace and project menus, and the phone bottom sheets have no trap or restore rule.
- **Return paths:** where focus goes after the issue view closes with `Esc`, after a toast's Undo, and after Trash, Restore or Delete is not given.
- **Confirmations:** the permanent-delete and Reset password / Deactivate confirmations have no rule.
- **Modality:** the list of which surfaces are modal is not given.

Keyboard and screen reader users get lost when focus falls to `<body>` (2.4.3).

Fix:
Add a § Focus management table to EXPERIENCE.md.

| Surface | Focus on open | Focus on close |
|---|---|---|
| Palette | Its input | The invoker |
| Menus and pickers | The current item | The invoker |
| Theme Preview popover | The Light/Dark switch | The Preview button |
| Bottom sheets | The sheet heading | The chip |
| Issue view (opened from a list) | The title (h1) | The originating row or card |
| Delete / restore | | Next row, or previous row if none, or the list heading if empty |
| After sign-in | Today's h1 | |

- **Modal (trap, `aria-modal`, `Esc` closes):** palette, confirmations, bottom sheets and the Preview popover.
- **Non-modal (no trap, `Esc` closes, Tab leaves):** menus, slash menu and floating toolbar.
- **Rail order:** skip link "Skip to content", org pill, workspace card, project dropdown, Today, Search, Activity, Knowledge header, tree (one tab stop, roving), footer tools, avatar.
- **Issue view order:** top bar, main column (title, description, sub-issues, linked pages, timeline, composer), then sidebar.
- Remove "[ASSUMPTION]" from the avatar menu's restore rule.

**[Accessibility · A11Y-05]** — Icon-only controls have no accessible names (A11Y-05)
Where:
- EXPERIENCE.md § Component Patterns (Rail footer, Theme toggle, Phone tab bar & FAB, Content box expand, Toast)
- DESIGN.md § Components (Floating formatting toolbar, Issue view top bar "icon buttons", Column "plus icon")
- key-login: password reveal is a `<span title>`

Only the avatar has a defined name ("Vipin (@vipin), account menu"). Screen reader users on desktop and phone hear "button" with no purpose (4.1.2) on all of these:
- Trash, Settings and the theme toggle
- The FAB
- The content-box expand arrow
- The toast close (×)
- Password reveal
- The toolbar buttons Bold, Italic, Link, Code, Highlight and Issue
- The board column "+"
- Issue view top-bar icon buttons
- Phone up/down (J/K) buttons
- Today group collapse chevrons
- The Knowledge header chevron

Fix:
Add an "Accessible name" column to the Component Patterns table:

| Control | Accessible name and state |
|---|---|
| Trash | "Trash" |
| Settings | "Settings" |
| Theme toggle | "Theme: Dark", `aria-pressed` or a menu with the current value; on login and wizard the segments are "Light" / "Dark" / "System" with `aria-checked` |
| FAB | "New issue" |
| Content-box expand arrow | "Hide sidebar" / "Show sidebar" with `aria-expanded` |
| Toast × | "Dismiss" |
| Password reveal | `<button aria-pressed>` "Show password" |
| Toolbar buttons | "Bold" etc. with `aria-pressed` |
| Column "+" | "New issue in {Status}" |
| Phone up/down | "Previous issue" / "Next issue" |
| Chevrons | "{Group} — collapse", with `aria-expanded` |

Decorative glyphs get `aria-hidden`.

**[Accessibility · A11Y-06]** — The Undo toast has no live region and no keyboard route (A11Y-06)
Where:
- EXPERIENCE.md § State Patterns (Undo)
- DESIGN.md § Feedback (Toast with Undo)
- EXPERIENCE.md § Interaction Primitives

The toast is the main action feedback (UJ-1 step 6). There is no `role="status"`, no rule on whether it takes focus, and no shortcut for Undo. Because it sits bottom-centre, outside the tab order near the item that changed, keyboard users cannot reach Undo without tabbing through the whole page. Screen reader users are never told the action happened (4.1.3).

Fix:
Add these spec lines:
- "Toast is a `role="status"` polite live region and never moves focus."
- "`⌘Z` / `Ctrl-Z` outside text fields triggers the toast's Undo; `F6` (or the palette command 'Undo last action') moves focus to the toast; `Esc` with focus in the toast dismisses it."
- "After Undo, announce '{Verb} undone' and return focus to the affected row."
- Add `⌘Z` to the shortcut map.

**[Accessibility · A11Y-07]** — Single-key shortcuts have no scope or opt-out rule, and Esc is overloaded (A11Y-07)
Where:
- EXPERIENCE.md § Interaction Primitives (`C`, `S`, `J`/`K`, `?`, the unset picker letters, `Esc`)
- E12

- **Character keys:** WCAG 2.1.4 (Level A) requires that single character shortcuts can be turned off or remapped, or are active only when a component has focus. The spine does not say that `C`, `S`, `J`, `K` and `?` are ignored while focus is in an input, the editor or a contenteditable, and it offers no off switch.
- **Screen reader conflicts:** speech-input users and screen reader browse-mode keys conflict with these letters (NVDA: C = combo box, S = separator, K = link).
- **Esc:** it already means close popover, leave the issue view, leave quick-add and dismiss the toolbar. Inside the issue description editor it is undefined whether Esc blurs the editor or leaves the view.

Fix:
- "Single-key shortcuts fire only when focus is not in a text input, textarea, contenteditable or open menu."
- "Personal setting 'Single-key shortcuts' (on by default) under the avatar menu turns them off; every action stays reachable via the palette."
- "Esc precedence: close topmost popover or menu, then collapse the editor selection, then blur the editor or field, then leave the issue view. Each press does one step."

**[Accessibility · A11Y-08]** — Dragging has no single-pointer alternative for the tree, block, row and ordering moves (WCAG 2.5.7) (A11Y-08)
Where:
- EXPERIENCE.md § Interaction Primitives (Pointer & touch)
- § Accessibility Floor ("status picker / move commands")
- § Component Patterns (KB tree, Block handle, Table, Board card)
- FR-32

- **Board cards:** status changes work through the issue's status picker. Order within a column (the drop line between slots) has no alternative.
- **KB tree:** moves (FR-32) have no keyboard command and no tap command.
- **Tables, images and code blocks:** they move only by their hover handle. `Alt+↑/↓` is defined for text blocks only.
- **Table rows and columns:** reordering is by hover handle only.
- **Phone:** a long-press drag collides with VoiceOver and TalkBack gestures.

2.5.7 (AA) requires a single-pointer alternative, and NFR-15 requires a keyboard one.

Fix:
- "Every draggable item has a '⋯' / context menu (button, keyboard `Shift+F10`, long-press on phone) with **Move to…** (folder picker for tree items; status/attribute picker for cards), **Move up / Move down** (card order, blocks, table rows/columns)."
- "`Alt+↑/↓` moves any focused block, including tables, images and code blocks."
- "The block handle appears on hover **and when the caret or focus is inside the block**, and is itself focusable."
- Announce the result, for example "Moved Squats to Fitness".

**[Accessibility · A11Y-09]** — Phone controls are drawn well under 44px, and the hit-area rule has no geometry (A11Y-09)
Where:
- EXPERIENCE.md § Accessibility Floor (touch targets)
- DESIGN.md § Components (Phone tab bar, Phone board, Issue view Phone, Toast, Floating formatting toolbar, KB tree)
- key-board, key-issue and key-today phone frames

Measured from the mock CSS:

| Control | Drawn size |
|---|---|
| Column status tabs `.ctab` (13px, 5px padding, 6px gap): the only non-swipe way to change column | about **27px** tall |
| Board/List segment on phone | about **27px** |
| Today "All workspaces" scope chip with its 26 × 16 toggle | about **26px** |
| Attribute chips `.achip` (6px padding, 6px gap) | about **30px** |
| Tab-bar items (68px bar with 8/22 padding) | **38px** tall |
| Phone nav icon buttons | **34px** |
| Password reveal | **32px** |
| Toast × / Undo (above the tab bar) | **28px / about 26px** |
| Floating toolbar buttons (2px gaps) | **28px** |
| KB tree rows (5px padding, 13.5px text) | about **29px** |
| Comment composer field | about **42px** |

"Keep a 44px hit area even when drawn smaller" cannot hold where the gaps are 2 to 6px unless the drawn size grows. Hit areas would overlap.

Fix:
Add a phone sizing table to DESIGN.md § Layout (phone):
- Column tabs, segments, scope chip and attribute chips: `min-height: 44px` (padding 12px 14px; the attribute row gets 8px vertical padding).
- Tab-bar items: the full width of the bar, with a 48px-tall tap zone above the safe-area inset.
- Icon buttons, password reveal and toast ×: 44 × 44.
- Undo: 44px-tall text button.
- Toolbar buttons: 44px on touch, with a 4px gap.
- Tree rows: 44px on touch.
- Composer: 44px.

Rule: "Where a drawn element is smaller than 44px, its invisible hit area extends to 44px and the gap to the neighbouring target is at least `44 − drawn size`; otherwise enlarge the drawn element."


### Medium (28)

**[Token completeness]** — Some unpaired tokens are not covered by the declared exceptions (§2 · DESIGN 608)
The Colors note (DESIGN 608) names the intentional gaps, but these are missing from it: light-only `button-primary-start/mid/end/edge`, `glow-special-bloom` and `app-icon-*`; dark-only `glow-special-{edge,field,field-ring,tick,pulse,pulse-ring}-dark`, `avatar-glow{,-ring}-dark`, `glow-mark-dark`, `login-hero-*-dark` and `login-right-*-dark`.
Fix: extend the exception sentence, or give each its counterpart. App-icon tokens could be renamed theme-neutral, for example `app-icon-*` with a "(both themes)" note.

**[Token completeness]** — The `button-*` pair names mean different things in each mode (§2 · DESIGN 65)
Light `button-start/mid/end` is the workspace-logo tile and avatars gradient (DESIGN 65), but `button-start/mid/end-dark` is the primary CTA gradient (`components.button-primary.background-dark`, line 422). Code that mirrors `X` / `X-dark` will paint the dark workspace tile with the CTA mint, and the light CTA has no pair.
Fix: rename to `button-primary-*` / `button-primary-*-dark` for CTAs and `tile-*` / `tile-*-dark` for the logo tile.

**[Token completeness]** — Load-bearing values appear as literals instead of tokens (§2)
Examples: the pending-row stripe `#FAFBFB` / `#F4F6F6` (807); "jade 24%", "jade 26%", "jade 55%" and "ink 8%" in `glow-subtle` and the Elevation table (539–542, 737–739); "danger mixed 7% (dark 10%)" for overdue cards (812); "accent 11% → 2%" for the AI banner (830); `issue-chip.radius: 7px` (456); `login-container.radius: 30px` (547).
Fix: tokenise any value that a theme override or `-dark` twin must reach.

**[Token completeness]** — A prose hex disagrees with its token (§2 · DESIGN 616)
"dark `#F4FBF8` → `#C4F2E2`" for the title gradient (DESIGN 616), but `title-start-dark` is `#F6F7F8` (line 147, changed with the neutral ramp). Line 612 says accent-dark is 11.6:1 on the dark box, while `kb-tree` and the script give 11.96.
Fix: quote token names only, or regenerate the prose hexes from the frontmatter.

**[Component coverage]** — "Toggle" means two different components (§3)
DESIGN "Toggle" is a 30 × 18 switch (792). EXPERIENCE "Check list, callout, toggle" is the editor's collapsible **toggle block** (176, FR-24), which has no visual spec.
Fix: rename them "Switch" and "Toggle block", and add a DESIGN entry for the toggle block (disclosure glyph, indent, collapsed state).

**[Component coverage]** — Editor blocks required by FR-24 to FR-27 and FR-30 have no visual or behavioural spec (§3)
**image** (only its handle is named), **file attachment**, **video link embed** and **Mermaid** (Could). Headings and lists are covered only by typography.
Fix: add Component rows for image, attachment card and video embed; mark Mermaid out of scope or specify it.

**[Component coverage]** — Several behavioural components have no DESIGN visual (§3 · EXPERIENCE 129)
**Content box expand** arrow (EXPERIENCE 129, FR-79); **Filter / sort / group** menu and its active-filter state (136, FR-47); **Shortcut list** (`?`, inventory row 80); **No access yet** state (generic empty pattern only).
Fix: add brief DESIGN entries, or explicitly bind each to an existing atom ("Filter menu = Menus + Chip").

**[State coverage]** — Root setup (FR-3) and the wizard have no error states (§4)
wrong or already-used setup token, password confirmation mismatch, empty or duplicate organization name, and "every page except root setup is unavailable" before root exists (redirect behaviour).
Fix: add State Pattern rows for root setup and the wizard.

**[State coverage]** — Failure states for optimistic moves are missing (§4)
A board drag or in-place status change rejected by the server (permission, conflict, network) has no rollback treatment; only optimistic create has one (E7).
Fix: add a "Move/attribute change failed" row: snap back, inline message or toast, no Undo.

**[State coverage]** — Filtered-to-empty is missing (§4)
A board or list whose filters match nothing (FR-47) is covered by neither "Empty column / group" nor "No results".
Fix: add a row with copy and a "Clear filters" action.

**[State coverage]** — Breakpoints and tablet layout are undecided (E14; EXPERIENCE 261) (§4 · EXPERIENCE 261)
The phone ↔ desktop switch point for the rail, the tab bar and the issue sidebar cannot be implemented.
Fix: commit at least the rail → tab-bar breakpoint.

**[Visual reference coverage]** — The spine says some components are not mocked, but the approved mocks render them (§5 · DESIGN 855)
- Feedback is "spine-only, no mock yet" (DESIGN 855), yet the Undo toast is in `key-issue` §2 and the Reconnecting banner is in `key-kb-editor` §2 (D12 at line 933 even says "Rendered since: toast, reconnecting banner…").
  - Today Scope toggle and Workspace group are "[ASSUMPTION: visual not mocked]" (804, 806), yet `key-today` §3 renders both.

  Because the spine wins on conflict, these stale flags tell a consumer to ignore approved visuals.
Fix: replace the flags with frame citations and lift the rendered values into the spine.

**[Visual reference coverage]** — Orphan and unspecific references (§5)
- `.working/logo-n-options-2.html` is referenced nowhere.
  - `logo-n-options.html` appears only in a YAML comment (503).
  - `key-board.html` appears only in the header list.
  - "accepted as rendered in `.working/key-issue.html`" names no frame (861; the frames are §2–3).
  - `key-login` §1–3 (layout and error states) are never cited where login layout and errors are specified (873–878).
Fix: cite frames inline, and list the logo explorations as history.

**[Bloat & overspecification]** — Retired values sit beside live ones (§6 · DESIGN 686–690)
- The "Contrast (measured, AA retune)" table keeps Core Glow dark rows (`faint-dark` `#6F8B83`, `hero-meta-dark` `#96AEA6`; DESIGN 686–690). Only a trailing sentence marks them as history (694).
  - "Unchanged and passing" quotes old dark ratios (692).
  - "Superseded login v6" ratios (663) are still there.
  - Footer `@handle` contrast (663) remains, though the footer no longer shows a handle (memlog line 179).

  A consumer copying the table gets dead values.
Fix: delete history rows (the memlog keeps them) and leave one current contrast table per mode.

**[Bloat & overspecification]** — Changelog narration runs through tokens and prose (§6 · DESIGN 177–193, 524–528, 577–581, 742–749, 780, 787)
"was 80%", "memlog 144: −30%", "supersedes the 18px capped gap", "retired …" (DESIGN 177–193, 524–528, 577–581, 742–749, 780, 787; EXPERIENCE 40, 167, 185). EXPERIENCE should carry no editorial or history voice, yet the Sign-in success row (185) is a single ~150-word cell of decision history.
Fix: state current values only, and keep the history in `.memlog.md`.

**[Inheritance discipline]** — Memlog citations do not resolve reliably (§7 · EXPERIENCE 374)
EXPERIENCE 374 says refs are "entry numbers (1-based, bullet order)", and that holds up to about entry 151. Later citations drift by 1–3 because duplicate "event" entries were inserted (memlog lines 150/151, 167/168, 173/174):
  - DESIGN "memlog 176" (one light glow) is entry 179.
  - "memlog 168" (KB tree override) is entry 171.
  - "memlog 161" (light primary = dark look) is entry 164.
  - "memlog 154" (multi-open tree) is entry 155.
  - "memlog 152" (root view) is entry 153.

  In P1, "supersedes #21, #26" should be #18, #21. bmad-correct-course and reviewers will follow these refs.
Fix: renumber every memlog citation against the current memlog, or cite by quoted decision keyword instead of number.

**[Inheritance discipline]** — Component names differ between the spines (§7)
- DESIGN "Level bar" vs EXPERIENCE "Settings level picker".
  - DESIGN "Sidebar" vs "Attribute sidebar".
  - DESIGN "Inline issue chip" / `issue-chip` vs EXPERIENCE "Inline link chip … Issue chips".
  - DESIGN "Chip" (links) vs "Inline issue/page link".
  - The "Toggle" collision from §3.
Fix: pick one name per component and use it in both files.

**[Inheritance discipline]** — The P2 delta wording conflicts with the latest KB-tree override (§7 · EXPERIENCE 370)
P2 says "only the folder holding the open page is **highlighted** (memlog 154)" (EXPERIENCE 370). The latest memlog decision (line 176, override) removes all highlight: the open-folder glyph turns accent and nothing else changes.
Fix: reword P2 to "marked by an accent open-folder glyph only".

**[Accessibility · A11Y-10]** — Light faint and label text fail on real tinted surfaces (A11Y-10)
Where:
- DESIGN.md § Colors (Contrast: "All text inks pass AA")
- § Components (Row pending, Card "↳ PARENT-KEY", Project group, Done foot)

The contrast tables only measured box and code surface. The failures, with how they appear in the mocks:

| Text | Surface | Ratio | Where it appears |
|---|---|---|---|
| `faint` `#6B7377` (pending key `PREFIX-…`) | pending stripe `#F4F6F6` | **4.46** | Today and list pending rows |
| `faint` (sub-issue parent hint, "no due date") | overdue tint / overdue card | **4.35** | `.ctop .par` on `.card.late` |
| `faint` | group-header gradient start / room | **4.43** | |
| `label-ink` `#6C7376` | group header / room | **4.42** | |
| `label-ink` | board column | **4.4999** | |
Fix: Change `faint: '#697074'` (4.53 to 5.04 on every surface above) and `label-ink: '#6B7174'` (at least 4.54). Both keep their hue and the look. Re-run the contrast table across all tinted surfaces and replace the "all pass" sentence with the measured worst case.

**[Accessibility · A11Y-11]** — Selected and active states rely on colour or on boundaries below 3:1 (A11Y-11)
Where:
- DESIGN.md § Components: Phone tab bar ("active in accent-text"), Segmented control, Phone board tabs, Project group (chevron in `faint-mark`), KB tree (open and closed folder glyphs in `faint-mark`; current folder shown by glyph colour only, `kb-tree`)

- **Phone tab bar:** the active item (accent-text) against an inactive one (faint) differs at **1.06:1** light and 2.06 dark. Only the hue changes.
- **Segments and phone column tabs:** the selected wash is **1.15** light and **1.21** dark against the box.
- **Chevrons and folder glyphs:** they carry the collapsed and expanded state but are drawn in `faint-mark` (**2.62**). This breaks DESIGN's own rule that faint-mark is "never a state cue".

These fail 1.4.1 and 1.4.11.

Fix:
- Tab bar active: a filled icon variant, 700-weight label and `aria-current="page"`.
- Selected segment and column tab: a 1px `{colors.accent}` inset ring (3.30), 650 weight and `aria-checked` / `aria-selected`.
- State-carrying chevrons and open/closed folder glyphs: `#878F93` (3.29 on box, 3.02 on the group header).
- KB current folder: also `aria-current="location"` on the folder in the tree.
- Active page: `aria-current="page"`.

**[Accessibility · A11Y-12]** — Status icons rely on colour alone where no text sits beside them (A11Y-12)
Where:
- DESIGN.md § Issue atoms ("16px ring icon coloured by status")
- `issue-chip` ("live status icon in its status colour")
- Link-to-issue picker rows, sub-issue rows, board column headers
- EXPERIENCE.md § Inline link chip (screen readers hear "done" only)

Todo (grey), In progress (amber) and Review (violet) are told apart only by colour wherever no status pill is shown: chips in pages, picker rows and sub-issue rows. Custom statuses (D5) make this worse.

Fix:
- "Each status category has a distinct glyph shape: backlog dashed ring, todo empty ring, in progress half-filled ring, review ring with dot, done filled tick, cancelled ring with slash."
- "Every status icon has a text equivalent ('In progress') in its accessible name."
- Change the chip's screen reader string to "{key} {title}, {status}" for every status, not only done.

**[Accessibility · A11Y-13]** — Several live regions are missing or contradict the mocks (A11Y-13)
Where:
- EXPERIENCE.md § State Patterns (Optimistic create, Rate-limited, Sign-in error, Post sign-in, Reconnecting, Save)
- key-login §3 markup

- **Optimistic create:** success and failure are not announced, and `PREFIX-…` is read as "prefix dash dot dot dot".
- **Lockout countdown:** the mock wraps the countdown text in `role="status"`, so every minute change is announced. That contradicts "announced once".
- **Invalid credentials:** the spec says polite, but the mock uses `role="alert"`.
- **Post sign-in:** no focus target or announcement when Today arrives.
- **Reconnecting:** there is no "Reconnected" announcement.
- **`⌘S`:** "Version n saved" is not announced.

Fix:
- Optimistic create: "announce 'Created {KEY} {title}' politely when the key is confirmed; failure announced assertively with the retry button focusable; pending key has accessible text 'saving'."
- Lockout: "the lockout sentence is announced once; the minute value sits in an `aria-live="off"` span; at zero, replace it with 'You can sign in again.' (polite)."
- Sign-in error: settle on polite `role="status"` and fix the mock.
- Post sign-in: "after sign-in focus moves to Today's h1."
- Reconnect: "on reconnect, announce 'Connected' once."
- `⌘S`: "`⌘S` announces 'Version {n} saved'; routine autosave is not announced."

**[Accessibility · A11Y-14]** — The reduce-motion inventory is incomplete (A11Y-14)
Where:
- EXPERIENCE.md § Motion
- § Accessibility Floor (Reduce motion)
- DESIGN.md § Components (Row pending "jade shimmer bar")

These are covered: caret, spring expand, card tilt, celebration, toast slide-in, sign-in sweep and fade, loader pulse and segment. These have no reduce-motion rule:
- the looping "Saving" shimmer
- the group and tree chevron rotation
- the drop-line glide between slots
- menu, popover, palette and bottom-sheet open and close transitions
- toast exit
- Today fading in after the loader
- optimistic page-switch transitions
- any smooth scroll on J/K or palette jumps
Fix: Replace the prose with a table (Animation · Duration · Default · Reduce-motion), one row per motion. The rows above become: shimmer static at 55%, chevrons swap without rotating, drop line jumps, menus appear with at most a 100 ms opacity change, scroll jumps instantly. Add the rule "no loop faster than 1 cycle/s; no full-screen luminance change faster than 300 ms." No current item flashes over the thresholds.

**[Accessibility · A11Y-15]** — Hover-only and tooltip affordances have no focus or touch equivalent (A11Y-15)
Where:
- EXPERIENCE.md § Rail footer (avatar "tooltip"), Board card ("name on hover / long-press"), Locked setting ("tooltip names the locking level"), Block handle, Floating formatting toolbar
- DESIGN.md § Issue view Sidebar (`attribute-hint` "`S` click or press to change")

- **Tooltips:** the mock uses `title` tooltips, which never appear on keyboard focus or on touch (1.4.13).
- **Floating toolbar:** it appears only on selection, with no keyboard way in and no formatting shortcuts listed.
- **Attribute hint:** it is not tied to the Status control, and on phone it tells users to "press" a key they don't have.

Fix:
- "Tooltips show on hover and on focus, persist while hovered, and dismiss on `Esc`; never use `title`."
- "Formatting shortcuts `⌘B`, `⌘I`, `⌘E` (code), `⌘⇧H` (highlight), `⌘⇧K` (link); `Alt+F10` moves focus into the floating toolbar (ARIA toolbar, arrow keys between buttons)." Add these to the shortcut map.
- "`attribute-hint` is exposed as `aria-keyshortcuts="S"` on the Status control, hidden from AT as text, and hidden on touch layouts."

**[Accessibility · A11Y-16]** — The rail footer (32px tools, 5px gap) contradicts "44px on phone and desktop" (A11Y-16)
Where:
- EXPERIENCE.md § Accessibility Floor ("44px on phone and desktop")
- DESIGN.md `rail-footer`
- E1

With a 37px pitch, 44px hit areas would overlap by 7px. The spines contradict each other. Where Trash, Settings and theme live on phone is still open (E1), so they could carry 32px over to phone.
Fix: Change the Floor line to: "≥ 44px on phone and touch input (`pointer: coarse`); ≥ 24px with 24px spacing (WCAG 2.5.8) on desktop pointer." The 32px / 5px desktop footer then passes. Add to E1: "rail tools on phone are 44px."

**[Accessibility · A11Y-17]** — Sticky phone chrome can hide focused items (WCAG 2.4.11), and forced colors is not considered (A11Y-17)
Where:
- DESIGN.md § Layout (phone: 68px tab bar, FAB, pinned composer)
- § Feedback (toast, banners)
- All rings drawn as `box-shadow`

Focus that moves under the tab bar, the pinned composer, the FAB or the toast is hidden (2.4.11 AA). In forced-colors or high-contrast mode, every box-shadow ring, input border, active wash and glow disappears.

Fix:
- "Scroll containers set `scroll-padding-bottom` = tab bar + composer + toast heights; focused elements scroll into the visible area."
- "Under `forced-colors: active`, boundaries and focus use `outline`/`border` with system colours; glows are dropped."

**[Accessibility · A11Y-18]** — Reflow, zoom and text spacing are not specified (E14 open) (A11Y-18)
Where:
- EXPERIENCE.md § Responsive & Platform (Breakpoints not decided)
- DESIGN.md fixed heights (AI and reconnecting banners 34px, tab bar 68px, toggles) and `white-space: nowrap` on chips and hints

At 400% zoom (320 CSS px wide), the 260px rail, the 316px sidebar and the 720px readable column cannot fit without two-dimensional scrolling (1.4.10). Fixed-height bars and no-wrap text clip at 200% text size or with text-spacing overrides (1.4.4, 1.4.12).

Fix:
- "Breakpoints are in CSS px; below 600px the phone layout applies, so desktop zoom ≥ 250% gets the phone layout."
- "Bars and pills use `min-height`, not `height`; labels may wrap; no text is truncated without its full value in the accessible name or a tooltip."

**[Accessibility · A11Y-19]** — Text next to special glows has no clearance rule (A11Y-19)
Where:
- DESIGN.md § Elevation & Depth (Rule: "pixel samples … ≥ 4.9")

Where the light halo (42%) is at its strongest, muted text measures 4.12, faint 3.67 and accent-text 3.45. Where the dark halo (43%) peaks, muted-dark measures 2.20 and faint-dark 1.89. The spine relies on pixel samples from today's layouts. Nothing stops a later layout from putting text inside the halo, for example a helper line under the FAB, quick-add or primary button.
Fix: Add to the Rule: "No text within 16px of a special-glow element's edge (12px for `tick`), except the element's own label; re-sample if a layout breaks this."


### Low (23)

**[Flow coverage]** — UJ-3 step 1 still tags root's create-user surface as "[surface: E2]", but E2 is partly closed (§1 · EXPERIENCE 354)
root uses Instance settings › Users (EXPERIENCE 354 vs 381; `.working/key-settings.html` §6).
Fix: cite Instance settings › Users and the mock frame.

**[Flow coverage]** — UJ-1 step 3 depends on E5 (which project gets a Today quick-add issue), and with All workspaces on (step 2) that is the hardest case (§1 · EXPERIENCE 332, 384)
The assumption "lands in the Life project" has no rule a story can implement (EXPERIENCE 332, 384).
Fix: decide E5 before stories, or state an interim rule (for example, the last-opened project in the workspace group the cursor is in).

**[Token completeness]** — The toggle's on-state colour is unspecified ("accent on [ASSUMPTION: on-state colour not mocked]", DESIGN 792), yet Safe mode and the setting toggles are in approved mocks (§2 · DESIGN 792)
Fix: read the value from `key-settings.html` §5 and give it a token reference.

**[Token completeness]** — The board header title size (44px) has no typography token (§2 · DESIGN 707)
It borrows `display-issue` implicitly ("board header uses 44px", DESIGN 707).
Fix: add `display-board` or point at `display-issue` explicitly.

**[Component coverage]** — Some visual components have no behavioural row (§3)
**Primary / Ghost button**, **Menus** (generic), **Drag** (behaviour lives in Interaction Primitives), **Done foot / Show all done** and **Instance settings › Users** (behaviour lives in Settings & Inheritance, not Component Patterns).
Fix: add one-line rows or cross-references, so a "find by component name" lookup succeeds.

**[State coverage]** — These states are not specified (§4)
Instance settings › Users "username already taken" on Add user, a deactivated user trying to sign in (FR-9), and an expired history version (3-day retention, FR-68).
Fix: add short rows or fold them into the existing sign-in error and History rows.

**[Visual reference coverage]** — The promotion set is unstated (§5)
"Mocks will be promoted to `mockups/` at Finalize" (590) does not say whether explorations (`direction-*`, `round3/4`, `logo-n-options*`, `dark-bg-variants`) go to `mockups/`, an archive, or stay in `.working/`.
Fix: state that only `key-*.html` (plus `dark-themes-v2.html` for the preset table) are promoted, and say where history goes.

**[Visual reference coverage]** — DESIGN 590 calls `round4.html` "(latest — …)" in the same list that ranks `key-*` above it (§5 · DESIGN 590)
Fix: drop "latest" from round4.

**[Bloat & overspecification]** — The Elevation & Depth "Dark analysis" paragraph (742) is design reasoning that no consumer acts on (§6)
Keep the role recipes and drop the analysis, or move it to the memlog.
Fix: 

**[Bloat & overspecification]** — EXPERIENCE "Accounts and roles" (42–48) partly restates the PRD glossary (Root, Member) and FR-12 (§6)
Fix: keep only the UX-specific lines (owner works as `@vipin`, which surfaces are drawn as root) and cite the PRD for the rest.

**[Bloat & overspecification]** — The Login component (DESIGN 874) is one ~400-word paragraph mixing layout, pixel values, fade stops and memlog history (§6 · DESIGN 874)
Fix: split it into a small table (element · token · value).

**[Inheritance discipline]** — The product rename is missing from the PRD deltas (§7)
The PRD used the earlier working name throughout and holds the name as Open Question 3 / addendum A3; the spines adopt NUCLEUS (memlog line 17). The deltas table omits this, so correct-course will not carry it back.
Fix: add a P5 row ("OQ3 resolved: NUCLEUS; availability unchecked").

**[Inheritance discipline]** — Glossary drift (§7)
the PRD status name is "In-progress", the spines use "In progress"; the PRD term is "KB" and "Workspace activity", the rail labels are "Knowledge" and "Activity". UI labels may differ, but EXPERIENCE Voice line 96 demands exact terms.
Fix: note in Voice and Tone that rail labels "Knowledge" / "Activity" are the UI names for KB / Workspace activity, and align "In-progress".

**[Shape fit]** — The invented sections (Editor, Settings & Inheritance, Theming, First-run wizard, Motion) earn their place, but some content is duplicated (§8)
The First-run wizard rules appear in three places (Component Patterns 169 → section 293–302, State Patterns 187–188), and Motion repeats the sign-in and loader timings given in State Patterns.
Fix: keep timings in State Patterns only and have Motion reference them.

**[Shape fit]** — DESIGN's Login section still says the theme toggle form is "[ASSUMPTION: form]" (877), while the wizard section (881) and memlog (line 159) fix it as the login's three-segment Light / Dark / System control (§8)
Fix: drop the assumption.

**[Accessibility · A11Y-20]** — Accent text on tints (A11Y-20)
Where:
DESIGN.md § Colors (rules after the retune).

`accent-text` measures 4.01 on accent-soft and 4.23 on the board column. `accent-ink` measures 4.46 at the Mist room's glow peak. The rule already forbids accent-text on tints. The login eyebrow (accent-ink) is safe only while it stays clear of the top-right glow.
Fix: Add a lint rule: "accent-text only on `{colors.box}`/`{colors.menu}`". Add: "login eyebrow stays in the left 60% of the hero."

**[Accessibility · A11Y-21]** — status-done on the overdue tint (A11Y-21)
Where:
DESIGN.md frontmatter `status-done`.

`status-done` measures **2.97** on the overdue tint. This only matters for a done item that still shows overdue styling, as in backlinks.
Fix: "Done items never take overdue styling" (spec line), or use `{colors.accent-ink}` for the icon on the tint.

**[Accessibility · A11Y-22]** — danger on danger-soft (A11Y-22)
Where:
DESIGN.md frontmatter `danger-soft`.

`danger` measures **4.40** on `danger-soft`. The token is defined but unused in the mocks.
Fix: "danger-soft is a fill behind icons only; danger text sits on box." Or set `danger-soft: '#FDF1F1'`.

**[Accessibility · A11Y-23]** — Copy that assumes a pointer, or leaves a state unexplained (A11Y-23)
Where:
EXPERIENCE.md § Voice and Tone (Empty board column, Login, Reconnecting), § State Patterns (Rate-limited, Optimistic create failure E7), DESIGN.md `attribute-hint`.

- "When something is ready for a second look, **drag** it here" assumes a pointer.
- The lockout counts only in minutes and says nothing when it ends.
- The failed-create copy is undefined.
- "Reconnecting…" doesn't say whether edits are safe.
- The disabled lockout button (42% opacity, label 1.77–2.23, exempt) drops out of the tab order with no reason given.

Fix:
- Empty column: "When something is ready for a second look, it shows up here."
- Lockout under 60 s: "Try again in {N} seconds." At zero: "You can sign in again."
- Use `aria-disabled` plus `aria-describedby` pointing to the lockout message instead of `disabled`.
- Failed create: "Couldn't save {title}. Retry".
- Reconnecting: "Reconnecting… Your changes are kept." (if E10 confirms).

**[Accessibility · A11Y-24]** — Inputs labelled only by placeholder (A11Y-24)
Where:
DESIGN.md § Quick-add field, Comment composer, Command palette, Search.

The placeholder is the only visible label, and the placeholder colour is faint or muted.
Fix: "Every input has a programmatic label (`aria-label="New issue title, due today"`, 'Write a comment', 'Search or run a command'); placeholders are never the only label."

**[Accessibility · A11Y-25]** — Smaller shortcut conflicts (A11Y-25)
Where:
EXPERIENCE.md § Component Patterns (Workspace card), § Interaction Primitives.

- `⌘1` / `⌘2` for workspaces override the browser's tab switching.
- `Alt+↑/↓` overrides macOS Option+Up/Down (jump to paragraph) inside text.
- `⌘K` for the palette conflicts with the common editor link shortcut.

Fix:
- Workspaces: `⌘⇧1…` or palette only.
- Block move: keep `Alt+↑/↓` but list it in `?`, and add `⌘⇧↑/↓` as an alias.
- Link: confirm `⌘K` = palette everywhere and give link `⌘⇧K` (see A11Y-15).

**[Accessibility · A11Y-26]** — Accessible authentication (WCAG 3.3.8) (A11Y-26)
Where:
EXPERIENCE.md § Login form.

Nothing guarantees that password managers and paste work on the login form.
Fix: "Username `autocomplete="username"`, password `autocomplete="current-password"`, paste never blocked; reveal toggle is a real button."

**[Accessibility · A11Y-27]** — Landmarks, language and dates (A11Y-27)
Where:
EXPERIENCE.md § Accessibility Floor, § Foundation (Language).

The phone tab bar is not listed as a landmark, and the document language and machine-readable dates are not specified.

Fix:
- "Phone tab bar is `<nav aria-label="Main">`; the issue sidebar is `<aside aria-label="Attributes">`."
- "`<html lang="en">`."
- "Dates render in `<time datetime>` with the full locale date as accessible text (e.g. relative 'Yesterday' reads 'Yesterday, 24 November 2026, overdue')."

## Mechanical notes

- **Token script.** 0 unresolved references, 0 invalid hex. Light-only: `backdrop-mid`, `backdrop-glow-2`, `box-shadow-tint`, `group-header-start/end`, `hero-mid`, `active-start/end`, `button-edge` (declared); `button-primary-start/mid/end/edge`, `glow-special-bloom`, `app-icon-tile-start/mid/end`, `app-icon-edge`, `app-icon-bloom` (undeclared). Dark-only: `frame-dark`, `box-glow-dark`, `group-header-dark`, `control-surface-dark`, `phone-surface-dark`, `active-dark` (declared); 14 glow/avatar/login tokens (undeclared, see §2).
- **Spot-checked contrast.** These match the spine: faint/box 4.83, label-ink/box 4.83, accent-text/box 4.54, on-accent/`button-primary-end` 6.62, danger/overdue-tint 4.53, hero-meta 5.00, chip-ink/chip 5.41, press-ink/press-end 4.98, faint-dark on overdue-tinted card 4.85, hero-meta-dark 6.06. Mismatches and gaps: accent-dark/box-dark 11.96 (prose says 11.6); focus-ring light 1.81 (not listed); control-ring 1.26 (D16, known).
- **Broken or stale cross-refs:**
  - DESIGN 590 "Known mock drift" covers only round4. `key-issue.html` §3's caption still says "form is an assumption, D8", but D8 is closed. Fine under spine-wins, but worth a note before promotion.
  - The no-org rail text differs between files. DESIGN 860: "Instance settings and the root avatar only". DESIGN 780 and EXPERIENCE 40: root's footer shows the theme button plus the avatar. Both are true but say it differently; align them.
  - The DESIGN 700 rule mentions "the FAB glyph use the same on-accent (5.05 on accent)". The FAB now sits on `button-primary-*` (≥ 6.62).
- **Frontmatter.** Both files are `status: draft` with `created`, `updated` and `sources`. DESIGN adds `title` and `description` (fine). DESIGN `sources` lists `.memlog.md`, but not the brainstorm-intent file that EXPERIENCE cites; harmless.
- **Mermaid.** None present.

## Reviewer files
- `review-rubric.md`
- `review-accessibility.md`
