import { describe, expect, it } from 'vitest'
import { presets, themeTokens, type ContextTheme } from './contextTheme'
import tokens from './tokens.css?raw'

// AA (WCAG 2.x, 4.5:1 for text) for the text and diff colors, in both themes,
// read from tokens.css itself: alpha fills are blended over the surface.

const block = (open: RegExp) => {
  const from = tokens.search(open)
  expect(from).toBeGreaterThan(-1)
  const body = tokens.slice(tokens.indexOf('{', from) + 1, tokens.indexOf('\n}', from))
  return new Map([...body.matchAll(/(--[\w-]+):\s*([^;]+);/g)].map((m) => [m[1], m[2].trim()]))
}
const both = block(/^:root,\n\[data-theme-sample\] \{/m)
const THEMES = { dark: new Map([...both, ...block(/^\[data-theme='dark'\] \{/m)]), light: new Map([...both, ...block(/^\[data-theme='light'\] \{/m)]) }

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
  ['--quiet-ink', '--quiet-surface'],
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

// Every kind of button in every state (DESIGN Buttons), on the surfaces it
// stands on. A theme's own accent is made to fit by contextTheme.ts.
const BUTTONS: [what: string, text: string, fill: string | null][] = [
  ['main, at its darkest', '--on-accent', '--button-primary-end'],
  ['main, in the middle', '--on-accent', '--button-primary-mid'],
  ['main, at its lightest', '--on-accent', '--button-primary-start'],
  ['normal', '--ink', '--button-fill'],
  ['normal, under the pointer', '--ink', '--button-fill-hover'],
  ['a quieter word or key cap in a normal button', '--muted', '--button-fill'],
  ['the same, under the pointer', '--muted', '--button-fill-hover'],
  ['quiet', '--accent-text', null],
  ['quiet, under the pointer', '--accent-ink', '--button-fill'],
  ['delete', '--danger', '--danger-soft'],
  ['on', '--accent-ink', '--accent-soft'],
  ['not available', '--muted', '--button-fill'],
  ['a segment', '--muted', '--button-fill'],
  ['the chosen segment', '--accent-ink', '--segment-on'],
]
const own = (mode: 'light' | 'dark', theme: ContextTheme) => new Map([...THEMES[mode], ...Object.entries(themeTokens(theme, mode))])
const BUILT_IN: [string, Map<string, string>][] = [
  ['light', THEMES.light],
  ['dark', THEMES.dark],
  ...(Object.keys(presets) as (keyof typeof presets)[]).filter((p) => p !== 'nucleus').map((preset): [string, Map<string, string>] => [preset, own('dark', { preset })]),
  ['light with a pale accent', own('light', { light: { accent: '#FFE066' } })],
  ['dark with a dark accent', own('dark', { dark: { accent: '#2B1A66' } })],
  ['graphite with a dark accent', own('dark', { preset: 'graphite', dark: { accent: '#2B1A66' } })],
]

describe.each(BUILT_IN)('buttons in %s', (_, theme) => {
  it.each(BUTTONS)('%s meets AA', (_what, text, fill) => {
    for (const surface of ['--box', '--card', '--menu']) {
      const base = color(theme, surface)
      const bg = fill ? over(color(theme, fill), base) : base
      expect(contrast(over(color(theme, text), bg), bg), `on ${surface}`).toBeGreaterThanOrEqual(4.5)
    }
  })

  it('shows a switch, a check box and a field against what they stand on, at 3:1', () => {
    for (const surface of ['--box', '--card', '--menu']) {
      const base = color(theme, surface)
      for (const edge of ['--toggle-off', '--accent', '--control-border', '--accent-text', '--danger'])
        expect(contrast(over(color(theme, edge), base), base), `${edge} on ${surface}`).toBeGreaterThanOrEqual(3)
    }
    // The thumb on its track, and the tick in its box.
    expect(contrast(color(theme, '--switch-thumb'), color(theme, '--toggle-off')), 'off').toBeGreaterThanOrEqual(3)
    expect(contrast(color(theme, '--on-accent'), color(theme, '--accent')), 'on').toBeGreaterThanOrEqual(3)
  })

  it.each([
    ['the text', '--message-ink', null],
    ['its action and ×', '--message-action', null],
    ['the same, under the pointer', '--message-action', '--message-hover'],
  ])('the message: %s meets AA', (_what, text, fill) => {
    const base = color(theme, '--message')
    const bg = fill ? over(color(theme, fill), base) : base
    expect(contrast(color(theme, text), bg)).toBeGreaterThanOrEqual(4.5)
  })

  it('tells a button from what it stands on', () => {
    for (const surface of ['--box', '--card', '--menu']) expect(luminance(color(theme, '--button-fill')), surface).not.toBe(luminance(color(theme, surface)))
  })
})

// The icons of a row, against what it stands on (DESIGN, the contrast table), and the words of a group header.
describe.each(BUILT_IN)('rows in %s', (_, theme) => {
  const on = (surface: string) => over(color(theme, surface), color(theme, '--box'))
  it('shows every status icon at 3:1', () => {
    for (const surface of ['--box', '--card', '--menu'])
      for (const icon of ['--status-backlog', '--status-todo', '--status-progress', '--status-review', '--status-done'])
        expect(contrast(color(theme, icon), on(surface)), `${icon} on ${surface}`).toBeGreaterThanOrEqual(3)
    expect(contrast(color(theme, '--status-review'), on('--group-header')), 'To check on a group header').toBeGreaterThanOrEqual(3)
  })

  it.each(['--ink', '--muted'])('%s on a group header meets AA', (text) => {
    expect(contrast(color(theme, text), on('--group-header'))).toBeGreaterThanOrEqual(4.5)
  })

  it('reads the initial on every tile', () => {
    for (const tile of ['jade', 'amber', 'violet', 'sky', 'rose', 'moss'])
      expect(contrast(color(theme, '--tile-initial'), color(theme, `--palette-${tile}`)), tile).toBeGreaterThanOrEqual(4.5)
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
