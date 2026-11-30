---
title: 'FEN-25–29: Focus dot, bracket shortcuts, list keys and clean sign-in fields'
type: 'feature'
created: '2026-11-30'
status: 'done'
baseline_commit: '235b0b0658f0903061c9cb06a87f1e0ba93418cc'
route: 'dispatch'
review_loop_iteration: 0
context:
  - '{project-root}/_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/EXPERIENCE.md'
  - '{project-root}/_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/DESIGN.md'
---

<frozen-after-approval reason="human-owned intent — do not modify unless human renegotiates">

## Intent

**Problem:** Keys pressed after a click draw a green line around the whole content box, focus is shown with boxes everywhere, the project list has no keyboard movement, and password managers colour the sign-in fields and leave their icons over the loading screen. The owner also wants `[` and `]` for the panels.

**Approach:** Replace every focus outline with one small glowing green dot, add list movement, and keep the sign-in fields clean for any password manager. One commit pushed to `origin/main`; no deploy.

## Boundaries & Constraints

**Always:**
- `[` toggles navigation and `]` the side panel, under the same rules as `L`/`R` before, which stop working.
- No outline anywhere in the app, sign-in page included. The dot sits just left of the focused button, link, field, check box, menu item or row. Large areas show nothing.
- The dot shows for keyboard use, for the issue just returned from, and after mouse clicks only while the pointer-focus setting is on. The editor's keyboard marker and the title underline become the dot.
- Project list: `↑`/`↓` and `J`/`K` move, `Enter` opens; not while typing or with a menu open.
- Filled sign-in fields look like typed ones in both themes.
- No password manager's icon shows on a sign-in or setup field, or stays after sign-in, whatever the manager. Filling keeps working and a list opened below a field stays.

**Never:** mark fields as ignored by managers; remove the New issue box's green border or red error borders; change server behaviour; deploy.

## I/O & Edge-Case Matrix

| Scenario | Input / State | Expected Output / Behavior | Error Handling |
|----------|--------------|---------------------------|----------------|
| Blank click then key | Content box focused | Nothing drawn | N/A |
| Tab to a control | Keyboard | Dot beside it, following scroll; hidden when covered or off screen | N/A |
| Mouse click | Setting off / on | No dot / dot | Setting unreadable: off |
| List keys | `J` with nothing marked; at the last row | First issue; stays | Pending rows skipped |
| Manager icon | Beside the input, floating over it, or in a shadow host | Hidden, also during loading | No hit testing: nothing happens |
| Manager list | Opens below a field | Stays | N/A |

</frozen-after-approval>

## Code Map

Paths under `web/src/`.

- `ui/shortcuts.ts` (`usePanelShortcut` key type, `useShortcuts` matches `e.key`), `ui/PanelToggle.tsx`, `AppFrame.tsx`, `features/kb/PageScreen.tsx`, `features/issues/IssueScreen.tsx`.
- `App.tsx` `PreferenceFocus` -- sets `data-input-modality`, `data-pointer-focus`, `data-pointer-focused` on `<html>`; reuse these.
- `ui/shell.css` ~140-205 -- global focus rules. Outline rules also in `auth.css`, `settings.css`, `links.css`, `history.css`, `issues.css`, `editor.css` (focus, selected divider, active block and chip), `kb.css` (open avatar), `controls.css`/`history.css` forced-colors selected segment. Forced-colors panel edges are not focus: keep.
- `features/issues/ProjectScreen.tsx` -- rows `.issue-row-line > a.issue-row-main`; return focus via `takeReturnFocus`.
- `features/auth/Field.tsx`, `auth.css` -- every username and password field. Password fields exist only in `Login.tsx` and `Wizard.tsx`. Login stays mounted under the sign-in overlay (`inert`).
- Norton (verified from its package): `div[id^='password-manager-field-styling-divId']` inserted after the input, `z-index` 2147483646.
- CSP `style-src 'self'`: no inline style attributes from app code (CSSOM property writes are allowed).
- Tests to update: `e2e/pointer-focus.spec.ts`, `editor.spec.ts` ~173, `content-layout.spec.ts`, `ui/shortcuts.test.tsx`.

## Tasks & Acceptance

**Execution:**
- [x] `ui/shortcuts.ts`, toggles -- `[`/`]` replace `L`/`R` (FEN-25).
- [x] `ui/FocusDot.tsx`, CSS -- one dot follows focus; all outlines removed; selected editor objects and the open avatar marked without outlines (FEN-26).
- [x] `ProjectScreen.tsx` -- row movement and the returned-issue mark (FEN-27).
- [x] `auth.css`, `shell.css` -- autofill and manager fill colours neutralised (FEN-28).
- [x] `features/auth/fieldOverlays.ts`, `Field.tsx`, CSS -- hide whatever a manager draws on a field, by position (FEN-29).
- [x] Unit and browser tests for the matrix; design pass; UX spines and memlog.

**Acceptance Criteria:**
- Given any of FEN-25 to FEN-29, when checked on desktop and phone in both themes, then its criteria hold.

## Implementation Notes

- The owner approved the approach in chat (all option A/B choices recorded above), so no second checkpoint. Several goals are kept in one spec, as the owner asked for one push.
- Implemented in the orchestrating session; subagents are used for the review layers.
- Design pass (screenshots, both themes, phone): the dot covered a neighbouring button's text in the top row and a menu item's icon; it now goes under a crowded control and on a menu item's edge.
- The autofill look is verified by forcing `:autofill` through the browser's debugging protocol; password managers are verified with stand-ins that add what real ones add, not with the extensions themselves.
- Windows high-contrast panel edges moved from `outline` to `border`, so no style sheet declares an outline (`ui/noOutline.test.ts`).

## Spec Change Log

## Review Triage Log

Verdict, then evidence and route.

- Blind 1 / Edge 7, `[` `]` need AltGr, Option or Shift on some layouts: low; real; rejected, the intent keeps the old modifier rule and the owner was told before approving.
- Blind 2 / Edge 8, arrows swallowed at the ends and outside the list: medium; patched (a handler that returns false leaves the key), test added.
- Blind 3, `ArrowDown` on a status button opens its menu: low; rejected, standard menu-button behaviour.
- Blind 4 / Edge 10, window switch drops the returned-issue mark: low; confirmed by reading; patched, test added.
- Blind 5 / Edge 12, tall editor loses its dot when scrolled: medium; patched (first line showing).
- Blind 6, some tabbable things show nothing: low; patched for video frames; scrolling code and tables are large areas, which show nothing by intent.
- Blind 7 / Edge 3 / Gap other, selected objects invisible in forced colors: medium; patched, test added.
- Blind 8, object markers differ from the dot and sit tight: low; ring added; spacing and the two marks while editing rejected, cosmetic.
- Blind 9 / Edge 13, "under" position unchecked: low; patched for tall and off-screen cases; the rest rejected.
- Blind 10 / Edge 2 / Gap 2, open avatar lost its mark: medium; patched with a dot (a ring would be an outline), docs and test updated.
- Blind 11, documents contradict the behaviour: low; patched.
- Blind 12 / Edge 5, a manager's list in the icon's element stays hidden: medium; patched (marks are re-examined), test added.
- Blind 13 / Edge 6, detection misses some placements: low; probe widened to three heights and over the reveal button; left-side and click-through icons stay undetected, recorded in the issue.
- Blind 14, other extensions over a field are hidden too, React keys assumed: low; accepted by the intent for fields; test added that nothing of the app is marked.
- Blind 15, Safari buttons hidden app-wide: low; patched (sign-in fields only).
- Blind 16, watchers do continuous work: low; dot loop now stops when nothing is marked; typing latency equals the previous release (p95 16 to 17ms measured on both).
- Blind 17, forced-colors borders shift layout by 1px: low; rejected, high contrast only and outlines are excluded by the intent.
- Blind 18, leftover comment and test wording: low; patched. Outline test scans style sheets only: rejected.
- Edge 1 / Gap 1, outline test read emptied sheets: high for the guard; confirmed; patched, proven with a planted outline.
- Edge 4 / Gap other, a wrapper around an input would hide it: high (blocks sign-in); patched in the rule and the probe, test added.
- Edge 9 / Gap other, list keys from a pending or failed row jump to the top: low; patched, test added.
- Edge 11, reveal button shows the field's dot: medium; patched, test added.
- Gap 3, selected-object markers untested: patched. Gap 4, wizard choice dot untested: patched. Gap 5, shadow-tree timer untested: patched. Gap 6, filled text colors untested: patched. Gap 7, list keys on unsaved rows untested: patched.
- Gap 8, forced-colors selected segments untested: low; deferred.
- Cleanup review: dot lost on tall controls, arrows screen-wide, manager list hidden: as above, patched; AltGr: as Blind 1.

## Design Notes

- One positioned element, not per-component pseudo-elements: it works on inputs, menus and rows alike. Anchor on the field box for sign-in fields and on the whole row for list rows.
- Manager icons: no list of brands can be complete. Hit-test the end of each field; anything React did not render that is there, but not across the field or below it, is an icon. Mark it hidden so it stays hidden after navigation.

## Verification

**Commands:**
- `make lint && make test && make build && make e2e` -- expected: all pass.
