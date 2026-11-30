# SVG lockup accessibility and UX review

## Findings

### P3 — Reference lockup glows shrink with the new SVG group transform

In `mockups/logo-n-options.html` the `.sm.cl` and `.sm.cd` rules at line 23 define their drop shadows in CSS pixels. At HEAD these rules apply to the outer 22px/36px mark SVGs. The replacement lockups apply those same classes to `<g>` elements inside an SVG, and scale the groups by 22/48 and 36/48 respectively (line 89 contains the generated examples). The group transforms therefore scale the filter too: the rail's light 1px offset / 2px blur becomes approximately 0.46px / 0.92px, and the dark 3px blur becomes approximately 1.38px. This weakens the glow in all 32 rail/login reference lockups, contrary to the requirement that these examples retain their prior appearance. Apply the filter in viewport coordinates or compensate for each group scale.

### P3 — Fixed text lengths distort the wordmark when system fonts differ

`web/src/ui/Logo.tsx:64-77` forces all instances of each variant to exactly 72, 104 or 135 units with `lengthAdjust="spacingAndGlyphs"`. The previous HTML wordmark sized itself to its actual system font and tracking; the new version horizontally scales the letters as well as spacing. For example, measuring the macOS system black face with the configured sizes and tracking gives about 75.8px for the standard 13.5px wordmark, versus the forced 72px (about 5% narrower), and about 106.6px for login versus 104px. Other supported platform fallback faces can differ more. The reference examples likewise fix 72px and 130px in the generated SVGs. This changes the letterforms and typography the spec says to preserve, rather than just reserving sufficient space. Avoid glyph scaling or demonstrate that chosen font/width combinations preserve appearance across target platforms.

## Checked and limitations

- Nondecorative app lockups expose one `role="img"` with accessible name `Nucleus`; the branded loader is hidden and still calls the separate loading announcement. Reference lockups also have one named image apiece. The login region already had its own Nucleus label before this change.
- The existing forced-color mark rules remain in place and the new wordmark has `CanvasText`; the core/halo animation selectors still match after nesting, and the reduced-motion overrides remain in place. No new accessibility defect was established by source inspection.
- Playwright browser rendering could not be checked: Chromium failed to launch under the sandbox with a macOS MachPortRendezvous permission error. Font width values above are from AppKit measurements of the system font, not a screenshot or cross-browser test. Forced-colors, reduced-motion, layout/clipping and the shadow change need browser confirmation.
