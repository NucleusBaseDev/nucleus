import { describe, expect, it } from 'vitest'
import { presets } from './contextTheme'
import tokens from './tokens.css?raw'

// AA (WCAG 2.x, 4.5:1 for text) for the text and diff colors, in both themes,
// read from tokens.css itself: alpha fills are blended over the surface.

const block = (open: RegExp) => {
  const from = tokens.search(open)
  expect(from).toBeGreaterThan(-1)
  const body = tokens.slice(tokens.indexOf('{', from) + 1, tokens.indexOf('\n}', from))
  return new Map([...body.matchAll(/(--[\w-]+):\s*([^;]+);/g)].map((m) => [m[1], m[2].trim()]))
}
const THEMES = { dark: block(/^\[data-theme='dark'\] \{/m), light: block(/^\[data-theme='light'\] \{/m) }

type RGBA = [number, number, number, number]

function color(theme: Map<string, string>, name: string): RGBA {
  const value = theme.get(name)
  expect(value, name).toBeDefined()
  const ref = /^var\((--[\w-]+)\)$/.exec(value!)
  if (ref) return color(theme, ref[1])
  const hex = /^#([0-9A-F]{6})([0-9A-F]{2})?$/i.exec(value!)
  expect(hex, `${name}: ${value}`).not.toBeNull()
  const n = parseInt(hex![1], 16)
  return [n >> 16, (n >> 8) & 255, n & 255, hex![2] ? parseInt(hex![2], 16) / 255 : 1]
}

const over = ([r, g, b, a]: RGBA, [R, G, B]: RGBA): RGBA => [r * a + R * (1 - a), g * a + G * (1 - a), b * a + B * (1 - a), 1]
const luminance = ([r, g, b]: RGBA) => {
  const lin = (c: number) => (c / 255 <= 0.04045 ? c / 255 / 12.92 : ((c / 255 + 0.055) / 1.055) ** 2.4)
  return 0.2126 * lin(r) + 0.7152 * lin(g) + 0.0722 * lin(b)
}
const contrast = (a: RGBA, b: RGBA) => {
  const [x, y] = [luminance(a), luminance(b)].sort((m, n) => n - m)
  return (x + 0.05) / (y + 0.05)
}

const PAIRS: [text: string, fill: string | null][] = [
  // Changed text on its fills, and the lines drawn under or through it.
  ['--ink', '--diff-added-fill'],
  ['--ink', '--diff-removed-fill'],
  ['--ink', '--diff-format-fill'],
  ['--diff-added-mark', '--diff-added-fill'],
  ['--diff-removed-mark', '--diff-removed-fill'],
  ['--diff-format-mark', '--diff-format-fill'],
  // Errors, accent text and quiet text on the surface.
  ['--danger', null],
  ['--accent-text', null],
  ['--muted', null],
  ['--muted', '--code-surface'],
  // The item meta line and the AI banner (both gradient stops).
  ['--faint', null],
  // A title's gradient, at both ends.
  ['--title-start', null],
  ['--title-end', null],
  ['--accent-ink', '--ai-banner-start'],
  ['--accent-ink', '--ai-banner-end'],
]

describe.each(Object.entries(THEMES))('%s theme contrast', (_, theme) => {
  it.each(PAIRS)('%s on %s meets AA', (text, fill) => {
    // The content box, and the phone surface the dark theme uses there.
    const surfaces = ['--box', '--phone-surface'].filter((s) => theme.get(s)?.startsWith('#'))
    expect(surfaces).toContain('--box')
    for (const surface of surfaces) {
      const base = color(theme, surface)
      const bg = fill ? over(color(theme, fill), base) : base
      expect(contrast(over(color(theme, text), bg), bg), `on ${surface}`).toBeGreaterThanOrEqual(4.5)
    }
  })
})

it('the layer behind a dialog darkens every surface, in both themes and the built-in ones', () => {
  const themes = [THEMES.light, THEMES.dark, ...Object.values(presets).map((over) => new Map([...THEMES.dark, ...Object.entries(over)]))]
  for (const theme of themes) {
    for (const surface of ['--box', '--card', '--menu', '--backdrop-end']) {
      const base = color(theme, surface)
      const [before, after] = [luminance(base), luminance(over(color(theme, '--scrim'), base))]
      if (before) expect(after, surface).toBeLessThan(before)
    }
  }
})
