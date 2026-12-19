import { expect, it } from 'vitest'

const sheets = import.meta.glob('../**/*.css', { query: '?raw', import: 'default', eager: true }) as Record<string, string>

it('reserves outlines for the shared navigation focus line', () => {
  expect(Object.keys(sheets).length).toBeGreaterThan(10)
  // Read for real: an emptied sheet would pass anything.
  expect(Object.entries(sheets).filter(([, css]) => !css.trim()).map(([file]) => file)).toEqual([])
  const found = Object.entries(sheets).flatMap(([file, css]) =>
    [...css.replace(/\/\*[\s\S]*?\*\//g, '').matchAll(/(?<![\w-])outline(?:-[a-z]+)?\s*:\s*([^;}]+)/g)].filter(([, value]) => value.trim() !== 'none').map(([line]) => `${file}: ${line}`),
  )
  expect(found).toEqual([
    './shell.css: outline: var(--focus-width) solid var(--focus-ring)',
    './shell.css: outline-offset: var(--focus-offset)',
    './shell.css: outline-offset: calc(-1 * var(--focus-width))',
    './shell.css: outline-color: Highlight',
  ])
  expect(sheets['./tokens.css']).toContain('--focus-width: 1.5px')
  expect(sheets['./tokens.css']).toContain('--focus-offset: 2px')
})
