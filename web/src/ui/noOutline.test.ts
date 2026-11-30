import { expect, it } from 'vitest'

const sheets = import.meta.glob('../**/*.css', { query: '?raw', import: 'default', eager: true }) as Record<string, string>

// The app never draws an outline (EXPERIENCE focus indicator): focus is a dot.
it('declares no outline but none, in any style sheet', () => {
  expect(Object.keys(sheets).length).toBeGreaterThan(10)
  // Read for real: an emptied sheet would pass anything.
  expect(Object.entries(sheets).filter(([, css]) => !css.trim()).map(([file]) => file)).toEqual([])
  const found = Object.entries(sheets).flatMap(([file, css]) =>
    [...css.replace(/\/\*[\s\S]*?\*\//g, '').matchAll(/(?<![\w-])outline(?:-[a-z]+)?\s*:\s*([^;}]+)/g)].filter(([, value]) => value.trim() !== 'none').map(([line]) => `${file}: ${line}`),
  )
  expect(found).toEqual([])
})
