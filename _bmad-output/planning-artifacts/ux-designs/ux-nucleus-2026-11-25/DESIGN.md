---
title: NUCLEUS — DESIGN
name: NUCLEUS
description: Visual spine for a self-hosted workspace where every to-do is an issue linked to a knowledge base, with a light theme (Nucleus Light), a default dark theme (Nucleus Dark), six more dark presets and every theme token overridable per settings level (FR-72..77).
status: final
created: 2026-11-25
updated: 2027-01-01
sources:
  - ../../prds/prd-nucleus-2026-11-24/prd.md
  - ../../prds/prd-nucleus-2026-11-24/addendum.md
  - .memlog.md
colors:
  # ---------- LIGHT · L1 Mist on Jade Precise ----------
  # Room (backdrop behind the floating rail and content box)
  backdrop-start: '#EEF7F4'
  backdrop-mid: '#F3F8F6'           # light-only stop
  backdrop-end: '#E7F2EE'
  backdrop-glow-1: '#0E9F8C2B'      # jade 17%, top-right radial
  backdrop-glow-2: '#5FD3C138'      # seafoam 22%, bottom-left radial (light-only)
  # Surfaces
  box: '#FFFFFF'                    # content box, rail, cards, menus
  box-ring: '#0E9F8C1A'             # jade 10% 1px ring on boxes
  box-shadow-tint: '#0A6F6257'      # jade-ink 34% long soft shadow (light-only)
  box-shadow-ink: '#16191B14'       # ink 8% short shadow under boxes (light-only)
  menu: '#FFFFFF'
  scrim: '#16191B6B'                # ink 42%: the layer behind a dialog, sheet or the command palette
  menu-ring: '#0E9F8C24'            # jade 14% 1px ring on menus and popovers
  menu-shadow-tint: '#0A6F6259'     # jade-ink 35% menu shadow (light-only)
  card-shadow-tint: '#0A6F621A'     # jade-ink 10% card shadow (light-only)
  board-column: '#F1F6F4'
  card: '#FFFFFF'
  card-ring: '#E1E9E7'
  group-header: '#EEF5F3'           # one fill for group headers and row hover (FEN-310)
  hero-start: '#CFEFE8'
  hero-mid: '#E8F8F4'               # light-only stop
  hero-end: '#FFFFFF'
  hero-meta: '#5C6366'              # counts line on the workspace card
  kbd: '#F4F8F7'
  code-surface: '#F5F9F8'
  button-fill: '#E9F1EF'            # normal buttons, segmented track, pills (FEN-315)
  button-fill-hover: '#DDE9E6'      # FEN-315
  quiet-surface: '#FFF3DC'          # 'Quiet for 26 h' pill (FEN-325)
  quiet-ink: '#8A5A0B'
  message: '#16191B'                # the message with Undo (FEN-309)
  message-ink: '#FFFFFF'
  message-action: '#5BF2C4'
  control-ring: '#DFE7E5'           # decorative ring on non-interactive frames only; never a control boundary
  control-border: '#74948C'         # boundary of a field: input, select, date, composer. Buttons have a fill instead (FEN-315)
  hairline: '#E8EEED'
  hairline-strong: '#D4DEDB'        # decorative dividers and outlines only
  guide: '#D6E2DF'                  # tree and sub-issue indent guides
  pending-stripe-start: '#FAFBFB'   # optimistic-create row stripes
  pending-stripe-end: '#F4F6F6'
  overdue-card: '#FCF0F0'           # danger 7% mixed into card
  ai-banner-start: '#0E9F8C1C'      # accent 11%
  ai-banner-end: '#0E9F8C05'        # accent 2%
  # Ink
  ink: '#16191B'
  ink-2: '#2C3133'
  ink-title: '#0F1213'
  muted: '#5F6669'                  # FEN-315: 4.5:1 on the button fills too (was #646B6E)
  faint: '#697074'                  # text-safe tertiary ink
  faint-mark: '#9AA1A4'             # decorative glyphs only, never text, state or informative icons
  state-mark: '#878F93'             # state-carrying glyphs (collapse chevrons, open/closed folder)
  label-ink: '#6B7174'              # small caps on the sign-in screen; other section labels use muted (FEN-316)
  # Accent (jade)
  accent: '#0E9F8C'
  accent-text: '#0B7D6E'            # accent as text on box / menu only (FEN-315; was #0B8575)
  accent-ink: '#0A6F62'             # chip / tag text and accent text on tints
  accent-soft: '#E1F5F2'
  agent-bubble: '#F3FAF9'            # accent 5% into box: an agent's comment bubble
  agent-ring: '#0E9F8C47'            # accent 28%: an agent's comment ring
  on-accent: '#03231A'              # dark jade ink on accent and mint fills
  focus-ring: '#0A6F62'             # keyboard focus line
  focus-halo: '#5FD3C1'             # decorative seafoam halo only (theme AA-warning example); never the focus indicator
  active-start: '#DDF4EF'           # light-only gradient stops
  active-end: '#EEFAF7'
  active-ink: '#0A5F55'
  chip: '#E3F6F2'
  chip-ink: '#0A6F62'
  toggle-off: '#76968C'             # switch off track and unchecked check-list box
  # Gradients (stops)
  tile-start: '#1CC0A8'             # workspace-logo tile and owner avatar gradient
  tile-mid: '#0E9F8C'
  tile-end: '#0C9684'
  tile-edge: '#0A8A78'              # light-only 1px tile edge
  button-primary-start: '#5BF2C4'   # main button and phone + gradient (same mint in both themes)
  button-primary-mid: '#2ED8A4'
  button-primary-end: '#16B98A'
  button-primary-edge: '#1AAF83'    # light-only 1px outer edge so the bright fill holds its shape on Mist
  title-start: '#16191B'
  title-end: '#155E54'
  # Status and signal
  status-todo: '#848E92'
  status-progress: '#C27D17'
  status-progress-text: '#95661A'
  status-review: '#7A69EF'          # violet: a status that waits for a person, such as To check (FEN-310; was #8B7CF6)
  status-done: '#0E9F8C'
  status-backlog: '#868E92'
  danger: '#C4242A'                 # FEN-315: 4.5:1 on danger-soft (was #D42A2F)
  diff-removed-mark: '#B3232A'     # danger darkened to hold 4.5:1 on the removed fill
  diff-format-fill: '#DCEBFF'       # formatting-only changes; ink on it
  diff-format-fill-dark: '#5AA9FF33'
  diff-format-mark: '#1D5A9E'       # their dotted line and the margin bar of an edited block
  diff-format-mark-dark: '#8CC4FF'
  danger-soft: '#FCECEC'            # delete-button fill (FEN-315) and the fill behind icons
  overdue-tint: '#FDF0F0'
  warn-surface: '#FFF6E6'
  warn-ink: '#8A5A0B'
  warn-ring: '#E8A23A73'
  watermark: '#0E9F8C'              # drawn at 7% opacity (dark 5.5%)
  login-room-start: '#CFDDD9'       # margin of room around the login container
  login-room-end: '#C3D4CF'
  # Syntax
  syntax-keyword: '#0A6F62'
  syntax-function: '#2F6DB0'
  syntax-type: '#8857D5'
  syntax-number: '#AF5B28'
  syntax-comment: '#697074'         # = faint
  # Curated project / workspace palette (auto-assigned in order)
  palette-jade: '#0E9F8C'
  palette-amber: '#E8A23A'
  palette-violet: '#8B7CF6'
  palette-sky: '#3A8FD6'
  palette-rose: '#D4609A'
  palette-moss: '#6E9F3D'
  tile-initial: '#0B0C0D'           # initial on a workspace or project tile; both themes (FEN-310; was #FFFFFF, below 4.5:1)

  # ---------- DARK · Nucleus Dark (default dark; N1 Deeper refined × N4 Obsidian) ----------
  # Neutral near-black room, N1-style elevated box / card / menu, neutral hairlines; no green in surfaces. Mint accent.
  frame-dark: '#060607'             # dark-only
  backdrop-start-dark: '#0E0F11'
  backdrop-end-dark: '#050506'
  backdrop-glow-1-dark: '#3BE8B514' # mint 8%, top-right radial
  box-dark: '#111214'
  box-ring-dark: '#FFFFFF10'
  box-glow-dark: '#3BE8B521'        # dark-only
  menu-dark: '#16171A'
  scrim-dark: '#0000009E'           # black 62%: darkens the app in every dark theme (FEN-289)
  menu-ring-dark: '#FFFFFF12'       # white 7% 1px ring on menus
  board-column-dark: '#0D0E10'
  card-dark: '#18191C'
  card-ring-dark: '#24262A'
  group-header-dark: '#1A1B1E'
  hero-start-dark: '#3BE8B526'
  hero-end-dark: '#3BE8B508'
  hero-meta-dark: '#A7ADB3'         # counts line on the workspace card
  kbd-dark: '#18191C'
  code-surface-dark: '#0B0C0D'
  button-fill-dark: '#212327'
  button-fill-hover-dark: '#2B2E33'
  quiet-surface-dark: '#33291A'
  quiet-ink-dark: '#F5C46A'
  message-dark: '#ECEEF0'
  message-ink-dark: '#111214'
  message-action-dark: '#0A6F62'
  control-surface-dark: '#FFFFFF06' # dark-only (light controls use box)
  control-ring-dark: '#FFFFFF14'    # decorative only
  control-border-dark: '#FFFFFF60'  # control boundary
  hairline-dark: '#222428'
  hairline-strong-dark: '#30333A'
  guide-dark: '#272A2E'
  pending-stripe-start-dark: '#FFFFFF05'
  pending-stripe-end-dark: '#FFFFFF0A'
  overdue-card-dark: '#2F2124'      # danger-dark 10% mixed into card-dark
  ai-banner-start-dark: '#3BE8B51C'
  ai-banner-end-dark: '#3BE8B505'
  phone-surface-dark: '#08090A'     # dark-only
  ink-dark: '#ECEEF0'
  ink-2-dark: '#C5C9CD'
  ink-title-dark: '#F6F7F8'
  muted-dark: '#969CA2'
  faint-dark: '#8A9097'
  faint-mark-dark: '#5E6369'        # decorative glyphs only
  state-mark-dark: '#70767D'        # state-carrying glyphs
  label-ink-dark: '#8F959C'
  accent-dark: '#3BE8B5'
  accent-text-dark: '#3BE8B5'
  accent-ink-dark: '#7FF5D2'
  accent-soft-dark: '#3BE8B524'
  agent-bubble-dark: '#131D1C'
  agent-ring-dark: '#3BE8B547'
  on-accent-dark: '#03231A'
  focus-ring-dark: '#3BE8B5'        # keyboard focus line
  focus-halo-dark: '#3BE8B5'
  active-dark: '#3BE8B51A'          # dark-only (single stop)
  active-ink-dark: '#E8FFF7'
  chip-dark: '#3BE8B51F'
  chip-ink-dark: '#7FF5D2'
  toggle-off-dark: '#7A808A'         # FEN-309 (was #5F6572)
  tile-start-dark: '#5BF2C4'
  tile-mid-dark: '#2ED8A4'
  tile-end-dark: '#16B98A'
  button-primary-start-dark: '#5BF2C4'
  button-primary-mid-dark: '#2ED8A4'
  button-primary-end-dark: '#16B98A'
  title-start-dark: '#F6F7F8'
  title-end-dark: '#C4F2E2'
  status-todo-dark: '#7D838A'        # FEN-310 (was #6B7178)
  status-progress-dark: '#F5B53F'
  status-progress-text-dark: '#F5B53F'
  status-review-dark: '#A196F8'
  status-done-dark: '#3BE8B5'
  status-backlog-dark: '#7D838A'     # FEN-310 (was #6B7178)
  danger-dark: '#FF7A7D'            # FEN-315 (was #FF6B6E)
  danger-soft-dark: '#3A1F22'       # FEN-315 (was #FF6B6E24)
  overdue-tint-dark: '#FF6B6E17'
  warn-surface-dark: '#F5B53F1A'
  warn-ink-dark: '#F5C46A'
  warn-ring-dark: '#F5B53F59'
  watermark-dark: '#3BE8B5'
  login-room-start-dark: '#26272A'
  login-room-end-dark: '#1B1C1F'
  syntax-keyword-dark: '#7FF5D2'
  syntax-function-dark: '#6DB8F7'
  syntax-type-dark: '#A196F8'
  syntax-number-dark: '#F5B53F'
  syntax-comment-dark: '#8A9097'
  palette-jade-dark: '#3BE8B5'
  palette-amber-dark: '#F5B53F'
  palette-violet-dark: '#A196F8'
  palette-sky-dark: '#6DB8F7'
  palette-rose-dark: '#F08DBE'
  palette-moss-dark: '#A5D46B'
  # Special glow: ONLY on special affordances (main buttons, quick-add field, completion tick and celebration; the rail avatar uses the same family)
  # Light: one family of three shared alphas (core / halo / bloom); roles differ only in radius. Dark: per-role alphas.
  glow-special: '#16B98A7A'               # light core 48%: jade-mint drop, the 'lift' layer
  glow-special-halo: '#2ED8A46B'          # light halo 42%: mint halo hugging the shape
  glow-special-bloom: '#2ED8A424'         # light-only bloom 14%: wide, faint mint bloom; also the field / pulse ring color
  glow-special-field-border: '#33A592'    # 1px quick-add border (a boundary, not glow)
  glow-special-dark: '#2ED8A459'          # 35%: 0 6px 20px -4px
  glow-special-halo-dark: '#3BE8B54A'     # 29%: 0 0 15px -2px
  glow-special-edge-dark: '#5BF2C480'     # dark-only 50%: 1px inset edge on the main button (light uses button-primary-edge)
  glow-special-field-dark: '#3BE8B552'    # dark-only 32%: 0 0 34px -4px (light field uses the shared halo + bloom)
  glow-special-field-ring-dark: '#3BE8B514' # dark-only 8%: 0 0 0 4px
  glow-special-field-border-dark: '#3BE8B594' # 58%: 1px quick-add border
  glow-special-tick-dark: '#3BE8B58F'     # dark-only 56%: drop-shadow 0 0 5px
  glow-special-pulse-dark: '#3BE8B57D'    # dark-only 49%: 0 0 24px 4px
  glow-special-pulse-ring-dark: '#3BE8B526' # dark-only 15%: 0 0 0 4px
  avatar-glow-ring-dark: '#5BF2C442'      # dark-only 26%: 1px mint halo ring on the rail avatar (light uses glow-special-halo)
  avatar-glow-dark: '#3BE8B54D'           # dark-only 30%: 0 0 12px -2px mint halo on the rail avatar
  # Sign-in press fill: a deeper mint that fills in over the unchanged button; same values in both themes, dark label throughout
  press-fill-start: '#2FCF9E'
  press-fill-mid: '#1AAF83'
  press-fill-end: '#169F78'
  press-ink: '#03231A'               # = on-accent
  press-fill-start-dark: '#2FCF9E'
  press-fill-mid-dark: '#1AAF83'
  press-fill-end-dark: '#169F78'
  press-ink-dark: '#03231A'          # = on-accent-dark
  # Subtle glow: everything else that glows stays quiet
  glow-mark: '#0E9F8C8C'            # 55%: 0 3px 8px -3px, workspace logo tile
  glow-mark-dark: '#3BE8B58C'       # 55%: 0 0 8px, workspace logo tile
  glow-ring: '#0E9F8C3D'            # 24%: 1px inset ring on active nav item
  glow-ring-dark: '#3BE8B53D'       # 24%: same, dark (workspace card dark uses glow-card-hero-dark as its ring)
  glow-chip-ring: '#0E9F8C42'       # 26%: 1px inset ring on chips
  glow-chip-ring-dark: '#3BE8B542'
  glow-active: '#0E9F8C47'          # 28%: 0 4px 12px -10px, active nav item / segment
  glow-active-dark: '#3BE8B533'     # 20%: 0 0 14px -8px
  glow-chip: '#0E9F8C2E'            # 18%: 0 2px 6px -4px, chips
  glow-chip-dark: '#3BE8B547'       # 28%: 0 0 10px -6px
  glow-card-hero: '#0E9F8C52'       # 32%: 0 10px 22px -14px, workspace card
  glow-card-hero-dark: '#3BE8B538'  # 22%: 0 0 22px -12px, workspace card (also its 1px ring)
  # Logo · Core N: mint gradient + glowing core at every size
  logo-start: '#22C7AE'
  logo-mid: '#0E9F8C'
  logo-end: '#0A6F62'
  logo-core: '#0E9F8C'
  logo-glow: '#0E9F8C99'            # 60%: core drop-shadow 0 0 2.4u (u = 1/48 of the mark), halo disc at 24%
  logo-start-dark: '#9AF9DC'
  logo-mid-dark: '#3BE8B5'
  logo-end-dark: '#16B98A'
  logo-core-dark: '#7FF5D2'
  logo-glow-dark: '#3BE8B5BF'       # 75%: core drop-shadow 0 0 2.4u, halo disc at 32%
  # App icon: theme-neutral (one value used in both themes, so no -dark twin)
  app-icon-tile-start: '#1B1C20'    # Nucleus Dark near-black squircle tile
  app-icon-tile-mid: '#0E0F11'
  app-icon-tile-end: '#050506'
  app-icon-edge: '#3BE8B529'        # 16%: hairline so the tile holds on dark tab strips
  app-icon-bloom: '#3BE8B538'       # 22%: radial bloom behind the core
  # Login hero (dark-only: the light hero uses the L1 Mist room tokens)
  login-hero-start-dark: '#141518'
  login-hero-mid-dark: '#0E0F11'
  login-hero-end-dark: '#0A0A0C'
  login-right-start-dark: '#08090A'
  login-right-end-dark: '#0B0C0D'
typography:
  # Families (themeable per FR-73; default = system stack, self-hosted curated set as alternatives)
  # title: -apple-system, "SF Pro Display", system-ui, "Segoe UI", sans-serif
  # ui:    -apple-system, "SF Pro Text", system-ui, "Segoe UI", sans-serif
  # mono:  ui-monospace, "SF Mono", Menlo, Consolas, monospace
  # Final set (approved 2027-01-01, FEN-316): 8 sizes, 4 weights. CSS names: --text-<name>, --weight-<name>.
  # Weights: text 400, ui 500, strong 600, title 800. A stronger line keeps its size and takes weight 600.
  title:                            # large title of an issue or page
    fontFamily: 'SF Pro Display, system-ui'
    fontSize: 40px
    fontWeight: '800'
    lineHeight: '1.1'
    letterSpacing: -0.035em
  title-small:                      # title in the top strip; large title of an issue or page on the phone
    fontFamily: 'SF Pro Display, system-ui'
    fontSize: 28px
    fontWeight: '800'
    lineHeight: '1.14'
    letterSpacing: -0.035em
  heading:                          # headings in text; at weight 800, the title in the phone header row
    fontFamily: 'SF Pro Display, system-ui'
    fontSize: 21px
    fontWeight: '600'
    lineHeight: '1.25'
    letterSpacing: -0.02em
  prose:
    fontFamily: 'SF Pro Text, system-ui'
    fontSize: 16px
    fontWeight: '400'
    lineHeight: '1.65'
  row:                              # issue titles in rows, setting names, rows of a phone sheet
    fontFamily: 'SF Pro Text, system-ui'
    fontSize: 15px
    fontWeight: '600'
    lineHeight: '1.4'
  ui:                               # buttons, menus, fields, card titles (600)
    fontFamily: 'SF Pro Text, system-ui'
    fontSize: 14px
    fontWeight: '500'
    lineHeight: '1.4'
  meta:                             # dates, counts, help, pills, small buttons, section labels (600)
    fontFamily: 'SF Pro Text, system-ui'
    fontSize: 13px
    fontWeight: '500'
    lineHeight: '1.5'
  tag:                              # tab-bar labels, key caps, avatar initials
    fontFamily: 'SF Pro Text, system-ui'
    fontSize: 11px
    fontWeight: '600'
    lineHeight: '1.3'
  # Own sizes, outside the eight: the logo, the sign-in screen and the NUCLEUS watermark on Today
  display-login:
    fontFamily: 'SF Pro Display, system-ui'
    fontWeight: '900'               # sized so the sign-in card stays focal
    lineHeight: '1.04'
    letterSpacing: -0.045em
    fontSize: 66px
  watermark:
    fontFamily: 'SF Pro Display, system-ui'
    fontSize: 156px
    fontWeight: '900'
    lineHeight: '1'
    letterSpacing: -0.045em
  login-wordmark:
    fontFamily: 'Inter Display Black outlines'
    width: '100% of the hero content width'
    fontWeight: '900'
    letterSpacing: -0.045em
  wordmark-login:
    fontFamily: 'SF Pro Display, system-ui'
    fontSize: 19px
    fontWeight: '900'
    letterSpacing: 0.1em
  loader-wordmark:
    fontFamily: 'SF Pro Display, system-ui'
    fontSize: 24px
    fontWeight: '900'
    lineHeight: '1'
    letterSpacing: 0.12em
  label-caps:                       # sign-in screen only
    fontFamily: 'SF Pro Text, system-ui'
    fontSize: 10.5px
    fontWeight: '700'
    lineHeight: '1.3'
    letterSpacing: 0.14em
  wordmark:
    fontFamily: 'SF Pro Display, system-ui'
    fontSize: 13.5px
    fontWeight: '850'
    letterSpacing: 0.08em
  # Monospace: keys and code only (FEN-317)
  key:
    fontFamily: 'ui-monospace, SF Mono'
    fontSize: 13px
    fontWeight: '500'
    lineHeight: '1.4'
  code:
    fontFamily: 'ui-monospace, SF Mono'
    fontSize: 13px
    fontWeight: '400'
    lineHeight: '1.7'
rounded:                            # final set (FEN-316). CSS names: --round-<name>
  mark: 6px                   # key caps, check boxes, inline chips, small tiles
  control: 10px               # buttons, fields, rows, group headers, tree nodes, 32px tiles
  card: 14px                  # cards, board columns, menus, messages, tables, code
  panel: 24px                 # rail, content box, dialogs, top corners of sheets
  full: 9999px                # pills, avatars, switches
  login: 30px                 # sign-in container only
spacing:
  '1': 4px
  '2': 8px
  '3': 12px
  '4': 16px
  '5': 24px
  '6': 32px
  '7': 44px
  '8': 56px
  frame-margin: 14px          # 12px on a tablet (600 to 1,024px); main box inset; also gap between rail and content box
  rail-width: 260px
  strip-height: 60px          # top strip; 56px on the phone (FEN-322, FEN-330)
  box-pad-x: 28px             # beside List, Board, Today, Search, Activity
  box-pad-bottom: 28px
  text-pad-x: 36px            # beside the text of an issue or page
  text-width: 'calc({typography.prose.fontSize} * 36.25)'  # 580px at the standard 16px, about 77 characters a line; it grows with a theme's text size; tables and other wide blocks may use the full column (FEN-329)
  list-max: 1440px            # List (FEN-296)
  today-max: 960px            # Today (FEN-296)
  right-column: 292px         # issue fields; page outline and backlinks
  settings-nav: 216px
  board-gap: 10px
  row-pad: 12px
  row-height: 44px            # issue rows; group headers 34px
  column-min: 264px           # board column; an empty or folded one is 44px
  phone-margin: 16px          # 18px beside the text of an issue or page
  phone-tabbar: 76px          # tap zone + safe area
  touch-min: 44px
components:
  focus-indicator:                  # FEN-175; a thin line around a control during keyboard navigation
    line: '1.5px solid {colors.focus-ring}; 2px outline offset; follows the control corners'
    line-dark: '1.5px solid {colors.focus-ring-dark}; 2px outline offset'
    row: 'rail, tree, list and menu rows use -1.5px outline offset'
    motion: 'none; no glow; standard-density screens may render the line as 1px'
    forced-colors: 'system Highlight'
    visibility: 'Tab, Shift+Tab and arrow navigation only; pointer presses and other keys clear the mark; large areas show nothing'
  hit-area:
    min: '{spacing.touch-min} × {spacing.touch-min} on every pointer type (desktop and touch)'
    rule: 'a control drawn smaller keeps its drawn size; its invisible hit area extends to 44px into padding and gaps; neighboring hit areas never overlap, except in the two midpoint splits below'
    rail-footer-tools: 'Settings, the theme button and the avatar; adjacent controls split a gap at its midpoint (accepted)'
    dense-lists: 'KB tree rows and desktop menu rows (34px) keep their drawn height; each row hit area is full-width and extends into the inter-row space to reach 44px, stacked neighbors splitting the shared space at its midpoint'
  content-box:
    background: '{colors.box}'
    radius: '{rounded.panel}'
    padding: 'top strip {spacing.strip-height}, then {spacing.box-pad-x} at the sides (FEN-322)'
    ring: '{colors.box-ring}'
  rail:
    background: '{colors.box}'
    radius: '{rounded.panel}'
    width: '{spacing.rail-width}'
  context-row:                      # FEN-176, FEN-295: the current workspace; opens the list of workspaces
    tile: '32px workspace tile in its palette color, {rounded.control}, initial in {colors.tile-initial}'
    caption: 'organization name, {typography.meta} in {colors.muted}'
    title: 'workspace name, {typography.ui} at 600, {colors.ink}, ellipsis only when it does not fit'
    chevron: 'up-and-down chevron, 16px, {colors.state-mark}'
    box: 'at least 44px high, 0 × 10px padding, {rounded.control}'
    hover-open: '{colors.group-header} fill'
  projects-section:
    header: 'collapse chevron, "Projects" in {typography.meta} at 600, {colors.muted}, "+" for New project (workspace admins)'
    row: '34px, 0 × 10px padding, {rounded.control}, 8px palette dot with a soft ring, name (ellipsis), open count in {typography.meta} at the right'
    current: 'nav-item-active'
  nav-item-active:
    background: '{colors.accent-soft} / {colors.accent-soft-dark}'
    foreground: '{colors.accent-ink} / {colors.accent-ink-dark}, weight 600'
    radius: '{rounded.control}'
  button:                           # FEN-315: four kinds, two sizes
    sizes: '36px (padding 0 14px, {typography.ui} at 600) and 28px (padding 0 10px, {typography.meta} at 600); at least 44px on the phone, on a tablet and on touch'
    radius: '{rounded.control}'
    border: 'none; only fields have an outline'
    focus: '{components.focus-indicator}'
    disabled: '{colors.button-fill} fill, {colors.muted} text, no glow'
    busy: 'its kind at 80% opacity, with a word such as "Saving…"'
  button-main:                      # one per screen area
    background: 'linear-gradient(135deg, {colors.button-primary-start}, {colors.button-primary-mid}, {colors.button-primary-end})'
    background-dark: 'linear-gradient(135deg, {colors.button-primary-start-dark}, {colors.button-primary-mid-dark}, {colors.button-primary-end-dark})'
    foreground: '{colors.on-accent}'
    glow: 'glow-special.button / glow-special-dark.button'
  button-normal:
    background: '{colors.button-fill} / {colors.button-fill-dark}; hover {colors.button-fill-hover} / {colors.button-fill-hover-dark}'
    foreground: '{colors.ink}'
  button-quiet:
    background: 'none; hover {colors.button-fill} / {colors.button-fill-dark}'
    foreground: '{colors.accent-text}; {colors.accent-ink} on the hover fill'
    padding: '0 8px'
  button-delete:
    background: '{colors.danger-soft} / {colors.danger-soft-dark}'
    foreground: '{colors.danger} / {colors.danger-dark}'
  icon-button:
    size: '36px or 28px, {rounded.control}; 44px on the phone, on a tablet and on touch'
    surface: 'no fill, {colors.muted} glyph; hover {colors.button-fill}'
  field:                            # input, select, date, composer (FEN-309)
    size: '36px; the quick-add field and the comment composer 40px; 44px on the phone'
    background: '{colors.box}'
    border: '1px {colors.control-border} / {colors.control-border-dark}; invalid {colors.danger}'
    typing: '1px {colors.accent-text} border and a 3px {colors.accent-soft} ring'
    radius: '{rounded.control}'
  switch:                           # on/off setting control (the editor's collapsible block is the separate toggle block)
    size: '42 × 24px pill, 18px thumb (FEN-309)'
    off-track: '{colors.toggle-off}'
    off-track-dark: '{colors.toggle-off-dark}'
    on-track: '{colors.accent}'
    on-track-dark: '{colors.accent-dark}'
    thumb: 'off: #FFFFFF (3.23 on the off track; dark 3.98); on: {colors.on-accent} / {colors.on-accent-dark} (5.05; dark 10.64)'
    state: 'thumb position plus role="switch" and aria-checked; never color alone'
  choices-panel:
    background: '{colors.group-header} / {colors.group-header-dark}'
    radius: '{rounded.card}'
    padding: '10px 14px'
    min-height: '56px, as high without the button as with it, so the text below stays in place'
    text: '{colors.muted} / {colors.muted-dark} {typography.meta}'
  check-box:
    size: '18px, {rounded.mark}; round for a choose-one list'
    unchecked: '1.5px {colors.toggle-off} / {colors.toggle-off-dark} outline'
    checked: '{colors.accent} fill, {colors.on-accent} tick, glow-special.tick'
  color-field:                      # a color: its swatch, and its hex value to type (FEN-297)
    swatch: '20px, {rounded.mark}, in a square with the outline and height of a field; opens the browser''s own color window, which only the browser can draw'
    hex: 'a field in {typography.key}''s font, #RGB or #RRGGBB; not valid: the danger border and a message under it'
  slider:                           # a number in a range (FEN-297)
    track: '4px, {colors.toggle-off} / {colors.toggle-off-dark}, {colors.accent} up to the thumb'
    thumb: '14px, {colors.box} with a 3px {colors.accent} ring'
    hit-area: '44px high, over its whole width'
  quick-add-project-chip:           # project picker inside the quick-add field (closes EXPERIENCE E5)
    placement: 'inside the quick-add field on Today, at its end, after the "due today" pill'
    size: '{components.button-normal}, 28px: project name and a chevron'
    focus: '{components.focus-indicator}'
    picker: 'menu surface, 288px wide, 8px below the button: filter field, workspace label in {typography.meta}, option rows (tile, name, key, "last opened" note, check on the selected project), highlighted row = active wash'
  chip:
    background: '{colors.chip}'
    foreground: '{colors.chip-ink}'
    radius: '{rounded.full}'
  pill:
    size: '{typography.meta} at 600, padding 2 × 10px, {rounded.full}'
    plain: '{colors.button-fill} fill, {colors.ink-2} text, icon in {colors.muted} ("From {level}", "Locked by {level}", "Default")'
    waits: '{colors.status-review} at 14% fill, {colors.ink} text ("To check")'
    quiet: '{colors.quiet-surface} fill, {colors.quiet-ink} text, clock icon ("Quiet for 26 h")'
    accent: '{colors.accent-soft} fill, {colors.accent-ink} text ("Set here", "due today", active filters)'
  issue-row:                        # one row everywhere: Today, List, sub-issues, linked issues, search (FEN-310)
    order: 'status icon (20px column) · key (72px) · title · type · labels · priority · due date (86px, right-aligned) · assignee (24px)'
    size: '{spacing.row-height} min height, 0 × 12px padding, 12px gaps, {colors.hairline} below'
    title: '{typography.row}'
    end: '{typography.meta} in {colors.muted}, 14px gaps'
    hover: '{colors.group-header}'
    overdue: '{colors.overdue-tint} fill, {rounded.control}, due date in {colors.danger} at 600'
    phone: 'title on its own, up to two lines; key, labels, priority, due date and assignee on a line below; 62px min height (FEN-326)'
  criteria-meter:
    size: 'one 14 × 5px bar per criterion, 3px gaps; done {colors.accent}, open {colors.button-fill-hover}; "3 of 5 done" beside it on a card'
  today-row-pending:
    background: 'repeating 135° stripes {colors.pending-stripe-start} / {colors.pending-stripe-end} (dark {colors.pending-stripe-start-dark} / {colors.pending-stripe-end-dark}), 8px'
    key: '{colors.faint} (4.64 on the stripe)'
  board-card:
    background: '{colors.card}'
    ring: '{colors.card-ring}'
    work-line: 'one line under a {colors.hairline} rule, only when there is something to say (FEN-325)'
    radius: '{rounded.card}'
    overdue-background: '{colors.overdue-card} / {colors.overdue-card-dark}'
  board-column:
    background: '{colors.board-column}'
    radius: '{rounded.card}'
  issue-key:
    typography: '{typography.key}'
    foreground: '{colors.muted}'
  issue-chip:                       # inline issue link in a page
    background: '{colors.chip}'
    foreground: '{colors.chip-ink}'
    radius: '{rounded.mark}'
    icon: 'live status icon (13px): status color plus its category glyph shape'
  issue-chip-done:                  # done-category status: struck, muted, neutral
    background: '{colors.kbd}'
    ring: '1px {colors.hairline} inset'
    foreground: '{colors.muted}'
    background-dark: '{colors.kbd-dark}'
    foreground-dark: '{colors.muted-dark}'
    title: 'line-through 1.5px in {colors.faint} / {colors.faint-dark}; key not struck'
    icon: 'done tick in {colors.status-done}, no special glow inside chips'
  section-label:                    # Projects, Knowledge, Activity, On this page (FEN-316)
    typography: '{typography.meta} at 600'
    foreground: '{colors.muted}'
  page-title:
    typography: '{typography.title} for an issue or page, {typography.title-small} in the top strip and on the phone'
    fill: 'linear-gradient(180deg, {colors.title-start} 35%, {colors.title-end} 100%), one line tall and repeated for each line'
  menu:
    background: '{colors.menu}'
    radius: '{rounded.card}'
    ring: '1px {colors.menu-ring} / {colors.menu-ring-dark}'
  code-block:
    background: '{colors.code-surface}'
    radius: '{rounded.card}'
    typography: '{typography.code}'
  image-viewer:                     # one image over the whole window
    background: '{colors.box}'
    image-ring: '1px {colors.hairline}'
    close: '32px drawn, 44px on phone'
  ai-banner:
    background: 'linear-gradient(90deg, {colors.accent-soft}, transparent)'
    min-height: 34px
    foreground: '{colors.accent-ink}, {typography.meta} at 600'
    scrolled: 'the banner folds away; a 28px icon button with the spark stays in the header (FEN-292)'
  aa-warning:
    background: '{colors.warn-surface}'
    foreground: '{colors.warn-ink}'
    ring: '{colors.warn-ring}'
    radius: '{rounded.control}'
  watermark:
    typography: '{typography.watermark}'
    color: '{colors.watermark}'
    opacity-light: '0.07'
    opacity-dark: '0.055'
  branded-loader:                   # lockup + loading line
    layout: 'mark + wordmark side by side; loading line below, as wide as the lockup'
    mark: '{components.logo-mark}'
    mark-size: 36px
    core-pulse: 'only the Core N center dot breathes: 1.6s ease-in-out loop, dot scale 1 → 1.14, halo opacity → 62% at scale 1.1; the N is still; none under reduce-motion'
    lockup-gap: '{spacing.3}'
    wordmark: '{typography.loader-wordmark}'
    wordmark-color: '{colors.ink-title}'
    line-gap: 18px
    line-height: 2px
    line-track: '{colors.hairline-strong}'
    line-segment: '{colors.accent}'
    segment-width: 38%
    segment-cycle: 1.3s
  logo-mark:                        # Core N (geometry from option N3 in mockups/logo-n-options.html)
    grid: '48 × 48 units (u)'
    letter: 'single stroke path M13 37 V11 l22 26 V11, stroke 7.5u, round caps and joins'
    gap: 'the diagonal is masked out inside a circle r 8.4u at the center (24, 24)'
    core: 'dot r 4.8u + halo disc r 7.6u at the center'
    fill-light: 'linear-gradient (6,4) → (42,44): {colors.logo-start} → {colors.logo-mid} → {colors.logo-end}; core {colors.logo-core}, halo 24%, core glow {colors.logo-glow}'
    fill-dark: 'linear-gradient (6,4) → (42,44): {colors.logo-start-dark} → {colors.logo-mid-dark} → {colors.logo-end-dark}; core {colors.logo-core-dark}, halo 32%, core glow {colors.logo-glow-dark}'
    mark-shadow: 'light drop-shadow 0 1.5u 2u jade 32%; dark 0 0 2.5u mint 38% (in mark units, so it scales with size)'
    sizes: 'rail 36px (left-aligned on its own row), wizard header 22px, login lockup 32px, loader 36px'
    min-size: '16px (mark alone, standard stroke); below 16px use the app-icon tile'
    clear-space: '0.25 × mark size on every side (≥ 4px); 0.4 × mark size between mark and wordmark, except the branded loader uses {spacing.3}'
    standard-wordmark: 'scales with the mark: 13.5px type and 72px width per 22px of mark (36px mark → about 22px type)'
    lockup-rendering: 'mark and wordmark share one SVG; NUCLEUS lettering is outlined vector paths rather than SVG text, with one accessible Nucleus name or the whole lockup hidden when decorative; outlines derive from Inter Display Black under SIL OFL 1.1 (web/public/inter-OFL.txt)'
    mono: 'single color (currentColor) allowed only where gradient is impossible (print, system tray); halo off'
  app-icon:                         # progressive web app (PWA) / touch icon and favicon
    tile: 'squircle M24 0 C42 0 48 6 48 24 S42 48 24 48 0 42 0 24 6 0 24 0 Z on a 48u grid'
    tile-fill: 'linear-gradient 135°: {colors.app-icon-tile-start} → {colors.app-icon-tile-mid} → {colors.app-icon-tile-end} + radial {colors.app-icon-bloom} behind the core + 0.7u {colors.app-icon-edge} hairline'
    mark: '{components.logo-mark} in its dark colors, in both themes'
    size-180-48: 'mark at 64% of the tile, standard stroke 7.5u / gap 8.4u / core 4.8u'
    size-32: 'mark at 78%, stroke 9u / gap 9u / core 5.6u / halo 8u'
    size-16: 'mark at 86%, stroke 10u / gap 9.2u / core 5.8u / halo 8.2u (favicon)'
    sizes: '512 and 192 (PWA), 180 (apple-touch), 48, 32, 16'
  glow-special:                     # light: one family, three shared alphas; only radius scales with the element. Allowed ONLY on the affordances listed in Elevation & Depth
    button: '0 0 0 1px {colors.button-primary-edge}, 0 1px 0 white 45% inset, 0 5px 15px -4px {colors.glow-special}, 0 0 13px -2px {colors.glow-special-halo}, 0 0 24px 0 {colors.glow-special-bloom}'   # every light main button
    field: '1px {colors.glow-special-field-border} border, 0 0 0 3px {colors.glow-special-bloom}, 0 0 22px -4px {colors.glow-special-halo}, 0 0 44px 0 {colors.glow-special-bloom}'   # quick-add: no drop (a field does not lift)
    tick: 'filter: drop-shadow(0 0 3px {colors.glow-special}) drop-shadow(0 0 7px {colors.glow-special-halo})'   # done tick / checked box
    pulse: '0 0 0 4px {colors.glow-special-bloom}, 0 0 24px 4px {colors.glow-special}, 0 0 48px 8px {colors.glow-special-bloom}'   # celebration peak (~300 ms), settles to tick
    avatar: '0 0 0 1px {colors.glow-special-halo}, 0 0 12px -2px {colors.glow-special-halo}, 0 0 22px 0 {colors.glow-special-bloom}'   # rail avatar
  glow-special-dark:
    button: '0 0 0 1px {colors.glow-special-edge-dark} inset, 0 6px 20px -4px {colors.glow-special-dark}, 0 0 15px -2px {colors.glow-special-halo-dark}'
    field: '1px {colors.glow-special-field-border-dark} border, 0 0 0 4px {colors.glow-special-field-ring-dark}, 0 0 34px -4px {colors.glow-special-field-dark}'
    tick: 'filter: drop-shadow(0 0 5px {colors.glow-special-tick-dark})'
    pulse: '0 0 0 4px {colors.glow-special-pulse-ring-dark}, 0 0 24px 4px {colors.glow-special-pulse-dark}'
  avatar-glow:                      # rail-footer avatar, both themes
    light: '= glow-special.avatar'
    dark: '0 0 0 1px {colors.avatar-glow-ring-dark}, 0 0 12px -2px {colors.avatar-glow-dark}'
    open: 'same halo kept while the avatar menu is open; no open dot and no ring (FEN-178)'
  glow-subtle:                      # everything else that glows
    mark: 'workspace logo tile only: light 0 3px 8px -3px {colors.glow-mark}; dark 0 0 8px {colors.glow-mark-dark} (the Core N logo uses its own core glow, {components.logo-mark})'
    nav-active: 'light inset 0 0 0 1px {colors.glow-ring}, 0 4px 12px -10px {colors.glow-active}; dark inset 0 0 0 1px {colors.glow-ring-dark}, 0 0 14px -8px {colors.glow-active-dark}'
    chip: 'light 0 0 0 1px {colors.glow-chip-ring} inset, 0 2px 6px -4px {colors.glow-chip}; dark 0 0 0 1px {colors.glow-chip-ring-dark} inset, 0 0 10px -6px {colors.glow-chip-dark}'
  login-hero-dark:
    background: 'radial mint 9% top-left + linear-gradient(160deg, {colors.login-hero-start-dark}, {colors.login-hero-mid-dark}, {colors.login-hero-end-dark})'
    right: 'radial mint 12% top-right + linear-gradient(180deg, {colors.login-right-start-dark}, {colors.login-right-end-dark})'
  login-container:
    radius: '{rounded.login}'
    margin: 20px
    room-light: 'linear-gradient(160deg, {colors.login-room-start}, {colors.login-room-end})'
    room-dark: 'linear-gradient(160deg, {colors.login-room-start-dark}, {colors.login-room-end-dark})'
  login-lockup:
    mark: '{components.logo-mark}'
    mark-size: 32px
    wordmark: '{typography.wordmark-login}'
  login-wordmark:
    typography: '{typography.login-wordmark}'
    fade-light: '{colors.accent} 40% → 17% → 7%'     # tail kept above 0 so the letters visibly meet the edge
    fade-dark: '{colors.accent-dark} 30% → 11% → 5%'
    inset: '96px left, 88px right; flush to the hero bottom edge, with the visible outlines aligned to Plan and Know'
  login-headline:
    typography: '{typography.display-login}'
    color: '{colors.ink-title}'
    know-light: '{colors.accent-ink}'
    know-dark: '{colors.accent-dark}'
    fade: 'per line: light ink 80% → 64%, dark 82% → 66%; KNOW IT light accent-ink 92% → 84%, dark accent 78% → 62% (fade bottoms 5.46 / 4.04 / 7.85 / 5.11, all ≥ 3:1 large text)'
  login-card:
    heading-align: 'center (Welcome back + Sign in to continue)'
    button-light: '{components.button-main} light + glow-special.button'
    button-dark: '{components.button-main} dark + glow-special-dark.button'
  sign-in-transition:
    sweep-fill: 'light linear-gradient(135deg, {colors.press-fill-start}, {colors.press-fill-mid}, {colors.press-fill-end}); dark {colors.press-fill-start-dark} → {colors.press-fill-mid-dark} → {colors.press-fill-end-dark}'
    sweep-under: 'none: the button keeps its own color; the deeper shade fills in over it left→right in 420 ms'
    sweep-label: 'dark ink throughout: inside the fill light {colors.press-ink}, dark {colors.press-ink-dark} (both = on-accent); no flip'
    sweep-bounds: 'the button rect only; the fill never grows past the button'
    fade: 'after the sweep completes, the whole screen fades into branded-loader on the app room over 300 ms (opacity 0 → 1, ease-out cubic-bezier(.4,0,.2,1))'
    reduce-motion: 'no fill sweep (button shade never changes), no press dip; 150 ms opacity crossfade to the loader on the press; loader line static, core still'
  rail-footer:
    row: 'one row above a hairline, 11px padding: Settings (gear and word) at the left, then the theme button, then the avatar (FEN-298)'
    avatar: '34px circle, owner tile gradient (root: ink disc "R"), {components.avatar-glow}, 44px hit area; opens the avatar menu'
    open: 'the avatar menu opens just above the footer hairline, no caret (FEN-178); only keyboard navigation marks focus (FEN-175)'
  top-strip:                        # one header for every screen (FEN-310, FEN-322)
    surface: '{colors.box} / {colors.box-dark}, {spacing.strip-height} high, stays at the top of the content box'
    screens: 'rail toggle · tile · title in {typography.title-small} · summary in {typography.meta} · view controls at the right'
    items: 'rail toggle · tile · path · key · Copy for agent · name once scrolled · then at the right: previous, next, position · save dot · Edit · History · more · right-column toggle'
  phone-header:                     # one row on every phone screen (FEN-330)
    surface: '56px, {colors.hairline} below'
    content: 'Menu or Back (44px) · title in {typography.heading} at 800, or the key or path · at most three 44px icon buttons'
  phone-menu:                       # opens from Menu
    content: 'the rail: workspace, Today, Search, Activity, Projects, Knowledge, then Settings, theme and the avatar'
  bottom-sheet:
    surface: '{colors.menu} / {colors.menu-dark}, {rounded.panel} top corners, over {colors.scrim} / {colors.scrim-dark}'
    grab: '38 × 4px handle in {colors.button-fill-hover}'
    rows: '48px min height, {typography.row}, 20px icon'
  panel-toggle:
    size: '{components.icon-button}, 36px'
  message:                          # one at a time (FEN-303, FEN-309)
    surface: '{colors.message} / {colors.message-dark}, {rounded.card}, soft shadow'
    content: 'tick · text at 600 in {colors.message-ink} · Undo and × in {colors.message-action}, which is the focus line there too; Undo only after a status change, a move or trash'
    place: 'bottom center of the content box, above the comment or action bar; on the phone 12px from the sides, above the tab bar'
  item-meta:
    text: '{typography.meta} in {colors.muted}, wraps; parts separated by a middle dot; each part can wrap within a narrow content column'
  version-diff:
    frame: 'none: the page as read, on the surface'
    added: 'accent-soft fill, 2px underline in accent-ink (light), accent-text (dark)'
    removed: 'danger-soft fill, 2px line through in {colors.diff-removed-mark} (light), danger (dark)'
    formatted: '{colors.diff-format-fill}, 2px dotted underline in {colors.diff-format-mark}; words in a tooltip'
    block-mark: '3px rounded bar in the margin, in the mark color of what happened'
    chip: '{rounded.full}, status or folder icon + name, on the removed or added fill'
  kb-tree:
    indent: 'one {spacing.4} step per level; a root folder''s chevron sits on the Knowledge header''s chevron, so root glyphs sit one step in from the header; chevron, folder and page glyphs share a column per level'
    open-folders: 'any number open at once; each open folder shows the open-folder glyph in {colors.state-mark}; closed folders the closed glyph in {colors.state-mark}'
    current-folder: 'ONLY the folder that holds the open page: NO fill, NO hairline, name in default ink; its open-folder glyph turns {colors.accent} (3.30:1 on box); aria-current="location"'
    active-page: 'the active look of a nav row ({components.nav-item-active}); aria-current="page"'
---

# NUCLEUS — Design Spine

> Visual source of truth for NUCLEUS. **This spine and EXPERIENCE.md win over every mock and import on conflict.** Today, List, Board, Issue, To check, Page, Choices, Search, Activity, Settings and the elements follow the approved v1 drawings in `mockups/v1-screens.html` (computer, tablet and phone; light and dark). The app gets them with the issue named beside each rule; until that issue ships, the app still looks as before, and that is not a bug. The older key-screen mocks stay the reference for what the v1 drawings don't show: `mockups/key-login.html`, `mockups/key-first-run.html`, `mockups/key-today.html`, `mockups/key-board.html`, `mockups/key-issue.html`, `mockups/key-kb-editor.html`, `mockups/key-settings.html`, plus `mockups/dark-themes-v2.html` for the dark preset surfaces (N1–N6) and `mockups/logo-n-options.html` (source of the Core N logo, option N3). Only these are promoted to `mockups/`; everything else stays in `.working/` as history, recorded in `.memlog.md`.

## Brand & Style

NUCLEUS is a place where your work lives. The brand line is **"Your work has a home"**, and the product should feel like one: calm, owned, quietly premium. It is a personal tool first, ready for a small team, and it competes on craft before anything else—the bar is Linear for issues and Notion / Obsidian for writing and the knowledge tree (PRD §1.1).

The style blends two directions. **Jade Precise** gives the structure: neutral hairlines, monospaced issue keys, jade used only where something is live. **Core Glow** gives the temperament: heavy, tight display titles, an elevated rounded content box floating over a tinted room, soft-filled pills and buttons, glow on main actions, and a giant faded NUCLEUS wordmark in the corner of Today. Light mode is **L1 Mist**—Jade Precise poured into a pale mint room with two soft glows and white boxes on jade-tinted shadows. Dark mode is **Nucleus Dark**—mint on a neutral near-black room (a refined blend of the Deeper (N1) and Obsidian (N4) presets) with elevated neutral boxes. Bright **special glow** (both modes) sits only on primary calls to action (CTAs), quick-add, the completion tick and celebration; everything else glows subtly. One structure, one token set; only values differ between modes.

Wordmark: uppercase **NUCLEUS**, set in `{typography.wordmark}` beside the mark. Each combined brand lockup uses one SVG as specified by `components.logo-mark.lockup-rendering`, including the rail, login, wizard and loader variants. The name is not yet cleared for availability or trademark.

**Logo — Core N** (`logo-mark`; rendered in every `mockups/key-*.html`, app icon in `mockups/key-login.html` §7). A rounded single-stroke **N** whose diagonal runs through a **glowing center dot** held in a small gap: the core of your work.
- **Color rule.** Always the **mint gradient + glowing core, at every size**; glows are set in mark units, so they scale with the mark. Single color only where a gradient is impossible.
- **Specification.** Geometry, fills, sizes, minimum size and clear space: `components.logo-mark`. App icon and favicon (progressive web app (PWA) and touch icon; the mark in its dark colors on a Nucleus Dark near-black squircle, the same in both themes, thicker strokes at small sizes): `components.app-icon`. At 16px the N reads clearly; the core reads as a bright center and its gap closes up.

## Colors

Tokens come in light / `-dark` pairs. Alpha values are written as 8-digit hex (`#RRGGBBAA`); unpaired tokens are listed at the end of this section.

**Room and surfaces.** The backdrop is a 165° linear gradient `{colors.backdrop-start}` → `{colors.backdrop-mid}` → `{colors.backdrop-end}` with two radial glows: `{colors.backdrop-glow-1}` at the top right and `{colors.backdrop-glow-2}` at the bottom left. Dark: 160° `{colors.backdrop-start-dark}` → `{colors.backdrop-end-dark}` with one mint bloom `{colors.backdrop-glow-1-dark}` at the top right. Glows never sit behind text: they live in the room, not in boxes, and no text sits at the room's glow peak. **Default dark = Nucleus Dark**: near-black neutral room with a slight gradient, elevated rail / box (`{colors.box-dark}`), cards (`{colors.card-dark}`) and menus (`{colors.menu-dark}`), neutral hairlines (`{colors.hairline-dark}`), box rings in white alpha (`{colors.box-ring-dark}`). No green in any surface; the text ramp is neutral too (`{colors.muted-dark}`, `{colors.faint-dark}`, `{colors.label-ink-dark}`). Mint lives only in the accent, its washes (active, chip) and the glow. Boxes, the rail, cards and menus are opaque (no translucency).

**Jade accent.** `{colors.accent}` marks what is live: the active nav item, primary actions, checked boxes, done status, list markers. As text it uses `{colors.accent-text}` (5.03:1) **on `{colors.box}` / `{colors.menu}` only**; on any tinted surface accent text uses `{colors.accent-ink}`. Text and glyphs on accent and mint fills use `{colors.on-accent}`. Dark mint `{colors.accent-dark}` passes as text on the dark box (11.96:1).

**Focus.** `{colors.focus-ring}` (deep jade) / `{colors.focus-ring-dark}` (mint) color the **focus indicator** (`components.focus-indicator`), a 1.5px solid outline with a 2px gap that follows the control's corners. Rail, tree, list and menu rows draw the line inside their edges with a -1.5px offset. Tab, Shift+Tab and arrow navigation reveal it. Pointer presses and other keys clear it. Large areas (the content box, panels, headings and editor body) show no focus mark. The line has no glow. Under forced colors use Highlight. The red error border and the New issue field glow retain their own meanings. `{colors.focus-halo}` is decorative seafoam only. Pressing J or K in an issue view briefly colors the matching next or previous arrow with the accent for about 300ms, with no transition under reduced motion. See `.working/focus-line.src.html`, style 1 (FEN-175).

**Control boundaries.** Only fields have an outline: input, select, date and comment composer use `{colors.control-border}` / `{colors.control-border-dark}` (3:1). Buttons and segmented controls have a soft fill, `{colors.button-fill}`, and are told apart by their text, so a button never looks like a field (FEN-315). Switch off tracks and unchecked boxes use `{colors.toggle-off}` / `{colors.toggle-off-dark}`; tree chevrons and open / closed folder glyphs use `{colors.state-mark}` / `{colors.state-mark-dark}`; chevrons on a group header use `{colors.muted}`. `{colors.control-ring}`, `{colors.hairline}` and `{colors.hairline-strong}` stay for purely decorative frames and dividers.

**Ink.** `{colors.ink}` body, `{colors.ink-2}` secondary body and prose, `{colors.muted}` meta, `{colors.faint}` placeholders and tertiary text, `{colors.muted}` also for section labels, `{colors.label-ink}` small caps on the sign-in screen, `{colors.faint-mark}` decorative glyphs only. Measured worst cases are in Contrast.

**Title gradient.** Page, issue, board, settings and preview titles fill with a 180° gradient, top stop held to 35% so the top of every letter is plain ink: light `{colors.title-start}` → `{colors.title-end}` (end stop 7.61:1 on box); dark `{colors.title-start-dark}` → `{colors.title-end-dark}` (end stop 14.9:1). The gradient is one line tall and repeats, so every line of a long title has the same colors, and the title looks the same while it is edited (FEN-318, built); only selected text turns plain `{colors.ink-title}`. Headings inside pages, body text and UI labels stay solid.

**Status.** Every status has its **own glyph shape**, so it never relies on color (FEN-310): Backlog a dashed ring `{colors.status-backlog}`; Todo an empty ring `{colors.status-todo}`; In progress a half-filled ring and Review a three-quarter ring, both `{colors.status-progress}`; **To check** a ring with a tick in `{colors.status-review}`; Done a filled tick `{colors.status-done}`. The violet ring with a tick marks a status whose "Waits for a person" switch is on (BEN-109). Other custom statuses take color and shape from their category (D5, decided 2026-12-10: by category, never picked per status); a started status after the first takes the three-quarter ring [ASSUMPTION]. `{colors.status-progress-text}` is the amber for text.

**Overdue.** A quiet signal: the row gets `{colors.overdue-tint}` (cards `{colors.overdue-card}`) and the due date turns `{colors.danger}` in a heavier weight. Key, title and priority stay normal. No red edge, no pill, no red title. Dark: `{colors.overdue-tint-dark}` / `{colors.overdue-card-dark}` + `{colors.danger-dark}`. **Done items never take overdue styling.** `{colors.danger-soft}` is the fill of the delete button and behind icons.

**Curated palette.** Workspaces and projects are auto-assigned, in order, Jade · Amber · Violet · Sky · Rose · Moss (`{colors.palette-jade}` … `{colors.palette-moss}`, each with a `-dark` twin); the user can override. Rose sits clear of danger so a project dot never reads as overdue. Palette colors appear as small dots and as project and workspace tiles with an initial in `{colors.tile-initial}`—never as large fills.

**Tiles vs main button.** `{colors.tile-start}` → `{colors.tile-mid}` → `{colors.tile-end}` (dark `-dark`) paint the workspace-logo tile and the owner avatar; `{colors.button-primary-start}` → `{colors.button-primary-end}` (dark `-dark`) paint main buttons and the + in the phone tab bar. Never use the tile tokens for main buttons, or the button tokens for tiles.

**Warning.** `{colors.warn-surface}` / `{colors.warn-ink}` / `{colors.warn-ring}` carry only the contrast (WCAG AA) warning in the theme editor. The amber "Quiet for 26 h" pill has its own pair, `{colors.quiet-surface}` / `{colors.quiet-ink}` (FEN-325).

**Contrast.** Script-measured with the WCAG 2.x relative-luminance formula; alpha tokens blended over the surface first. Bare numbers in this section are contrast ratios (x:1). Targets: text ≥ 4.5:1 (large text ≥ 3:1), non-text UI (focus, boundaries, status icons, state glyphs) ≥ 3:1. One table per mode, both with the same columns: the worst surface the token actually sits on, its ratio, then the other measured surfaces (or the best case as "max").

*Nucleus Light*

| Token | Worst surface | Min | Other surfaces |
|---|---|---|---|
| `ink` | box | 17.66 | — |
| `muted` | `button-fill-hover` | **4.70** | `button-fill` 5.09, accent-soft 5.16, group header 5.29, board column 5.35, box 5.85 |
| `faint` | overdue card | **4.52** | overdue tint 4.53, group header 4.55, board column 4.61, pending stripe 4.64, code surface 4.74, box 5.04 (4.39 on `button-fill`: not used there) |
| `label-ink` | room | **4.54** | box 4.95 |
| `accent-text` | box / menu only | 5.03 | (4.38 `button-fill`, 4.44 accent-soft: use `accent-ink` there) |
| `accent-ink` | Mist room with glow | 4.65 | `button-fill` 5.28, accent-soft 5.36, box 6.06 |
| `chip-ink` on `chip` | — | 5.41 | — |
| `active-ink` on `active-start` | — | 6.57 | — |
| `danger` | `danger-soft` (delete button) | 5.05 | overdue tint 5.20, box 5.78 |
| `status-progress-text` | overdue tint | 4.51 | box 5.01 |
| `warn-ink` on `warn-surface` | — | 5.52 | — |
| `quiet-ink` on `quiet-surface` | — | 5.38 | — |
| `tile-initial` on the palette tiles | Rose | 5.54 | Sky 5.67, others higher |
| `message-action` on `message` | — | 12.57 | — |
| `title-end` | box | 7.61 | — |
| `syntax-comment` / `-number` / `-type` | code surface | 4.74 / 4.55 / 4.53 | — |
| `on-accent` on `button-primary-*` | end stop | 6.62 | 9.11 / 11.87 |
| `press-ink` on `press-fill-*` | end stop | 4.98 | 5.96 / 8.37 |
| `focus-ring` (non-text) | room with glow | 4.65 | room 5.56, board column 5.65, box 6.06 |
| `control-border` (non-text) | code surface | 3.11 | box 3.30 |
| `toggle-off` (non-text) | box | 3.23 | white thumb on it 3.23 |
| switch on: `on-accent` thumb on `accent` | — | 5.05 | — |
| `glow-special-field-border` (non-text) | box | 3.03 | — |
| `state-mark` (non-text) | box | 3.29 | — |
| `accent` (current-folder glyph) | box | 3.30 | — |
| `status-todo` / `-backlog` / `-progress` icons | box | 3.35 / 3.33 / 3.37 | — |
| `status-review` icon | group header | 3.73 | box 4.12 |
| Root avatar initial (`box` on `ink-title`) | — | 18.81 | — |

*Nucleus Dark*

| Token | Worst surface | Min | Other surfaces |
|---|---|---|---|
| `ink-dark` | overdue tint on card | 13.45 | max 17.01 |
| `ink-2-dark` | overdue tint on card | 9.39 | max 11.88 |
| `muted-dark` | `button-fill-hover-dark` | 4.91 | overdue tint on card 5.64, max 7.13 |
| `faint-dark` | overdue tint on card | **4.85** | max 6.14 |
| `label-ink-dark` | overdue tint on card | 5.17 | max 6.54 |
| `accent-text-dark` | overdue tint on card | 9.98 | max 12.62 |
| `danger-dark` | `danger-soft-dark` (delete button) | 5.96 | overdue tint on card 6.21, box 7.44 |
| `status-progress-text-dark` | overdue tint on card | 8.61 | max 10.89 |
| `accent-ink-dark` on mint washes | `hero-start-dark` | 10.39 | max 11.79 |
| `active-ink-dark` on mint washes | `hero-start-dark` | 13.13 | max 14.90 |
| `syntax-comment-dark` | `code-surface-dark` | 6.08 | — |
| `warn-ink-dark` | `warn-surface-dark` | 9.75 | — |
| `quiet-ink-dark` | `quiet-surface-dark` | 8.82 | — |
| `message-action-dark` | `message-dark` | 5.21 | — |
| `on-accent-dark` / `press-ink-dark` on the mint fills | end stops | 6.62 / 4.98 | max 11.87 / 8.37 |
| `focus-ring-dark` (non-text) | card | 11.21 | box 11.96 |
| `control-border-dark` (non-text) | box / menu | 3.52 | card 3.54 |
| `toggle-off-dark` (non-text) | card | 4.42 | menu 4.51, box 4.71; white off-thumb on it 3.98 |
| switch on: `on-accent-dark` thumb on `accent-dark` | — | 10.64 | — |
| `state-mark-dark` (non-text) | card | 3.83 | box 4.08 |
| `status-todo-dark` / `-backlog-dark` icons | overdue tint on card | 4.09 | card 4.59, box 4.90 |
| Root avatar initial (`box-dark` on `ink-title-dark`) | — | 17.47 | — |

Login headline (large text ≥ 3:1) at its faded bottom: light ink 5.46, light KNOW IT 4.04, dark ink 7.85, dark KNOW IT 5.11.

**Rules that follow:**
- **Accent text** only on `{colors.box}` / `{colors.menu}`; on any tint use `{colors.accent-ink}`. The login eyebrow (`accent-ink`) stays in the left 60% of the hero, clear of the top-right glow.
- **Decorative glyphs.** `{colors.faint-mark}` / `{colors.faint-mark-dark}` only for marks that carry no information (nav and button icons beside a text label). Never text, never a status or state cue; state glyphs use `{colors.state-mark}` [D15 keeps the split under review].
- **Hierarchy.** `faint` sits close to `muted`; the tertiary step is carried by size and weight rather than lightness (D15).
- **Main button.** Dark jade ink on the mint gradient in both modes; checked boxes, accent count pills and the phone + use the same `{colors.on-accent}` (≥ 6.62 on the mint fills, 5.05 on `{colors.accent}`).
- **Text beside glows.** No text within 16px of a special-glow element's edge (12px for `tick`), except the element's own label; re-sample if a layout breaks this.

**Unpaired tokens, by design:**
- **Light-only:** `backdrop-mid`, `backdrop-glow-2`, `hero-mid`, `active-start` / `active-end`, (dark uses one stop: `active-dark`), `box-shadow-tint`, `box-shadow-ink`, `menu-shadow-tint`, `card-shadow-tint` (dark uses black shadows and `box-glow-dark`), `tile-edge`, `button-primary-edge` (dark uses `glow-special-edge-dark`), `glow-special-bloom` (dark has no bloom layer).
- **Dark-only:** `frame-dark`, `box-glow-dark`, `control-surface-dark` (light controls use `box`), `phone-surface-dark`, `glow-special-edge-dark`, `glow-special-field-dark`, `glow-special-field-ring-dark`, `glow-special-tick-dark`, `glow-special-pulse-dark`, `glow-special-pulse-ring-dark`, `avatar-glow-ring-dark`, `avatar-glow-dark` (light builds these roles from the shared `glow-special` / `-halo` / `-bloom`), `login-hero-*-dark`, `login-right-*-dark` (the light login uses the Mist room).
- **Theme-neutral (one value in both themes):** `app-icon-*`.

## Typography

Size/weight notation: "15/600" means 15px at weight 600.

Three families, all themeable (FR-73): **title** (`SF Pro Display`, falling back to the system stack), **UI** (`SF Pro Text`, falling back to the system stack), **mono** (`ui-monospace`, `SF Mono`). The default is the system font; the curated self-hosted set is Inter and Source Sans 3 for title and UI, and IBM Plex Mono for code. Nothing loads from a CDN.

**The whole app uses 8 sizes and 4 weights** (FEN-316):

| Size | Token | Used for |
|---|---|---|
| 40 | `--text-title` | large title of an issue or page |
| 28 | `--text-title-small` | title in the top strip; large title of an issue or page on the phone |
| 21 | `--text-heading` | headings in text; the title in the phone header row (weight 800) |
| 16 | `--text-prose` | text of pages and issues |
| 15 | `--text-row` | issue titles in rows, setting names, rows of a phone sheet |
| 14 | `--text-ui` | buttons, menus, fields, card titles, tables |
| 13 | `--text-meta` | dates, counts, help, pills, small buttons, section labels, issue keys |
| 11 | `--text-tag` | tab-bar labels, key caps, avatar initials |

Weights: `--weight-text` 400, `--weight-ui` 500, `--weight-strong` 600, `--weight-title` 800. The logo, the sign-in screen (with the first-run wizard) and the large NUCLEUS on Today keep their own sizes and weights, in tokens of their own: `--text-login-*` and `--text-watermark-*`, which only those files may use. The three heading levels in text are 1.25, 1 and 0.86 times `--text-heading`. A project or workspace tile's initial is 11px, 14px in the rail's workspace row.

- **Titles** are heavy and tight: weight 800, tracking −0.035em, gradient fill. **Headings in text** are 21/600, solid ink. **Prose** is 16 / 1.65 in `{colors.ink-2}`, list markers in accent.
- **Section labels** (Projects, Knowledge, Activity, On this page, the settings groups) are 13/600 in `{colors.muted}`, in normal case. Letter-spaced small caps stay on the sign-in screen only.
- **Monospace means a key or code** (FEN-317): issue keys, project prefixes, key caps, code, access tokens and version numbers. Buttons, menu items, dates, counts and labels use the normal font, with even-width digits (`tabular-nums`) so columns line up. The setup token and the characters to type for a block in the slash menu count as code. `web/src/monospace.test.ts` lists the files that may use it, each with its reason.
- **Watermark** `{typography.watermark}`: 156px / 900 / −0.045em, smaller in a narrow window (`--text-watermark-fit`), see Components.
- **Text resize.** Bars, pills and chips use `min-height`, never a fixed `height`; labels may wrap; no text is truncated without its full value in the accessible name or a tooltip.

## Layout & Spacing

Base scale `{spacing.1}`–`{spacing.8}` = 4 / 8 / 12 / 16 / 24 / 32 / 44 / 56px. Desktop is **airy** (Notion-like); phone is **compact** (Linear-like). At 600px and wider Compact uses 6 / 8 / 12 / 16px for spacing 2–5, 8px board gaps and 8px row padding. Touch targets and panel toggle gaps keep their original sizes.

**Fixed steps.** Spacing that is the same in both densities, such as the padding inside a menu row or a chip, uses `--space-<px>` (`--space-6` is 6px). `web/src/ui/tokens.css` lists the steps in use, and is the only style sheet with raw colors, spacing, text sizes, weights and corners; stylelint refuses them everywhere else.

**Desktop frame.** The app frame fills the window, inset by `{spacing.frame-margin}` (14px). Inside it: the **floating rail** (`{spacing.rail-width}`, its own elevated rounded panel) then, after a 14px gap, the **content box**: the top strip (`{spacing.strip-height}`), then the content with `{spacing.box-pad-x}` at the sides. Both share `{rounded.panel}` and the box shadow, so they read as two objects on one table. The backdrop shows through the margin and the gap.

**Surface grids.**
- **Top strip** (FEN-322): every screen starts with one strip that holds the title or path and the view controls. On List the first issue starts about 164px down, whatever groups are empty (FEN-305). Built (FEN-310, FEN-322): 16px at the strip's ends, 12px above and below its buttons; a title, path and content column start at the same place as the tile's row, so columns stand at the left of a wide box. The strip follows its own width, not the window's. Narrower, the choice in Sort and Group goes first (760px), and beside the view controls the summary with it; then the position's words and key cap; below 700px (List, Board; 760px while a filter is on) or 480px (the others) the controls take a second line and the content starts below it. Search and the audit log cover more than one workspace, so they have no tile. A cover image lies behind the strip. Activity, Trash and the audit log use the strip too; the settings screens have it too, with the area's name (FEN-311). Phone, until FEN-330: the title stands at the top of the content with its summary under it and the controls below, and an issue's bar has Back, previous, next, position, save dot, ⋯ and the panel toggle, with the key over the title.
- **Today:** one column up to `{spacing.today-max}`: strip, new-issue field, then the groups (FEN-296, FEN-319).
- **List:** grows with the window up to `{spacing.list-max}`; the title takes the extra room, the other columns keep their width. The new-issue field and the title filter above it end where the list does. **Board:** no limit; more room shows more columns (FEN-296). Columns have a `{spacing.board-gap}` gap and are at least `{spacing.column-min}` wide; those that don't fit scroll sideways inside the box.
- **Issue and page:** the text beside the right column (`{spacing.right-column}`), with a hairline between them from the strip to the bottom, or to the comment bar; each scrolls on its own (FEN-294). Built: the content box scrolls the text, so its scrollbar is at the box's edge, and the right column stays in place with a scrollbar of its own when it doesn't fit. 36px at both sides of the text, 20px at both sides of the column. Above 1,024px, where the box leaves less than 800px for the two, the column goes below the text under a hairline, in one scroll; a tablet opens it over the text. Text stops at `{spacing.text-width}`, 36.25 times the text size: 580px at 16px, about 77 characters a line, also when both side columns are hidden, and as many when a theme changes the text size. Tables, code, images, diagrams and HTML blocks may use the full width (FEN-329). Built: a table, a code block and an image are as wide as the text at least (an image itself is never enlarged) and grow with what they hold up to the full width, then scroll or shrink; diagrams and HTML blocks always take the full width. Lists, quotes, callouts, toggles and captions count as text, and a wide block inside one keeps to its width. An issue's title, sub-issues, links and activity end where the text does. The left edge stays fixed for every block.
- **Settings:** a side menu (`{spacing.settings-nav}`), then the level path and the setting rows; each row is a three-column grid (name and help · value 220px · source tag and action 180px) (FEN-298).
- **Search and Activity:** strip, then one column of rows.

**Tablet, 600 to 1,024px** (FEN-307). The left rail and the right column start hidden and the content uses the full width. Each opens from its button in the top strip, over the content: the rail as a floating box over a scrim, the right column at the right edge below the strip, with a soft shadow. Frame margin 12px. Every button is at least 44px high. The strip keeps the title and, on List and Board, the Board/List control and Filter; Sort and Group move into the ⋯ menu, as on the phone [ASSUMPTION: the drawing leaves them out]. Built: the rail is `{spacing.rail-width}` wide and slides in from the left in 200ms (at once with reduced motion); the right column is `{spacing.right-column}` wide, from below the strip to the bottom of the box, also over the comment bar, with a hairline and its shadow (`--shadow-over`) at its left and no scrim. The button that hides each is in the panel; the right column's stands exactly where the one that opened it was. Sort and Group open as dialogs in the middle. The sizes of the phone and of touch below hold on a tablet whatever points at it. Under about 640px the strip's buttons take a second line while a filter is on, and an item's save status is its dot alone while all is well. Text keeps `{spacing.text-width}`, so a wide tablet leaves room at its right.

**Phone** (390pt reference). Content fills the screen, no frame margin, `{spacing.phone-margin}` side padding. **One header row** (`components.phone-header`, 56px), then the content, then the tab bar (`{spacing.phone-tabbar}`) with + in the middle; nothing floats over the content (FEN-330). An issue has the comment box, or Accept and Send back, above the tab bar. The phone layout applies below 600 CSS px wide, so desktop zoom at 250% and above also gets it.

**Hit areas** (`components.hit-area`). Every control has a 44 × 44px hit area on every pointer type. Where a drawn element is smaller, its invisible hit area extends to 44px into padding and gaps, and the gap to the next target is at least 44px minus the drawn size; where the gap is smaller, the drawn element grows. The two midpoint-split exceptions (rail-footer tools, dense desktop lists) are stated once in `components.hit-area`.

| Control | Phone and tablet (drawn / hit) | Desktop (drawn / hit) |
|---|---|---|
| Tab-bar item (phone only) | full bar width ÷ 5, at least 44px, 44px high; the + is 48 × 44px | — |
| Buttons, segments, column tabs, scope switch | at least 44px high | 36px or 28px drawn / 44px hit; segments 30px in a 36px control |
| Icon buttons, Close | 44 × 44px | 36px or 28px drawn / 44px hit |
| Avatar in the rail or phone menu | 34px drawn / 44px | 34px drawn / 44px |
| Undo and × of the message | 44px high | 28px drawn (the small button) / 44px hit |
| Password reveal | 44 × 44px | 28px drawn / 44px hit |
| Floating toolbar buttons | 44px, 4px gap | 36px drawn, 8px gap (44px pitch) |
| Sheet and menu rows | 48px in a sheet, else 44px | menu rows 34px drawn / 44px hit, extending into the inter-row space |
| KB tree rows | 44px | 34px drawn / 44px hit, full rail width, extending into the inter-row space |
| Fields, comment composer | 44px | 36px; quick-add and composer 40px; 44px hit |
| Switch, check box | 44px high touch area | 44px hit |

**Sticky chrome.** Scroll containers set `scroll-padding-bottom` to the tab bar + composer or action bar + message heights, so a focused element always scrolls into the visible area (WCAG 2.4.11).

## Elevation & Depth

Depth comes from **tonal layering plus tinted shadow**, never from gray drop shadows.

| Level | Used for | Light | Dark |
|---|---|---|---|
| Room | backdrop | gradient + glows | gradient + mint bloom |
| Box | rail, content box | 1px `{colors.box-ring}` + `0 34px 70px -36px {colors.box-shadow-tint}` + `0 8px 18px -10px {colors.box-shadow-ink}` | 1px `{colors.box-ring-dark}` + `0 30px 70px -30px` black 90% + `0 0 80px -44px {colors.box-glow-dark}` |
| Card | board cards | 1px `{colors.card-ring}` + `0 2px 6px -3px {colors.card-shadow-tint}` | 1px `{colors.card-ring-dark}` |
| Menu | dropdowns, slash menu, floating toolbar, popovers, bottom sheets | 1px `{colors.menu-ring}` + `0 22px 44px -18px {colors.menu-shadow-tint}` | 1px `{colors.menu-ring-dark}` + deep shadow + faint mint glow |
| Lifted | dragged card | 1.5px accent ring + long shadow, rotated −2.2° | same + mint glow |

**Glow** is a brand device in two strengths. **Light uses one glow family:** three shared alphas (core `{colors.glow-special}`, halo `{colors.glow-special-halo}`, bloom `{colors.glow-special-bloom}`), and its roles (button, field, tick, pulse, avatar) differ only in radius; the recipes are in `components.glow-special`. The field has no core because a field does not lift; the tick uses drop-shadows so a 16px glyph glows as brightly as a button without blurring its outline; the avatar uses about the button's radius on a 32px disc. **Dark** keeps per-role alphas (`components.glow-special-dark`, `components.avatar-glow`). The 1px button edge, inset highlight and quick-add borders are edges, not glow. Side-by-side reference: the **Glow check** at the end of `mockups/key-today.html`.

| Strength | Tokens (light / dark) | Allowed on—and only on |
|---|---|---|
| **Special**—bright, both modes | `components.glow-special.*` (light) / `components.glow-special-dark.*` (dark); every role and its color tokens are in the YAML | **Main buttons** (`button-main`: New issue, Accept, Sign in to Nucleus, Apply, Create…, Continue; one recipe, no per-button variant); the **quick-add / create-issue field**; the **completion tick** (done status icon on rows, sub-issues, done footer) and **checked check-list box**; the **completion celebration** peak |
| **Avatar** | `avatar-glow.light` = `glow-special.avatar` / `avatar-glow.dark` (`{colors.avatar-glow-ring-dark}` + `{colors.avatar-glow-dark}`) | The **rail-footer avatar** only (closed and while its menu is open), also when the phone menu shows the rail. |
| **Subtle** | `glow-subtle.*`: `{colors.glow-active}` / `{colors.glow-active-dark}` (active nav item), `{colors.glow-chip}` / `{colors.glow-chip-dark}` (chips), workspace logo (`{colors.glow-mark}` / `{colors.glow-mark-dark}`), drop line, Lifted card, menu | Everything else that glows. Never raised to special strength. |

**The glow stays as it is** in v1 (owner, 2026-12-31): it is not limited to live work. The + in the phone tab bar has the mint gradient without a glow. **Rule:** special glow is a reward for the few places where the user creates or completes something. Nav items, chips, cards, status icons in column headers / tabs, menus and general UI never get it; a new component earns it only by a spine change. Glow is always outside the element: it never sits under a label (button text keeps the gradient contrast, ≥ 6.62:1) and never surrounds body text or a whole surface. Measured: text next to a special glow stays ≥ 4.9:1 light and ≥ 6.1:1 dark (pixel samples, `mockups/key-today.html`), and the 16px clearance rule in Colors keeps it so. Under `forced-colors: active` glows are dropped and boundaries and focus use `outline` / `border` with system colors.

## Shapes

Soft corners in **four sizes** (FEN-316), plus fully round:

- `{rounded.mark}` 6px (`--round-mark`): key caps, check boxes, inline issue and page chips, 22px tiles.
- `{rounded.control}` 10px (`--round-control`): buttons, fields, rows, group headers, tree nodes, 32px tiles.
- `{rounded.card}` 14px (`--round-card`): cards, board columns, menus, messages, tables, code blocks, comment bubbles.
- `{rounded.panel}` 24px (`--round-panel`): rail, content box, dialogs [ASSUMPTION: dialogs aren't drawn], the top corners of bottom sheets. Themeable from 0 to 32px; smaller radii scale in proportion to the 24px default and round to whole pixels.
- `{rounded.full}`: pills, labels, source tags, switches, avatars.

The sign-in container keeps its own `{rounded.login}` 30px. An inset part, such as a segment, may use its parent's corner minus the inset: `calc(var(--round-control) - var(--space-3))`. Project and workspace tiles are rounded squares, never circles; the NUCLEUS mark is the Core N (no tile) and the app icon is a squircle. Avatars are circles.

## Components

**Whole-instance restore (FEN-91).** Reload into the existing loading and session states. Suppress save-on-leave warnings for discarded pre-restore edits. No new color, motion or dialog tokens are needed.

Fully custom component layer. Radix or shadcn primitives may supply headless behavior (focus traps, menus, popovers, dialogs) but every visual comes from these tokens so that per-level themes can restyle everything. Behavior for each component lives in EXPERIENCE.md → Component Patterns under the same name. **Every control and row shows `components.focus-indicator` during keyboard navigation** (the FEN-175 focus-line mockup supersedes the earlier focus treatments). Names, keys and counts quoted below are mock sample data unless marked as copy.

### Frame & navigation

Reference: `mockups/v1-screens.html`, any screen; Elements for the menus.

- **Rail (floating)** — `{rounded.panel}` box, padding 16 × 12px. Top: the mark + NUCLEUS wordmark, left-aligned on its own row; the lockup is a link to Today (accessible name "Today"). Below it the **context row** (`components.context-row`): workspace tile, organization name over workspace name, up-and-down chevron; it opens the workspace switcher (Menus). Then the **nav rows** (Nav item): Today, Search, Activity. Then the **Projects** section (`components.projects-section`) and the **Knowledge** section, each under a `{colors.hairline}` rule with a section label, a chevron that collapses it and a "+"; Projects has one row per project with its open count; Knowledge holds the KB tree (Editor & KB), which stays in the rail (PRD delta P2). Both scroll together; the head and footer stay put. **Footer** (`rail-footer`): **Settings** at the left, then the theme button and the avatar. Audit log and Trash are not in the rail: they are in Settings (FEN-298). Settings is in the active look while the area is open. In the no-organization state the rail shows Settings, the theme button and the root avatar.
- **Nav item** (FEN-177) — 34px rows, 0 × 10px padding, `{rounded.control}`, `{typography.ui}`, 16px icon: Today (sun), Search (magnifier), Activity (pulse line). **Today** shows its count in a pill at the right, `{colors.accent}` with `{colors.on-accent}` text (FEN-319). **Search** shows its key cap (`Ctrl K`, `⌘K` on Mac). **Activity** shows its panel button (tooltip "Open activity beside this screen") only while the row is hovered or focus is inside it, or while the panel is open. Hover: `{colors.group-header}`. Active: `nav-item-active` with the subtle glow (`glow-subtle.nav-active`; never special); `aria-current="page"`.
- **Menus** — `{colors.menu}`, `{rounded.card}`, menu elevation, 6px padding; 34px items with an icon or tile and the name at weight 500; current item on `{colors.accent-soft}` with a check; section labels as headers; destructive items in `{colors.danger}`. Generic menus, filter / sort / group menus and pickers reuse this surface. The status menu shows a number key cap at the right of each of the first nine statuses, from 1, except the current one, which has its check; the phone and touch screens show none (FEN-323). Built. The **workspace switcher** (FEN-176, FEN-295) is 240px wide and opens below the context row: a "Find a workspace" field, the workspaces of the **current organization** with 22px tiles, then "New workspace". The **avatar menu** (FEN-295, FEN-298) is 260px wide: 34px avatar, name over `@handle`; under a rule, "Organizations" with the current one checked and "New organization"; under a rule, "Sign out". Someone with one organization sees no list, only "New organization" where allowed.
- **Phone header** (`phone-header`, FEN-330) — one row, 56px. Today, List, Board, Search, Activity and Settings: Menu button, title in 21/800, then the screen's actions. An issue or page: Back, its key or folder, then Copy for agent and ⋯; its large title stays below and moves into this row when it scrolls away (FEN-293). Actions: Today ⋯; List and Board one button that switches to the other view, Filter, and ⋯ with Sort and Group; Search and Activity Filter. The avatar isn't in the header: it is in the phone menu. Built: an issue's title stands under its key once it has moved into the row, at 600; a page's takes the place of its folder. A long one ends in an ellipsis and the row stays 56px. Today's ⋯ holds "All workspaces".
- **Phone menu** (`phone-menu`, FEN-330) — opens from Menu at the left and shows the rail: workspace, Today, Search, Activity, Projects, Knowledge, then Settings, the theme button and the avatar, whose menu holds organizations and Sign out. Command palette is a row under Activity [ASSUMPTION: not drawn]. Built.
- **Bottom sheet** (`bottom-sheet`) — the phone's menus and pickers: grab handle, then 48px rows, the current one on `{colors.accent-soft}` with a check. Used for +, status, attributes, filters, Sort and Group, the page outline and Send back. Built: the status is the same menu as on the computer, drawn as a sheet, so its keys work; filter rows are 44px. Other small menus, such as ⋯, stay beside their button with 44px rows (FEN-281).
- **App update** uses the existing notice surface and small main Reload button above the frame. It reserves its own row so editors and phone controls remain visible.
- **Phone tab bar** (FEN-330) — Today · Projects · **+** · Knowledge · Search; `{spacing.phone-tabbar}`, hairline top, 21px icons over 11/600 labels in `{colors.muted}`; the active one in `{colors.accent-text}` with a filled icon (not color alone); `<nav aria-label="Main">`. The **+** is a 48 × 44px mint button with `{rounded.card}` corners, without a label or glow. It opens a bottom sheet with "New issue" ("in Frontend") and "New page" ("in Nucleus Plan"). It is on every screen that shows the tab bar; who may create nothing sees four items. **Today** has its number at the corner of its icon, 11/600 in `{colors.accent}` with `{colors.on-accent}`, not for 0 (FEN-319) [ASSUMPTION: the drawing shows none]. No button floats over the content. The frame reserves the bar below the scrolling content and grows the safe area when needed.
- **Panel toggles** (`panel-toggle`) — matching 36px icon buttons at the two ends of the top strip: the rail at the left, the right column of an issue or page at the right. Matching glyphs show which side each hides; the accessible name says Hide or Show; character-key hints show only when single-key shortcuts are on. On a tablet they open the columns over the content (built, FEN-307), and the open panel has the button that hides it. The phone has none: Menu opens the rail's content, and the right column's content is in the text or the ⋯ menu.
- **Scrollbars** — every application scroll surface uses the active theme's `{colors.control-border}` thumb on `{colors.box}` track. `web/src/ui/base.css` maps these existing runtime tokens globally, retaining native scrollbar width and panel-specific gutters. Forced-colors mode uses system scrollbar colors.
- **Watermark** — the word NUCLEUS in `{typography.watermark}`, `{colors.watermark}` at 7% light / 5.5% dark, anchored bottom-right inside the content box, the whole word visible (about 24px in from the right edge and 12px up from the bottom, clear of the scrollbar), never clipped. Phone: sized to the screen (`--text-watermark-phone`), above the tab bar (FEN-250). **Today only.** Never on other screens, never above content, no pointer events.

### Actions & inputs

Reference: `mockups/v1-screens.html`, Elements.

- **Buttons** (`button`, FEN-315) — four kinds in two sizes, 36 and 28px; at least 44px on the phone, on a tablet and on touch. Buttons are filled; only fields have an outline.

| Kind | Look | Use |
|---|---|---|
| **Main** | mint gradient, `{colors.on-accent}` text, special glow | the one main action of a screen area: New issue, Accept, I’m done choosing |
| **Normal** | `{colors.button-fill}`, ink text | everything else: Filter, Sort, Send back, Move to Review, Cancel |
| **Quiet** | no fill, `{colors.accent-text}`; soft fill on hover | actions inside text and rows: Edit, History, Sub-issue, Link page, Reset |
| **Delete** | `{colors.danger-soft}`, `{colors.danger}` text | trash, delete, revoke |

  States, the same for every kind: hover (a darker fill), focused (the focus line), not available (soft fill, muted text, `aria-disabled` with a reason), busy (80% opacity, "Saving…"). A filter that filters, or a button with two states that is on, has the `{colors.accent-soft}` fill and `{colors.accent-ink}` text, and a 2px Highlight border under forced colors.

  Two main buttons keep a size of their own: **Sign in to Nucleus** (full width, its fill sweeps over it) and **+** in the phone tab bar (48 × 44px, no glow).

  **Not a button to the eye.** These are buttons for the keyboard and a screen reader, and keep the look of what they are. `web/src/buttons.test.ts` holds the same list and refuses any other:

| What | Why it has its own look |
|---|---|
| Rows of lists and menus, group headers, a folded board column, the workspace row | the whole row is the target |
| The arrow and name that fold a section (also of an issue to check, on the phone), a sub-issue tree, a toggle block, a run in an issue's history or its empty fields | an arrow beside what it folds |
| Phone tab bar and board tabs | tabs |
| The code language, and a filter that is on (`FilterChip`) | chips that say what is chosen |
| The name of an issue or page in its header, once scrolled | the title in small: ink text that goes back to the top |
| Steps of the settings level path | a path: ink text, the open level on accent-soft |
| An issue's fields, and "Add a description" | the value or the empty text itself; the empty text keeps a field's outline |
| A status icon in a row | the icon is the value |
| Switches | see **Switch** |
| A select and a date (computer) | fields: they have a field's outline and open a list or a calendar |
| The avatar, and Play on a video | pictures |
| Handles of blocks, table rows and columns, and of the rows of a list in Settings | a grip beside what it moves |
| The formatting toolbar | see **Floating formatting toolbar** |
- **Icon button** (`icon-button`) — 36 or 28px, no fill, muted glyph, soft fill on hover; 44px on the phone. Always named. Not available: only the glyph fades, to `{colors.faint-mark}`. The button of an open panel is on accent-soft.
- **Fields** (`field`, FEN-309) — input, select, date and composer: 36px (the quick-add field and the composer 40px, all 44px on the phone), box fill, 1px `{colors.control-border}`, `{rounded.control}`. Typing: accent border and a soft ring. Not valid: `{colors.danger}` border and a message. A select shows a chevron, a date a calendar glyph. The browser's own drop-down, date, check box, radio, file, color and range controls are never drawn (FEN-297). A file button is a normal button, "Choose file".

  Each is built once in `web/src/ui`, and `web/src/controls.test.ts` refuses the browser's own anywhere else: **`Select`**, whose list is a menu with a check on the chosen option, and with a search field on top when it has more than eight; **`DatePicker`**, which opens a month (`MonthGrid`): 36px days, 44px on touch, the chosen one in `{colors.accent}`, today with a dot, "Today" and "Clear" below (the due date picker holds the same month, with "Today", "Tomorrow" and "Clear"); **`CheckBox`** and **`RadioGroup`** (`check-box`; the words beside the mark are part of the 44px touch area); **`RadioTiles`**, a choice drawn as cards, rows or colors by its place; **`FileButton`**; **`ColorField`** (`color-field`); **`Slider`** (`slider`); **`Switch`**. On the phone the first two open the phone's own picker behind the same look. Text fields take `ui/field.module.css`.
- **Quick-add field** (create-issue) — 40px, `{rounded.control}`, **special glow** `glow-special.field` / `glow-special-dark.field` (1px `{colors.glow-special-field-border}` border, ring, halo, bloom); plus icon in accent, "New issue", key cap `C`. On Today: "Add an issue for today", a "due today" pill and the **Quick-add project chip**. On List and Board the 210px "Filter by title" field sits beside it. Has a programmatic label ("New issue title, due today"). Not on the phone: + opens it.
- **Quick-add project chip** (`quick-add-project-chip`) — a small normal button inside the quick-add field that names the project the next issue lands in and opens the project picker. Placement and picker: `components.quick-add-project-chip`.
- **Segmented control** — `{colors.button-fill}` track with 3px inset, no outline; the selected segment is a raised tile (`{colors.box}`; dark `{colors.accent-soft-dark}`) with a small shadow and `{colors.accent-ink}` text, all at 600 (FEN-315). Under forced colors the selected one gets a border. Used for Board/List, Light/Dark/System, Airy/Compact, Diff/Preview, the sections of Settings, the theme preview, and the filters and order of links.
- **Key cap (kbd)** — mono 11/500, `{colors.button-fill}` fill, `{colors.muted}` text, `{rounded.mark}`, no border.
- **Switch** (`switch`, FEN-309) — 42 × 24px pill, 18px thumb; off track `{colors.toggle-off}`, on track `{colors.accent}` with the thumb moved right and dark (`{colors.on-accent}`). A locked one is dimmed. It has no outline around it and its words. `SwitchTrack` is its drawing alone, for a menu item that is the switch. Used for All workspaces, Waits for a person, Safe mode, Single-key shortcuts and on/off settings.
- **Tooltip** — menu surface, `{typography.meta}`, 6 × 9px padding, `{rounded.control}`; shows on hover and on keyboard focus, never via `title`. The full date of a date (`DateTip`, one for the app) also shows on a long press, 6px over the control it is in, or under it where that is nearer.

### Issue atoms

- **Issue key** — `{typography.key}`, `{colors.muted}`. Pending (before the server confirms) renders `PREFIX-…` in `{colors.faint}` on the pending stripe (`today-row-pending`); the "Saving" text beside it carries the state.
- **Status icon** — 17px, in its status color **and own shape** (see Colors → Status). In rows and cards the icon stands alone, with the status as its accessible name; a **pill** (`pill`) names the status only where it is the point, such as "To check". The filled **Done tick** carries the special tick glow (`glow-special.tick`) on rows, sub-issues and the done footer—not in board column headers or tabs.
- **Claim** (`components.pill`, FEN-325) — who works on an issue: an 8px accent dot with a soft ring and "Claude Code, 40 min". After 12 hours without a change it becomes the amber pill with a clock, "Quiet for 26 h". Less than an hour is in minutes, then hours, and days from 48 hours ("3 days"). A long name is shortened, the time never. `Claim` in `ui`, which draws its quiet pill with `Pill`; used on Today, board cards and the issue's Claimed by field.
- **Criteria meter** (`criteria-meter`) — one short bar per acceptance criterion, done ones in accent. More than 8 criteria get 8 bars that show the share that is done: none filled only at 0, all only when everything is done. `CriteriaMeter` in `ui`; beside the Acceptance criteria heading and on board cards ("3 of 5 done").
- **Copy for agent** (FEN-324) — a 28px copy icon button after an issue's key, a page's path and each heading; on the phone in the header row. A message confirms "Copied for your agent", without Undo. Built: with a mouse a heading's button shows while the pointer is on the heading, 8px after its last word or after the count of a choice list, and it never moves the text. Touch has no hover, so there it always shows, 44px at the right end of the heading's last line, with its glyph on the text's edge; headings keep 32px free for it. Headings have it while reading, not while editing, in a version preview, in a comparison or while their save is refused. Where the browser refuses to copy, a dialog holds the line in a field, selected.
- **Priority bars** — three 4px bars rising, filled bars `{colors.ink-2}`, empty at 25%: Low fills one, Medium two, High three, No priority none. **Urgent** is its own shape, a 15px rounded square in `{colors.danger}` with a "!" in `{colors.box}`, so it never relies on color alone (FEN-36). Issue-list and Today rows show the icon (with its name as the accessible label) for every priority but No priority.
- **Label** — 8px dot in the label color and the name in `{typography.meta}`, no outline. A label's color is one of eight, picked when it is created: the six palette colors (Jade, Amber, Violet, Sky, Rose, Moss), Slate (`{colors.status-backlog}`) and Red (`{colors.danger}`), each with its dark twin. In project settings the picker is a row of eight 14px dots, the chosen one ringed in `{colors.ink-2}`, each named for screen readers; on touch each is 44px high and the eight share the width.
- **Avatar** — 24px circle (20px in phone rows, 28px in comments, 34px in the rail); the owner uses the tile gradient (`{colors.tile-start}` → `{colors.tile-end}`), others a palette color; a deactivated account has no colour: the initial in `{colors.faint}` in a 1px `{colors.hairline-strong}` ring (BEN-76); unassigned shows nothing in a row (its space stays) and "Nobody" in the right column. Agent marker: 14px spark badge at bottom-right.
- **Chip** (links to pages/issues) — `{colors.chip}`, `{colors.chip-ink}`, 1px inset `{colors.glow-chip-ring}` + faint glow, full-round, icon in accent, optional key.
- **Due date** — `DueText`: calendar icon and the short date (EXPERIENCE → Dates and times), `{typography.meta}` muted; overdue = `{colors.danger}`, 600 (5.20:1 on `{colors.overdue-tint}`); in a `<time datetime>`.

### Today

Reference: `mockups/v1-screens.html`, Today (FEN-319).

- **Strip** — workspace tile, title "Today" in `{typography.title-small}`, then the summary in `{typography.meta}`: "Thu 31 December. 2 due, 1 of them overdue" (FEN-251). At the right the "All workspaces" switch with its label, and the main button "New issue". Phone: title in the header row, "All workspaces" in ⋯. A day taken in UTC because no time zone is set says so in its tooltip and to a screen reader.
- **Groups** — a header (List → Group header) with a name and count, in this order: **Due** ("1 overdue" at the right), **Needs you**, **Agents at work**, **Changed since you last looked** ("3 h ago" at the right). A group without items doesn't show.
- **Rows** — the shared issue row. Due: type, priority, relative date, assignee. Needs you: the violet "To check" pill and "since 9:40". Agents at work: the claim, or "Quiet for 26 h". Changed: what happened, such as "Claude Code moved it to Review" or "6 changes, last: Claude Code moved it to Done" (the earlier changes may be by others, so the words name only who made the last one); a page row has a page icon and "Page" in place of the key. On the phone these words follow the key and take the lines they need, and a page row leaves "Page" to its icon and to screen readers. A group with more items than are shown ends in the quiet button "Show more". Titles are not underlined at rest; hover and keyboard focus underline them. Pending row = `today-row-pending`.
- **Done footer** — `{typography.meta}` line under the groups: done icon in accent + "{N} done today · {KEY} {title}" (FEN-253) [ASSUMPTION: kept; the drawing doesn't show it].
- **All clear** — a 44px accent-soft tile with a tick, "All clear" in `{typography.heading}` and one muted line; the other groups may follow. Watermark and quick-add stay (FEN-252).

### Board & list

Reference: `mockups/v1-screens.html`, List and Board.

- **Strip** (FEN-322) — project tile, title in `{typography.title-small}`, "12 open, 27 done this week" in `{typography.meta}` (FEN-262; only "12 open" when nothing was done in the last 7 days), then at the right Board/List, Filter, Sort and Group as normal buttons, with the current choice in muted after Sort and Group. A long title is shortened and never pushes the controls away. The quick-add field and the title filter are the row below.
- **Column** — `{colors.board-column}`, `{rounded.card}`, 8px padding; 32px header: status icon, name at 600, count, the **Fold column** button [ASSUMPTION: kept; not drawn] and a "+" icon button at the right end (`New issue in {Status}`, FEN-261). Both are 28px, 44px on the phone, on a tablet and on touch. While it is used, the quick-add field shows the column as a pill at its right: status icon and name, `{colors.chip}` fill.
- **Empty or folded column** (FEN-305, FEN-179) — a 44px strip in the same position and surface: status icon, the name running downward at 600, the count. An empty column is a strip by itself and opens to full width on click and while a card is dragged, over 160 ms (instant with reduced motion). During the drag the columns that were open keep their width and the column under the pointer its place; the board scrolls instead. The strip has no "+", and an opened empty column shows only its header. The drop ring and wash take precedence.
- **Card** — `board-card`, 11 × 12px padding; top line: key (+ faint "↳ PARENT-KEY" on sub-issues), priority at right; title 14/600; labels; due date and assignee, only when set. **Work line** (FEN-325): one extra line under a hairline, only when there is something to say; the first that applies wins: "Quiet for 26 h", the claim, then the criteria meter with "3 of 5 done". Overdue card: `{colors.overdue-card}` / `{colors.overdue-card-dark}` + red due date. Done card: muted title.
- **Drag** — lifted card (Elevation: Lifted); a 3px accent **drop line** with a ringed dot at its left end and accent glow; a dashed slot holds the old place; target column gets a 45% accent inset ring and 5% accent wash. Every draggable item also has a **"⋯" menu** on the menu surface; its actions are in EXPERIENCE.md → Board card. An action that does nothing now is in `{colors.muted}` with its reason at the right, 13px.
- **Layout steady** — switching between List and Board never changes the content box or toolbar width or height; a board wider than the box scrolls sideways inside it.
- **Filtered to empty** — a dashed box across the board / list with "No issues match these filters" and a normal "Clear filters".
- **Done foot** — dashed top rule, "Done in the last 7 days", `{colors.accent-ink}` link "Show all done · N" (sits on the tinted column).
- **Filter / sort / group** — Filter is a normal button opening a Menu with checkable rows; while filters are active it shows the active wash, a count pill and a "Clear" text button beside it. The Search and Activity filter buttons take the same active look while they filter (Activity's has no count: its chips say what is on); under forced colors every one of them gets a 2px Highlight border (FEN-231). **Collapse all** / **Expand all** is in the Group menu. Phone (FEN-330): Filter in the header row opens a bottom sheet with the title filter and 44px check rows under a section label per filter; Sort, Group and Collapse all are in the header's ⋯ menu; active filters show as chips under the header, with ×.
- **Phone board** — status tabs along the top (44px buttons with icon, name and count; the current one on `{colors.accent-soft}`), then one 330px column at a time with the next one peeking. The board opens at the first column that is no strip; the strips before it are a swipe or a tab away. The tabs list every status, also empty ones. Holding a dragged card near either edge of the tabs scrolls them, so off-screen tabs become drop targets (FEN-109). No page dots.
- **Group header** (List and Today) — 34px, `{colors.group-header}`, `{rounded.control}`: chevron, status icon, name at 600, count, and a note at the right in `{typography.meta}`. On Today it has no icon. `←` and `→` fold and open it on both screens. Built-in dark presets mix 4% white into their own box for its fill. Groups without issues don't show (FEN-305).
- **Issue row** (`issue-row`, FEN-310) — one row for Today, List, sub-issues, linked issues and search, always in the same order: status icon, key, title, type, labels, priority, due date, assignee. A place may leave parts out; it never draws its own row. Sub-issues are indented on a guide line with an elbow, 34px on the computer and 24px on the phone for the first level, no further than 8 levels (phone 3); an expandable parent has a caret, only while a row is nested, and collapsed it shows a "0/2" pill. A sub-issue away from its parent has the faint "↳ PARENT-KEY" after its key. A row ends in the "⋯" button (with a mouse, only while the pointer or the focus is on the row); its place stays, but not for read-only users. A row held on a touch screen takes the hover fill until it is let go. The hover fills the whole row, also an overdue one, and underlines the title. Labels give way before the title does. Sub-issues leave out type and labels; linked issues and search results show status, key and title, and a search result its project at the right, because the server's answers carry no more (FEN-310). With `today-row-pending` stripes for a row that isn't saved.
- **Issue row on the phone** (FEN-326) — the title has the full width and up to two lines at 15/600; below it, in `{typography.meta}`, the key, labels, priority, due date and, at the right, the assignee. The type isn't shown, and a part without a value takes no room. At least 62px high, with 4px at the sides; the status icon stands beside the title's first line. The "⋯" button is in the bottom right corner, over the end of the second line [ASSUMPTION: kept; not drawn], so the title keeps the full width. The status button and a parent's arrow beside it are each 44px to the touch: the arrow reaches to the left, the status to the right. A linked issue has a remove button there instead: with only the key beside it, its second line is as high as the button, so a touch on the title never removes the link. Where the second line has too little room, as in a deep sub-issue on a small phone, it wraps, and the key stays with its first line.
- **No issues** — "No issues yet" in `{typography.heading}` and "Write the first one in the field above, or let an agent file it."

### Issue view

Reference: `mockups/v1-screens.html`, Issue and To check.

- **Header** (`top-strip`; one header for issues and pages, FEN-310) — rail toggle · project tile · "Frontend / FEN-260" · Copy for agent · the title, once the large one has scrolled away (FEN-293) · at the right: previous (`K`) and next (`J`) as small icon buttons, "5 of 42" · save dot · quiet Edit with its key cap · quiet History · ⋯ (Save version `⌘S`, Move to trash) · right-column toggle. There is no Back button: the path does the same and `Esc` still works. A narrower box shortens the project name first, then drops the key cap and the position's words. The title once scrolled is one line in `{typography.ui}` at 600, ink, fading in over 150ms (not with reduced motion); it takes the room the path leaves, at least 80px, and below 640px the path is only its last step while it shows. Phone: see Phone header.
- **Main** — `{typography.title}` gradient title, `item-meta` ("Updated 40 min ago by Claude Code"; the created date, author, sub-issue and page counts follow when there is room, FEN-268; built as "Created … · @author · Updated … · 1 sub-issue · 2 linked pages", each count only above zero), the description, then **Sub-issues**, **Links** and **Linked pages**, each only when it has something (FEN-328): lists of shared issue rows, relations under a muted line such as "Blocks", pages as chips. What is empty is one line of quiet buttons: "+ Sub-issue", "+ Link issue", "+ Link page", at most 60px with the space above it; in a section's head the same button is small, at the right. Built. Then **Activity** (timeline).
- **Check screen** (FEN-320) — an issue in a status that waits for a person: under the title the "To check" pill and "since 9:40, from Claude Code"; then an accent-soft panel (`{rounded.card}`, 16 × 18px) with **Outcome** and **Acceptance criteria** with the meter; then the other sections, on the phone each folded to a 44px line with a chevron. The pill has the status's own name, and this line takes the place of `item-meta`. The Outcome is in `{typography.row}`, the criteria in `{typography.ui}`, all in `{colors.ink}`; a ticked criterion is not struck out here, since it is what one reads. An action bar stays at the bottom, in the same bar as the comment composer: main "Accept", normal "Send back", and "Accept moves it to Done" (on the phone the two buttons share the width and the sentence is only for a screen reader). The header shows "1 of 2 to check". **Send back** opens "What is missing?" with a text field, "Saved as a comment. The issue goes back to Todo.", main "Send back" and "Cancel": in place of the action bar on the computer, as a bottom sheet on the phone. The field is 84px high, grows with the text, and has the width of a comment. Built.
- **Criteria meter** (`ui/CriteriaMeter`) — one short bar per criterion, accent when done; a screen reader hears "2 of 3 done".
- **Bottom sheet** (`ui/BottomSheet`) — the phone's surface for a short question: menu surface, rounded at the top with a small grip, over a dimmed page; Esc or a tap beside it closes it.
- **More actions** — the ⋯ menu's "Move to trash…", for Admins and for the Editor who created the issue, opens the standard dialog surface (`dialog`: title, × close, text, normal Cancel and the delete button "Move to trash"). With sub-issues the dialog holds a radio group: "Move them to the trash too" and "Keep them as top-level issues", with a muted help line when only the second is offered; a refusal shows in `{colors.danger}` above the buttons.
- **Timeline** — entries with a 28px round icon or avatar, the text in `{typography.ui}` with the actor at 600, and the time at the right in `{typography.meta}`. The icon is the pulse line on `{colors.button-fill}`, with the spark badge for an agent. An entry says what changed; a run by one person or agent is one line, with a small chevron after its words, that opens to list each change under them in `{typography.meta}` `{colors.muted}`, with its time at the right (FEN-327). `ChangeLines` in `ui` draws these lines, here and in Activity. Comments as `{rounded.card}` bubbles with 1px hairline. **Agent comment**: accent mixed 5% into the bubble (`{colors.agent-bubble}`), accent 28% ring (`{colors.agent-ring}`), spark badge on the avatar, author "{user} ({client})".
- **Comment composer** — `field`, 40px at rest (44px on the phone and on a tablet), in a bar with a hairline above it that stays at the bottom of the issue, on the computer, tablet and phone; labelled "Write a comment". Grows with content to about ten lines (bounded by available height), then scrolls internally. Post shows once it has focus or text. On the computer and a tablet the bar is the field alone, as wide as the box less the side padding; on the phone the avatar is before it. On an issue to check, the action bar takes its place.
- **Right column** — `{spacing.right-column}`, scrolls on its own. First the **status with the next step** (FEN-323): status icon and name at 15/600 with a chevron, which opens all statuses, and a small normal button for the next one ("Move to Review", "Ready to check"). The button goes under the status when both don't fit on one line; a longer name ends in an ellipsis. Who may only read sees the status as a labelled row. Then rows of an 84px muted label and the value, 36px high (44px on touch): Priority, Assignee, Type, Claimed by, and every other field that has a value. Empty fields fold behind one line, "3 empty fields" (FEN-328): 44px, under a hairline, a chevron and the words in `{colors.muted}` at 600; on the phone it is the last chip, and open the chips wrap so all are in view. Hover shows the soft fill. Built; Claimed by shows the claim, and clearing or taking it over comes later.
- **Empty description** (FEN-264) — for who may edit, a 44px dashed `{colors.control-border}` box with `{rounded.card}` corners and "Add a description" in `{colors.muted}`; for others one empty line, not the room for a text.
- **Phone** — the status and the next-step button are a row of two 44px buttons above the title, the status with the larger share (FEN-323; built). It doesn't show on the check screen, whose next steps are in the action bar, nor to who may only read: there the status is with the other fields; priority, assignee and the other fields open from the ⋯ menu's sheet [ASSUMPTION: the drawing shows only the status row]. The comment box, or Accept and Send back, stays above the tab bar.

### Feedback

- **Message with Undo** (`message`, FEN-303, FEN-309) — one at a time: a dark bar (light in dark mode) with a tick, the text ("FEN-260 moved to Review"), "Undo" and a "Dismiss" ×. It never covers the tab bar, the comment box or the action bar. `showMessage()` in `web/src/ui` shows it, in the frame's one `MessageHost`; `useOfferUndo()` in `web/src/features/undo` shows it with Undo.
- **Reconnecting banner** (`mockups/key-kb-editor.html` §2) — slim bar matching the AI banner geometry (min-height 34px) at the top of the content box, warn colors, small spinner + "Reconnecting… Your changes are kept." with a right-aligned note.
- **Changed-item notice** — same slim-bar geometry in accent colors with a small main "Reload" button. On draft-save failure, keep the notice near the editor and show the error with a "Retry" action in the same position.
- **Move failed** — the item snaps back; the same slim-bar geometry in `{colors.danger}` text on box with the reason, no Undo.
- **Branded loader** (`branded-loader`; `mockups/key-login.html` §4–6, `mockups/key-first-run.html` §3) — app-wide lockup of the 36px Core N mark and the NUCLEUS wordmark side by side, with a thin full-round loading line below whose indeterminate accent segment, with soft transparent ends and a faint accent glow, slides left to right on a loop; while loading, only the mark's center dot pulses and the N stays still. The in-app loader is centered in the content box, or on the room while the frame loads. Geometry and colors: `components.branded-loader`; placements, timings and reduce-motion: EXPERIENCE.md → Branded loader and Motion.
- **Empty states** — centered in the content box: accent-soft icon tile where drawn, otherwise a 14/600 or `{typography.heading}` line + muted helper; on Today the watermark stays visible. **No access yet** uses this pattern with a normal "Sign out". **A link that leads nowhere** (FEN-291) uses it inside the frame, with a main "Go to Today" and a normal "Search"; in the trash, "Open trash" is the main button. **No organization yet** (after Skip in the wizard; `mockups/key-first-run.html` §4–4b): same pattern with a main "Create organization" and a normal **"Manage users"** beside it with a faint route line "Manage users opens Settings › Users"; the rail keeps mark + wordmark, shows a dashed "No organization yet" placeholder in place of the context row, and the footer with Settings, the theme button and the root avatar.
- **Completion celebration** (`mockups/key-issue.html` §2–3) — the status icon fills, a brief **special** glow pulse (`glow-special.pulse` / `glow-special-dark.pulse`) plus a faint accent tint on the row/card, then it settles to the done tick's `glow-special.tick`; reduce-motion shows the settled state only.

### Editor & KB

Reference: `mockups/v1-screens.html`, Page and Choices; `mockups/key-kb-editor.html` §1–4 for the blocks and menus.

- **KB tree** (`kb-tree`) — lives in the floating rail under the collapsible Knowledge header. Nodes 34px high like the nav rows, `{rounded.control}`, 14px; the header's chevron sits 10px in, on the nav items' icon column; folders first with chevron + folder glyph + 600 weight, both in `{colors.state-mark}`; pages with document glyph, regular weight, with the AI spark at the right on a tagged page; 1px `{colors.guide}` indent guides. Open-folder, current-folder and active-page states: `components.kb-tree` (only the open page gets a fill). AI-tag and Non-AI (lock) badges on tagged nodes [ASSUMPTION: badge visuals beyond the AI spark not rendered; D23]. Root glyphs sit one step in from the header, a root folder's chevron under the header's chevron (`components.kb-tree.indent`). A template page (FR-36) carries a quiet **Template** text badge after its name: `{typography.meta}` in `{colors.faint}`, no fill or border, like the Move dialog's "Current" mark; its text is part of the row's description. Under the Knowledge header, Home's purpose (FR-35) shows as one muted line (`{typography.meta}`, `{colors.muted}`, aligned with the empty-state text) when set; editors get a ⋯ button for Home beside the "+" (the tree's ⋯ glyph, always visible there). The template picker reuses the Move dialog's list: a "Blank page" row first, then each template with its folder path at the end in `{typography.meta}` `{colors.muted}`.
- **Header** — the same as an issue's (Issue view → Header): rail toggle · workspace tile · "Nucleus Dev / Nucleus Plan" · Copy for agent · the AI mark and the page's name, once scrolled · save dot · Edit · History · ⋯ · right-column toggle. When it gets tight, the path keeps its last folder and the name is shortened. Phone: Back · folder, then the name once scrolled · AI mark · Copy for agent · ⋯ (On this page, Edit, History).
- **AI banner** (`ai-banner`) — slim bar edge to edge across the top of the content box, above the header (phone: under the header row), 34px high with 24px side padding (phone: `{spacing.phone-margin}`) and a 9px gap: a wash from `{colors.accent-soft}` to nothing, 13/600 `{colors.accent-ink}` text after a 15px spark icon ("Only AI is expected to change this page."); at the right, in 13/400 `{colors.muted}`, "Tagged by {name} · last AI edit {time}" (FEN-276): a fact that isn't known is left out with its dot, and a long name is cut with an ellipsis before the sentence or the time. Where the box is under 700px wide, and on the phone, the banner is the sentence alone; the AI mark's note shows the facts, on a line under the sentence. As the page scrolls the banner folds away, and a small AI mark (28px, 44px on the phone) stays in the header beside the name; choosing it shows the banner's text and actions (FEN-292). Built: the mark comes when half of the banner has left the box, so one of the two always shows; on the computer it is before the name, on the phone after it, as drawn. It opens a menu-styled popover (`{rounded.card}`) with the banner's spark and text. Where the box keeps scrollbar gutters (classic scrollbars), the box paints the bar's wash and rule under them, moving with the bar, so it still reads edge to edge (a visible scrollbar paints over the right gutter; browsers without scroll-driven animations keep the gutters plain). Shown in read and edit mode.
- **Save status** — in the header, quiet: 6px accent dot with soft halo + "Saved". Save version is in the ⋯ menu, also on the computer; `⌘S` stays. Phone: the dot alone, a ring while saving; "Version {n} saved" shows for a moment as a note under the header, and trouble (offline, not saved, an error with Retry and Discard) keeps its dot and words on a line of its own there.
- **Outline** (FEN-301) — **On this page** at the top of the right column, on pages with three headings or more: 14px lines with a 2px line at the left, sub-headings indented; the heading you are reading in `{colors.accent-ink}` at 600 with an accent line. Backlinks follow below. A long one takes half the column's height and scrolls on its own. Phone and tablet: the same list opens from ⋯; on a tablet also with the right column. Built: ⋯ has **On this page** wherever the column doesn't show the outline: on the phone, while the column is hidden or shows History, and where the window is too narrow for a column beside the text. It opens as a `bottom-sheet` with 44px lines on the phone and as a dialog elsewhere, both with a Close button.
- **Choice lists** (FEN-321) — a list made for choosing: ticked items stay fully readable, never struck or faded; a choose-one list has round marks. The heading or list says "3 of 5 chosen" or "1 chosen, pick one" in muted `{typography.meta}`. A mark keeps its full strength where it can't be changed. At the top of the page, or above a description, a soft panel (`{components.choices-panel}`) holds the main button "I’m done choosing" and "Tells your agent that your choices are final."; afterwards it says who finished and when, and says so when a choice changed since.
- **Floating formatting toolbar** — menu elevation, `{rounded.card}`, 36px buttons with an 8px gap (Bold, Italic, Link, Code, Highlight, plus "Issue" link), small pointer nub; active button on accent-soft; ARIA toolbar.
- **Selection** — accent 22% fill with 2px accent 22% ring.
- **Block handles** — only on tables, images, code blocks, attachments and video embeds (rule: EXPERIENCE.md → Block handle): 24 × 30px grip in a menu-styled tile at the left gutter, itself focusable; the hovered block gets a 1.5px accent 50% ring and accent glow. Text blocks never show a handle or any hover block control.
- **Slash menu** — menu surface, section labels, 26px icon tiles, key-cap hints; footer hint row "↑↓ choose · ↵ insert · esc close".
- **Link suggestions** (`[[` and `@`) — slash-menu surface, 340px wide: the section label "Pages" or "Issues", then the rows of the Link-to-issue picker without its header and filter field: document glyph · name · folder path, or status icon · mono key · title · status words. Active row in the active wash, done issues with struck muted titles, rows 44px high on the phone, the same footer.
- **Code block** — `{colors.code-surface}`, `{rounded.card}`, header with language pill (accent-soft), file name, "Copy"; syntax colors `{colors.syntax-keyword}`, `{colors.syntax-function}`, `{colors.syntax-type}`, `{colors.syntax-number}`, `{colors.syntax-comment}` (italic).
- **Table** — full column width, 14px, hairline between rows, header row 13/600 in `{colors.muted}` on code surface.
- **Image** — full column width or natural size if smaller, `{rounded.card}`, 1px hairline ring, optional muted 13px caption below; handle as above. While reading, the image is itself the button that opens it (`zoom-in` cursor). While editing, a 36px icon button on a tile of the menu surface (`{colors.menu}`, menu elevation) sits 8px inside its bottom right corner and shows together with the block handle; beside an image too small to hold it.
- **Image viewer** (`image-viewer`) — one image over the whole window on `{colors.box}`. A bar at the top right holds the button "Show real size" / "Fit to window" (only when the image is larger than the window) and the Close icon button. The image is centered between the bar and its words with a 1px hairline ring, 16px from the sides on desktop and edge to edge on phone, as large as fits and never enlarged. Below it, centered: the description in `{colors.ink}` and a differing caption one size smaller in `{colors.muted}`; at most a quarter of the window, then they scroll. Without either nothing is drawn there. Cursor: `zoom-in` when a click shows the real size, `grab` when the image can be moved. Nothing is animated.
- **Attachment card** — `{rounded.card}` row on `{colors.code-surface}`: 28px file-type tile in accent-soft, file name 14/600, size + type in muted ("14 KB · PDF"), normal "Download". While its details load the meta reads "Loading…"; a file that is gone or not readable here keeps the card with name "Attachment", a Download that is not available and a small muted reason below ("This file is gone or you don't have access to it.").
- **Upload in progress** — a muted 13px "Uploading {name}…" inline where the file will go; it becomes the image or attachment card when stored.
- **Upload refused** — a small menu-surface note (`{rounded.card}`, menu shadow, max 280px) under the drop point or caret, text in `{colors.danger}` at 13px; it clears on the next edit or after a few seconds.
- **Video link embed** — 16:9 frame on `{colors.code-surface}`, `{rounded.card}`, play glyph centered, title and host below; links only (uploads refused, FR-26).
- **Mermaid diagram** (FR-30) — a code block with language Mermaid. Its header adds a **Source / Diagram** pair of small buttons beside the language pill (the pressed one on accent-soft, `aria-pressed`). The diagram draws in the same sandboxed frame as the HTML preview (1px hairline, `{rounded.card}`, height follows the drawing), themed from the current tokens (surface, ink, hairline, accent, accent-soft, code surface, UI font) and redrawn when the theme changes. While it draws, "Rendering diagram…", and if the script can't load, "Diagram could not load." with Retry, both in the HTML block's status style (muted 13px, Retry a small quiet button). A source error shows an alert under the source: "This diagram has an error." in `{colors.danger}` 13/600, the parser's message as plain mono text on `{colors.code-surface}`, and a normal "Edit source" in edit mode. An empty block reads "Empty diagram" in muted text. History previews and diffs show the source only. No new colors.
- **Callout** — accent 7% fill, 22% inset ring, 28px accent-soft icon tile.
- **Toggle block** — disclosure chevron (`{colors.state-mark}`, rotates 90° when open) + summary line in prose style; children indented 24px on a 1px `{colors.guide}` line; collapsed shows the summary only.
- **Check list** (to do) — 16px; 18px box, `{rounded.mark}`; unchecked box 1.5px `{colors.toggle-off}` outline; checked box in accent with an `{colors.on-accent}` tick and the **special tick glow** (`glow-special.tick` / `glow-special-dark.tick`); unchecked boxes never glow; done text faint with strikethrough.
- **Inline link chip** (pages) — chip styling at 14px, `{rounded.mark}` corners, document glyph, optional location.
- **Inline issue chip** (`issue-chip`; §3–4) — inserted with `/` → **Link to issue** (or the toolbar's Issue link): live 13px status icon + mono key + title on the chip fill. **Done state** (`issue-chip-done`): any issue whose status is in the done category turns the chip neutral (`{colors.kbd}` fill, 1px hairline, `{colors.muted}` ink), keeps the done tick without special glow, and **strikes the title through** (1.5px `{colors.faint}` line; the key stays unstruck). Measured: muted on kbd 5.07:1 light, 6.34:1 dark. Chip only: no embed/card block for issues in v1. The status glyph keeps the color of its category. A section link names its heading quietly after the page: faint, 13px, no box.
- **Link-to-issue picker** (§3–4) — slash-menu surface (`{rounded.card}`, menu elevation): header tile + "Link to issue" + scope, "Issues" group, rows with status icon · key · title · project, active row in the active wash, done issues listed last with struck muted titles, footer "↑↓ choose · ↵ insert · esc close".
- **Caret** — 2px accent bar.
- **Backlinks** — under the outline in the right column: "Backlinks" as a section label with its count, then rows without cards: status icon (15px), key and title in `{typography.meta}`, one line each; a page has a page icon. An overdue one has a red date [ASSUMPTION; D7]. "Links out" follows in the same form. Each list keeps its **All · Issues · Pages** segmented control with counts, zero included [ASSUMPTION: kept; not drawn]. **Done issues** keep their place and strike the title through in `{colors.muted}`.

### Settings

Reference: `mockups/v1-screens.html`, Settings; `mockups/key-settings.html` §3–4b for the theme editor (FEN-298, FEN-311).

- **Frame** — one settings area with the title "Settings" in the strip and a **side menu** (`{spacing.settings-nav}`, hairline at its right) that stays while the content changes: 34px entries under three section labels, the open one in the active look. **You**: Password, Access tokens, Appearance, Accessibility. **Workspace**: General, Theme, Projects, Statuses and types, Members, Trash. **Instance**: Organizations, Users, Backups, Audit log. People see only what they may use. Phone: the menu is the first screen, with a chevron on each row; each entry opens its own screen with Back. Built (FEN-311): "Settings" in the strip is the area's name, and the screen's own title is the heading at the top of the content, which starts at the left beside the menu. The menu stays in view while the screen scrolls. Where the box leaves less than 620px for the two, the groups stand above the screen over a hairline, each with its entries in a wrapping line. The screen's heading is 21px under the level path; "Settings" in the strip is a label, so the page has one main heading. Phone: the header has the back arrow and the screen's name, and on the menu the navigation button and "Settings" in the title gradient. Projects and Organizations are 44px rows with a hairline between them: tile or icon, name at 600, a meta detail, chevron.
- **Level path** — above the content: Instance › Organization › Workspace › Project as small buttons with chevrons between them; the open level on `{colors.accent-soft}` in `{colors.accent-ink}`. A step opens a menu to switch (FEN-271). Long names end in an ellipsis, and the path wraps when it doesn't fit. A down chevron shows only on a step that isn't chosen yet. A small info button at the end opens "How levels work" in a popover (FEN-275) [ASSUMPTION: not drawn].
- **Root access note** — one sentence of small text in `{colors.muted}` under the screen's heading (phone: under the level path), with no icon, box or close button.
- **Setting row** — name 15/600 and help 13 muted · value (a field, select or switch) · source tag and action; 15px above and below, hairline between rows. Tags are pills (FEN-286): **"Set here"** in accent for a value set at this level, with a quiet "Reset" when a level above also has one (the help says what that is: "Nucleus Dev uses Comfortable."); **"From {level}"** with an up arrow for an inherited one; **"Locked by {level}"** with a lock, where the value is plain muted text or a dimmed control; **"Default"** for Nucleus's own value. An inherited control looks like any other: the tag says it, not the control. ⋯ is at the end of the row where there is a level below to lock. Three columns (words, 220px, 180px); a list takes the whole width below its words. Phone: the name and help on their own lines, value and tag below.
- **Statuses and types** (FEN-299) — one 44px row per status: drag handle, status icon, name at 600 (edited in place), kind (Backlog, Not started, Started, Done), the "Waits for a person" switch, ⋯. "New status" is a normal button below. Issue types and labels use the same rows. Phone: without the kind, and the switch's words are in a line above the list. A Done status has no switch, because finished work waits for nobody (decided 2027-01-01; the drawing shows one). Built: rows end in a hairline and the name is a field without its outline until the pointer or the focus is on it. The ⋯ menu has Move up, Move down and Remove, each saying at its right why it does nothing ("First here", "The only Done status"); for a list of new projects' statuses it also has the kind. "New status" opens its fields in its own place: name, kind (labels: the eight colour dots), a normal **Add** and a quiet **Cancel**. A dragged row is lifted on the menu surface with the board's drop line where it would land. A list that comes from above, or that may not be edited, has no handles, fields or menus, its names at the normal weight in `{colors.ink-2}`; below an inherited one stands a normal **Change for {level}**. Who may not edit a project's statuses reads "Waits for a person" in `{colors.muted}` in place of the switch. The rows follow the width of their column, so a narrow window has the phone's. Labels have no handle: they are listed by name.
- **Image file control** (FEN-257) — the normal button "Choose image"; the browser's own file control is never drawn. The name and the logo are setting rows at the top of General; the logo's value is the tile, Choose image and Remove logo in one line, the tile as tall as the buttons. A theme image has its 46 × 30px thumbnail before the button, and the name of a chosen file that is not saved yet under it.
- **Theme editor** (§3–4b) — paired Light and Dark columns, stacked on phones; presets as normal buttons with a colour swatch (the chosen one is on); the accent as a `color-field`: a 20px swatch in a field's outline, beside a field for its hex value; the corner radius as a `slider` with its value above; cover thumbnails 46 × 30px. **AA warning**: `aa-warning` block with bold ratio, hexes, a small normal button for the corrected accent and a checkbox to keep the selected colors.
- **Theme preview** (§3–4) — a "Preview" button opens a **popover** (menu elevation, `{rounded.card}`) showing a mini Today and mini board with the pending values, a Light/Dark segmented switch, and footer "Preview only · Discard · Apply to {level}". Not a persistent side panel.
- **Backups** (Instance) — use the settings rows, form fields, and inline status treatment. Show Local and S3 as destination choices, with Local selected initially. Keep S3 configuration in its own group, with labelled endpoint, region, bucket, optional prefix, and password fields. Show whether credentials are saved. Start backup is the main button, with its status next to it.
- **Version retention** — a General setting row, "Keep old versions for", with the period as text, locked by the instance.
- **Audit log** — in Settings → Instance: a newest-first list. Use the UI text tokens for event and actor names and the meta tokens for the exact time and target details. Wrap event details on phones and keep the pagination action below the list.
- **Users** (Instance) — title, helper and main button "Add user"; rows: avatar, name at 600, handle, access dot + text, then a normal "Reset password" and a delete-kind "Deactivate". Root's own row (ink avatar disc "R" in `{colors.ink-title}`, a "You" pill, `@root`, "Instance admin", no row actions) is shown only to root, on the group-header fill (FR-12); every other row is a normal user.
- **Appearance (FEN-98)** — in Settings → You: Light, Dark and System as a segmented control (three labelled 44px rows on the phone) with sun, moon and monitor icons, and Safe mode. The rail's theme button shows the resolved light or dark appearance, including while following System.
- **Avatar menu** — see Menus: who you are, your organizations, Sign out. Password, access tokens, appearance, safe mode and single-key shortcuts are in Settings → You (FEN-298).

### Spine-only surfaces

Search and Activity are drawn in `mockups/v1-screens.html`; the rest is composed from the atoms above [ASSUMPTION: visuals until rendered; D12].

- **Command palette (⌘K)** — centered menu-elevation panel, `{rounded.card}`, labelled search field on top, result rows like nav items with a type icon, title, location or key, active row in the active wash; commands show their key caps right-aligned; a `>` prefix shows a "Commands" header. Full-screen sheet on phone. Built (FEN-79): 600px wide, 12vh from the top, at most 520px tall; a 42px field with a leading search icon (the search field's style); rows as menu items, the active row in the active wash with the nav-active shadow; issue keys in mono, locations faint and right-aligned; key caps per Key cap (kbd); a "Commands" header above the commands whenever results precede them; a faint footer hint row "↑↓ choose · ↵ open · esc close · > commands" above a hairline. Opens with a 160 ms fade and scale (none with reduced motion). Phone: full screen, no key caps or footer, 44px rows, and a Cancel button beside the field (touch has no Esc).
- **Search** — title "Search" and "5 results in Nucleus" in the strip; below it the search field and the normal buttons "Any project" and "Pages and issues"; the workspace filter stays beside them [ASSUMPTION: not drawn]. An issue is the shared issue row with its real status (FEN-310). A page row has a page icon, "Page", the title, its folder at the right, and under the title the line that matched. Matches have `{colors.accent-soft}` behind them. Nothing found: "Nothing found for “board”" and what to try. Phone: the field below the header row, filters behind the header's Filter button; rows at least 44px. Forced colors give the row a border and the mark the system Mark colors.
- **Activity** (FEN-306) — title in the strip; at the right the active filters as accent pills with ×, and one **Filter** button (phone: Filter in the header row, the chips under it). Entries under a section label per day ("Today", "Yesterday"): 28px round icon (spark for an agent, initial for a person), actor at 600 ("{user} ({client})"), what happened with the item at 600 (struck through when it is in the trash), and the time in `{typography.meta}` at the right; hairline between rows. An issue is named by its key, with its title in the tooltip and for a screen reader. Changes to one item in a row are one line, "changed Build order 12 times", with a chevron icon button before the time that opens it to list each change with its time. A quiet Revert icon button (28px drawn, 44px hit area) stands before the time of a row that can be reverted, so that the times line up, with the accessible name and tooltip **Revert…**, or the expired note in `{colors.muted}`; in a run it stands in the line of the change it belongs to. The phone has the same row, with the time at the right.
- **Activity panel** — the same feed over the right of the content box: `{colors.menu}` surface, `shadow-menu`, `{rounded.card}`, inset by the frame margin top, right and bottom, `min(400px, 100vw − 2 × frame margin)` wide, padding 16px; head row: "Activity" title, "Open full page" text link, close icon button. On phones it is full height and full width with square corners. The **Filter** button opens a menu, on phones a bottom sheet (at most 80vh, filters stacked at 44px, each with its name at the left and what is chosen at the right; then Clear filters and Done). Phone panels and sheets share one layer, the last to open on top, and menus lie over all of them (FEN-280).
- **History panel** — right-side panel on the editor/issue (side-panel width), version rows with version number (mono) and author label, under them the kind and, at the right, the exact time; selected version previews in the main column; "Restore" small main button. Below the text (box under 800px, and the phone) the preview's bar also has a small normal "All versions" (FEN-284).
- **Version comparison** (`version-diff`) — bar with the version's facts, Restore and Back to current; then a Diff / Preview segmented control and a "Compare with" menu trigger, a normal button. The diff sits on the surface with no frame: a summary line with a pill per count in its fill; the title in the preview title style; status and folder as pill chips (icon + name), old on the removed fill (struck) → new on the added fill; then the page body as read. Added text: accent-soft fill with a 2px underline in the added mark. Removed text: danger-soft fill with a 2px line through in the removed mark. Formatting only: blue fill with a 2px dotted underline; its words in a menu-surface tooltip under the line on hover and focus. Changed blocks carry a 3px rounded bar in the margin in the mark color of what happened; added or removed table rows are filled instead; a block setting or an added or removed image or divider is named by a small pill.
- **Edit** — a quiet button in the header with its key cap: Edit `E`; while editing it is **Done** `Esc`. Phone: Edit is in the ⋯ menu; Done is in the header row while editing; no key caps, 44px targets.
- **Trash** — in Settings → Workspace (deleted organizations: Settings → Instance → Organizations) [ASSUMPTION]: rows with item glyph, title, original location, who deleted it and when, a normal "Restore" and a delete-kind "Delete permanently…". On phone the buttons wrap below the text. The confirmation is the standard dialog with a "Type {name} to confirm" field. The level's own "Delete {level}…" uses the same delete button under a "Delete {level}" section.
- **Members & access tokens** — settings rows; tokens show name, "last used", and a delete-kind "Revoke".
- **Shortcut list** (`?`) — menu-elevation panel, `{rounded.card}`, groups (Navigation, Issue, Editor), rows of action + right-aligned key caps; a note line about the Single-key shortcuts switch. Built (FEN-79): the dialog surface, 440px wide, titled "Keyboard shortcuts" with a close button; groups by screen (Anywhere, Navigation, Issue list, Issue, Page and issue) with section labels; 30px rows, alternative keys joined by a faint "or". Built (FEN-80): a muted small note under the title links to the switch ("Turn them off" / "Turn them on"); with the switch off, rows whose keys are all character keys show a faint "Off" and struck-through faint key caps, and rows with an arrow alternative show only the arrow. The switch on the Accessibility page is a labelled check box.
- **Confirmation dialog** — over `{colors.scrim}`, which always darkens the app behind it; menu-elevation panel, `{rounded.panel}`, title 15/600, body muted, normal "Cancel" + main or delete button; names what will be lost.

### Login

Reference: `mockups/key-login.html`; follows the user's light/dark appearance (FR-82).

- **Mood** — the bold, poster-like hero is kept on purpose, as a contrast with the calmer app.
- **Container** (`login-container`) — the whole split sits inside one large rounded container over a 20px margin of room; the margin is a muted, darker tint of the theme family.
- **Split layout** (§1–2):

| Element | Token / value |
|---|---|
| Container | `{rounded.login}`, soft deep shadow, 20px room margin `{colors.login-room-start}` → `{colors.login-room-end}` / `{colors.login-room-start-dark}` → `{colors.login-room-end-dark}` |
| Hero surface | light: L1 Mist room; dark: `login-hero-dark` |
| Brand lockup | `login-lockup`: 32px Core N + NUCLEUS in `{typography.wordmark-login}`, headline ink, top of the hero |
| Eyebrow | "YOUR WORK HAS A HOME", `{typography.label-caps}`, `{colors.accent-ink}` at 85%, left 60% of the hero |
| Headline | `login-headline`: PLAN IT / TRACK IT / KNOW IT in `{typography.display-login}`, per-line fade, KNOW IT in accent; 56px under the lockup; sized so the sign-in card stays the focal point |
| Supporting paragraph | projects, issues and knowledge stay connected; worded for a solo owner and a team [DRAFT] |
| Icon row | PLAN · TRACK · KNOW: three rounded icon tiles with small-caps captions joined by a thin accent connector line |
| Giant wordmark | `login-wordmark`: `{typography.login-wordmark}`, scaled to the full width from the left edge of Plan to the right edge of Know, flush to the hero bottom edge, soft accent fade |
| Right half | calmer surface with a top-right atmospheric glow (dark `login-hero-dark.right`) |
| Theme switch | three-segment Light / Dark / System icon control, top-right of the right half, `{colors.control-border}` track |
| Card | `{colors.box}`, radius ≥ `{rounded.panel}`, box elevation; "Welcome back" [ASSUMPTION: card heading; D21] + "Sign in to continue", center-aligned |
| Fields | Username, Password: 48px, `{rounded.control}`, 1px `{colors.control-border}`, leading icon, visible labels; password reveal is a small icon button (28px, 44px hit area) |
| Button | full-width `login-card` button "Sign in to Nucleus" with `glow-special.button` / `glow-special-dark.button` |

- **After sign-in** (`sign-in-transition`; §5–6) — the button immediately shows “Signing in…” while the request is pending. On success, a deeper mint fill sweeps across the button only, then the whole screen fades into the branded loader on the bare app room; the button never expands or morphs. Fill colors, label ink and bounds: `components.sign-in-transition`; sequence and timings: EXPERIENCE.md → State Patterns → Sign-in success and Motion.
- **Errors** (§3) — invalid credentials and the rate-limit lockout share one quiet inline slot under the fields (`{typography.meta}`, `{colors.danger}`); behavior in EXPERIENCE.md → State Patterns.

### First-run wizard

Reference: `mockups/key-first-run.html` §1–4b.

Uses the app's own frame (L1 Mist / Nucleus Dark room, single centered 820px content box), not the login split. Mark + wordmark and a three-step stepper in the box header; no rail, no watermark. The login's **Light / Dark / System** switch sits **top-right of every wizard screen** (24px top / 26px right inset). Footer: normal "Back" left, main action right. The **create-first-organization** step adds a quiet **"Skip for now"** text button (14/600 `{colors.muted}`, no fill) just left of Continue. Between steps the branded loader replaces the box content while the box keeps its size (flow and timing: EXPERIENCE.md → First-run wizard). Every frame is rendered in light and dark with no new tokens. Field errors use the login's inline error slot under the field. Remaining wizard visuals and copy [ASSUMPTION / DRAFT; E16 in EXPERIENCE.md].

## Do's and Don'ts

| Do | Don't |
|---|---|
| Use jade only for what is live: active, primary, done | Use accent for decoration, borders on idle content, or large fills |
| Mark Tab and arrow navigation with the thin focus line on controls and rows | Mark clicks, taps, shortcuts or large areas, or add a glow to the focus line |
| Draw field, switch and check-box boundaries in `control-border` / `toggle-off` (≥ 3:1) | Use `control-ring` or `hairline-strong` as the only edge of an input, switch or check box |
| Use `accent-text` for jade text on box / menu, `accent-ink` on tinted surfaces | Set text in `accent` on white, or `accent-text` on tints |
| Use `faint` for tertiary text; `faint-mark` only for decorative glyphs; `state-mark` for chevrons and folder state | Set any text or state cue in `faint-mark` |
| Pair every status color with its category glyph shape | Tell statuses apart by color alone |
| Put dark `on-accent` ink on the mint button in both modes | Put white text on the mint or jade gradients |
| Mark overdue with the row tint plus a red due date | Add red edges, pills, red titles or red keys to overdue items |
| Put issue keys, key caps, code, tokens and version numbers in mono | Set buttons, dates, counts, labels, titles or prose in mono |
| Fill buttons, outline fields | Give a button a field's outline, or a field a button's fill |
| Use the 8 text sizes, 4 weights and 4 corners | Write a raw size, weight or corner in a style sheet |
| Use the subtle title gradient on surface titles only | Gradient-fill headings inside pages, labels or body text |
| Keep the NUCLEUS watermark on Today only, behind content | Show the watermark on other screens or let it cross interactive content |
| Reserve **special** glow for main buttons, quick-add, the completion tick and celebration | Special glow on nav items, chips, cards or general UI; glow around text blocks or whole panels |
| Float rail and content box as two elevated boxes over a tinted room | Use gray drop shadows or frosted glass |
| Show block handles only on tables, images, code blocks, attachments and embeds | Show handles, hover controls or block borders on text blocks |
| Put + in the phone tab bar | Float a button over the content |
| Give every control a 44px hit area | Draw targets that sit closer than their hit areas allow |
| Draw project color as dots and small tiles from the curated palette | Paint large areas in project colors or use free-picked hues by default |
| Write section labels in normal case at 13/600 | Use small caps outside the sign-in screen |

## Appendix — Themes (per-level overrides)

Themes are token overrides applied through the settings cascade instance > organization > workspace > project (FR-72), each with a light and a dark value (FR-73). Themeable tokens:

| Theme control | Tokens it overrides |
|---|---|
| Preset | whole theme set (shipped: **Nucleus Light** = L1 Mist, **Nucleus Dark** = default dark, plus dark presets Deeper, Graphite, Ink, Obsidian, Slate, Warm charcoal; listed under Presets below) |
| Accent | `accent`, `accent-text`, `accent-ink`, `accent-soft`, `focus-ring`, `active-*`, `chip*`, `button-primary-*`, `tile-*`, `title-end`, `watermark`, `backdrop-glow-*` (derived from accent with contrast checks; `focus-ring` must stay ≥ 3:1 on box) |
| Font | `typography.*.fontFamily` (system by default, with bundled Inter, Source Sans 3 and IBM Plex Mono) |
| Density | `spacing.*` (Airy / Compact); Compact ("Spacing" in Settings) tightens desktop spacing and preserves `touch-min` |
| Radius | `rounded.panel` (smaller radii scale with it) |
| Cover image | workspace cards and project overview headers, with an opaque surface behind project text |
| Background image | the room (`backdrop-*`) |
| Branding (FR-74) | Organization and workspace logos, project logo when allowed. The header uses a 32px tile with {rounded.control} corners; the phone has the workspace's in the menu's context row instead. Contain the image without cropping. Use the initial in {colors.tile-initial} on the palette color when unavailable. |

Not user-overridable: `danger*`, `overdue-*`, `warn-*`, status colors, syntax colors, `control-border`, `toggle-off`, `state-mark`. Each shipped preset defines its own boundary values. **Safe mode** (FR-77) forces the built-in Nucleus Light / Nucleus Dark tokens regardless of any level. Settings → You → Appearance has its switch, with the checked state exposed to assistive technology. Header logos fall back to initials and both cover and background images disappear.

**Presets** (FR-75). Every preset is a full light + dark token set. Each dark preset pairs with Nucleus Light (L1 Mist). Mint accent and status / signal tokens are shared; surfaces, the text ramp and the control boundary are per preset. Source: `mockups/dark-themes-v2.html`; picker in `mockups/key-settings.html` §4b. **Control** is the preset's control-boundary color (its `control-border-dark` / `toggle-off-dark`, ≥ 3.0:1 on box and card); **Faint** is its tertiary ink; **Min text** is the worst text ratio across box, card, menu and the overdue tint on a card. A preset's button fill is its card 2% lighter, 5% under the pointer (FEN-315); every kind of button is ≥ 4.5:1 in every preset (`web/src/ui/contrast.test.ts`).

| Preset | Mode | Room (start → end) | Box | Card | Menu | Hairline | Control | Faint | Min text |
|---|---|---|---|---|---|---|---|---|---|
| **Nucleus Light** (L1 Mist) | default light | `#EEF7F4` → `#E7F2EE` | `#FFFFFF` | `#FFFFFF` | `#FFFFFF` | `#E8EEED` | `#74948C` | `#697074` | 4.52 |
| **Nucleus Dark** | default dark | `#0E0F11` → `#050506` | `#111214` | `#18191C` | `#16171A` | `#222428` | `#FFFFFF60` | `#8A9097` | 4.85 |
| Deeper (N1) | dark | `#15171A` → `#090A0B` | `#111214` | `#17191B` | `#15171A` | `#222428` | `#5F6572` | `#76938B` | 4.63 |
| Graphite (N2) | dark | `#1A1B1E` → `#121315` | `#1F2023` | `#27282C` | `#26272B` | `#2E2F34` | `#6F707B` | `#859E96` | 4.53 |
| Ink (N3) | dark | `#141B2B` → `#080B13` | `#0D1119` | `#131826` | `#111622` | `#1C2333` | `#54648D` | `#76938B` | 4.63 |
| Obsidian (N4) | dark | `#060606` → `#000000` | `#0E0E10` | `#19191C` | `#18181B` | `#1F1F23` | `#64646F` | `#76938B` | 4.63 |
| Slate (N5) | dark | `#1A1F27` → `#12161B` | `#1D232B` | `#252B34` | `#242A33` | `#2E353F` | `#677487` | `#88A099` | 4.51 |
| Warm charcoal (N6) | dark | `#1D1B1A` → `#141312` | `#221F1E` | `#2A2726` | `#292625` | `#33302E` | `#757069` | `#859E96` | 4.55 |

Preset status icons: Graphite (N2) sets `status-todo` / `status-backlog` to `#747B82` (3.43 on its card) and Slate (N5) to `#767D84` (3.42); the other presets keep the shared values. If a preset adopts the neutral Nucleus Dark ramp instead of its own, Slate (N5) needs `faint-dark: '#969BA2'` (5.09 on its card).

## Appendix — Open Questions (visual)

| ID | Question | Blocks |
|---|---|---|
| D7 | Overdue backlink card: tint + red date only, or also a 3px danger edge? | KB page |
| D12 | Visuals for spine-only components (changed-item notice, ⌘K palette, trash, history, members, shortcut list, confirmation dialog)—render key ones before build. | Build |
| D15 | `faint` is close to `muted`: keep both, or merge faint into muted? Confirm the `faint-mark` split for decorative glyphs [ASSUMPTION]. | Tokens |
| D21 | Login card heading: confirm "Welcome back" (the subline and button label are approved). | Login |
| D23 | Visuals for the AI-tag and Non-AI (lock) badges in the KB tree beyond the AI spark. | KB tree |

Closed questions and their decisions are in `.memlog.md`.

### Phone command access (FEN-93)

The phone menu has **Command palette** below Search [ASSUMPTION: the drawing doesn't show it], with the menu's row and touch target. The palette fills the viewport below 600 CSS px. Keep Cancel beside the field, use the touch minimum for results and omit keyboard hints. [Phone acceptance](PHONE-PARITY.md) covers the menu, palette and shortcut list.
