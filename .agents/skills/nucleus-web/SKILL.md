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

## Folders (*not enforced*, FEN-211)

| Folder | Holds | Imports from features |
| --- | --- | --- |
| `ui` | Shared components and tokens | None |
| `data` | Server state, the command queue, API types | None |
| `editor` | The document editor | None |
| `features/<name>` | One screen area | Only what another feature's `index.ts` exports |

- No feature has an `index.ts` yet, and many import each other's files. Don't
  add to that: export what you need through the other feature's `index.ts`.
- `ui/Shell.tsx` and two files in `editor` still import from features. Don't
  copy them.
- Something two features need moves to `ui` or `data`.

## Components (*not enforced*)

- A component does one job. Past about 200 lines, split it: data loading in a
  hook, each region in its own component.
- Prefer composition (`children`, slots) to a growing list of on/off props.
  Two modes that share parts are two components that share parts.
- `useEffect` is for synchronising with something outside React. Compute what
  you can while rendering; don't store it in state.
- No `any`. A cast through `unknown` needs a comment saying why.

## API types

- **Not built (BEN-86)**: types for API responses, generated from the Go
  structs. Until it ships, write the type by hand in `web/src/data`, next to
  its request, with the Go struct's JSON names. Once it ships, never edit the
  generated file.

## CSS

- A new component's styles go in a CSS Module next to it
  (`ItemMeta.module.css`). Existing files move over with their component's
  refactor (*not enforced*; none has moved yet).
- `ui/tokens.css` stays global and is the only place for raw colours, spacing
  and type sizes. Stylelint enforces the colours; spacing and type sizes are
  *not enforced*.
- Tests never find an element by class name (*not enforced*; see
  `nucleus-test`).

## Storybook

- **Not built (FEN-212)**: every component in `ui` has a story showing its
  states in light and dark, and a change to its look or props changes the
  story too. Feature components get one when they are reused or have states
  that are hard to reach. Until FEN-212 ships, there is nowhere to put a
  story: don't add Storybook as part of other work.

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
everything else while rendering. Its styles are still global; a new component
would use a CSS Module.

```tsx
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
    <p className="item-meta" data-testid={testId}>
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
