---
title: NUCLEUS — DESIGN
name: NUCLEUS
description: Visual spine for a self-hosted workspace where every to-do is an issue linked to a knowledge base, with a light theme (Nucleus Light), a default dark theme (Nucleus Dark), six more dark presets and every theme token overridable per settings level (FR-72..77).
status: final
created: 2026-11-25
updated: 2026-11-30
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
  board-column: '#F3F8F6'
  card: '#FFFFFF'
  card-ring: '#E1E9E7'
  group-header-start: '#EEF7F4'     # light-only gradient stops
  group-header-end: '#F8FBFA'
  hero-start: '#CFEFE8'
  hero-mid: '#E8F8F4'               # light-only stop
  hero-end: '#FFFFFF'
  hero-meta: '#5C6366'              # counts line on the workspace card
  kbd: '#F4F8F7'
  code-surface: '#F5F9F8'
  control-ring: '#DFE7E5'           # decorative ring on non-interactive frames only; never a control boundary
  control-border: '#74948C'         # boundary that identifies a control (input, select, ghost button, segmented track, composer, rail tools)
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
  muted: '#646B6E'
  faint: '#697074'                  # text-safe tertiary ink
  faint-mark: '#9AA1A4'             # decorative glyphs only, never text, state or informative icons
  state-mark: '#878F93'             # state-carrying glyphs (collapse chevrons, open/closed folder)
  label-ink: '#6B7174'              # small-caps labels
  # Accent (jade)
  accent: '#0E9F8C'
  accent-text: '#0B8575'            # accent as text on box / menu only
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
  button-primary-start: '#5BF2C4'   # primary CTA / FAB gradient (same mint in both themes)
  button-primary-mid: '#2ED8A4'
  button-primary-end: '#16B98A'
  button-primary-edge: '#1AAF83'    # light-only 1px outer edge so the bright fill holds its shape on Mist
  title-start: '#16191B'
  title-end: '#155E54'
  # Status and signal
  status-todo: '#848E92'
  status-progress: '#C27D17'
  status-progress-text: '#95661A'
  status-review: '#8B7CF6'
  status-done: '#0E9F8C'
  status-backlog: '#868E92'
  danger: '#D42A2F'
  diff-removed-mark: '#B3232A'     # danger darkened to hold 4.5:1 on the removed fill
  diff-format-fill: '#DCEBFF'       # formatting-only changes; ink on it
  diff-format-fill-dark: '#5AA9FF33'
  diff-format-mark: '#1D5A9E'       # their dotted line and the margin bar of an edited block
  diff-format-mark-dark: '#8CC4FF'
  danger-soft: '#FCECEC'            # fill behind icons only; danger text sits on box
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
  tile-initial: '#FFFFFF'           # workspace tile initial on its palette color (rail context row and switcher, FEN-176); both themes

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
  board-column-dark: '#FFFFFF05'
  card-dark: '#18191C'
  card-ring-dark: '#24262A'
  group-header-dark: '#FFFFFF06'    # dark-only (single stop)
  hero-start-dark: '#3BE8B526'
  hero-end-dark: '#3BE8B508'
  hero-meta-dark: '#A7ADB3'         # counts line on the workspace card
  kbd-dark: '#18191C'
  code-surface-dark: '#0B0C0D'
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
  toggle-off-dark: '#5F6572'
  tile-start-dark: '#5BF2C4'
  tile-mid-dark: '#2ED8A4'
  tile-end-dark: '#16B98A'
  button-primary-start-dark: '#5BF2C4'
  button-primary-mid-dark: '#2ED8A4'
  button-primary-end-dark: '#16B98A'
  title-start-dark: '#F6F7F8'
  title-end-dark: '#C4F2E2'
  status-todo-dark: '#6B7178'
  status-progress-dark: '#F5B53F'
  status-progress-text-dark: '#F5B53F'
  status-review-dark: '#A196F8'
  status-done-dark: '#3BE8B5'
  status-backlog-dark: '#6B7178'
  danger-dark: '#FF6B6E'
  danger-soft-dark: '#FF6B6E24'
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
  # Special glow: ONLY on special affordances (primary CTAs, FAB, quick-add field, completion tick and celebration; the rail avatar uses the same family)
  # Light: one family of three shared alphas (core / halo / bloom); roles differ only in radius. Dark: per-role alphas.
  glow-special: '#16B98A7A'               # light core 48%: jade-mint drop, the 'lift' layer
  glow-special-halo: '#2ED8A46B'          # light halo 42%: mint halo hugging the shape
  glow-special-bloom: '#2ED8A424'         # light-only bloom 14%: wide, faint mint bloom; also the field / pulse ring color
  glow-special-field-border: '#33A592'    # 1px quick-add border (a boundary, not glow)
  glow-special-dark: '#2ED8A459'          # 35%: 0 6px 20px -4px
  glow-special-halo-dark: '#3BE8B54A'     # 29%: 0 0 15px -2px
  glow-special-edge-dark: '#5BF2C480'     # dark-only 50%: 1px inset edge on the primary button (light uses button-primary-edge)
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
  glow-ring: '#0E9F8C3D'            # 24%: 1px inset ring on active nav item / segment and the workspace card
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
  display:
    fontFamily: 'SF Pro Display, system-ui'
    fontSize: 52px
    fontWeight: '800'
    lineHeight: '1'
    letterSpacing: -0.035em
  display-page:
    fontFamily: 'SF Pro Display, system-ui'
    fontSize: 46px
    fontWeight: '800'
    lineHeight: '1.02'
    letterSpacing: -0.035em
  display-issue:
    fontFamily: 'SF Pro Display, system-ui'
    fontSize: 44px
    fontWeight: '800'
    lineHeight: '1.02'
    letterSpacing: -0.035em
  display-settings:
    fontFamily: 'SF Pro Display, system-ui'
    fontSize: 40px
    fontWeight: '800'
    lineHeight: '1.02'
    letterSpacing: -0.035em
  display-phone:
    fontFamily: 'SF Pro Display, system-ui'
    fontSize: 30px
    fontWeight: '800'
    lineHeight: '1.05'
    letterSpacing: -0.035em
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
  workspace-name:
    fontFamily: 'SF Pro Display, system-ui'
    fontSize: 19px
    fontWeight: '800'
    lineHeight: '1.1'
    letterSpacing: -0.03em
  heading:
    fontFamily: 'SF Pro Display, system-ui'
    fontSize: 21px
    fontWeight: '750'
    lineHeight: '1.25'
    letterSpacing: -0.02em
  prose:
    fontFamily: 'SF Pro Text, system-ui'
    fontSize: 15.5px
    fontWeight: '400'
    lineHeight: '1.72'
  row-title:
    fontFamily: 'SF Pro Text, system-ui'
    fontSize: 15px
    fontWeight: '550'
    lineHeight: '1.4'
  ui:
    fontFamily: 'SF Pro Text, system-ui'
    fontSize: 14px
    fontWeight: '500'
    lineHeight: '1.4'
  ui-strong:
    fontFamily: 'SF Pro Text, system-ui'
    fontSize: 14px
    fontWeight: '700'
    lineHeight: '1.3'
  card-title:
    fontFamily: 'SF Pro Text, system-ui'
    fontSize: 13.5px
    fontWeight: '620'
    lineHeight: '1.35'
  small:
    fontFamily: 'SF Pro Text, system-ui'
    fontSize: 12.5px
    fontWeight: '500'
    lineHeight: '1.5'
  label-caps:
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
  key:
    fontFamily: 'ui-monospace, SF Mono'
    fontSize: 12px
    fontWeight: '500'
    lineHeight: '1.4'
  meta-mono:
    fontFamily: 'ui-monospace, SF Mono'
    fontSize: 11.5px
    fontWeight: '400'
    lineHeight: '1.4'
    letterSpacing: 0.02em
  code:
    fontFamily: 'ui-monospace, SF Mono'
    fontSize: 12.5px
    fontWeight: '400'
    lineHeight: '1.7'
rounded:
  kbd: 6px
  tree: 9px
  chip-inline: 7px
  control: 11px
  row: 12px
  button: 12px
  board-card: 13px
  menu: 14px
  card: 16px
  panel: 18px
  box: 24px
  login: 30px
  full: 9999px
spacing:
  '1': 4px
  '2': 8px
  '3': 12px
  '4': 16px
  '5': 24px
  '6': 32px
  '7': 44px
  '8': 56px
  frame-margin: 14px          # main box inset; also gap between rail and content box
  rail-width: 260px
  box-pad-y: 44px
  box-pad-x: 56px
  readable-width: 720px
  readable-width-expanded: 960px   # issue and page column while the side panel is hidden
  page-side-panel: 252px      # backlinks / links-out column beside the editor
  issue-sidebar: 316px
  settings-nav: 236px
  board-gap: 10px
  row-pad: 12px
  phone-margin: 18px
  phone-tabbar: 70px          # 48px tap zone + 22px safe area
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
    rail-footer-tools: '32px drawn tools with 5px gaps; adjacent tools split each gap at its midpoint (effective 37 × 44px, accepted)'
    dense-lists: 'KB tree rows (28px) and desktop menu rows (36px) keep their drawn height; each row hit area is full-width and extends into the inter-row space to reach 44px, stacked neighbors splitting the shared space at its midpoint'
  content-box:
    background: '{colors.box}'
    radius: '{rounded.box}'
    padding: '{spacing.box-pad-y} {spacing.box-pad-x}'
    ring: '{colors.box-ring}'
  rail:
    background: '{colors.box}'
    radius: '{rounded.box}'
    width: '{spacing.rail-width}'
  context-row:                      # FEN-176: replaces the org dropdown, workspace card and project dropdown
    tile: '28px workspace tile in its palette color, 9px corners, initial in {colors.tile-initial}'
    caption: 'organization name, 9px, {typography.label-caps} weight and tracking, {colors.label-ink}'
    title: 'workspace name, 15px / 750, title font, {colors.ink-title}, ellipsis only when it does not fit'
    chevron: 'up-and-down chevron, 15px, {colors.state-mark}'
    box: '7 × 10px padding, {rounded.control}'
    hover-open: '{colors.group-header-start} fill with a 1px {colors.hairline-strong} inset ring'
  projects-section:
    header: 'as the Knowledge header: collapse chevron, small-caps "Projects", "+" for New project (workspace admins)'
    row: '32px, 0 × 10px padding, {rounded.control}, 18px project tile, name 13.5px (ellipsis), mono 11px open count in {colors.faint} at the right; rows 2px apart'
    current: 'nav-item-active wash, inset 1px {colors.glow-ring}, 650 weight, {colors.active-ink}'
  nav-item-active:
    background: 'linear-gradient(90deg, {colors.active-start}, {colors.active-end})'
    foreground: '{colors.active-ink}'
    radius: '{rounded.control}'
  button-primary:
    background: 'linear-gradient(135deg, {colors.button-primary-start}, {colors.button-primary-mid}, {colors.button-primary-end})'
    background-dark: 'linear-gradient(135deg, {colors.button-primary-start-dark}, {colors.button-primary-mid-dark}, {colors.button-primary-end-dark})'
    foreground: '{colors.on-accent}'
    radius: '{rounded.button}'
    typography: '{typography.ui-strong}'
  button-ghost:
    background: '{colors.box}'
    border: '1px {colors.control-border}'
    border-dark: '1px {colors.control-border-dark}'
    foreground: '{colors.ink-2}'
    radius: '{rounded.control}'
  switch:                           # on/off setting control (the editor's collapsible block is the separate toggle block)
    size: '30 × 18px pill, 14px thumb'
    off-track: '{colors.toggle-off}'
    off-track-dark: '{colors.toggle-off-dark}'
    on-track: '{colors.accent}'
    on-track-dark: '{colors.accent-dark}'
    thumb: '#FFFFFF (3.23 on the off track, 3.30 on the on track)'
    thumb-on-dark: '{colors.on-accent-dark} (10.64 on accent-dark); off thumb white (5.85)'
    state: 'thumb position plus role="switch" and aria-checked; never color alone'
  check-box:
    unchecked: '1.5px {colors.toggle-off} / {colors.toggle-off-dark} outline'
    checked: '{colors.accent} fill, {colors.on-accent} tick, glow-special.tick'
  quick-add-project-chip:           # project picker inside the quick-add field (closes EXPERIENCE E5)
    placement: 'inside the quick-add field, trailing group, before the "due today" tag and key cap'
    size: '26px drawn (phone 28px), padding 0 8px 0 6px, gap 6px; 44px hit area extending into the field padding'
    background: '{colors.box} / {colors.control-surface-dark}'
    border: '1px {colors.control-border} / {colors.control-border-dark}'
    radius: '{rounded.full}'
    content: '14px project tile (palette color) + name in 12.5px/600 {colors.ink-2} + mono key 10.5px {colors.muted} + 12px chevron in {colors.state-mark}; phone hides the name (tile + key + chevron)'
    open: '1px {colors.accent} border plus 1px inset {colors.accent} ring; chevron rotates 180°'
    focus: '{components.focus-indicator}'
    picker: 'menu surface ({colors.menu} / {colors.menu-dark}, {rounded.menu}, menu shadow), 288px wide, anchored 8px below the chip: filter field, workspace label in {typography.label-caps}, 36px option rows (tile, name, mono key, "last opened" note, {colors.accent-text} check on the selected project), highlighted row = active wash, footer hint in {colors.muted}'
  chip:
    background: '{colors.chip}'
    foreground: '{colors.chip-ink}'
    radius: '{rounded.full}'
  today-row-overdue:
    background: '{colors.overdue-tint}'
    due-date: '{colors.danger}'
  today-row-pending:
    background: 'repeating 135° stripes {colors.pending-stripe-start} / {colors.pending-stripe-end} (dark {colors.pending-stripe-start-dark} / {colors.pending-stripe-end-dark}), 8px'
    key: '{colors.faint} (4.64 on the stripe)'
  board-card:
    background: '{colors.card}'
    ring: '{colors.card-ring}'
    radius: '{rounded.board-card}'
    overdue-background: '{colors.overdue-card} / {colors.overdue-card-dark}'
  board-column:
    background: '{colors.board-column}'
    radius: '{rounded.panel}'
  issue-key:
    typography: '{typography.key}'
    foreground: '{colors.muted}'
  attribute-hint:                   # issue sidebar hint under Status (desktop pointer only)
    gap-above: '{spacing.1}'
    gap-below: '{spacing.3}'
    indent: '100px (aligns with the value column: 10px row pad + 82px label + 8px gap)'
    foreground: '{colors.faint}'
  issue-chip:                       # inline issue link in a page
    background: '{colors.chip}'
    foreground: '{colors.chip-ink}'
    radius: '{rounded.chip-inline}'
    icon: 'live status icon (13px): status color plus its category glyph shape'
  issue-chip-done:                  # done-category status: struck, muted, neutral
    background: '{colors.kbd}'
    ring: '1px {colors.hairline} inset'
    foreground: '{colors.muted}'
    background-dark: '{colors.kbd-dark}'
    foreground-dark: '{colors.muted-dark}'
    title: 'line-through 1.5px in {colors.faint} / {colors.faint-dark}; key not struck'
    icon: 'done tick in {colors.status-done}, no special glow inside chips'
  label-caps:
    typography: '{typography.label-caps}'
    foreground: '{colors.label-ink}'
  page-title:
    typography: '{typography.display}'
    fill: 'linear-gradient(180deg, {colors.title-start} 35%, {colors.title-end} 100%), one line tall and repeated for each line'
  menu:
    background: '{colors.menu}'
    radius: '{rounded.menu}'
    ring: '1px {colors.menu-ring} / {colors.menu-ring-dark}'
  code-block:
    background: '{colors.code-surface}'
    radius: '{rounded.menu}'
    typography: '{typography.code}'
  ai-banner:
    background: 'linear-gradient(90deg, {colors.ai-banner-start}, {colors.ai-banner-end}); dark {colors.ai-banner-start-dark} → {colors.ai-banner-end-dark}'
    min-height: 34px
    foreground: '{colors.accent-ink}'
  aa-warning:
    background: '{colors.warn-surface}'
    foreground: '{colors.warn-ink}'
    ring: '{colors.warn-ring}'
    radius: '{rounded.row}'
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
    button: '0 0 0 1px {colors.button-primary-edge}, 0 1px 0 white 45% inset, 0 5px 15px -4px {colors.glow-special}, 0 0 13px -2px {colors.glow-special-halo}, 0 0 24px 0 {colors.glow-special-bloom}'   # every light primary and the FAB
    field: '1px {colors.glow-special-field-border} border, 0 0 0 3px {colors.glow-special-bloom}, 0 0 22px -4px {colors.glow-special-halo}, 0 0 44px 0 {colors.glow-special-bloom}'   # quick-add: no drop (a field does not lift)
    tick: 'filter: drop-shadow(0 0 3px {colors.glow-special}) drop-shadow(0 0 7px {colors.glow-special-halo})'   # done tick / checked box
    pulse: '0 0 0 4px {colors.glow-special-bloom}, 0 0 24px 4px {colors.glow-special}, 0 0 48px 8px {colors.glow-special-bloom}'   # celebration peak (~300 ms), settles to tick
    avatar: '0 0 0 1px {colors.glow-special-halo}, 0 0 12px -2px {colors.glow-special-halo}, 0 0 22px 0 {colors.glow-special-bloom}'   # rail and phone-header avatar
  glow-special-dark:
    button: '0 0 0 1px {colors.glow-special-edge-dark} inset, 0 6px 20px -4px {colors.glow-special-dark}, 0 0 15px -2px {colors.glow-special-halo-dark}'
    field: '1px {colors.glow-special-field-border-dark} border, 0 0 0 4px {colors.glow-special-field-ring-dark}, 0 0 34px -4px {colors.glow-special-field-dark}'
    tick: 'filter: drop-shadow(0 0 5px {colors.glow-special-tick-dark})'
    pulse: '0 0 0 4px {colors.glow-special-pulse-ring-dark}, 0 0 24px 4px {colors.glow-special-pulse-dark}'
  avatar-glow:                      # rail-footer avatar and phone-header avatar, both themes
    light: '= glow-special.avatar'
    dark: '0 0 0 1px {colors.avatar-glow-ring-dark}, 0 0 12px -2px {colors.avatar-glow-dark}'
    open: 'same halo kept while the avatar menu or sheet is open; no open dot and no ring (FEN-178)'
  glow-subtle:                      # everything else that glows
    mark: 'workspace logo tile only: light 0 3px 8px -3px {colors.glow-mark}; dark 0 0 8px {colors.glow-mark-dark} (the Core N logo uses its own core glow, {components.logo-mark})'
    nav-active: 'light inset 0 0 0 1px {colors.glow-ring}, 0 4px 12px -10px {colors.glow-active}; dark inset 0 0 0 1px {colors.glow-ring-dark}, 0 0 14px -8px {colors.glow-active-dark}'
    chip: 'light 0 0 0 1px {colors.glow-chip-ring} inset, 0 2px 6px -4px {colors.glow-chip}; dark 0 0 0 1px {colors.glow-chip-ring-dark} inset, 0 0 10px -6px {colors.glow-chip-dark}'
    workspace-card: 'light 0 0 0 1px {colors.glow-ring}, 0 10px 22px -14px {colors.glow-card-hero}; dark 0 0 0 1px {colors.glow-card-hero-dark}, 0 0 22px -12px {colors.glow-card-hero-dark}'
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
    button-light: '{components.button-primary} light + glow-special.button'
    button-dark: '{components.button-primary} dark + glow-special-dark.button'
  sign-in-transition:
    sweep-fill: 'light linear-gradient(135deg, {colors.press-fill-start}, {colors.press-fill-mid}, {colors.press-fill-end}); dark {colors.press-fill-start-dark} → {colors.press-fill-mid-dark} → {colors.press-fill-end-dark}'
    sweep-under: 'none: the button keeps its own color; the deeper shade fills in over it left→right in 420 ms'
    sweep-label: 'dark ink throughout: inside the fill light {colors.press-ink}, dark {colors.press-ink-dark} (both = on-accent); no flip'
    sweep-bounds: 'the button rect only; the fill never grows past the button'
    fade: 'after the sweep completes, the whole screen fades into branded-loader on the app room over 300 ms (opacity 0 → 1, ease-out cubic-bezier(.4,0,.2,1))'
    reduce-motion: 'no fill sweep (button shade never changes), no press dip; 150 ms opacity crossfade to the loader on the press; loader line static, core still'
  rail-footer:
    row: 'ONE row above a hairline, 10px top padding: tools at the LEFT, avatar at the RIGHT (justify space-between); no name, @handle or chevron in the rail'
    tools: 'Trash · Settings · theme: 32px drawn icon buttons with a 1px {colors.control-border} / {colors.control-border-dark} boundary, 5px gap, grouped tight at the left; root rail (no organization) shows only the theme button'
    hit-area: '44 × 44px per tool, extending invisibly into the gaps and footer padding; gap split per {components.hit-area.rail-footer-tools}'
    avatar: '32px circle at the right (2px inset from the edge), owner tile gradient (root: ink disc "R"), {components.avatar-glow} in both themes, 44px hit area; opens the avatar menu'
    open: 'avatar keeps {components.avatar-glow}, no open dot; the avatar menu opens just above the footer hairline, exactly as wide as the rail ({spacing.rail-width}) with its left and right edges flush with the rail edges, no caret (FEN-178); only keyboard navigation marks focus, with the focus line of FEN-175'
  phone-header-avatar:
    position: 'top-right of every phone screen header'
    size: '32px drawn, 44px hit area, {components.avatar-glow}'
    opens: '{components.avatar-sheet}'
  avatar-sheet:                     # phone: modal bottom sheet from the header avatar
    surface: '{colors.menu} / {colors.menu-dark}, radius 26px top corners, menu elevation, over {colors.scrim} / {colors.scrim-dark}'
    grab: '38 × 5px handle in {colors.toggle-off}'
    header: '36px avatar + name 15/650 + mono @handle in {colors.faint}; Close icon button 44px'
    rows: '44px min height, 15px/550, 16px glyph in {colors.faint-mark}; groups: Switch (the context row) · Activity, Trash, Audit log (root) · Settings · Account (Profile & password, Access tokens) · Preferences (Appearance, Safe mode, Single-key shortcuts with a hardware keyboard, each switch with its note) · Sign out, as in the avatar menu (FEN-178)'
  top-bar:
    surface: '{colors.box} / {colors.box-dark}, {spacing.3} padding, sticky at the top of the content box'
    content: 'navigation toggle; identity in mono; right-aligned text buttons; side panel toggle'
  item-bar:                          # phone only
    surface: '{colors.box} / {colors.box-dark}, one line, sticky at the top of the content box'
    content: 'issue: Back, neighbours, position; page: path in mono; then save dot, Done while editing, more menu (Edit, Save version, History, Move to trash), side panel toggle'
  panel-toggle:
    size: '32px drawn icon button, 44px hit area'
    surface: 'ghost: {colors.control-border} boundary, {colors.faint-mark} panel glyph'
  edit-toggle:
    surface: 'text button as Save version: mono, no box, key cap first (E Edit when single-key shortcuts are on, Esc Done)'
  item-meta:
    text: '{typography.meta-mono} in {colors.faint}, wraps; parts separated by a middle dot; each part can wrap within a narrow content column'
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
    active-page: 'no pill / wash / ring: text 650 weight + document glyph in {colors.accent-text} (4.54:1 on box; dark 11.96:1); aria-current="page"'
---

# NUCLEUS — Design Spine

> Visual source of truth for NUCLEUS. **This spine and EXPERIENCE.md win over every mock and import on conflict.** Visual references are the approved key-screen mocks: `mockups/key-login.html`, `mockups/key-first-run.html`, `mockups/key-today.html`, `mockups/key-board.html`, `mockups/key-issue.html`, `mockups/key-kb-editor.html`, `mockups/key-settings.html`, plus `mockups/dark-themes-v2.html` for the dark preset surfaces (N1–N6) and `mockups/logo-n-options.html` (source of the Core N logo, option N3). Only these are promoted to `mockups/`; everything else stays in `.working/` as history, recorded in `.memlog.md`.

## Brand & Style

NUCLEUS is a place where your work lives. The brand line is **"Your work has a home"**, and the product should feel like one: calm, owned, quietly premium. It is a personal tool first, ready for a small team, and it competes on craft before anything else—the bar is Linear for issues and Notion / Obsidian for writing and the knowledge tree (PRD §1.1).

The style blends two directions. **Jade Precise** gives the structure: neutral hairlines, monospaced issue keys and dates, jade used only where something is live. **Core Glow** gives the temperament: heavy, tight display titles, an elevated rounded content box floating over a tinted room, pill chips with a soft ring, glow on primary actions, and a giant faded NUCLEUS wordmark in the corner of Today. Light mode is **L1 Mist**—Jade Precise poured into a pale mint room with two soft glows and white boxes on jade-tinted shadows. Dark mode is **Nucleus Dark**—mint on a neutral near-black room (a refined blend of the Deeper (N1) and Obsidian (N4) presets) with elevated neutral boxes. Bright **special glow** (both modes) sits only on primary calls to action (CTAs), quick-add, the completion tick and celebration; everything else glows subtly. One structure, one token set; only values differ between modes.

Wordmark: uppercase **NUCLEUS**, set in `{typography.wordmark}` beside the mark. Each combined brand lockup uses one SVG as specified by `components.logo-mark.lockup-rendering`, including the rail, login, wizard and loader variants. The name is not yet cleared for availability or trademark.

**Logo — Core N** (`logo-mark`; rendered in every `mockups/key-*.html`, app icon in `mockups/key-login.html` §7). A rounded single-stroke **N** whose diagonal runs through a **glowing center dot** held in a small gap: the core of your work.
- **Color rule.** Always the **mint gradient + glowing core, at every size**; glows are set in mark units, so they scale with the mark. Single color only where a gradient is impossible.
- **Specification.** Geometry, fills, sizes, minimum size and clear space: `components.logo-mark`. App icon and favicon (progressive web app (PWA) and touch icon; the mark in its dark colors on a Nucleus Dark near-black squircle, the same in both themes, thicker strokes at small sizes): `components.app-icon`. At 16px the N reads clearly; the core reads as a bright center and its gap closes up.

## Colors

Tokens come in light / `-dark` pairs. Alpha values are written as 8-digit hex (`#RRGGBBAA`); unpaired tokens are listed at the end of this section.

**Room and surfaces.** The backdrop is a 165° linear gradient `{colors.backdrop-start}` → `{colors.backdrop-mid}` → `{colors.backdrop-end}` with two radial glows: `{colors.backdrop-glow-1}` at the top right and `{colors.backdrop-glow-2}` at the bottom left. Dark: 160° `{colors.backdrop-start-dark}` → `{colors.backdrop-end-dark}` with one mint bloom `{colors.backdrop-glow-1-dark}` at the top right. Glows never sit behind text: they live in the room, not in boxes, and no text sits at the room's glow peak. **Default dark = Nucleus Dark**: near-black neutral room with a slight gradient, elevated rail / box (`{colors.box-dark}`), cards (`{colors.card-dark}`) and menus (`{colors.menu-dark}`), neutral hairlines (`{colors.hairline-dark}`), box rings in white alpha (`{colors.box-ring-dark}`). No green in any surface; the text ramp is neutral too (`{colors.muted-dark}`, `{colors.faint-dark}`, `{colors.label-ink-dark}`). Mint lives only in the accent, its washes (active, chip, workspace card) and the glow. Boxes, the rail, cards and menus are opaque (no translucency).

**Jade accent.** `{colors.accent}` marks what is live: the active nav item, primary actions, checked boxes, done status, list markers. As text it uses `{colors.accent-text}` (4.54:1) **on `{colors.box}` / `{colors.menu}` only**; on any tinted surface accent text uses `{colors.accent-ink}`. Text and glyphs on accent and mint fills use `{colors.on-accent}`. Dark mint `{colors.accent-dark}` passes as text on the dark box (11.96:1).

**Focus.** `{colors.focus-ring}` (deep jade) / `{colors.focus-ring-dark}` (mint) color the **focus indicator** (`components.focus-indicator`), a 1.5px solid outline with a 2px gap that follows the control's corners. Rail, tree, list and menu rows draw the line inside their edges with a -1.5px offset. Tab, Shift+Tab and arrow navigation reveal it. Pointer presses and other keys clear it. Large areas (the content box, panels, headings and editor body) show no focus mark. The line has no glow. Under forced colors use Highlight. The red error border and the New issue field glow retain their own meanings. `{colors.focus-halo}` is decorative seafoam only. Pressing J or K in an issue view briefly colors the matching next or previous arrow with the accent for about 300ms, with no transition under reduced motion. See `.working/focus-line.src.html`, style 1 (FEN-175).

**Control boundaries.** Anything that identifies a control or its state draws in a 3:1 boundary token: input, select, ghost button, segmented track, comment composer and rail tools use `{colors.control-border}` / `{colors.control-border-dark}`; switch off tracks and unchecked check-list boxes use `{colors.toggle-off}` / `{colors.toggle-off-dark}`; collapse chevrons and open / closed folder glyphs use `{colors.state-mark}` / `{colors.state-mark-dark}`. `{colors.control-ring}`, `{colors.hairline}` and `{colors.hairline-strong}` stay for purely decorative frames and dividers.

**Ink.** `{colors.ink}` body, `{colors.ink-2}` secondary body and prose, `{colors.muted}` meta, `{colors.faint}` placeholders and tertiary text, `{colors.label-ink}` small-caps labels, `{colors.faint-mark}` decorative glyphs only. Measured worst cases are in Contrast.

**Title gradient.** Page, issue, board, settings and preview titles fill with a 180° gradient, top stop held to 35% so the top of every letter is plain ink: light `{colors.title-start}` → `{colors.title-end}` (end stop 7.61:1 on box); dark `{colors.title-start-dark}` → `{colors.title-end-dark}` (end stop 14.9:1). The gradient is one line tall and repeats, so every line of a long title has the same colors, and the title looks the same while it is edited (FEN-318); only selected text turns plain `{colors.ink-title}`. Headings inside pages, body text and UI labels stay solid.

**Status.** Todo `{colors.status-todo}`, In progress `{colors.status-progress}` (text variant `{colors.status-progress-text}`), Review `{colors.status-review}`, Done `{colors.status-done}`, Backlog `{colors.status-backlog}`. Every status category also has its **own glyph shape**, so status never relies on color: backlog dashed ring, todo empty ring, in progress half-filled ring, review ring with a center dot, done filled tick, cancelled ring with a slash. Custom statuses take color and shape from their category (D5, decided 2026-12-10: by category, never picked per status).

**Overdue.** A quiet signal: the row gets `{colors.overdue-tint}` (cards `{colors.overdue-card}`) and the due date turns `{colors.danger}` in a heavier weight. Key, title and priority stay normal. No red edge, no pill, no red title. Dark: `{colors.overdue-tint-dark}` / `{colors.overdue-card-dark}` + `{colors.danger-dark}`. **Done items never take overdue styling.** `{colors.danger-soft}` is a fill behind icons only; danger text sits on box.

**Curated palette.** Workspaces and projects are auto-assigned, in order, Jade · Amber · Violet · Sky · Rose · Moss (`{colors.palette-jade}` … `{colors.palette-moss}`, each with a `-dark` twin); the user can override. Rose sits clear of danger so a project dot never reads as overdue. Palette colors appear as small dots, project glyph tiles (color at 16% behind a solid dot) and workspace logos—never as large fills.

**Tiles vs primary.** `{colors.tile-start}` → `{colors.tile-mid}` → `{colors.tile-end}` (dark `-dark`) paint the workspace-logo tile and the owner avatar; `{colors.button-primary-start}` → `{colors.button-primary-end}` (dark `-dark`) paint primary CTAs and the floating action button (FAB). Never use the tile tokens for primary buttons, or the button tokens for tiles.

**Warning.** `{colors.warn-surface}` / `{colors.warn-ink}` / `{colors.warn-ring}` carry only the contrast (WCAG AA) warning in the theme editor.

**Contrast.** Script-measured with the WCAG 2.x relative-luminance formula; alpha tokens blended over the surface first. Bare numbers in this section are contrast ratios (x:1). Targets: text ≥ 4.5:1 (large text ≥ 3:1), non-text UI (focus, boundaries, status icons, state glyphs) ≥ 3:1. One table per mode, both with the same columns: the worst surface the token actually sits on, its ratio, then the other measured surfaces (or the best case as "max").

*Nucleus Light*

| Token | Worst surface | Min | Other surfaces |
|---|---|---|---|
| `ink` | box | 17.66 | — |
| `muted` | box | 5.43 | — |
| `faint` | overdue card | **4.52** | overdue tint 4.53, group header 4.61, pending stripe 4.64, board column 4.69, code surface 4.74, box 5.04 |
| `label-ink` | group header / room | **4.54** | board column 4.62, code surface 4.67, box 4.95 |
| `accent-text` | box / menu only | 4.54 | (4.23 board column, 4.01 accent-soft: not used there) |
| `accent-ink` | Mist room with glow | 4.65 | tints 5.36–5.65 |
| `chip-ink` on `chip` | — | 5.41 | — |
| `active-ink` on `active-start` | — | 6.57 | — |
| `hero-meta` on `hero-start` | — | 5.00 | — |
| `danger` | overdue tint | 4.53 | box 5.03 |
| `status-progress-text` | overdue tint | 4.51 | box 5.01 |
| `warn-ink` on `warn-surface` | — | 5.52 | — |
| `title-end` | box | 7.61 | — |
| `syntax-comment` / `-number` / `-type` | code surface | 4.74 / 4.55 / 4.53 | — |
| `on-accent` on `button-primary-*` | end stop | 6.62 | 9.11 / 11.87 |
| `press-ink` on `press-fill-*` | end stop | 4.98 | 5.96 / 8.37 |
| `focus-ring` (non-text) | room with glow | 4.65 | room 5.56, board column 5.65, box 6.06 |
| `control-border` (non-text) | group header | 3.03 | board column 3.08, code surface 3.11, box 3.30 |
| `toggle-off` (non-text) | board column | 3.01 | box 3.23; white thumb on it 3.23 |
| switch on: white thumb on `accent` | — | 3.30 | — |
| `glow-special-field-border` (non-text) | box | 3.03 | — |
| `state-mark` (non-text) | group header | 3.02 | box 3.29 |
| `accent` (current-folder glyph, segment ring) | box | 3.30 | — |
| `status-todo` / `-backlog` / `-progress` icons | box | 3.35 / 3.33 / 3.37 | — |
| Root avatar initial (`box` on `ink-title`) | — | 18.81 | — |

*Nucleus Dark*

| Token | Worst surface | Min | Other surfaces |
|---|---|---|---|
| `ink-dark` | overdue tint on card | 13.45 | max 17.01 |
| `ink-2-dark` | overdue tint on card | 9.39 | max 11.88 |
| `muted-dark` | overdue tint on card | 5.64 | max 7.13 |
| `faint-dark` | overdue tint on card | **4.85** | max 6.14 |
| `label-ink-dark` | overdue tint on card | 5.17 | max 6.54 |
| `accent-text-dark` | overdue tint on card | 9.98 | max 12.62 |
| `danger-dark` | overdue tint on card | 5.65 | max 7.14 |
| `status-progress-text-dark` | overdue tint on card | 8.61 | max 10.89 |
| `accent-ink-dark` on mint washes | `hero-start-dark` | 10.39 | max 11.79 |
| `active-ink-dark` on mint washes | `hero-start-dark` | 13.13 | max 14.90 |
| `hero-meta-dark` | `hero-start-dark` over box | 6.06 | — |
| `syntax-comment-dark` | `code-surface-dark` | 6.08 | — |
| `warn-ink-dark` | `warn-surface-dark` | 9.75 | — |
| `on-accent-dark` / `press-ink-dark` on the mint fills | end stops | 6.62 / 4.98 | max 11.87 / 8.37 |
| `focus-ring-dark` (non-text) | card | 11.21 | box 11.96 |
| `control-border-dark` (non-text) | box / menu | 3.52 | card 3.54 |
| `toggle-off-dark` (non-text) | card | 3.01 | menu 3.07, box 3.20; white off-thumb on it 5.85 |
| switch on: `on-accent-dark` thumb on `accent-dark` | — | 10.64 | — |
| `state-mark-dark` (non-text) | card | 3.83 | box 4.08 |
| `status-todo-dark` / `-backlog-dark` icons | overdue tint on card | 3.17 | max 4.01 |
| Root avatar initial (`box-dark` on `ink-title-dark`) | — | 17.47 | — |

Login headline (large text ≥ 3:1) at its faded bottom: light ink 5.46, light KNOW IT 4.04, dark ink 7.85, dark KNOW IT 5.11.

**Rules that follow:**
- **Accent text** only on `{colors.box}` / `{colors.menu}`; on any tint use `{colors.accent-ink}`. The login eyebrow (`accent-ink`) stays in the left 60% of the hero, clear of the top-right glow.
- **Decorative glyphs.** `{colors.faint-mark}` / `{colors.faint-mark-dark}` only for marks that carry no information (nav and button icons beside a text label). Never text, never a status or state cue; state glyphs use `{colors.state-mark}` [D15 keeps the split under review].
- **Hierarchy.** `faint` sits close to `muted`; the tertiary step is carried by size, weight and mono rather than lightness (D15).
- **Primary button.** Dark jade ink on the mint gradient in both modes; checked boxes, accent count pills and the FAB glyph use the same `{colors.on-accent}` (≥ 6.62 on the mint fills, 5.05 on `{colors.accent}`).
- **Text beside glows.** No text within 16px of a special-glow element's edge (12px for `tick`), except the element's own label; re-sample if a layout breaks this.

**Unpaired tokens, by design:**
- **Light-only:** `backdrop-mid`, `backdrop-glow-2`, `hero-mid`, `active-start` / `active-end`, `group-header-start` / `group-header-end` (dark uses one stop: `active-dark`, `group-header-dark`), `box-shadow-tint`, `box-shadow-ink`, `menu-shadow-tint`, `card-shadow-tint` (dark uses black shadows and `box-glow-dark`), `tile-edge`, `button-primary-edge` (dark uses `glow-special-edge-dark`), `glow-special-bloom` (dark has no bloom layer).
- **Dark-only:** `frame-dark`, `box-glow-dark`, `control-surface-dark` (light controls use `box`), `phone-surface-dark`, `glow-special-edge-dark`, `glow-special-field-dark`, `glow-special-field-ring-dark`, `glow-special-tick-dark`, `glow-special-pulse-dark`, `glow-special-pulse-ring-dark`, `avatar-glow-ring-dark`, `avatar-glow-dark` (light builds these roles from the shared `glow-special` / `-halo` / `-bloom`), `login-hero-*-dark`, `login-right-*-dark` (the light login uses the Mist room).
- **Theme-neutral (one value in both themes):** `app-icon-*`.

## Typography

Size/weight notation: "15/550" means 15px at weight 550.

Three families, all themeable (FR-73): **title** (`SF Pro Display`, falling back to the system stack), **UI** (`SF Pro Text`, falling back to the system stack), **mono** (`ui-monospace`, `SF Mono`). The default is the system font; the curated self-hosted set is Inter and Source Sans 3 for title and UI, and IBM Plex Mono for code. Nothing loads from a CDN.

- **Display titles** are heavy and tight: weight 800, tracking −0.035em, gradient fill. Ramp: Today `{typography.display}` 52px, page `{typography.display-page}` 46px, issue and board header `{typography.display-issue}` 44px, settings `{typography.display-settings}` 40px, phone `{typography.display-phone}` 30px.
- **In-page headings** `{typography.heading}` 21/750, solid ink.
- **Prose** `{typography.prose}` 15.5px / 1.72, in `{colors.ink-2}`. List markers in accent.
- **UI** `{typography.ui}` 14px; row titles `{typography.row-title}` 15/550; board card titles `{typography.card-title}`.
- **Letter-spaced small caps** `{typography.label-caps}`: 10.5px, 700, +0.14em, uppercase, `{colors.label-ink}`. Section labels only (rail section headers, "Backlinks", table headers, "Settings for", theme column heads). Never sentences.
- **Mono** carries identity and time: issue keys `{typography.key}` (`BLD-31`), eyebrows, dates, counts, status words in pills, source tags, version meta (`{typography.meta-mono}`), and code (`{typography.code}`).
- **Watermark** `{typography.watermark}`: 156px / 900 / −0.045em, smaller in a narrow window (`--type-watermark-fit-size`), see Components.
- **Text resize.** Bars, pills and chips use `min-height`, never a fixed `height`; labels may wrap; no text is truncated without its full value in the accessible name or a tooltip.

## Layout & Spacing

Base scale `{spacing.1}`–`{spacing.8}` = 4 / 8 / 12 / 16 / 24 / 32 / 44 / 56px. Desktop is **airy** (Notion-like); phone is **compact** (Linear-like). At 600px and wider Compact uses 6 / 8 / 12 / 16px for spacing 2–5, 32 × 40px box padding, 8px board gaps and 8px row padding. Touch targets and panel toggle gaps keep their original sizes.

**Fixed steps.** Spacing that is the same in both densities, such as the padding inside a menu row or a chip, uses `--space-<px>` (`--space-6` is 6px); text whose size belongs to none of the styles under Typography uses `--type-size-<px>` (`--type-size-13-5` is 13.5px). `web/src/ui/tokens.css` lists the steps in use, and is the only style sheet with raw colors, spacing and type sizes.

**Desktop frame** (`mockups/key-today.html` §1–2). The app frame fills the window, inset by `{spacing.frame-margin}` (14px). Inside it: the **floating rail** (`{spacing.rail-width}`, its own elevated rounded panel) then, after a 14px gap, the **content box**, padded `{spacing.box-pad-y}` × `{spacing.box-pad-x}`. Both share `{rounded.box}` and the box shadow, so they read as two objects on one table. The backdrop shows through the margin and the gap.

**Surface grids.**
- Today: single column, header row (eyebrow, title, subline left; scope chip + primary button right), quick-add field, project groups (`mockups/key-today.html` §1–4).
- Board and list: the full width of the content box's padding box, with no column of their own (FEN-260). Board columns in an equal grid with `{spacing.board-gap}`, at least 232px wide; those that don't fit scroll sideways (`mockups/key-board.html` §1–2).
- Issue view: the content box's top row (Back, neighbours, position) then main column + `{spacing.issue-sidebar}` attribute sidebar separated by a hairline (`mockups/key-issue.html` §1–2).
- Issue and page content column: `{spacing.readable-width}` with the side panel shown, `{spacing.readable-width-expanded}` with it hidden, **left edge fixed** in both states; every block in the column shares its two edges, and tables may break out to the main width. The page editor sits beside the `{spacing.page-side-panel}` backlinks column, 56px gap (`mockups/key-kb-editor.html` §1–2). Below an 800px view the side panel moves under the column, separated by a hairline.
- Settings: settings level picker on top, then the section bar across the column and the content under it (FEN-256; the mock's left section menu is not used); each setting row is a three-column grid (label + help · value · source tag / actions) (`mockups/key-settings.html` §1–2).

**Phone** (390pt reference; `mockups/key-today.html` §5, `mockups/key-board.html` §3, `mockups/key-issue.html` §4). Content fills the screen, no frame margin, `{spacing.phone-margin}` side padding, a header with the **avatar at the top right**, bottom tab bar `{spacing.phone-tabbar}` high (48px tap zone above the 22px safe area), floating new-issue button above it. The phone layout applies below 600 CSS px wide, so desktop zoom at 250% and above also gets it.

**Hit areas** (`components.hit-area`). Every control has a 44 × 44px hit area on every pointer type. Where a drawn element is smaller, its invisible hit area extends to 44px into padding and gaps, and the gap to the next target is at least 44px minus the drawn size; where the gap is smaller, the drawn element grows. The two midpoint-split exceptions (rail-footer tools, dense desktop lists) are stated once in `components.hit-area`.

| Control | Phone (drawn / hit) | Desktop (drawn / hit) |
|---|---|---|
| Tab-bar item | full bar width ÷ 4 × 48px | — |
| Column tabs, Board/List segment, scope chip, attribute chips | min-height 44px (padding 0 14px; chip row 8px vertical padding) | segments 30px in the 36px control / 44px hit |
| Board and list toolbar beside the segment (Filter, Clear, Sort, Group, title filter, Collapse all) | Filter and Clear 44px, as the segment | 36px, as the segment (FEN-254) / buttons 44px hit |
| Header icon buttons (Previous / Next issue, filter), Close | 34px ring in a 44 × 44px button | 32px drawn / 44px hit |
| Header avatar | 32px drawn / 44px | rail avatar 32px drawn / 44px |
| Password reveal, toast × | 44 × 44px | 32px drawn / 44px hit |
| Toast Undo | 44px-tall text button | 44px hit |
| Floating toolbar buttons | 44px, 4px gap | 36px drawn, 8px gap (44px pitch) |
| Sheet and menu rows | min-height 44px | menu rows 36px drawn / 44px hit, extending into the inter-row space |
| KB tree rows | 44px | 28px drawn / 44px hit, full rail width, extending into the inter-row space |
| Comment composer | 44px | 44px |
| Quick-add project chip | 28px drawn / 44px | 26px drawn / 44px hit |

**Sticky chrome.** Scroll containers set `scroll-padding-bottom` to the tab bar + composer + toast heights, so a focused element always scrolls into the visible area (WCAG 2.4.11).

## Elevation & Depth

Depth comes from **tonal layering plus tinted shadow**, never from gray drop shadows.

| Level | Used for | Light | Dark |
|---|---|---|---|
| Room | backdrop | gradient + glows | gradient + mint bloom |
| Box | rail, content box | 1px `{colors.box-ring}` + `0 34px 70px -36px {colors.box-shadow-tint}` + `0 8px 18px -10px {colors.box-shadow-ink}` | 1px `{colors.box-ring-dark}` + `0 30px 70px -30px` black 90% + `0 0 80px -44px {colors.box-glow-dark}` |
| Card | board cards, backlink cards | 1px `{colors.card-ring}` + `0 2px 6px -3px {colors.card-shadow-tint}` | 1px `{colors.card-ring-dark}` |
| Menu | dropdowns, slash menu, floating toolbar, popovers, avatar sheet | 1px `{colors.menu-ring}` + `0 22px 44px -18px {colors.menu-shadow-tint}` | 1px `{colors.menu-ring-dark}` + deep shadow + faint mint glow |
| Lifted | dragged card | 1.5px accent ring + long shadow, rotated −2.2° | same + mint glow |

**Glow** is a brand device in two strengths. **Light uses one glow family:** three shared alphas (core `{colors.glow-special}`, halo `{colors.glow-special-halo}`, bloom `{colors.glow-special-bloom}`), and its roles (button, field, tick, pulse, avatar) differ only in radius; the recipes are in `components.glow-special`. The field has no core because a field does not lift; the tick uses drop-shadows so a 16px glyph glows as brightly as a button without blurring its outline; the avatar uses about the button's radius on a 32px disc. **Dark** keeps per-role alphas (`components.glow-special-dark`, `components.avatar-glow`). The 1px button edge, inset highlight and quick-add borders are edges, not glow. Side-by-side reference: the **Glow check** at the end of `mockups/key-today.html`.

| Strength | Tokens (light / dark) | Allowed on—and only on |
|---|---|---|
| **Special**—bright, both modes | `components.glow-special.*` (light) / `components.glow-special-dark.*` (dark); every role and its color tokens are in the YAML | **Primary CTAs** (`button-primary`: New issue, Sign in to Nucleus, Apply, Create…, Continue; one recipe, no per-button variant) and the phone **FAB**; the **quick-add / create-issue field**; the **completion tick** (done status icon on rows, sub-issues, done footer, Undo toast) and **checked check-list box**; the **completion celebration** peak |
| **Avatar** | `avatar-glow.light` = `glow-special.avatar` / `avatar-glow.dark` (`{colors.avatar-glow-ring-dark}` + `{colors.avatar-glow-dark}`) | The **rail-footer avatar** and the **phone-header avatar** only (closed and while their menu / sheet is open). |
| **Subtle** | `glow-subtle.*`: `{colors.glow-active}` / `{colors.glow-active-dark}` (active nav item, segment), `{colors.glow-chip}` / `{colors.glow-chip-dark}` (chips), `{colors.glow-card-hero}` / `{colors.glow-card-hero-dark}` (workspace card), workspace logo (`{colors.glow-mark}` / `{colors.glow-mark-dark}`), drop line, Lifted card, menu | Everything else that glows. Never raised to special strength. |

**Rule:** special glow is a reward for the few places where the user creates or completes something. Nav items, chips, cards, status icons in column headers / tabs, menus and general UI never get it; a new component earns it only by a spine change. Glow is always outside the element: it never sits under a label (button text keeps the gradient contrast, ≥ 6.62:1) and never surrounds body text or a whole surface. Measured: text next to a special glow stays ≥ 4.9:1 light and ≥ 6.1:1 dark (pixel samples, `mockups/key-today.html`), and the 16px clearance rule in Colors keeps it so. Under `forced-colors: active` glows are dropped and boundaries and focus use `outline` / `border` with system colors.

## Shapes

Large, soft corners, tuned per content size:

- `{rounded.box}` 24px — content box and rail (themeable from 0 to 32px. Smaller radii scale in proportion to the 24px default and round to whole pixels. Pills stay fully rounded).
- `{rounded.login}` 30px — the login container.
- `{rounded.panel}` 18px — workspace card, board columns.
- `{rounded.card}` 16px — backlink cards, outbound link cards.
- `{rounded.menu}` 14px — menus, code blocks, tables, callouts, comment bubbles, sub-issue list.
- `{rounded.board-card}` 13px — board cards.
- `{rounded.button}` / `{rounded.row}` 12px — buttons, list and Today rows.
- `{rounded.control}` 11px — nav items, inputs, setting values, segmented controls.
- `{rounded.tree}` 9px — tree nodes; `{rounded.chip-inline}` 7px — inline issue / page chips; `{rounded.kbd}` 6px — key caps.
- `{rounded.full}` — chips, status pills, labels, avatars, source tags, switches.

Project glyph tiles and workspace logos are rounded squares (7px at 22px), never circles; the NUCLEUS mark is the Core N (no tile) and the app icon is a squircle. Avatars are circles.

## Components

**Whole-instance restore (FEN-91).** Reload into the existing loading and session states. Suppress save-on-leave warnings for discarded pre-restore edits. No new color, motion or dialog tokens are needed.

Fully custom component layer. Radix or shadcn primitives may supply headless behavior (focus traps, menus, popovers, dialogs) but every visual comes from these tokens so that per-level themes can restyle everything. Behavior for each component lives in EXPERIENCE.md → Component Patterns under the same name. **Every control and row shows `components.focus-indicator` during keyboard navigation** (the FEN-175 focus-line mockup supersedes the earlier focus treatments); every key-screen mock draws focus states (for example `mockups/key-today.html` §1–2 and `mockups/key-settings.html` §1–5). Names, keys and counts quoted below are mock sample data unless marked as copy.

### Frame & navigation

Reference: `mockups/key-today.html` §1–3.

- **Rail (floating)** — `{rounded.box}` box, padding 14 × 12px (`mockups/rail-options.html`, Chosen design sheets, light and dark). Top: the mark + NUCLEUS wordmark at 36px, left-aligned on its own row; the lockup is a link to Today (accessible name "Today"), with no visual change. Below it the **context row** (`components.context-row`, FEN-176): a 28px workspace tile in the workspace's palette color (9px corners, initial in `{colors.tile-initial}`), the organization name in small caps (9px, `{typography.label-caps}` weight and tracking, `{colors.label-ink}`) over the workspace name (15px / 750, title font, `{colors.ink-title}`, ellipsis only when it doesn't fit), then an up-and-down chevron in `{colors.state-mark}`; 7 × 10px padding, `{rounded.control}`; hover and open take `{colors.group-header-start}` with a 1px `{colors.hairline-strong}` inset ring. It opens the switcher menu (Menus). Then, 10px below, the **nav rows** (Nav item): Today with its count, Search with its key cap, Activity, Audit log (root only). Then the **Projects** section (`components.projects-section`) and the **Knowledge** section, each its own group under a `{colors.hairline}` rule with 12px above and below: a small-caps header with a chevron (`{colors.state-mark}`) that collapses or expands the section; Projects lists one 32px row per project of the workspace (18px tile, name, mono open count), the current one in the nav active wash; Knowledge holds the KB tree (see Editor & KB → KB tree), which stays in the rail (PRD delta P2). Projects and Knowledge scroll together inside the rail; the head and footer stay put. The organization dropdown, the workspace hero card and the project dropdown are gone. **Footer** (`rail-footer`): one row above a hairline, the tools Trash · Settings · theme button at the left and the avatar alone at the right, with `components.avatar-glow` in both themes; Settings opens a menu of the level settings the user can read, Members, Users and Accessibility; the avatar opens the avatar menu. In the no-organization state the root rail shows the theme button and the root avatar, with Instance settings in the nav.
- **Nav item** (FEN-177) — 34px rows, 2px apart, 0 × 10px padding, `{rounded.control}`, `{typography.ui}`, each with a 17px icon in `{colors.faint-mark}`: Today (sun), Search (magnifier), Activity (pulse line), Audit log (shield with a tick; root only). **Today** shows its selected-scope issue count in a pill at the right (mono 11px on `{colors.hairline}`, `{colors.muted}` text; on the active row `{colors.accent}` with `{colors.on-accent}` text). **Search** shows its key cap at the right (`Ctrl K`, `⌘K` on Mac; mono 10.5px on `{colors.kbd}`, 1px `{colors.hairline-strong}` border, `{rounded.kbd}`). **Activity** shows its 24px panel button (panel icon, `{colors.box}` with a 1px `{colors.hairline-strong}` inset ring, tooltip "Open activity beside this screen") only while the row is hovered or focus is inside it, or while the panel is open; never a boxed square at rest. Hover: `{colors.group-header-start}` fill. Active: `nav-item-active` gradient wash, inset 1px `{colors.glow-ring}` and a **subtle** glow (`glow-subtle.nav-active`; never special), `{colors.active-ink}` text at 650 weight, accent icon; `aria-current="page"`.
- **Menus** — `{colors.menu}`, `{rounded.menu}`, menu elevation, 6px padding; items 8px padding with tile or icon and name; current item on `{colors.accent-soft}` with an accent check; small-caps headers. Generic menus, filter / sort / group menus and pickers reuse this surface. The **workspace switcher** (FEN-176) is 300px wide and opens below the context row: a "Find a workspace" field (32px, 1px `{colors.control-border}` inset ring, accent while focused) that filters as you type, then the workspaces of every organization the user belongs to, grouped under small-caps organization headers, with 22px palette tiles (7px corners); below a separator, "New workspace" and "New organization" in `{colors.muted}` with dashed tiles (1.5px dashed `{colors.hairline-strong}`, a plus in `{colors.faint-mark}`).
- **Phone header** — screen title or Back on the left, screen actions, and the **avatar** (`phone-header-avatar`) at the top right on every phone screen.
- **Settings overview** (FEN-239). In the desktop Settings menu and the Settings group of the phone avatar sheet, use a standard **Overview** row directly above **Accessibility** when there is no level link.
- **Avatar sheet** (`avatar-sheet`; `mockups/key-today.html` §5 dark, `mockups/key-issue.html` §4 light) — the phone's modal bottom sheet from the header avatar: grab handle, header with Close, then the small-caps Switch group, the destinations and the personal items, drawn as in the Avatar menu. Surface, header, rows and groups: `components.avatar-sheet`.
- **App update** uses the existing notice surface and small primary Reload button above the frame. It reserves its own row so editors and phone controls remain visible.
- **Phone tab bar** — Today · Projects · Knowledge · Search; `{spacing.phone-tabbar}`, hairline top, 10px/600 labels in `{colors.faint}`. Active: `{colors.accent-text}`, **filled icon variant** and 700-weight label (not color alone); `<nav aria-label="Main">`. **FAB** 48px (FEN-255), 17px corners, primary gradient + special glow (`glow-special.button`). The phone frame (FEN-92) reserves the bar below the scrolling content and grows the safe area beyond 22px when needed. The button sits 16px above the bar, with 16px of free room above it at the end of the content. It is not drawn on the issue view, knowledge pages (and the empty knowledge base) or Settings (FEN-266, FEN-270, FEN-274); the bar is.
- **Panel toggles** (`panel-toggle`) — matching 32px icon buttons at the two ends of the content box's top row, 12px in from each edge (a classic scrollbar's width is reserved on both sides, so they stay equal): navigation at the left, the issue or page side panel at the right. Matching panel glyphs show which side each hides; the accessible name says Hide or Show; character-key hints are only exposed when single-key shortcuts are enabled. Phone: the side panel toggle ends the first line (issue top bar, page location).
- **Scrollbars** — every application scroll surface uses the active theme's `{colors.control-border}` thumb on `{colors.box}` track. `web/src/ui/base.css` maps these existing runtime tokens globally, retaining native scrollbar width and panel-specific gutters. Forced-colors mode uses system scrollbar colors. The phone attribute row retains its horizontal scrollbar and, when overflowing, a persistent directional scroll cue in `{colors.muted}` even where the system auto-hides overlay scrollbars.
- **Watermark** — the word NUCLEUS in `{typography.watermark}`, `{colors.watermark}` at 7% light / 5.5% dark, anchored bottom-right inside the content box, the whole word visible (about 24px in from the right edge and 12px up from the bottom, clear of the scrollbar), never clipped. Phone: sized to the screen (`--type-watermark-phone-size`), above the tab bar and the floating new-issue button (FEN-250). **Today only.** Never on other screens, never above content, no pointer events.

### Actions & inputs

- **Primary button** — `button-primary`: 135° mint gradient in both modes (`{colors.button-primary-start}` → `{colors.button-primary-end}`; dark `{colors.button-primary-start-dark}` → `{colors.button-primary-end-dark}`), light adds a 1px `{colors.button-primary-edge}` edge and white inset highlight; `{colors.on-accent}` text (≥ 6.62:1 on every stop), 11 × 18px, `{typography.ui-strong}`, **special glow** (`glow-special.button` / `glow-special-dark.button`). One recipe for every primary. Small primary button: 7 × 12px, `{rounded.control}`, same glow. Disabled: 42% opacity, no glow, `aria-disabled` with a reason.
- **Ghost button** — `button-ghost`: box fill, 1px `{colors.control-border}`, 13px/600 `{colors.ink-2}`, `{colors.faint-mark}` icon, optional key cap. Icon-only ghost buttons are 32px drawn with a 44px hit area.
- **Quick-add field** (create-issue) — 13 × 16px, 13px corners (`{rounded.board-card}`), **special glow** `glow-special.field` / `glow-special-dark.field` (1px `{colors.glow-special-field-border}` border, ring, halo, bloom); plus icon in accent; placeholder in muted; trailing context tag ("due today", mono, accent-soft pill) and key caps. Has a programmatic label ("New issue title, due today"). Carries the **Quick-add project chip** in its trailing group.
- **Quick-add project chip** (`quick-add-project-chip`; `mockups/key-today.html` §1–6) — a full-round control chip inside the quick-add field that names the project the next issue lands in and opens the project picker. No glow: it is a control inside a special-glow field. Placement, size, content, open state and picker: `components.quick-add-project-chip`.
- **Segmented control** — 3px inset track with a `{colors.control-border}` boundary; selected segment uses the active wash **plus a 1px `{colors.accent}` inset ring and 650 weight** (3.30:1 against the track). Used for Board/List, Light/Dark/System, Airy/Compact, page width.
- **Key cap (kbd)** — mono 10.5–11px, 1px hairline, `{colors.kbd}`, `{rounded.kbd}`.
- **Switch** (`switch`) — 30 × 18px pill, off track `{colors.toggle-off}`, on track `{colors.accent}` with the thumb moved right. In dark mode, the thumb is `{colors.on-accent-dark}` when on (`mockups/key-settings.html` §5). Used for Safe mode, Single-key shortcuts and on/off settings.
- **Tooltip** — menu surface, `{typography.small}`, 6 × 9px padding, 8px corners (`{rounded.kbd}` + 2px); shows on hover and on keyboard focus, never via `title`.

### Issue atoms

- **Issue key** — `{typography.key}`, `{colors.muted}`. Pending (before the server confirms) renders `PREFIX-…` in `{colors.faint}` on the pending stripe (`today-row-pending`); the "Saving" text beside it carries the state.
- **Status icon + status pill** — 16px icon in its status color **and category shape** (see Colors → Status); pill is mono 11px text in a 1px `{colors.hairline-strong}` full-round outline, min-width ~92px; In progress and Done tint text and border to their status color. The filled **Done tick** carries the special tick glow (`glow-special.tick`) on rows, sub-issues, the done footer and the Undo toast—not in board column headers or tabs.
- **Priority bars** — three 3px bars rising, filled bars `{colors.ink-2}`, empty `{colors.hairline-strong}`: Low fills one, Medium two, High three, No priority none. **Urgent** is its own shape, a 13px rounded square in `{colors.danger}` with a "!" in `{colors.on-accent}`, so it never relies on color alone (FEN-36). Issue-list and Today rows show the icon (with its name as the accessible label) for every priority but No priority.
- **Label** — full-round 1px outline, 6px dot in the label color, 11.5px/550. A label's color is one of eight, picked when it is created: the six palette colors (Jade, Amber, Violet, Sky, Rose, Moss), Slate (`{colors.status-backlog}`) and Red (`{colors.danger}`), each with its dark twin. In project settings the picker is a row of eight 14px dots, the chosen one ringed in `{colors.ink-2}`, each named for screen readers.
- **Avatar** — 20px circle (18px on cards, 28px in comments); the owner uses the tile gradient (`{colors.tile-start}` → `{colors.tile-end}`), others a palette color; unassigned is a dashed empty circle. Agent marker: 14px spark badge at bottom-right.
- **Chip** (links to pages/issues) — `{colors.chip}`, `{colors.chip-ink}`, 1px inset `{colors.glow-chip-ring}` + faint glow, full-round, icon in accent, optional mono key.
- **Due date** — mono 11.5px muted with a calendar glyph; overdue = `{colors.danger}`, 600 (4.53:1 on `{colors.overdue-tint}`); in a `<time datetime>`.

### Today

Reference: `mockups/key-today.html`.

- **Header** — eyebrow in mono faint (weekday · date · workspace, for example "Wed · 25 Nov · Nucleus", workspace name in accent-text; reads "All workspaces" when All workspaces is on; a day taken in UTC because no time zone is set says so in its tooltip and to a screen reader), `{typography.display}` gradient title "Today", one-line summary in muted 15px; scope chip and primary button "New issue" right.
- **Scope toggle** (§1–3) — a `{rounded.full}` chip "All workspaces" with a small switch inside it, `{colors.control-border}` boundary; on = active wash + switch on. Phone: compact "All" chip, 44px tall (§5).
- **Project group** — header bar on the group-header gradient, `{rounded.control}`: collapse chevron (`{colors.state-mark}`, rotates on collapse), project tile, name (13.5/700), mono key and count, right-aligned "N overdue" in muted mono (no red dot). A collapsed group shows the header bar only.
- **Workspace group** (All workspaces on; §3) — one level above project groups: 24px workspace logo (palette color) + name in `{typography.ui-strong}` with a mono count, no fill, hairline below; project groups nest under it; not collapsible.
- **Row** — 12px padding, 15px, status icon, key, title, spacer, status pill, priority, due; rows separated by a hairline. Overdue row = `today-row-overdue`. Pending row = `today-row-pending`: muted title, "Saving" mono text with a jade shimmer bar. Titles are not underlined at rest; hover and keyboard focus underline them. Phone: the title takes its own line above the key, priority and due date, as in the issue list, and the status pill is hidden (FEN-242).
- **Done footer** — faint 13px line: done icon in accent + "{N} done today · {KEY} {title}".
- **Empty Today** (§4) — display title "All clear." centered under the page title with a 36px accent-soft tile, the drafted line and optional done count; watermark and quick-add stay.

### Board & list

Reference: `mockups/key-board.html`.

- **Column** — `{colors.board-column}`, `{rounded.panel}`, inset hairline ring; header 13px/700 status icon + name + mono count + inward-arrow **Fold column** button before the planned "+" icon button (`New issue in {Status}`). Empty status columns stay visible.
- **Folded column** (FEN-179, `.working/folding.src.html`, option 1) — a 46px strip in the same position and surface, with a status icon, mono 11px/600 count pill on `{colors.box}`, then the name running downward in 13px/700 `{colors.ink-2}`. Centre the stack with 12px top padding and 9px gaps. Hover uses the group-header tint and stronger hairline. The drop ring and wash take precedence.
- **Card** — `board-card`; top line: mono key (+ faint "↳ PARENT-KEY" on sub-issues), priority at right; title `{typography.card-title}`; labels row; footer avatar + mono due date right. Overdue card: `{colors.overdue-card}` / `{colors.overdue-card-dark}` + red due date. Done card: muted title.
- **Drag** — lifted card (Elevation: Lifted); a 3px accent **drop line** with a ringed dot at its left end and accent glow; a dashed slot holds the old place; target column gets a 45% accent inset ring and 5% accent wash. Every draggable item also has a **"⋯" menu** on the menu surface; its actions are in EXPERIENCE.md → Board card. An action that does nothing now is in `{colors.muted}` with its reason at the right, 12px.
- **Empty column** — one centred 13px line in `{colors.faint}` per status ("Nothing in progress", "Nothing waiting on review"); no box, tile or helper. The column stays a drop target with the normal drop ring.
- **Layout steady** — switching between List and Board never changes the content box or toolbar width or height; a board wider than the box scrolls sideways inside it.
- **Filtered to empty** — a dashed box across the board / list with "No issues match these filters" and a ghost "Clear filters".
- **Done foot** — dashed top rule, mono "Done in the last 7 days", `{colors.accent-ink}` link "Show all done · N" (sits on the tinted column).
- **Filter / sort / group** — ghost "Filter" button opening a Menu with checkable rows; while filters are active the button shows the active wash, a count pill and a "Clear" text button beside it. The Search and Activity filter buttons take the same active look while they filter; under forced colors every one of them gets a 2px Highlight border (FEN-231). Phone (FEN-258): only the segment and Filter in one row, with Clear after them while a filter is on and, for a title filter, a 44px full-round chip on the active wash ("Title: {text}" and ×). Filter opens a bottom sheet (menu surface, 26px top corners, at most 80% of the height): title and Close, the title filter, Sort, Group and (list) Collapse all, then 44px check rows under a small-caps name per filter.
- **Phone board** (§3) — header (project dropdown, Board/List segment, filter, avatar), no new-issue field (the FAB opens it in a panel at the top of the screen, clear of the keyboard; FEN-259), status tabs (full-round, active wash + 1px accent ring, 44px) along the top, one column at a time at 322px with the next column peeking, page dots (active dot stretched 18px in accent) above the tab bar, compact cards. Holding a dragged card near either edge of the status tabs scrolls them, so off-screen tabs become drop targets (FEN-109).
- **List** — group header like Today, with a right-facing chevron that points down when open. A ghost **Collapse all** or **Expand all** button with inward or outward vertical chevrons ends the grouped list toolbar. Reserve its space on Board to keep wrapping steady. List rows 10 × 12px, 14.5px; caret column (`{colors.state-mark}`) for expandable parents; sub-issues indented on a 1px `{colors.guide}` line with an elbow, 24px per level (phone 14px), no further than 8 levels (phone 3); collapsed parents show a mono "0/2" count pill; a sub-issue away from its parent has the faint "↳ PARENT-KEY" of the board card after its key. The caret column is there only while a row is nested. A row ends in the "⋯" button of the board card (26px, 44px touch area; with a mouse, only while the pointer or the focus is on the row); its 26px place is there on every row, also one not saved yet, but not for read-only users. A row held on a touch screen takes the hover fill until it is let go. On phone, a list with sub-issues puts each title on a line of its own, above the key, hint, pill and due date, in 54px rows; empty groups collapse to one line.

### Issue view

Reference: `mockups/key-issue.html` §1–2, phone §4.

- **Top row** (`top-bar`) — desktop: box surface, 12px padding, sticky; navigation toggle · issue key or page path in mono · right-aligned text buttons · side panel toggle. Issue buttons: `Esc` Back, `K` ⌃ and `J` ⌄ (named Previous / Next issue), the mono position ("{n} / {total} in {project}", or "Not in this view"). Under 960px of box width the position drops "in {project}"; under 760px gaps tighten; under 700px key caps and the divider go; under 480px the buttons take their own lines. Phone: the item bar (`item-bar`).
- **Main** — mono key line with project tile, `{typography.display-issue}` gradient title, `item-meta` (created date and time · author · updated date and time · sub-issue and page counts), description in the editor, then small-caps sections in this order: **Sub-issues** (rounded `{rounded.menu}` list with hairline separators: 14px status icon, mono muted key, title on one line; progress bar 64 × 5px in `{colors.accent}` on `{colors.hairline}`; "+ Add sub-issue" ghost text button (no box, 13px/600 `{colors.accent-text}`, accent-soft on hover and while open, 32px tall, 44px on phone; "Link issue" and "Link page" look the same, FEN-267) opens the quick-add field below the list), **Links** (the same `{rounded.menu}` list per relation, each under a muted 12.5px semibold relation line such as "Blocks" or "Is blocked by"; a 28px × remove button ends each row, 44px on phone; "Link issue" ghost text button opens a menu of the relations, then the link-to-issue picker), **Linked pages** (chips), **Activity** (timeline).
- **More actions** — a "⋯" text button in the top row's actions, after History, for Admins and for the Editor who created the issue: a menu with "Move to trash…". It opens the standard dialog surface (`dialog`: title, × close, text, Cancel ghost and the danger "Move to trash" button). With sub-issues the dialog holds a borderless radio group, 8px gaps, 32px rows (44px on phone), radios in `{colors.accent}`: "Move them to the trash too" and "Keep them as top-level issues", with a muted help line when only the second is offered; a refusal shows in `{colors.danger}` above the buttons.
- **Timeline** — 1px vertical rule; system events with a 24px ringed icon, muted text, mono time right; comments as `{rounded.menu}` bubbles with 1px hairline. **Agent comment**: accent mixed 5% into the bubble (`{colors.agent-bubble}`), accent 28% ring (`{colors.agent-ring}`), spark badge on the avatar, mono uppercase "AGENT" tag, author "{user} ({client})".
- **Comment composer** — `{rounded.menu}` field, 44px at rest, 1px `{colors.control-border}`, `⌘↵` cap; labelled "Write a comment". Grows with content to about ten lines (bounded by available phone height), then scrolls internally. Phone (FEN-265): pinned above the tab bar from the top of the issue, edge to edge on the content box surface under a hairline, the field with 22px corners and the hint "Write a comment" while empty; Post (44px, no key cap) shows beside the field once it has focus or text. An empty composer returns to one line; its growth stays below the timeline.
- **Attribute sidebar** — attribute rows (82px label column, value, edit glyph): Assignee, Status, Type, Priority, Labels, Due date, Parent. Hover shows group-header fill and a strong hairline ring, value in active ink. **Attribute hint** (`attribute-hint`): the faint 11px line "Click or press S to change" (S drawn as a key cap) under Status sits in the value column (100px indent), `{spacing.1}` below the Status row and `{spacing.3}` above the next attribute, on a 16px line box with 8px gaps around the key cap, so it never touches the row's hover ring. Desktop pointer only.
- **Empty description** (FEN-264) — for who may edit, a 44px dashed `{colors.control-border}` box with `{rounded.menu}` corners and "Add a description" in `{colors.muted}`; for others one empty line, not the room for a text.
- **Phone** (§4) — `{typography.display-phone}` title; the item bar, then the key line and the title; attributes become a sideways-scrolling row of 44px chips (full-round, strong hairline ring) with an edge fade and a tiny scroll indicator; comment box pinned at the bottom as a 44px field.

### Feedback

- **Toast with Undo** (`mockups/key-issue.html` §2) — menu surface, `{rounded.menu}`, bottom-center on desktop, above the tab bar on phone; done tick (special tick glow) + message in `{typography.ui}` with mono key, a vertical hairline, accent-text "Undo" text button and a "Dismiss" × icon button (32px drawn on desktop, 44px on phone).
- **Reconnecting banner** (`mockups/key-kb-editor.html` §2) — slim bar matching the AI banner geometry (min-height 34px) at the top of the content box, warn colors, small spinner + "Reconnecting… Your changes are kept." with a right-aligned mono note.
- **Changed-item notice** — same slim-bar geometry in accent colors with a "Reload" small primary button. On draft-save failure, keep the notice near the editor and show the error with a "Retry" action in the same position.
- **Move failed** — the item snaps back; the same slim-bar geometry in `{colors.danger}` text on box with the reason, no Undo.
- **Branded loader** (`branded-loader`; `mockups/key-login.html` §4–6, `mockups/key-first-run.html` §3) — app-wide lockup of the 36px Core N mark and the NUCLEUS wordmark side by side, with a thin full-round loading line below whose indeterminate accent segment, with soft transparent ends and a faint accent glow, slides left to right on a loop; while loading, only the mark's center dot pulses and the N stays still. The in-app loader is centered in the content box, or on the room while the frame loads. Geometry and colors: `components.branded-loader`; placements, timings and reduce-motion: EXPERIENCE.md → Branded loader and Motion.
- **Empty states** — centered in the content box: 36px accent-soft icon tile, display-size title only on Today, otherwise bold 14px line + muted helper; on Today the watermark stays visible. **No access yet** uses this pattern with a ghost "Sign out". **A link that leads nowhere** (FEN-291) uses it inside the frame, with a primary "Go to Today" and a ghost "Search"; in the trash, "Open trash" is the primary. **No organization yet** (after Skip in the wizard; `mockups/key-first-run.html` §4–4b): same pattern with a primary "Create organization" and a ghost **"Manage users"** beside it with a faint route line "Manage users opens Instance settings › Users"; the rail keeps mark + wordmark, shows a dashed "No organization yet" placeholder in place of the org pill, Instance settings in the nav, and the footer with the theme button and the root avatar.
- **Completion celebration** (`mockups/key-issue.html` §2–3) — the status icon fills, a brief **special** glow pulse (`glow-special.pulse` / `glow-special-dark.pulse`) plus a faint accent tint on the row/card, then it settles to the done tick's `glow-special.tick`; reduce-motion shows the settled state only.

### Editor & KB

Reference: `mockups/key-kb-editor.html` §1–4.

- **KB tree** (`kb-tree`) — lives in the floating rail under the collapsible Knowledge header. Nodes 26px high (5px above and below the name), `{rounded.tree}`, 13.5px; the header's chevron sits 10px in, on the nav items' icon column; folders first with chevron + folder glyph + 600 weight, both in `{colors.state-mark}`; pages with document glyph, regular weight; 1px `{colors.guide}` indent guides. Open-folder, current-folder and active-page states: `components.kb-tree` (no row ever gets a fill, pill or ring). AI-tag and Non-AI (lock) badges on tagged nodes [ASSUMPTION: badge visuals beyond the AI spark not rendered; D23]. Root glyphs sit one step in from the header, a root folder's chevron under the header's chevron (`components.kb-tree.indent`). A template page (FR-36) carries a quiet **Template** text badge after its name: `{typography.meta-mono}` in `{colors.faint}`, no fill or border, like the Move dialog's "Current" mark; its text is part of the row's description. Under the Knowledge header, Home's purpose (FR-35) shows as one muted line (`{typography.small}`, `{colors.muted}`, aligned with the empty-state text) when set; editors get a ⋯ button for Home beside the "+" (the tree's ⋯ glyph, always visible there). The template picker reuses the Move dialog's list: a "Blank page" row first, then each template with its folder path at the end in `{typography.small}` `{colors.muted}`.
- **Location path** — mono faint "{workspace} / {folder}" above the page title.
- **AI banner** (`ai-banner`) — slim bar edge to edge across the top of the content box, above the top row (phone: under the phone header, above the item bar), 34px high with `{spacing.5}` side padding (phone: `{spacing.phone-margin}`) and a 9px gap: `{colors.ai-banner-start}` → `{colors.ai-banner-end}` horizontal wash, accent 18% bottom rule, 12.5px/600 `{colors.accent-ink}` text after a 14px spark icon in `{colors.accent}` ("Only AI is expected to change this page."); the right-side mono faint note appears once its data is served. It scrolls away with the page; the top row stays. Where the box keeps scrollbar gutters (classic scrollbars), the box paints the bar's wash and rule under them, moving with the bar, so it still reads edge to edge (a visible scrollbar paints over the right gutter; browsers without scroll-driven animations keep the gutters plain). Shown in read and edit mode.
- **Save status** — in the top row (phone: item bar), quiet: 6px accent dot with soft halo + mono "Saved · {time}", then `E` Edit, a divider, "`⌘S` Save version" and History. Phone: the dot alone, a ring while saving; "Version {n} saved" shows for a moment as a note under the bar, and trouble (offline, not saved, an error with Retry and Discard) keeps its dot and words on a line of its own under the bar. A per-page width toggle is not built; width follows the side panel.
- **Floating formatting toolbar** — menu elevation, 12px corners (`{rounded.button}`), 36px buttons with an 8px gap (Bold, Italic, Link, Code, Highlight, plus "Issue" link), small pointer nub; active button on accent-soft; ARIA toolbar.
- **Selection** — accent 22% fill with 2px accent 22% ring.
- **Block handles** — only on tables, images, code blocks, attachments and video embeds (rule: EXPERIENCE.md → Block handle): 24 × 30px grip in a menu-styled tile at the left gutter, itself focusable; the hovered block gets a 1.5px accent 50% ring and accent glow. Text blocks never show a handle or any hover block control.
- **Slash menu** — menu surface, small-caps group headers, 26px icon tiles, mono shortcut hints; footer hint row "↑↓ choose · ↵ insert · esc close".
- **Code block** — `{colors.code-surface}`, `{rounded.menu}`, header with mono language pill (accent-soft), file name, "Copy"; syntax colors `{colors.syntax-keyword}`, `{colors.syntax-function}`, `{colors.syntax-type}`, `{colors.syntax-number}`, `{colors.syntax-comment}` (italic).
- **Table** — `{rounded.menu}`, 1px hairline, small-caps header row on code surface.
- **Image** — full readable width or natural size if smaller, `{rounded.menu}`, 1px hairline ring, optional muted 12.5px caption below; handle as above.
- **Attachment card** — `{rounded.menu}` row on `{colors.code-surface}`: 28px file-type tile in accent-soft, file name 14/600, mono size + type in muted ("14 KB · PDF"), ghost "Download". While its details load the meta reads "Loading…"; a file that is gone or not readable here keeps the card with name "Attachment", a disabled Download and a small muted reason below ("This file is gone or you don't have access to it.").
- **Upload in progress** — a muted 12.5px "Uploading {name}…" inline where the file will go; it becomes the image or attachment card when stored.
- **Upload refused** — a small menu-surface note (`{rounded.menu}`, menu shadow, max 280px) under the drop point or caret, text in `{colors.danger}` at 12.5px; it clears on the next edit or after a few seconds.
- **Video link embed** — 16:9 frame on `{colors.code-surface}`, `{rounded.menu}`, play glyph centered, title and mono host below; links only (uploads refused, FR-26).
- **Mermaid diagram** (FR-30) — a code block with language Mermaid. Its header adds a **Source / Diagram** pair of small buttons beside the language pill (the pressed one on accent-soft, `aria-pressed`). The diagram draws in the same sandboxed frame as the HTML preview (1px hairline, `{rounded.menu}`, height follows the drawing), themed from the current tokens (surface, ink, hairline, accent, accent-soft, code surface, UI font) and redrawn when the theme changes. While it draws, "Rendering diagram…", and if the script can't load, "Diagram could not load." with Retry, both in the HTML block's status style (muted 12px, Retry underlined). A source error shows an alert under the source: "This diagram has an error." in `{colors.danger}` 12.5px/600, the parser's message as plain mono text on `{colors.code-surface}`, and a ghost "Edit source" in edit mode. An empty block reads "Empty diagram" in muted text. History previews and diffs show the source only. No new colors.
- **Callout** — accent 7% fill, 22% inset ring, 28px accent-soft icon tile.
- **Toggle block** — disclosure chevron (`{colors.state-mark}`, rotates 90° when open) + summary line in prose style; children indented 24px on a 1px `{colors.guide}` line; collapsed shows the summary only.
- **Check list** — 15.5px; unchecked box 1.5px `{colors.toggle-off}` outline; checked box in accent with an `{colors.on-accent}` tick and the **special tick glow** (`glow-special.tick` / `glow-special-dark.tick`); unchecked boxes never glow; done text faint with strikethrough.
- **Inline link chip** (pages) — chip styling at 14px, `{rounded.chip-inline}` corners, document glyph, optional mono location.
- **Inline issue chip** (`issue-chip`; §3–4) — inserted with `/` → **Link to issue** (or the toolbar's Issue link): live 13px status icon + mono key + title on the chip fill. **Done state** (`issue-chip-done`): any issue whose status is in the done category turns the chip neutral (`{colors.kbd}` fill, 1px hairline, `{colors.muted}` ink), keeps the done tick without special glow, and **strikes the title through** (1.5px `{colors.faint}` line; the key stays unstruck). Measured: muted on kbd 5.07:1 light, 6.34:1 dark. Chip only: no embed/card block for issues in v1. The status glyph keeps the color of its category. A section link names its heading quietly after the page: faint mono, 11px, no box.
- **Link-to-issue picker** (§3–4) — slash-menu surface (`{rounded.menu}`, menu elevation): header tile + "Link to issue" + mono scope, small-caps "Issues" group, rows with status icon · mono key · title · project, active row in the active wash, done issues listed last with struck muted titles, footer "↑↓ choose · ↵ insert · esc close".
- **Caret** — 2px accent bar.
- **Backlinks panel** (§1) — small-caps "Backlinks N" label with accent icon; cards on group-header fill, `{rounded.card}`, status icon + mono key, title 14.5/650, status pill + due date; an overdue backlink takes the overdue tint + red date [ASSUMPTION: whether it also keeps a 3px danger edge; D7]. "Links out" section below with outbound link cards. Each list has its own full-width **All · Issues · Pages** segmented control above the cards. Each segment shows its count, including zero. Use the active wash and accent outline for the selection, with 30px segments and 44px hit areas. **Done issues** in Backlinks and Links out keep their place but strike the title through in `{colors.muted}` (1.5px `{colors.faint}` line) with the "Done" pill; struck muted on group-header fill measures 4.97:1 light, 6.41:1 dark.

### Settings

Reference: `mockups/key-settings.html`.

- **Settings level picker** (§1) — small-caps "Settings for", then a segmented breadcrumb-style picker Instance › Org › Workspace › Project; current level in the active wash + 1px accent ring, a project's key in an accent-soft mono pill (FEN-271). Each step is a 30px segment with a 44px hit area (44px tall on phone) with its tile and a small chevron; a level not chosen yet shows its name ("Workspace", "Project") in `{colors.muted}`. Long names end in an ellipsis, and the path wraps when it doesn't fit; on phone it sits below its label. Its menus are picker menus, with projects under a small-caps heading per workspace and their keys in mono.
- **Root access note** — one sentence of small text in `{colors.muted}` between the lead and the level picker, with no icon, box or close button. It wraps when the column is too narrow.
- **Section nav** — one segmented bar as wide as the column, 36px with 30px segments and 44px hit areas, the current section in the active wash with the accent outline (FEN-256): General · Theme, and Backup on the instance.
- **Control size** (FEN-272) — on desktop the level settings' fields, selects, buttons and preset chips are 32px, and list rows (statuses, issue types, labels, attributes) are 32px with 8px between them. From 599px down they keep `{spacing.touch-min}`. Dialogs and other screens keep their sizes. A section's help text uses the column's width, with `{spacing.3}` before the first control (FEN-273).
- **Image file control** (FEN-257) — the ghost button "Choose image"; the browser's own file control is never drawn. The Branding logo row is one line: logo tile, "Logo", Choose image, Remove logo, the tile as tall as the buttons. A theme image has its 46 × 30px thumbnail before the button, and the name of a chosen file that is not saved yet under it.
- **Setting row** (§1–2) — label (14/650) + help (12.5 muted); value field (`{rounded.control}`, 1px `{colors.control-border}`); right column: source tag / actions. **Own value**: accent 55% ring + 4px accent-soft halo, no tag. **Inherited**: value grayed (faint text, hairline ring, no fill) with a mono full-round **source tag** "From {level}". **Locked**: grayed plus lock glyph, tag "Locked by {level}". **Overridden**: own styling plus a muted "Overrides {level} · {value}" note and accent-text "Revert to inherited". Legend above rows: Set here · Inherited · Locked above. No tag for values defined at the current level.
- **Theme editor** (§3–4b) — paired Light and Dark columns, stacked on phones; presets as chips (selected: accent ring + halo); accent swatches 20px; range slider (4px track, 14px thumb with accent ring); cover thumbnails 46 × 30px. **AA warning**: `aa-warning` block with bold ratio, mono hexes, a solid warn-ink button for the corrected accent and a checkbox to keep the selected colors.
- **Theme preview** (§3–4) — a "Preview" button opens a **popover** (menu elevation, `{rounded.panel}`) showing a mini Today and mini board with the pending values, a Light/Dark segmented switch, and footer "Preview only · Discard · Apply to {level}". Not a persistent side panel.
- **Instance settings › Backup** — use the existing settings section, form fields, and inline status treatment. Show Local and S3 as destination choices, with Local selected initially. Keep S3 configuration in its own group, with labelled endpoint, region, bucket, optional prefix, and password fields. Show whether credentials are saved. Use the normal primary action for Start backup and keep status feedback next to it.
- **Instance settings › Version retention** — a General setting row with the resolved period as text and its description underneath. Keep the same label and spacing as other settings rows.
- **Audit log** — use the existing content box with a screen heading and a newest-first list. Use the document text tokens for event and actor names and the metadata tokens for timestamps and target details. Wrap event details on phones and keep the pagination action below the list.
- **Instance settings › Users** (§6) — drawn **as seen by root** (level picker on Instance only, hint "Signed in as root"); section nav General · Users · Organizations · Theme [ASSUMPTION: section list; E15 in EXPERIENCE.md]; title + helper + small primary button "Add user"; list on a `{rounded.menu}` hairline frame with a small-caps header row on code surface (User · Access · Actions); rows: avatar, name 13.5/650, mono handle, access dot + text, actions right—ghost "Reset password", `{colors.danger}` text "Deactivate". Root's own row (ink avatar disc "R" in `{colors.ink-title}`, accent-soft mono "You" tag, `@root`, "Instance admin", no row actions) is shown only to root, on the group-header tint (FR-12); every other row is a normal user.
- **Personal appearance (FEN-98).** The desktop menu uses the Light, Dark and System segments with the selected segment in the active wash. The phone avatar sheet uses three labelled radio rows with 44px targets and the same sun, moon and monitor icons. The rail icon shows the resolved light or dark appearance, including while following System.
- **Avatar menu** (FEN-178; `mockups/rail-options.html` Chosen design, state 3) — menu surface (`{colors.menu}`, `{rounded.menu}`, menu elevation, 6px padding) opened from the rail-footer avatar; placement: `components.rail-footer.open` (as wide as the rail, flush with its edges, just above the footer hairline, no caret, no open dot). Header: 34px avatar, name 13.5/650 over the mono `@handle` in `{colors.faint}`, then a separator. **Account** (small-caps label): "Profile & password" (person icon), "Access tokens" (key icon, count pill). **Preferences** (small-caps label): "Appearance" with a 3-way icon segmented control (Light sun · Dark moon · System monitor, each named for screen readers, the current one in the selected-segment style); "Safe mode" switch with the faint 11px note "Ignores custom themes and images"; "Single-key shortcuts" switch with the note "C, S, J, K without a modifier". A separator, then "Sign out" in `{colors.muted}` with a sign-out icon.

### Spine-only surfaces

Not yet rendered; compose from the atoms above [ASSUMPTION: visuals until rendered; D12].

- **Command palette (⌘K)** — centered menu-elevation panel, `{rounded.panel}`, labelled search field on top, result rows like nav items with a type icon, title, mono location/key, active row in the active wash; commands show their key caps right-aligned; a `>` prefix shows a small-caps "Commands" header. Full-screen sheet on phone. Built (FEN-79): 600px wide, 12vh from the top, at most 520px tall; a 42px field with a leading search icon (the search field's style); rows 36px with 9px corners as menu items, the active row in the active wash with the nav-active shadow; issue keys and locations in mono, locations faint and right-aligned; key caps per Key cap (kbd); a small-caps "Commands" header above the commands whenever results precede them; a faint footer hint row "↑↓ choose · ↵ open · esc close · > commands" above a hairline. Opens with a 160 ms fade and scale (none with reduced motion). Phone: full screen, no key caps or footer, 44px rows, and a Cancel button beside the field (touch has no Esc).
- **Search results** — list rows like Today rows: type icon, title, mono location, matching text excerpt in muted with the match in accent-soft highlight. Built (FEN-78): the screen uses the Activity screen's title and width; a 40px search field with a leading search icon; filter buttons like the activity filters (active ones take the active wash); rows of a 15px muted type icon, the mono key and the 600-weight title, a small muted "Issue · workspace · project" line, and the excerpt in `{colors.ink-2}` with `<mark>` in `{colors.accent-soft}` as in the editor. Hover and focus take the active wash; phone rows and filters are 44px tall; forced colors give the row a border and the mark the system Mark colors.
- **Activity feed** — timeline styling from the issue view; each entry: 26px avatar in `{colors.accent-soft}` / `{colors.accent-ink}` (14px agent spark badge at its lower right when applicable), actor label ("{user} ({client})") in `{colors.ink}` 650, verb in `{colors.ink-2}`, item chip (`{colors.chip}`, `{rounded.chip-inline}`, kind glyph in `{colors.faint-mark}`, issue key in mono `{colors.muted}`; struck through in `{colors.faint}` when the item is in the trash), mono time in `{colors.muted}` at the right; rows split by `{colors.hairline}`; a ghost Revert icon button (32px drawn, 44px hit area) at the end of the row, centred on the first line, with the accessible name and hover/focus tooltip **Revert…**, when the entry can be reverted, or the expired note in `{typography.small}` `{colors.muted}`. Filter bar of ghost buttons on top; an active filter takes the active wash (`{colors.wash-active}`, `glow-subtle` nav-active, `{colors.active-ink}` 650). The Activity screen uses the readable width (expanded) with the page title in `{typography.display-page}`. Comment text in an issue is 14.5px with a line height of 1.6.
- **Activity panel** — the same feed over the right of the content box: `{colors.menu}` surface, `shadow-menu`, `{rounded.panel}`, inset by the frame margin top, right and bottom, `min(400px, 100vw − 2 × frame margin)` wide, padding 16px; head row: small-caps "Activity" title, "Open full page" text link, close icon button. On phones it is full height and full width with square corners, stacked above the rail sheet and its scrim. In the panel and on phones the filters collapse to one **Filters** ghost button opening a bottom sheet (`{colors.menu}`, 26px top corners, `shadow-menu`, at most 80vh, filters stacked at 44px).
- **Rail nav item** — 44px row, 15px/550 label in `{colors.ink-2}` with a 16px glyph in `{colors.faint-mark}`, `{rounded.control}`; the current one takes the active wash and an accent glyph. The Activity row has a 28px icon button at its right that opens the Activity panel (accent glyph while open).
- **History panel** — right-side panel on the editor/issue (side-panel width), version rows with mono version number, author label, time; selected version previews in the main column; "Restore" small primary button.
- **Version comparison** (`version-diff`) — bar with the version's facts, Restore and Back to current; then a Diff / Preview segmented control and a "Compare with" menu trigger styled as a ghost button. The diff sits on the surface with no frame: a summary line with a pill per count in its fill; the title in the preview title style; status and folder as pill chips (icon + name), old on the removed fill (struck) → new on the added fill; then the page body as read. Added text: accent-soft fill with a 2px underline in the added mark. Removed text: danger-soft fill with a 2px line through in the removed mark. Formatting only: blue fill with a 2px dotted underline; its words in a menu-surface tooltip under the line on hover and focus. Changed blocks carry a 3px rounded bar in the margin in the mark color of what happened; added or removed table rows are filled instead; a block setting or an added or removed image or divider is named by a small pill.
- **Edit control** (`edit-toggle`) — a text button like Save version (no box, mono, key cap first): `E` Edit, `Esc` Done. Back and the issue arrows match it. Phone: Edit is in the "⋯" menu; Done is in the item bar while editing; no key caps, 44px targets.
- **Item bar** (`item-bar`, phone only; FEN-263, FEN-269) — one line, edge to edge, that stays at the top. Issue: Back · Previous / Next issue · position; page: the location in mono, shortened with an ellipsis. Then the save dot, Done while editing, the "⋯" menu (44px rows: Edit, Save version, History with a check while it is open, and Move to trash… for who may) and the side panel toggle. It fits 320px. The issue's key line is under it, above the title.
- **Trash** — list rows with item glyph, title, mono original location and deletion time, ghost "Restore" and `{colors.danger}` text "Delete permanently". Built for containers (FEN-59), in Settings: a small-caps "Trash" section title and help, then rows with the name in 600 weight over a mono hint ("1 issue · deleted by root just now"). The buttons are a ghost "Restore" and the `btn-danger` control (hairline frame, `{colors.danger}` text) "Delete permanently…". On phone the buttons wrap below the text. The confirmation is the standard dialog with a "Type {name} to confirm" field. The level's own "Delete {level}…" uses the same danger control under a "Delete {level}" section.
- **Members & access tokens** — settings rows; tokens show name, mono "last used", and a `{colors.danger}` text "Revoke".
- **Shortcut list** (`?`) — menu-elevation panel, `{rounded.panel}`, small-caps groups (Navigation, Issue, Editor), rows of action + right-aligned key caps; a note line about the Single-key shortcuts switch. Built (FEN-79): the dialog surface, 440px wide, titled "Keyboard shortcuts" with a close button; groups by screen (Anywhere, Navigation, Issue list, Issue, Page and issue) with small-caps headings; 30px rows, alternative keys joined by a faint "or". Built (FEN-80): a muted small note under the title links to the switch ("Turn them off" / "Turn them on"); with the switch off, rows whose keys are all character keys show a faint "Off" and struck-through faint key caps, and rows with an arrow alternative show only the arrow. The switch on the Accessibility page is a labelled check box.
- **Confirmation dialog** — over `{colors.scrim}`, which always darkens the app behind it; menu-elevation panel, `{rounded.panel}`, title 15/700, body muted, ghost "Cancel" + primary or `{colors.danger}` text action; names what will be lost.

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
| Card | `{colors.box}`, radius ≥ `{rounded.box}`, box elevation; "Welcome back" [ASSUMPTION: card heading; D21] + "Sign in to continue", center-aligned |
| Fields | Username, Password: 48px, `{rounded.control}`, 1px `{colors.control-border}`, leading icon, visible labels; password reveal is a 32px icon button with a 44px hit area |
| Button | full-width `login-card` button "Sign in to Nucleus" with `glow-special.button` / `glow-special-dark.button` |

- **After sign-in** (`sign-in-transition`; §5–6) — the button immediately shows “Signing in…” while the request is pending. On success, a deeper mint fill sweeps across the button only, then the whole screen fades into the branded loader on the bare app room; the button never expands or morphs. Fill colors, label ink and bounds: `components.sign-in-transition`; sequence and timings: EXPERIENCE.md → State Patterns → Sign-in success and Motion.
- **Errors** (§3) — invalid credentials and the rate-limit lockout share one quiet inline slot under the fields (`{typography.small}`, `{colors.danger}`); behavior in EXPERIENCE.md → State Patterns.

### First-run wizard

Reference: `mockups/key-first-run.html` §1–4b.

Uses the app's own frame (L1 Mist / Nucleus Dark room, single centered 820px content box), not the login split. Mark + wordmark and a three-step stepper in the box header; no rail, no watermark. The login's **Light / Dark / System** switch sits **top-right of every wizard screen** (24px top / 26px right inset). Footer: ghost "Back" left, primary action right. The **create-first-organization** step adds a quiet **"Skip for now"** text button (13.5px/650 `{colors.muted}`, no ring) just left of Continue. Between steps the branded loader replaces the box content while the box keeps its size (flow and timing: EXPERIENCE.md → First-run wizard). Every frame is rendered in light and dark with no new tokens. Field errors use the login's inline error slot under the field. Remaining wizard visuals and copy [ASSUMPTION / DRAFT; E16 in EXPERIENCE.md].

## Do's and Don'ts

| Do | Don't |
|---|---|
| Use jade only for what is live: active, primary, done | Use accent for decoration, borders on idle content, or large fills |
| Mark Tab and arrow navigation with the thin focus line on controls and rows | Mark clicks, taps, shortcuts or large areas, or add a glow to the focus line |
| Draw control boundaries in `control-border` / `toggle-off` (≥ 3:1) | Use `control-ring` or `hairline-strong` as the only edge of an input, switch or check box |
| Use `accent-text` for jade text on box / menu, `accent-ink` on tinted surfaces | Set text in `accent` on white, or `accent-text` on tints |
| Use `faint` for tertiary text; `faint-mark` only for decorative glyphs; `state-mark` for chevrons and folder state | Set any text or state cue in `faint-mark` |
| Pair every status color with its category glyph shape | Tell statuses apart by color alone |
| Put dark `on-accent` ink on the mint button in both modes | Put white text on the mint or jade gradients |
| Mark overdue with the row tint plus a red due date | Add red edges, pills, red titles or red keys to overdue items |
| Put issue keys, dates, counts and source tags in mono | Set titles or prose in mono |
| Use the subtle title gradient on surface titles only | Gradient-fill headings inside pages, labels or body text |
| Keep the NUCLEUS watermark on Today only, behind content | Show the watermark on other screens or let it cross interactive content |
| Reserve **special** glow for primary CTAs / New issue / FAB, quick-add, the completion tick and celebration | Special glow on nav items, chips, cards or general UI; glow around text blocks or whole panels |
| Float rail and content box as two elevated boxes over a tinted room | Use gray drop shadows or frosted glass |
| Show block handles only on tables, images, code blocks, attachments and embeds | Show handles, hover controls or block borders on text blocks |
| Give every control a 44px hit area | Draw targets that sit closer than their hit areas allow |
| Draw project color as dots and small tiles from the curated palette | Paint large areas in project colors or use free-picked hues by default |
| Use small caps (+0.14em) for short section labels | Use small caps for sentences or buttons |

## Appendix — Themes (per-level overrides)

Themes are token overrides applied through the settings cascade instance > organization > workspace > project (FR-72), each with a light and a dark value (FR-73). Themeable tokens:

| Theme control | Tokens it overrides |
|---|---|
| Preset | whole theme set (shipped: **Nucleus Light** = L1 Mist, **Nucleus Dark** = default dark, plus dark presets Deeper, Graphite, Ink, Obsidian, Slate, Warm charcoal; listed under Presets below) |
| Accent | `accent`, `accent-text`, `accent-ink`, `accent-soft`, `focus-ring`, `active-*`, `chip*`, `button-primary-*`, `tile-*`, `title-end`, `watermark`, `backdrop-glow-*` (derived from accent with contrast checks; `focus-ring` must stay ≥ 3:1 on box) |
| Font | `typography.*.fontFamily` (system by default, with bundled Inter, Source Sans 3 and IBM Plex Mono) |
| Density | `spacing.*` (Airy / Compact); Compact tightens desktop spacing and preserves `touch-min` |
| Radius | `rounded.box` (smaller radii scale with the box radius) |
| Cover image | workspace cards and project overview headers, with an opaque surface behind project text |
| Background image | the room (`backdrop-*`) |
| Branding (FR-74) | Organization and workspace logos, project logo when allowed. The desktop and phone header use a 32px tile with {rounded.control} corners and a 2px {colors.accent} edge. Contain the image without cropping. Use an initial in {colors.on-accent} on {colors.accent} when unavailable. |

Not user-overridable: `danger*`, `overdue-*`, `warn-*`, status colors, syntax colors, `control-border`, `toggle-off`, `state-mark`. Each shipped preset defines its own boundary values. **Safe mode** (FR-77) forces the built-in Nucleus Light / Nucleus Dark tokens regardless of any level. The avatar menu and sheet show a 30 × 18px switch with the checked state exposed to assistive technology. Header logos fall back to initials and both cover and background images disappear.

**Presets** (FR-75). Every preset is a full light + dark token set. Each dark preset pairs with Nucleus Light (L1 Mist). Mint accent and status / signal tokens are shared; surfaces, the text ramp and the control boundary are per preset. Source: `mockups/dark-themes-v2.html`; picker in `mockups/key-settings.html` §4b. **Control** is the preset's control-boundary color (its `control-border-dark` / `toggle-off-dark`, ≥ 3.0:1 on box and card); **Faint** is its tertiary ink; **Min text** is the worst text ratio across box, card, menu and the overdue tint on a card.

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
| D12 | Visuals for spine-only components (changed-item notice, ⌘K palette, activity feed, trash, history, search results, members, shortcut list, confirmation dialog)—render key ones before build. | Build |
| D15 | `faint` is close to `muted`: keep both, or merge faint into muted? Confirm the `faint-mark` split for decorative glyphs [ASSUMPTION]. | Tokens |
| D21 | Login card heading: confirm "Welcome back" (the subline and button label are approved). | Login |
| D23 | Visuals for the AI-tag and Non-AI (lock) badges in the KB tree beyond the AI spark. | KB tree |

Closed questions and their decisions are in `.memlog.md`.

### Phone command access (FEN-93)

The workspace avatar sheet puts **Command palette** before Switch, using the sheet’s menu row and touch target. The palette fills the viewport below 600 CSS px. Keep Cancel beside the field, use the touch minimum for results and omit keyboard hints. [Phone acceptance](PHONE-PARITY.md) covers the sheet, palette and shortcut list.
