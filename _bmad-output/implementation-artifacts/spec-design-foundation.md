---
title: 'Design foundation: tokens, Core N logo and branded shell'
type: 'feature'
created: '2026-11-26'
status: 'done'
route: 'oneshot'
review_loop_iteration: 0
context:
  - '{project-root}/_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md'
  - '{project-root}/_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md'
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** The web app's `tokens.css` holds a handful of guessed colors, the favicon is a placeholder, and the shell ignores DESIGN.md. Every later UI story needs the real token set and the Core N logo to build on. The owner asked to apply the Nucleus logo and every design decision in the UX folder before the build continues.

**Approach:**
- **Tokens:** transcribe DESIGN.md's front-matter tokens (colors, typography, rounded, spacing, elevation and glow recipes) into `web/src/ui/tokens.css` as CSS custom properties with the DESIGN.md names. Nucleus Light goes under `[data-theme='light']` and Nucleus Dark under `[data-theme='dark']`. With no stored choice the theme follows the system (`prefers-color-scheme`), and dark is the default when the system expresses none. Every `-dark` token becomes the same property name inside the dark block.
- **Logo:** build the Core N mark exactly per `components.logo-mark` (48u grid, path, gap mask, core and halo, light and dark gradients, mark shadow) as a React component `web/src/ui/Logo.tsx`. Build the app icon per `components.app-icon` as `web/public/favicon.svg` and `web/public/app-icon.svg`. Add the NUCLEUS wordmark lockup per `components.wordmark` (clear space per spec).
- **Shell:** restyle the placeholder shell to the design: the room backdrop (gradients and glows per Colors), one floating content box (`rounded.box`, box elevation), the mark-plus-wordmark lockup, the brand line "Your work has a home", and the server status in mono. Type, spacing and radii come only from tokens.
- **Rules kept:**
  - reduce-motion honored
  - focus indicator per `components.focus-indicator`
  - forced-colors drops glows
  - no external font or asset loads
  - stylelint still bans literal colors outside `tokens.css`
  - the Playwright smoke still passes on desktop and phone-touch, with the phone layout below 600 px
- **Out of scope:** dark presets N1–N6, the themes cascade, real screens (Today, KB, issues, login), PWA manifest PNGs.

</frozen-after-approval>

## Implementation Notes

- **Token naming.** Colors keep their DESIGN.md names (`--box`, `--accent-text`). Each `-dark` token is the same property name in the dark block. Other groups get a prefix: typography as `--type-<style>-size|weight|line|tracking` plus `--font-title|ui|mono` (the system stacks from DESIGN's Typography comment), radii as `--rounded-*`, spacing as `--spacing-*`. Recipes go under names that can't collide with color names: `--room` (backdrop gradients and glows), `--shadow-box|card|menu` (Elevation table), `--shadow-special-*`, `--border-special-field`, `--filter-special-tick` and `--shadow-avatar` (glow-special and avatar-glow), and `--shadow-subtle-*`. Recipes are declared inside each theme block, so a nested `[data-theme]` resolves them again. The dark box and menu recipes use the black alphas from `mockups/key-today.html` (`#000000E6`, `#000000D9`, menu mint `#3BE8B533`), because DESIGN only says "black 90%" and "deep shadow + faint mint glow". Lifted elevation is left out: DESIGN gives no values for it.
- **Cascade.** `:root, [data-theme='dark']` holds Nucleus Dark, so dark is the default before any JS runs. `[data-theme='light']` comes after it, because the selectors have equal specificity. Each block resets the other theme's unpaired tokens to `initial`. This stops them leaking through `:root` or a nested theme: dark-only `--phone-surface` was showing up in light until this reset. The reset lists match DESIGN's "Unpaired tokens". `app-icon-*`, the focus width and offset, and the logo mask fills are theme-neutral and live in `:root`.
- **Added tokens beyond DESIGN names.** `--logo-shadow` (jade 32% `#0E9F8C52` / mint 38% `#3BE8B561`), `--logo-shadow-filter`, `--logo-halo-opacity` (0.24 / 0.32), `--watermark-opacity` (0.07 / 0.055), `--logo-mask-keep|cut` (luminance mask fills, so no literal colors appear in `logo.css`) and `--focus-width|offset`. All come from values stated in DESIGN `components.*`.
- **Theme selection** is in `web/src/ui/theme.ts`, which `main.tsx` calls before render. It uses the stored choice (`localStorage['nucleus.theme']`, `light|dark`), then the system (`prefers-color-scheme: light`), then dark. It follows system changes while no choice is stored. `setThemeChoice` is ready for the future theme button and Appearance setting (FR-76 will move storage server-side). Chromium reports "no preference" as light, because the CSS spec dropped `no-preference`. So the dark fallback only applies when `matchMedia` is unavailable. It is unit-tested, not tested in e2e.
- **Logo** is in `web/src/ui/Logo.tsx` and `logo.css`. It reproduces the N3 geometry exactly. A single gradient's stops take `--logo-*`, so the mark follows the theme with no second gradient. Ids come from `useId`, so several marks can share a page. The core glow (`drop-shadow 0 0 2.4px`) and the mark shadow are CSS filters on SVG elements, so their lengths are in mark units and scale with size, as in the mock. The mark is `aria-hidden` unless it gets a `label`. Under forced colors it becomes single-color `CanvasText`, with no halo and no glow (the logo-mark `mono` rule). No `mono` prop was added: nothing needs it yet.
- **Lockup.** `Lockup` puts a 22px mark (the rail and wizard size) beside the wordmark set in `typography.wordmark`. Clear space is 0.25 × size (minimum 4px) around and 0.4 × size between mark and wordmark. The DOM text stays "Nucleus" so screen readers say the word, and CSS uppercases it. The `h1` wraps the lockup, so the existing heading assertions still hold.
- **App icon.** `web/public/app-icon.svg` uses the 180/48 parameters (64%, stroke 7.5, gap 8.4, core 4.8, halo 7.6). `favicon.svg` uses the 16px parameters (86%, stroke 10, gap 9.2, core 5.8, halo 8.2). These are static files with literal colors, since `public/` is outside stylelint. Glows use `feDropShadow` with stdDeviation equal to half the CSS blur radius, so they also render when the file is used as an `<img>`. No 32px-specific SVG and no `apple-touch-icon` link were added: Safari needs a PNG there, and PNGs are out of scope.
- **Shell.** The room fills the window, inset by `frame-margin`. One content box uses `rounded.box`, `--shadow-box` and `box-pad-y` × `box-pad-x`. The header holds the lockup on the left and the brand line on the right, set like the login eyebrow (label-caps in `accent-ink`). The server status is set in `meta-mono`. Below 600px (`@media (width < 600px)`) the margin, radius and shadow go away, padding becomes `phone-margin`, and the dark surface becomes `phone-surface` (light keeps `box`). Focus uses a global `:focus-visible` with a 2px `focus-ring` outline and a 2px offset; under forced colors the outline uses `Highlight` and the box gets a `CanvasText` border. Every glow and shadow recipe is set to `none` under `forced-colors: active`. Reduce motion: the box entrance animation is skipped when `useReducedMotion()` is true. MotionConfig `reducedMotion="user"` is kept.
- **Known gap.** The theme is applied by the module script, so a system-light user can see one dark paint of the html background before JS runs. Fixing that needs either an inline script in `index.html` or a second copy of the light block under `@media (prefers-color-scheme: light)`. I deferred it to keep one source of values.
- **Tests.** Added `theme.test.ts` (precedence, unknown stored value, system changes, no-matchMedia fallback to dark) and `Logo.test.tsx` (geometry, unique ids, accessible name, clear space). New e2e checks: theme follows the system; a stored choice wins (box computes to white); the lockup and brand line render and the status is monospace; the 14px frame margin applies on desktop while the phone-touch box sits at x = 0 at full width; and both icons are served. Results: `make lint`, `make test` and `make build && make e2e` (20/20, desktop and phone-touch) all pass.
- **Review fixes (main session).** `public/theme-init.js` is a same-origin classic script in `<head>` that sets `data-theme` before first paint (no dark flash; CSP-safe, unlike an inline script), plus `<meta name="color-scheme">`. `theme.ts` reads `localStorage` through a guarded accessor. The lockup no longer pads itself: the container keeps the clear space, so the lockup aligns with the content edge. Under forced colors the box edge is an inset outline, not a border.

## Review Triage Log

- Dark flash before the module runs — medium; real for system-light users. Patched: `theme-init.js` + `color-scheme` meta.
- `localStorage` getter throwing blanks the page — medium; the getter was read outside the `try`. Patched, with a test.
- Untested theme fallbacks — low; patched together with the fix above (getter throws, setter stores and clears).
- App icon partial: no 32px variant, no apple-touch PNG, no manifest — low; PNGs and the PWA manifest are out of scope in the intent. Rejected.
- Icon SVG colors duplicate the tokens — low; static files, rarely changed. Rejected.
- README overstates the literal-color rule — low; one sentence. Patched.
- Focus offset not surface-colored — false; focusable elements sit on the box, so the offset gap shows the surface. Comment reworded.
- Lockup padding misaligns the brand — low; visible 5.5px offset in the screenshot. Patched: no self-padding.
- e2e repeats token values and branches on viewport — low; works today, and the rework adds churn. Rejected.
- Forced-colors border changes layout — low; one-line correction. Patched: inset outline.
- No cross-tab theme sync; setter has no caller — low; nothing sets the theme yet. Rejected (revisit with FR-76).
- README: `make e2e` needs a build first — low. Patched. No license section — owner decision, not invented.
