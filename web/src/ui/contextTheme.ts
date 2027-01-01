import type { Theme } from './theme'

export type ThemeVariant = {
  accent?: string
  density?: 'airy' | 'compact'
  font?: 'system' | 'inter' | 'source-sans-3' | 'ibm-plex-mono'
  radius?: number
  cover?: string
  background?: string
}

type Tokens = Record<string, string>

// DESIGN → Presets. Only these shipped values may change protected controls and status icons.
function preset(start: string, end: string, box: string, card: string, menu: string, line: string, control: string, faint: string, todo?: string): Tokens {
  return {
    '--backdrop-start': start, '--backdrop-end': end, '--box': box, '--card': card, '--menu': menu,
    '--hairline': line, '--control-border': control, '--toggle-off': control, '--faint': faint,
    '--button-fill': mix(card, '#FFFFFF', 0.02), '--button-fill-hover': mix(card, '#FFFFFF', 0.05), '--kbd': card, '--group-header': mix(box, '#FFFFFF', 0.04), '--phone-surface': end, '--card-ring': line,
    '--ink': '#E8F3EF', '--ink-2': '#C3D3CD', '--ink-title': '#F4FBF8', '--muted': '#8AA39B',
    '--label-ink': luminance(faint) > luminance('#7E978F') ? faint : '#7E978F', '--faint-mark': '#5F7770',
    ...(todo && { '--status-todo': todo, '--status-backlog': todo }),
  }
}

export const presets = {
  nucleus: {},
  deeper: preset('#15171A', '#090A0B', '#111214', '#17191B', '#15171A', '#222428', '#5F6572', '#76938B'),
  graphite: preset('#1A1B1E', '#121315', '#1F2023', '#27282C', '#26272B', '#2E2F34', '#6F707B', '#859E96', '#747B82'),
  ink: preset('#141B2B', '#080B13', '#0D1119', '#131826', '#111622', '#1C2333', '#54648D', '#76938B'),
  obsidian: preset('#060606', '#000000', '#0E0E10', '#19191C', '#18181B', '#1F1F23', '#64646F', '#76938B'),
  slate: preset('#1A1F27', '#12161B', '#1D232B', '#252B34', '#242A33', '#2E353F', '#677487', '#88A099', '#767D84'),
  'warm-charcoal': preset('#1D1B1A', '#141312', '#221F1E', '#2A2726', '#292625', '#33302E', '#757069', '#859E96'),
}
export type ContextTheme = { preset?: keyof typeof presets; light?: ThemeVariant; dark?: ThemeVariant }

function channels(hex: string) { return [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16)) }

function luminance(hex: string) {
  const [r, g, b] = channels(hex).map((v) => {
    const s = v / 255
    return s <= 0.04045 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4
  })
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}

export function contrast(a: string, b: string) {
  const x = luminance(a)
  const y = luminance(b)
  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05)
}

function mix(a: string, b: string, amount: number) {
  const to = channels(b)
  return '#' + channels(a).map((v, i) => Math.round(v + (to[i] - v) * amount).toString(16).padStart(2, '0')).join('')
}

// Keep the chosen hue as close as possible while making the derived role legible.
function legible(color: string, surface: string, ratio: number) {
  const target = luminance(surface) > 0.179 ? '#000000' : '#ffffff'
  for (let i = 0; i < 100; i++) {
    const candidate = mix(color, target, i / 100)
    if (contrast(candidate, surface) >= ratio) return candidate
  }
  return target
}

function accents(color: string, dark: boolean, tokens: Tokens) {
  const box = tokens['--box'] ?? (dark ? '#111214' : '#ffffff')
  const card = tokens['--card'] ?? (dark ? '#18191C' : '#ffffff')
  const accent = legible(color, card, 3)
  const soft = mix(box, accent, 0.12)
  // Text on the accent tint, and on a button's fill under the pointer.
  const fill = tokens['--button-fill'] ?? (dark ? '#212327' : '#E9F1EF')
  const ink = legible(legible(color, soft, 4.5), fill, 4.5)
  const text = legible(color, dark ? mix(card, accent, 0.14) : box, 4.5)
  const onAccent = contrast(accent, '#000000') >= 4.5 ? '#000000' : '#ffffff'
  const highlight = mix(accent, onAccent === '#ffffff' ? '#000000' : '#ffffff', 0.18)
  return {
    '--accent': accent, '--accent-text': text, '--accent-ink': ink, '--accent-soft': soft,
    '--focus-ring': text, '--on-accent': onAccent, '--active-ink': ink, '--chip': soft, '--chip-ink': ink,
    '--button-primary-start': highlight, '--button-primary-mid': accent, '--button-primary-end': accent,
    '--tile-start': highlight, '--tile-mid': accent, '--tile-end': accent,
    '--title-end': text, '--watermark': accent, '--backdrop-glow-1': accent + (dark ? '14' : '2b'),
    ...(dark ? { '--active': soft } : {
      '--active-start': soft, '--active-end': mix(box, accent, 0.06), '--backdrop-glow-2': accent + '38',
      '--tile-edge': accent, '--button-primary-edge': accent,
    }),
  }
}

/** The corners a theme's corner size scales, at the default of 24px. The sign-in container keeps its own. */
const corners = { mark: 6, control: 10, card: 14, panel: 24 }
const asset = /^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/

export function themeTokens(theme: ContextTheme, mode: Theme): Tokens {
  const tokens: Tokens = {}
  if (mode === 'dark' && typeof theme.preset === 'string' && Object.hasOwn(presets, theme.preset)) Object.assign(tokens, presets[theme.preset])
  const v = theme[mode]
  if (!v) return tokens
  if (typeof v.accent === 'string' && /^#[0-9a-fA-F]{6}$/.test(v.accent)) Object.assign(tokens, accents(v.accent, mode === 'dark', tokens))
  if (v.font === 'inter' || v.font === 'source-sans-3') {
    const font = v.font === 'inter' ? 'Inter Variable' : 'Source Sans 3 Variable'
    tokens['--font-ui'] = tokens['--font-title'] = `"${font}", system-ui, sans-serif`
  }
  if (v.font === 'ibm-plex-mono') tokens['--font-mono'] = '"IBM Plex Mono", monospace'
  if (v.radius !== undefined && Number.isInteger(v.radius) && v.radius >= 0 && v.radius <= 32) {
    for (const [name, size] of Object.entries(corners)) tokens['--round-' + name] = Math.round(size * v.radius / 24) + 'px'
  }
  for (const key of ['cover', 'background'] as const) {
    const id = v[key]
    if (typeof id === 'string' && asset.test(id)) tokens['--theme-' + key] = `url("/api/v1/theme-assets/${id}")`
  }
  return tokens
}

/** One binding per signed-in screen. Restore the built-ins before changing context or appearance. */
export function bindTheme(root: HTMLElement, theme: ContextTheme) {
  let applied: Tokens = {}
  const clear = () => {
    for (const name of Object.keys(applied)) root.style.removeProperty(name)
    delete root.dataset.density
    delete root.dataset.cover
  }
  const apply = () => {
    clear()
    const mode = root.dataset.theme === 'light' ? 'light' : 'dark'
    applied = themeTokens(theme, mode)
    for (const [name, value] of Object.entries(applied)) root.style.setProperty(name, value)
    if (theme[mode]?.density === 'compact') root.dataset.density = 'compact'
    if (applied['--theme-cover']) root.dataset.cover = 'true'
  }
  apply()
  const observer = new MutationObserver(apply)
  observer.observe(root, { attributes: true, attributeFilter: ['data-theme'] })
  return () => {
    observer.disconnect()
    clear()
  }
}
