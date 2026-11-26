---
title: NUCLEUS — Accessibility review (Reviewer Gate, accessibility lens)
reviewed: DESIGN.md, EXPERIENCE.md (2026-11-26), .memlog.md (to entry 188), PRD NFR-15 / FR-22, FR-23, FR-32, FR-33, FR-46, FR-55, FR-75, FR-77, FR-81, FR-82, approved mocks .working/key-*.html, presets in .working/dark-themes-v2.html
date: 2026-11-26
floor: WCAG 2.2 AA (text 4.5:1, non-text UI 3:1); full keyboard operation; screen reader support on desktop and phone (labels, focus order, landmarks); 44px touch targets on phone; reduce-motion respected (glow pulse, sign-in sweep and fade, celebration, loader pulse, caret); overdue not shown by colour alone; English only, locale dates
---

# Accessibility review

**Severity** is the impact on users: **critical** means users cannot do the task, **high** means a floor commitment or a WCAG 2.2 AA criterion fails for a whole group of users, **medium** means a partial or conditional failure or a missing spec line that is likely to cause a failure in build, and **low** means polish or a risk worth closing.

| Severity | Count |
|---|---|
| Critical | 1 |
| High | 8 |
| Medium | 10 |
| Low | 8 |
| **Total** | **27** |

## Method

Contrast was recomputed with a Python script using WCAG 2.x relative luminance. The script parsed every `colors:` token in the DESIGN.md frontmatter. Alpha tokens were blended over the surface they actually sit on: box, card, menu, kbd, code surface, board column, group header, overdue tint, the overdue card (danger mixed in at 7% light and 10% dark), the pending stripe, the chip and active washes, the hero card, the Mist room with its glow, the phone surface and the login surfaces. The script checked **505 pairs**: light, Nucleus Dark, and presets N1–N6, each preset with both its mock ramp from `dark-themes-v2.html` and the neutral Nucleus Dark ramp. **80 pairs fail.** Pairs that never occur in the spine or the mocks are left out of the findings below.

Script: `/private/tmp/claude-502/-Users-vkarade-work-nucleus-claude/7552f3ca-2f91-4f3f-9ad1-6012b1fca72b/scratchpad/contrast.py` (run `python3 contrast.py all` for every pair). The fix values below were found by keeping each token's hue and changing only its lightness until it passes.

The mocks were checked from their extracted CSS and markup:

- No mock has a `:focus` or `:focus-visible` rule. The only focus state drawn is `.lin.focus` on the login field.
- Only key-login and key-first-run have `prefers-reduced-motion` rules.
- `aria-label` appears only in login, first-run, kb-editor and settings.

### What passes (no action)

- **Core text ramps on their main surfaces.** Ink, ink-2, muted, accent-text on white, chip-ink, active-ink, status-progress-text, danger on box and on the overdue tint (4.53), hero-meta, warn-ink and all syntax colours pass. In dark, every text token passes on every Nucleus Dark surface, and faint-dark is at least 4.85.
- **Labels on fills.** on-accent passes on every primary, accent and press-fill stop in both themes (minimum 4.98).
- **Done chip and strike.** Muted on kbd is 5.07 light and 6.34 dark, and the strike line is at least 3:1.
- **Status icons.** Light todo, backlog and progress icons are at least 3.33. Dark icons are at least 3.17.
- **Overdue cue.** The tint is backed by relative wording, heavier weight, "N overdue" in the group header and "overdue" in the accessible name. This meets 1.4.1.
- **Flashing.** Nothing exceeds the thresholds. The fastest loop is the 1.3 s loader segment, and the celebration pulse, sign-in sweep and fade each run once.
- **No time limits.** The undo toast has no timer, which removes a 2.2.1 risk.

---

## Critical

### A11Y-01 · The focus ring is nearly invisible in light mode and on primary buttons, and no component specifies it
**Where:**
- DESIGN.md frontmatter `focus-ring` / `focus-ring-dark`
- DESIGN.md § Colors (Jade accent)
- EXPERIENCE.md § State Patterns (Focus)
- All key-*.html: no focus rules

**Problem:** `focus-ring` `#5FD3C1` measures:

| Against | Ratio |
|---|---|
| box | **1.81:1** |
| Mist room | **1.66** |
| board column | **1.69** |
| light primary button (start / end stop) | **1.29 / 1.39** |
| its own 24% halo | **1.15** |

The dark `#3BE8B5` passes on the dark box (11.96) but measures **1.12 to 1.61** against the dark mint primary button it surrounds.

No component gives the ring's width, offset, shape or presence. The mocks implement rings with `box-shadow`, which disappears in Windows forced-colors mode. Keyboard-first is the product's first promise (FR-55, NFR-15), and in the default light theme sighted keyboard users cannot see where they are (1.4.11, 2.4.7).

**Fix:**
- Light: `focus-ring: '#0A6F62'` (6.06 on box, 5.56 on the room, 5.65 on the board column, 4.31 on the mint button).
- Keep `#5FD3C1` only as the decorative quick-add ring, under the name `focus-halo`.
- Add a component token:
  `focus-indicator: { outline: '2px solid {colors.focus-ring}', offset: '2px', offset-fill: '{colors.box}', radius: 'element radius + 2px', implementation: 'CSS outline (forced-colors safe), never box-shadow alone', applies: 'every focusable element incl. rows, cards, tree nodes, chips, segments, menu items, editor blocks with handles' }`
- Dark: keep `#3BE8B5`. The 2px offset gap in `{colors.box-dark}` separates the ring from the mint buttons.
- Add focused-state frames for the rail, a Today row, a board card, a tree node, the primary button and a segmented control to one mock before build.

---

## High

### A11Y-02 · Input borders, toggles and unchecked checkboxes are below 3:1 (D16 still open)
**Where:**
- DESIGN.md § Colors (Contrast, the "Not retuned" rule)
- DESIGN.md § Components (Toggle, Ghost button, Quick-add, Check list)
- Appendix D16
- Mocks: `.tgl`, `.ck .cbx`, `--ctl-ring`

**Problem:** These boundaries identify a control or its state. Users with low vision cannot find the input or tell whether a toggle is on, which affects Safe mode and every setting (1.4.11).

| Token | Use | Light | Dark |
|---|---|---|---|
| `control-ring` `#DFE7E5` / `#FFFFFF14` | input and ghost borders | **1.26** | **1.22** |
| `hairline-strong` `#D4DEDB` / `#30333A` | toggle-off track, unchecked check-list box (`.ck .cbx`) | **1.38** | **1.48** |
| White thumb on the toggle-off track | toggle state | **1.38** | n/a |
| White thumb on the toggle-on track (accent-dark) | toggle state | n/a (3.3, passes) | **1.57** |
| `glow-special-field-border` `#3FC4AE` | quick-add border | **2.16** | n/a |
| N1–N6 `hairline-strong` / control ring | same | **1.43–1.66 / 1.20–1.27** | |

**Fix:** Close D16 as "darken to 3:1". Keep hairlines that only decorate as they are. Add new tokens for boundaries that identify a control:
- `control-border: '#7A9B93'` (3.03) and `control-border-dark: '#FFFFFF60'` (3.53 over box-dark). Use them for input, select, ghost-button and comment-composer borders.
- `toggle-off: '#76968C'` (3.23 on box, 3.01 on the column) and `toggle-off-dark: '#5F6572'` (3.20).
- Toggle-on thumb in dark: `{colors.on-accent-dark}` `#03231A` (10.64) instead of `#FFFFFF`.
- Unchecked box border: `{colors.toggle-off}` / `{colors.toggle-off-dark}`.
- `glow-special-field-border: '#33A592'` (3.03). The glow stays.
- Presets need a per-preset `hairline-strong` for control use: N1 `#5F6572`, N2 `#6F707B`, N3 `#54648D`, N4 `#64646F`, N5 `#677487`, N6 `#757069`. Each is at least 3.0 on box and card.

### A11Y-03 · The shipped dark presets N1–N6 fail AA and would trip their own AA warning
**Where:**
- DESIGN.md § Colors (Theme presets): the "follow-up check" note
- EXPERIENCE.md § Theming (Presets)
- FR-75

**Problem:** In every preset, the mock ramp's `faint` on the overdue tint over a card fails, at **4.07 to 4.28** (N1 4.25, N2 4.07, N3 4.28, N4 4.22, N5 4.07, N6 4.09).

The neutral Nucleus Dark ramp also fails on N5: `faint-dark` measures **4.42** on the card, **4.48** on the menu and **4.42** on the kbd. `status-todo-dark` measures **2.99** on the N2 card and **2.89** on the N5 card.

The table's "Min text" column (4.61 to 4.78) was measured on box only. Because these are curated presets, a user who picks one gets the FR-75 "below AA" warning on a theme the product shipped.

**Fix:** Before the presets ship, give each one its own text ramp. Faint (mock ramp): N1 `#749088`, N2 `#859E96`, N3 `#728F87`, N4 `#749088`, N5 `#88A099`, N6 `#859E96`, each at least 4.51 on the overdue card and at least 4.97 elsewhere. If the neutral ramp is adopted instead: N5 `faint-dark: '#969BA2'` (minimum 4.50). Set `status-todo` / `status-backlog` to `#747B82` on N2 and `#767D84` on N5. Replace the "Min text" column with the worst case across all surfaces, including the overdue card.

### A11Y-04 · Focus order, trap and restore are specified only for the avatar menu
**Where:**
- EXPERIENCE.md § Component Patterns (Avatar menu: "[ASSUMPTION]"; Command palette; Theme editor; Attribute chips; Issue view)
- EXPERIENCE.md § Accessibility Floor ("focus never trapped except inside modal surfaces")

**Problem:** Missing or unspecified:
- **Rail:** no full tab order is given, and there is no skip link.
- **Issue view:** the order between the main column and the sidebar, and where focus lands on open, are not given.
- **Palette:** no focus rule (input focus, combobox with `aria-activedescendant`).
- **Popovers:** the theme Preview popover, attribute pickers, slash menu, Link-to-issue picker, org, workspace and project menus, and the phone bottom sheets have no trap or restore rule.
- **Return paths:** where focus goes after the issue view closes with `Esc`, after a toast's Undo, and after Trash, Restore or Delete is not given.
- **Confirmations:** the permanent-delete and Reset password / Deactivate confirmations have no rule.
- **Modality:** the list of which surfaces are modal is not given.

Keyboard and screen reader users get lost when focus falls to `<body>` (2.4.3).

**Fix:** Add a § Focus management table to EXPERIENCE.md.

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

### A11Y-05 · Icon-only controls have no accessible names
**Where:**
- EXPERIENCE.md § Component Patterns (Rail footer, Theme toggle, Phone tab bar & FAB, Content box expand, Toast)
- DESIGN.md § Components (Floating formatting toolbar, Issue view top bar "icon buttons", Column "plus icon")
- key-login: password reveal is a `<span title>`

**Problem:** Only the avatar has a defined name ("Vipin (@vipin), account menu"). Screen reader users on desktop and phone hear "button" with no purpose (4.1.2) on all of these:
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

**Fix:** Add an "Accessible name" column to the Component Patterns table:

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

### A11Y-06 · The Undo toast has no live region and no keyboard route
**Where:**
- EXPERIENCE.md § State Patterns (Undo)
- DESIGN.md § Feedback (Toast with Undo)
- EXPERIENCE.md § Interaction Primitives

**Problem:** The toast is the main action feedback (UJ-1 step 6). There is no `role="status"`, no rule on whether it takes focus, and no shortcut for Undo. Because it sits bottom-centre, outside the tab order near the item that changed, keyboard users cannot reach Undo without tabbing through the whole page. Screen reader users are never told the action happened (4.1.3).

**Fix:** Add these spec lines:
- "Toast is a `role="status"` polite live region and never moves focus."
- "`⌘Z` / `Ctrl-Z` outside text fields triggers the toast's Undo; `F6` (or the palette command 'Undo last action') moves focus to the toast; `Esc` with focus in the toast dismisses it."
- "After Undo, announce '{Verb} undone' and return focus to the affected row."
- Add `⌘Z` to the shortcut map.

### A11Y-07 · Single-key shortcuts have no scope or opt-out rule, and Esc is overloaded
**Where:**
- EXPERIENCE.md § Interaction Primitives (`C`, `S`, `J`/`K`, `?`, the unset picker letters, `Esc`)
- E12

**Problem:**
- **Character keys:** WCAG 2.1.4 (Level A) requires that single character shortcuts can be turned off or remapped, or are active only when a component has focus. The spine does not say that `C`, `S`, `J`, `K` and `?` are ignored while focus is in an input, the editor or a contenteditable, and it offers no off switch.
- **Screen reader conflicts:** speech-input users and screen reader browse-mode keys conflict with these letters (NVDA: C = combo box, S = separator, K = link).
- **Esc:** it already means close popover, leave the issue view, leave quick-add and dismiss the toolbar. Inside the issue description editor it is undefined whether Esc blurs the editor or leaves the view.

**Fix:**
- "Single-key shortcuts fire only when focus is not in a text input, textarea, contenteditable or open menu."
- "Personal setting 'Single-key shortcuts' (on by default) under the avatar menu turns them off; every action stays reachable via the palette."
- "Esc precedence: close topmost popover or menu, then collapse the editor selection, then blur the editor or field, then leave the issue view. Each press does one step."

### A11Y-08 · Dragging has no single-pointer alternative for the tree, block, row and ordering moves (WCAG 2.5.7)
**Where:**
- EXPERIENCE.md § Interaction Primitives (Pointer & touch)
- § Accessibility Floor ("status picker / move commands")
- § Component Patterns (KB tree, Block handle, Table, Board card)
- FR-32

**Problem:**
- **Board cards:** status changes work through the issue's status picker. Order within a column (the drop line between slots) has no alternative.
- **KB tree:** moves (FR-32) have no keyboard command and no tap command.
- **Tables, images and code blocks:** they move only by their hover handle. `Alt+↑/↓` is defined for text blocks only.
- **Table rows and columns:** reordering is by hover handle only.
- **Phone:** a long-press drag collides with VoiceOver and TalkBack gestures.

2.5.7 (AA) requires a single-pointer alternative, and NFR-15 requires a keyboard one.

**Fix:**
- "Every draggable item has a '⋯' / context menu (button, keyboard `Shift+F10`, long-press on phone) with **Move to…** (folder picker for tree items; status/attribute picker for cards), **Move up / Move down** (card order, blocks, table rows/columns)."
- "`Alt+↑/↓` moves any focused block, including tables, images and code blocks."
- "The block handle appears on hover **and when the caret or focus is inside the block**, and is itself focusable."
- Announce the result, for example "Moved Squats to Fitness".

### A11Y-09 · Phone controls are drawn well under 44px, and the hit-area rule has no geometry
**Where:**
- EXPERIENCE.md § Accessibility Floor (touch targets)
- DESIGN.md § Components (Phone tab bar, Phone board, Issue view Phone, Toast, Floating formatting toolbar, KB tree)
- key-board, key-issue and key-today phone frames

**Problem:** Measured from the mock CSS:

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

**Fix:** Add a phone sizing table to DESIGN.md § Layout (phone):
- Column tabs, segments, scope chip and attribute chips: `min-height: 44px` (padding 12px 14px; the attribute row gets 8px vertical padding).
- Tab-bar items: the full width of the bar, with a 48px-tall tap zone above the safe-area inset.
- Icon buttons, password reveal and toast ×: 44 × 44.
- Undo: 44px-tall text button.
- Toolbar buttons: 44px on touch, with a 4px gap.
- Tree rows: 44px on touch.
- Composer: 44px.

Rule: "Where a drawn element is smaller than 44px, its invisible hit area extends to 44px and the gap to the neighbouring target is at least `44 − drawn size`; otherwise enlarge the drawn element."

---

## Medium

### A11Y-10 · Light faint and label text fail on real tinted surfaces
**Where:**
- DESIGN.md § Colors (Contrast: "All text inks pass AA")
- § Components (Row pending, Card "↳ PARENT-KEY", Project group, Done foot)

**Problem:** The contrast tables only measured box and code surface. The failures, with how they appear in the mocks:

| Text | Surface | Ratio | Where it appears |
|---|---|---|---|
| `faint` `#6B7377` (pending key `PREFIX-…`) | pending stripe `#F4F6F6` | **4.46** | Today and list pending rows |
| `faint` (sub-issue parent hint, "no due date") | overdue tint / overdue card | **4.35** | `.ctop .par` on `.card.late` |
| `faint` | group-header gradient start / room | **4.43** | |
| `label-ink` `#6C7376` | group header / room | **4.42** | |
| `label-ink` | board column | **4.4999** | |

**Fix:** Change `faint: '#697074'` (4.53 to 5.04 on every surface above) and `label-ink: '#6B7174'` (at least 4.54). Both keep their hue and the look. Re-run the contrast table across all tinted surfaces and replace the "all pass" sentence with the measured worst case.

### A11Y-11 · Selected and active states rely on colour or on boundaries below 3:1
**Where:**
- DESIGN.md § Components: Phone tab bar ("active in accent-text"), Segmented control, Phone board tabs, Project group (chevron in `faint-mark`), KB tree (open and closed folder glyphs in `faint-mark`; current folder shown by glyph colour only, `kb-tree`)

**Problem:**
- **Phone tab bar:** the active item (accent-text) against an inactive one (faint) differs at **1.06:1** light and 2.06 dark. Only the hue changes.
- **Segments and phone column tabs:** the selected wash is **1.15** light and **1.21** dark against the box.
- **Chevrons and folder glyphs:** they carry the collapsed and expanded state but are drawn in `faint-mark` (**2.62**). This breaks DESIGN's own rule that faint-mark is "never a state cue".

These fail 1.4.1 and 1.4.11.

**Fix:**
- Tab bar active: a filled icon variant, 700-weight label and `aria-current="page"`.
- Selected segment and column tab: a 1px `{colors.accent}` inset ring (3.30), 650 weight and `aria-checked` / `aria-selected`.
- State-carrying chevrons and open/closed folder glyphs: `#878F93` (3.29 on box, 3.02 on the group header).
- KB current folder: also `aria-current="location"` on the folder in the tree.
- Active page: `aria-current="page"`.

### A11Y-12 · Status icons rely on colour alone where no text sits beside them
**Where:**
- DESIGN.md § Issue atoms ("16px ring icon coloured by status")
- `issue-chip` ("live status icon in its status colour")
- Link-to-issue picker rows, sub-issue rows, board column headers
- EXPERIENCE.md § Inline link chip (screen readers hear "done" only)

**Problem:** Todo (grey), In progress (amber) and Review (violet) are told apart only by colour wherever no status pill is shown: chips in pages, picker rows and sub-issue rows. Custom statuses (D5) make this worse.

**Fix:**
- "Each status category has a distinct glyph shape: backlog dashed ring, todo empty ring, in progress half-filled ring, review ring with dot, done filled tick, cancelled ring with slash."
- "Every status icon has a text equivalent ('In progress') in its accessible name."
- Change the chip's screen reader string to "{key} {title}, {status}" for every status, not only done.

### A11Y-13 · Several live regions are missing or contradict the mocks
**Where:**
- EXPERIENCE.md § State Patterns (Optimistic create, Rate-limited, Sign-in error, Post sign-in, Reconnecting, Save)
- key-login §3 markup

**Problem:**
- **Optimistic create:** success and failure are not announced, and `PREFIX-…` is read as "prefix dash dot dot dot".
- **Lockout countdown:** the mock wraps the countdown text in `role="status"`, so every minute change is announced. That contradicts "announced once".
- **Invalid credentials:** the spec says polite, but the mock uses `role="alert"`.
- **Post sign-in:** no focus target or announcement when Today arrives.
- **Reconnecting:** there is no "Reconnected" announcement.
- **`⌘S`:** "Version n saved" is not announced.

**Fix:**
- Optimistic create: "announce 'Created {KEY} {title}' politely when the key is confirmed; failure announced assertively with the retry button focusable; pending key has accessible text 'saving'."
- Lockout: "the lockout sentence is announced once; the minute value sits in an `aria-live="off"` span; at zero, replace it with 'You can sign in again.' (polite)."
- Sign-in error: settle on polite `role="status"` and fix the mock.
- Post sign-in: "after sign-in focus moves to Today's h1."
- Reconnect: "on reconnect, announce 'Connected' once."
- `⌘S`: "`⌘S` announces 'Version {n} saved'; routine autosave is not announced."

### A11Y-14 · The reduce-motion inventory is incomplete
**Where:**
- EXPERIENCE.md § Motion
- § Accessibility Floor (Reduce motion)
- DESIGN.md § Components (Row pending "jade shimmer bar")

**Problem:** These are covered: caret, spring expand, card tilt, celebration, toast slide-in, sign-in sweep and fade, loader pulse and segment. These have no reduce-motion rule:
- the looping "Saving" shimmer
- the group and tree chevron rotation
- the drop-line glide between slots
- menu, popover, palette and bottom-sheet open and close transitions
- toast exit
- Today fading in after the loader
- optimistic page-switch transitions
- any smooth scroll on J/K or palette jumps

**Fix:** Replace the prose with a table (Animation · Duration · Default · Reduce-motion), one row per motion. The rows above become: shimmer static at 55%, chevrons swap without rotating, drop line jumps, menus appear with at most a 100 ms opacity change, scroll jumps instantly. Add the rule "no loop faster than 1 cycle/s; no full-screen luminance change faster than 300 ms." No current item flashes over the thresholds.

### A11Y-15 · Hover-only and tooltip affordances have no focus or touch equivalent
**Where:**
- EXPERIENCE.md § Rail footer (avatar "tooltip"), Board card ("name on hover / long-press"), Locked setting ("tooltip names the locking level"), Block handle, Floating formatting toolbar
- DESIGN.md § Issue view Sidebar (`attribute-hint` "`S` click or press to change")

**Problem:**
- **Tooltips:** the mock uses `title` tooltips, which never appear on keyboard focus or on touch (1.4.13).
- **Floating toolbar:** it appears only on selection, with no keyboard way in and no formatting shortcuts listed.
- **Attribute hint:** it is not tied to the Status control, and on phone it tells users to "press" a key they don't have.

**Fix:**
- "Tooltips show on hover and on focus, persist while hovered, and dismiss on `Esc`; never use `title`."
- "Formatting shortcuts `⌘B`, `⌘I`, `⌘E` (code), `⌘⇧H` (highlight), `⌘⇧K` (link); `Alt+F10` moves focus into the floating toolbar (ARIA toolbar, arrow keys between buttons)." Add these to the shortcut map.
- "`attribute-hint` is exposed as `aria-keyshortcuts="S"` on the Status control, hidden from AT as text, and hidden on touch layouts."

### A11Y-16 · The rail footer (32px tools, 5px gap) contradicts "44px on phone and desktop"
**Where:**
- EXPERIENCE.md § Accessibility Floor ("44px on phone and desktop")
- DESIGN.md `rail-footer`
- E1

**Problem:** With a 37px pitch, 44px hit areas would overlap by 7px. The spines contradict each other. Where Trash, Settings and theme live on phone is still open (E1), so they could carry 32px over to phone.

**Fix:** Change the Floor line to: "≥ 44px on phone and touch input (`pointer: coarse`); ≥ 24px with 24px spacing (WCAG 2.5.8) on desktop pointer." The 32px / 5px desktop footer then passes. Add to E1: "rail tools on phone are 44px."

### A11Y-17 · Sticky phone chrome can hide focused items (WCAG 2.4.11), and forced colors is not considered
**Where:**
- DESIGN.md § Layout (phone: 68px tab bar, FAB, pinned composer)
- § Feedback (toast, banners)
- All rings drawn as `box-shadow`

**Problem:** Focus that moves under the tab bar, the pinned composer, the FAB or the toast is hidden (2.4.11 AA). In forced-colors or high-contrast mode, every box-shadow ring, input border, active wash and glow disappears.

**Fix:**
- "Scroll containers set `scroll-padding-bottom` = tab bar + composer + toast heights; focused elements scroll into the visible area."
- "Under `forced-colors: active`, boundaries and focus use `outline`/`border` with system colours; glows are dropped."

### A11Y-18 · Reflow, zoom and text spacing are not specified (E14 open)
**Where:**
- EXPERIENCE.md § Responsive & Platform (Breakpoints not decided)
- DESIGN.md fixed heights (AI and reconnecting banners 34px, tab bar 68px, toggles) and `white-space: nowrap` on chips and hints

**Problem:** At 400% zoom (320 CSS px wide), the 260px rail, the 316px sidebar and the 720px readable column cannot fit without two-dimensional scrolling (1.4.10). Fixed-height bars and no-wrap text clip at 200% text size or with text-spacing overrides (1.4.4, 1.4.12).

**Fix:**
- "Breakpoints are in CSS px; below 600px the phone layout applies, so desktop zoom ≥ 250% gets the phone layout."
- "Bars and pills use `min-height`, not `height`; labels may wrap; no text is truncated without its full value in the accessible name or a tooltip."

### A11Y-19 · Text next to special glows has no clearance rule
**Where:**
- DESIGN.md § Elevation & Depth (Rule: "pixel samples … ≥ 4.9")

**Problem:** Where the light halo (42%) is at its strongest, muted text measures 4.12, faint 3.67 and accent-text 3.45. Where the dark halo (43%) peaks, muted-dark measures 2.20 and faint-dark 1.89. The spine relies on pixel samples from today's layouts. Nothing stops a later layout from putting text inside the halo, for example a helper line under the FAB, quick-add or primary button.

**Fix:** Add to the Rule: "No text within 16px of a special-glow element's edge (12px for `tick`), except the element's own label; re-sample if a layout breaks this."

---

## Low

### A11Y-20 · Accent text on tints
**Where:** DESIGN.md § Colors (rules after the retune).
**Problem:** `accent-text` measures 4.01 on accent-soft and 4.23 on the board column. `accent-ink` measures 4.46 at the Mist room's glow peak. The rule already forbids accent-text on tints. The login eyebrow (accent-ink) is safe only while it stays clear of the top-right glow.
**Fix:** Add a lint rule: "accent-text only on `{colors.box}`/`{colors.menu}`". Add: "login eyebrow stays in the left 60% of the hero."

### A11Y-21 · status-done on the overdue tint
**Where:** DESIGN.md frontmatter `status-done`.
**Problem:** `status-done` measures **2.97** on the overdue tint. This only matters for a done item that still shows overdue styling, as in backlinks.
**Fix:** "Done items never take overdue styling" (spec line), or use `{colors.accent-ink}` for the icon on the tint.

### A11Y-22 · danger on danger-soft
**Where:** DESIGN.md frontmatter `danger-soft`.
**Problem:** `danger` measures **4.40** on `danger-soft`. The token is defined but unused in the mocks.
**Fix:** "danger-soft is a fill behind icons only; danger text sits on box." Or set `danger-soft: '#FDF1F1'`.

### A11Y-23 · Copy that assumes a pointer, or leaves a state unexplained
**Where:** EXPERIENCE.md § Voice and Tone (Empty board column, Login, Reconnecting), § State Patterns (Rate-limited, Optimistic create failure E7), DESIGN.md `attribute-hint`.
**Problem:**
- "When something is ready for a second look, **drag** it here" assumes a pointer.
- The lockout counts only in minutes and says nothing when it ends.
- The failed-create copy is undefined.
- "Reconnecting…" doesn't say whether edits are safe.
- The disabled lockout button (42% opacity, label 1.77–2.23, exempt) drops out of the tab order with no reason given.

**Fix:**
- Empty column: "When something is ready for a second look, it shows up here."
- Lockout under 60 s: "Try again in {N} seconds." At zero: "You can sign in again."
- Use `aria-disabled` plus `aria-describedby` pointing to the lockout message instead of `disabled`.
- Failed create: "Couldn't save {title}. Retry".
- Reconnecting: "Reconnecting… Your changes are kept." (if E10 confirms).

### A11Y-24 · Inputs labelled only by placeholder
**Where:** DESIGN.md § Quick-add field, Comment composer, Command palette, Search.
**Problem:** The placeholder is the only visible label, and the placeholder colour is faint or muted.
**Fix:** "Every input has a programmatic label (`aria-label="New issue title, due today"`, 'Write a comment', 'Search or run a command'); placeholders are never the only label."

### A11Y-25 · Smaller shortcut conflicts
**Where:** EXPERIENCE.md § Component Patterns (Workspace card), § Interaction Primitives.
**Problem:**
- `⌘1` / `⌘2` for workspaces override the browser's tab switching.
- `Alt+↑/↓` overrides macOS Option+Up/Down (jump to paragraph) inside text.
- `⌘K` for the palette conflicts with the common editor link shortcut.
**Fix:**
- Workspaces: `⌘⇧1…` or palette only.
- Block move: keep `Alt+↑/↓` but list it in `?`, and add `⌘⇧↑/↓` as an alias.
- Link: confirm `⌘K` = palette everywhere and give link `⌘⇧K` (see A11Y-15).

### A11Y-26 · Accessible authentication (WCAG 3.3.8)
**Where:** EXPERIENCE.md § Login form.
**Problem:** Nothing guarantees that password managers and paste work on the login form.
**Fix:** "Username `autocomplete="username"`, password `autocomplete="current-password"`, paste never blocked; reveal toggle is a real button."

### A11Y-27 · Landmarks, language and dates
**Where:** EXPERIENCE.md § Accessibility Floor, § Foundation (Language).
**Problem:** The phone tab bar is not listed as a landmark, and the document language and machine-readable dates are not specified.
**Fix:**
- "Phone tab bar is `<nav aria-label="Main">`; the issue sidebar is `<aside aria-label="Attributes">`."
- "`<html lang="en">`."
- "Dates render in `<time datetime>` with the full locale date as accessible text (e.g. relative 'Yesterday' reads 'Yesterday, 24 November 2026, overdue')."

---

## Contrast failures (all failing pairs that occur in use)

| # | Pair | Theme | Ratio | Need | Finding |
|---|---|---|---|---|---|
| 1 | focus-ring `#5FD3C1` on box / room / column / primary start / primary end | light | 1.81 / 1.66 / 1.69 / 1.29 / 1.39 | 3 | 01 |
| 2 | focus halo 24% on box | light | 1.15 | 3 | 01 |
| 3 | focus-ring-dark on button start / end | dark | 1.12 / 1.61 | 3 | 01 |
| 4 | control-ring on box | light / dark | 1.26 / 1.22 | 3 | 02 |
| 5 | hairline-strong (toggle off, checkbox) on box | light / dark | 1.38 / 1.48 | 3 | 02 |
| 6 | white thumb on toggle-off track | light | 1.38 | 3 | 02 |
| 7 | white thumb on accent-dark track | dark | 1.57 | 3 | 02 |
| 8 | quick-add border `#3FC4AE` on box | light | 2.16 | 3 | 02 |
| 9 | N1–N6 hairline-strong / control-ring on box | dark presets | 1.43–1.66 / 1.20–1.27 | 3 | 02 |
| 10 | N1–N6 faint (mock ramp) on overdue card | dark presets | 4.07–4.28 | 4.5 | 03 |
| 11 | N5 faint-dark on card / menu / kbd | dark preset | 4.42 / 4.48 / 4.42 | 4.5 | 03 |
| 12 | status-todo-dark on N2 / N5 card | dark presets | 2.99 / 2.89 | 3 | 03 |
| 13 | faint on pending stripe / overdue tint / overdue card / group header / room | light | 4.46 / 4.35 / 4.35 / 4.43 / 4.43 | 4.5 | 10 |
| 14 | label-ink on group header / room / board column | light | 4.42 / 4.42 / 4.4999 | 4.5 | 10 |
| 15 | tab bar active against inactive | light / dark | 1.06 / 2.06 | 3 | 11 |
| 16 | selected segment wash on box | light / dark | 1.15 / 1.21 | 3 | 11 |
| 17 | faint-mark state chevrons and folder glyphs on box | light | 2.62 | 3 | 11 |
| 18 | text at the special-glow halo peak (muted / faint / label-ink / accent-text) | light | 4.12 / 3.67 / 3.67 / 3.45 | 4.5 | 19 |
| 19 | text at the halo peak (muted / faint / label-ink / ink-2) | dark | 2.20 / 1.89 / 2.01 / 3.66 | 4.5 | 19 |
| 20 | accent-text on accent-soft / board column; accent-ink at the room glow peak | light | 4.01 / 4.23 / 4.46 | 4.5 | 20 |
| 21 | status-done on overdue tint | light | 2.97 | 3 | 21 |
| 22 | danger on danger-soft | light | 4.40 | 4.5 | 22 |
| 23 | disabled primary label at 42% opacity (exempt, 1.4.3) | light | 1.77–2.23 | — | 23 |

Not counted as failures: decorative hairlines and card rings (1.15–1.28) and `faint-mark` on icons that sit next to a text label, because they carry no information. The workspace-card `muted` (4.44) is not counted either, because `hero-meta` replaced it.
