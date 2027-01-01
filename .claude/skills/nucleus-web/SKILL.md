---
name: nucleus-web
description: The Nucleus standard for the React and TypeScript web app - folder boundaries, components, server state, API types, CSS and Storybook, with an example component to copy. Use before writing, changing or reviewing code or styles in web/src. For tests also load nucleus-test.
---

# Nucleus web standard

Runs the same way on Claude Code and Codex (Cursor later). It applies to new
and changed code; old code moves over in its screen's refactor, not in
passing. A rule marked *not enforced* has no automatic check yet: follow it
anyway. One marked *not built* needs something that doesn't exist yet.

How a screen looks and behaves is in `DESIGN.md` and `EXPERIENCE.md`; this
skill is about the code.

## Keep

- React, TanStack Query and Router, TipTap, Radix and Vite. No new runtime
  dependency without the owner's agreement.
- Server state goes through `web/src/data`. Components never call `fetch`.
  Enforced by oxlint. `useAudit` in `data/audit.ts` is a small query hook to
  copy.

## Folders (enforced)

| Folder | Holds | Imports from features |
| --- | --- | --- |
| `ui` | Shared components and tokens | None |
| `data` | Server state, the command queue, API types | None |
| `editor` | The document editor | None |
| `features/<name>` | One screen area | Only what another feature's `index.ts` exports |

- `web/src/boundaries.test.ts` checks this with the unit tests. It reads every
  import, type import, re-export, `import()`, CSS `@import` and `composes`, and
  names the file, line and import that breaks a rule. It refuses
  `import.meta.glob`. Test files are left out, and so
  are `main.tsx`, `App.tsx`, `router.tsx` and `sheets.ts`, which put the app
  together.
- The same test refuses import cycles inside `data`, type imports included, and
  names the cycle. Move what both files need into a file of its own.
- When a boundary fails: move the shared piece to `ui` or `data`, or pass it in from
  outside (`Shell` takes the palette as a prop). If it belongs to the other
  feature, export it from that feature's `index.ts` and import the folder
  (`from '../history'`).
- An `index.ts` exports only what another feature uses. Don't make two
  features import each other (*not enforced*).
- `KNOWN` in the same file lists violations that wait for a larger refactor,
  each with its reason. It is empty, and may only get shorter: an entry that no
  longer matches fails too. Don't add one without the owner's agreement. There
  is no such list for cycles.

## Components (*not enforced*)

- A component does one job. Past about 200 lines, split it: data loading in a
  hook, each region in its own component.
- Prefer composition (`children`, slots) to a growing list of on/off props.
  Two modes that share parts are two components that share parts.
- `useEffect` is for synchronising with something outside React. Compute what
  you can while rendering; don't store it in state.
- No `any`. A cast through `unknown` needs a comment saying why.

## API types

- The types of API responses are generated from the Go structs into
  `web/src/data/api.gen.ts`. Never edit that file, and don't write a response
  type by hand: run `scripts/dev.sh api-types` after a Go change. `make lint`
  fails when the file is out of date.
- For a new response, list its Go struct in `tools/apitypes/config.go`. A body
  the server writes from a map gets a struct in `tools/apitypes/bodies`.
- A closed list of values (a status, a role) is a union made from the Go
  constants: add it to `Unions` there, and to `Fields` when the Go field is a
  plain string. Don't retype the values in the web app.
- A list is `| null` unless `NonNil` names it, because Go sends a nil slice as
  `null`. `TestAPITypes` in `internal/adapter/http` checks each claim against
  real responses.
- Rows the app itself builds, and request bodies, stay handwritten; derive
  them from the generated type (`Omit`, `Pick`) where they share fields.

## CSS

Styles live in CSS Modules (*not enforced*).

- `X.module.css` sits next to `X.tsx`, imported as `styles`, with camelCase
  classes. Join names with `classes()` from `ui/classes.ts`; don't use
  `composes`.
- Styles that several components share are a lower-case module, such as
  `ui/rowList.module.css`, imported by its name. Features share styles only
  through `ui` (enforced by `boundaries.test.ts`).
- Every `styles.x` has its class, and every class and keyframes is used.
  Enforced by `web/src/styleNames.test.ts` in the unit tests, because a missing
  class is only `undefined`. It refuses a key known only at run time: write the
  choice out, `{ ok: styles.ok, late: styles.late }`.
- A button is a `Button`, `IconButton` or `Segmented` from `ui`: four kinds
  (main, normal, quiet, delete), two sizes, and `busy`, `unavailable` and
  `on`. One that can't be used gets `unavailable` with the reason, not `disabled`:
  it keeps the focus and a screen reader says why. A link or a menu's button takes `buttonLook()`. A class you give one may
  only place it. Enforced by `web/src/buttons.test.ts`. `ALLOWED` there lists
  what is a button only for the keyboard (rows, tabs, handles), as DESIGN.md
  does; add to both, and only for such a thing.
- A control is a `Select`, `DatePicker`, `CheckBox`, `RadioGroup`, `Switch`,
  `FileButton`, `ColorField` or `Slider` from `ui`, never the browser's own: no
  `<select>`, and no `<input>` of type checkbox, radio, date, file, color or
  range. `RadioTiles` is for a choice drawn as cards or colors, `FileChooser` for
  a file window that something else opens. Enforced by `web/src/controls.test.ts`.
  While a change is saved it gets `busy`, not `disabled`: it keeps the focus. In
  a browser test, choose with `web/e2e/control-helpers.ts`. A text field takes `fieldInput` from
  `ui/field.module.css`. To say what just happened, with or without Undo, call
  `showMessage()` from `ui/showMessage.ts`.
- A date is a `DateText` from `ui` (a due date in a list, a `DueText`): `at` for a
  moment, `date` for a calendar date, `exact` for a record. Don't format one
  yourself, and give no `title`. Enforced by `web/src/friendlyDates.test.ts`;
  `ALLOWED` there lists the few exceptions, with reasons. What depends on today,
  such as overdue, reads `useToday()` from `ui/clock.ts`.
- No rule may win by the order of the sheets. A parent that overrides a child's
  style uses two classes; better, one component owns each property.
- Show a state with a `data-*` or ARIA attribute, also to style by another
  component's state. Use `:global` only for classes the document or the editor
  library writes.
- Six sheets are global, listed in `web/src/sheets.ts`: `ui/tokens.css`,
  `ui/base.css` (the page and bare elements) and `proseMirror`, `prose`,
  `codeHighlight` and `diffMarks` in `editor` (elements the document or the
  library writes). Add no others.
- `ui/tokens.css` is the only place for raw colours, spacing (margin, padding,
  gap), text sizes, weights and corners. Enforced by stylelint, which can't see
  a raw length that a component passes on in its own custom property (*not
  enforced*).
- Which token: `--spacing-<name>` for space that Compact should tighten (2 to 5,
  `box-pad`, `board-gap` and `row-pad` change); `--space-<px>` for space that is
  the same in every density (4, 32, 44 and 56px are `--spacing-1`, `6`, `7` and
  `8`). Prefer a step that exists.
- Text takes one of eight sizes and four weights, `--text-<name>` and
  `--weight-<name>`, and a corner one of four, `--round-<name>` (or
  `--round-full`), by its role in `DESIGN.md` (Typography, Shapes). An inset
  part may take `calc(var(--round-control) - var(--space-3))`. Only the sign-in
  screen, the wizard and Today's watermark have tokens of their own. Enforced by
  stylelint (`web/stylelint.config.js`).
- Monospace is for keys and code. Dates, counts and labels use the normal font,
  with `font-variant-numeric: tabular-nums` for numbers in a column. Enforced by
  `web/src/monospace.test.ts`, which lists the files that use it, with reasons;
  an entry that is no longer needed fails too.
- Tests never find an element by class name (enforced; see `nucleus-test`),
  and code finds one by a ref, a test id or a `data-*` attribute (*not
  enforced*).

## Storybook

- `cd web && npm run storybook` shows every component in `ui` with its states,
  in light and dark. Look there before you build a new one.
- A commit that changes a component's look or props updates its story (*not
  enforced*; the review checks it).
- Every component in `ui` has a story in the file beside it (`Confirm.tsx`,
  `Confirm.stories.tsx`), one per state. Enforced by lint:
  `web/scripts/check-stories.ts` names the component without one. `NO_STORY`
  there lists the few that draw nothing, each with its reason; an entry that is
  no longer needed fails too.
- The docs add-on gives each story file a page with the props of its components.
  Name the component as `component` in the meta, and the file's others in
  `subcomponents`; the same lint check asks for it. The table shows the types
  and the comments on the props, so document a prop there, in its type. Stories
  that open a menu or dialog or fill the screen take
  `parameters: framedInDocs(<height>)`.
- Every story must open in light and dark without an error, an accessibility
  problem, a real server or anything from another site. Enforced by Vitest,
  which opens each one in Chromium (`nucleus-test`). A story
  with a `play` function is played too: use one for a state that only a click
  reaches.
- `signedIn()` and `withRouter` in `web/.storybook/decorators.tsx` give a
  story a user, their preferences and a router. `web/.storybook/server.ts`
  answers its requests: add the answer there when a component needs a new one.
  Don't change the component for its story.
- A story is shared code when its component is: in `ui` it imports no feature.
- A feature component gets a story when it is reused or has states that are
  hard to reach (*not enforced*).
- The accessibility add-on shows a story's problems in its panel. Fix a new
  problem in the component. `web/.storybook/a11yExceptions.ts` lists the known
  ones, each with its issue; don't add one without the owner's agreement.
- The add-ons are docs, accessibility (a11y) and Vitest. No others without the
  owner's agreement, and none may contact an outside service.

## Router questions

The router's own guides match the installed version. Start at
`web/node_modules/@tanstack/router-core/skills/router-core/SKILL.md` and open
only the topic you need. Nucleus differs from them in three ways: routes are
defined in code in `web/src/router.tsx`, not in files; `validateSearch` is a
plain function, without Zod; and data loads through `web/src/data`, not route
loaders.

## Example to copy

`ItemMeta` in `web/src/features/meta/ItemMeta.tsx`, shortened: it asks only
for the fields it shows, gets server state from a `data` hook, and computes
everything else while rendering. Its styles are in the module beside it.

```tsx
import styles from './ItemMeta.module.css'

/** A row of a page or issue, as far as the meta line needs it. */
type Stamped = { createdBy?: string; createdAt?: string; updatedAt?: string; pending?: boolean; failed?: string }

export function ItemMeta({ row, testId }: { row: Stamped | undefined; testId: string }) {
  const user = useSession().data?.user
  if (!row || row.pending || row.failed) return null
  const author = row.createdBy ? (user && row.createdBy === user.id ? `@${user.username}` : 'someone') : undefined
  const parts = [
    { key: 'created', node: stamp('Created', row.createdAt) },
    { key: 'author', node: author },
    { key: 'updated', node: stamp('Updated', row.updatedAt) },
  ].filter((p) => p.node)
  if (!parts.length) return null
  return (
    <p className={styles.itemMeta} data-testid={testId}>
      {parts.map((p, i) => (
        <span key={p.key}>
          {p.node}
          {i < parts.length - 1 && ' · '}
        </span>
      ))}
    </p>
  )
}
```

```css
/* components.item-meta */
.itemMeta {
  color: var(--faint);
  font-size: var(--text-meta);
  font-variant-numeric: tabular-nums;
  margin: var(--spacing-3) 0 var(--spacing-5);
}
```
