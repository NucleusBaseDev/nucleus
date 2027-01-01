import { createElement } from 'react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, waitFor } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import { ThemeBinding } from './ThemeBinding'
import { bindTheme, contrast, presets, themeTokens, type ContextTheme } from './contextTheme'

const asset = '01926200-f8bc-7000-aa00-000000000001'

describe('contextual theme', () => {
  it('pairs each dark preset with Nucleus Light and preserves the control boundary', () => {
    expect(Object.keys(presets)).toHaveLength(7)
    for (const preset of Object.keys(presets) as (keyof typeof presets)[]) {
      expect(themeTokens({ preset }, 'light')).toEqual({})
      const t = themeTokens({ preset }, 'dark')
      if (preset === 'nucleus') expect(t).toEqual({})
      else {
        for (const key of ['--card', '--box']) {
          expect(contrast(t['--control-border'], t[key])).toBeGreaterThanOrEqual(3)
        }
        for (const surface of [t['--card'], t['--box'], t['--menu'], '#2F2124']) {
          expect(contrast(t['--faint'], surface)).toBeGreaterThanOrEqual(4.5)
        }
      }
    }
  })

  it('derives legible accents even when the selected color matches the surface', () => {
    for (const mode of ['light', 'dark'] as const) {
      for (const accent of ['#ffffff', '#000000', '#252B34', '#ff0000', '#ffff00', '#00ff00', '#777777']) {
        const t = themeTokens({ preset: 'slate', [mode]: { accent } }, mode)
        const box = t['--box'] ?? '#ffffff'
        expect(contrast(t['--focus-ring'], box)).toBeGreaterThanOrEqual(3)
        expect(contrast(t['--accent-text'], box)).toBeGreaterThanOrEqual(4.5)
        expect(contrast(t['--accent-ink'], t['--accent-soft'])).toBeGreaterThanOrEqual(4.5)
        for (const fill of ['--accent', '--button-primary-start', '--button-primary-end']) {
          expect(contrast(t['--on-accent'], t[fill])).toBeGreaterThanOrEqual(4.5)
        }
      }
    }
  })

  it('only emits known tokens and canonical same-origin image paths', () => {
    for (const id of ['https://example.invalid/', 'blob:x', '../x', asset.toUpperCase(), asset.replace('-7', '-4'), asset + '?x']) {
      expect(themeTokens({ light: { cover: id, background: id, accent: 'url(x)', danger: 'red' } } as ContextTheme, 'light')).toEqual({})
    }
    expect(themeTokens({ light: { cover: asset } }, 'light')).toEqual({ '--theme-cover': `url("/api/v1/theme-assets/${asset}")` })
  })

  it('scales every corner with the corner size of a saved theme, in whole pixels', () => {
    const corners = (radius: number) => themeTokens({ light: { radius } }, 'light')
    expect(corners(24)).toEqual({ '--round-mark': '6px', '--round-control': '10px', '--round-card': '14px', '--round-panel': '24px' })
    expect(corners(16)).toEqual({ '--round-mark': '4px', '--round-control': '7px', '--round-card': '9px', '--round-panel': '16px' })
    expect(corners(33)).toEqual({})
  })

  it('clears scoped properties on appearance change and unmount, leaving unrelated styles intact', async () => {
    const root = document.createElement('html')
    root.style.setProperty('--other', 'keep')
    const clear = bindTheme(root, {
      preset: 'ink',
      dark: { font: 'inter', density: 'compact', radius: 12, background: asset, cover: asset },
      light: { font: 'ibm-plex-mono', radius: 0 },
    })
    expect(root.style.getPropertyValue('--round-control')).toBe('5px')
    expect(root.style.getPropertyValue('--font-title')).toContain('Inter')
    expect(root.dataset.density).toBe('compact')
    expect(root.style.getPropertyValue('--spacing-touch-min')).toBe('')
    expect(root.style.getPropertyValue('--theme-background')).toContain(asset)
    root.dataset.theme = 'light'
    await Promise.resolve()
    expect(root.dataset.density).toBeUndefined()
    expect(root.dataset.cover).toBeUndefined()
    for (const name of ['--font-title', '--box', '--theme-cover', '--theme-background']) expect(root.style.getPropertyValue(name)).toBe('')
    expect(root.style.getPropertyValue('--round-panel')).toBe('0px')
    expect(root.style.getPropertyValue('--font-mono')).toContain('IBM Plex Mono')
    clear()
    expect(root.style.length).toBe(1)
    expect(root.style.getPropertyValue('--other')).toBe('keep')
  })
})

it('switches from the signed-in instance read to scoped settings and falls back on a failed read', async () => {
  const client = new QueryClient()
  const fetch = vi.fn(async (path: string) => {
    if (path === '/api/v1/theme') return Response.json({ key: 'theme', value: { preset: 'ink' } })
    if (path === '/api/v1/settings?orgId=org&projectId=project') {
      return Response.json({ settings: [{ key: 'theme', value: { dark: { radius: 16 } } }] })
    }
    return Response.json({ code: 'not_found' }, { status: 404 })
  })
  vi.stubGlobal('fetch', fetch)
  const screen = (projectId?: string) => createElement(QueryClientProvider, { client },
    createElement(ThemeBinding, { at: projectId ? { orgId: 'org', projectId } : undefined }))
  const view = render(screen())
  const style = document.documentElement.style
  try {
    await waitFor(() => expect(style.getPropertyValue('--box')).toBe('#0D1119'))
    view.rerender(screen('project'))
    await waitFor(() => expect(style.getPropertyValue('--round-panel')).toBe('16px'))
    expect(style.getPropertyValue('--box')).toBe('')
    view.rerender(screen('missing'))
    await waitFor(() => expect(client.isFetching()).toBe(0))
    expect(style.getPropertyValue('--round-panel')).toBe('')
    expect(fetch).toHaveBeenCalledTimes(3)
  } finally {
    view.unmount()
    client.clear()
    vi.unstubAllGlobals()
  }
})
