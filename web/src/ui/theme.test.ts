import { afterEach, describe, expect, it, vi } from 'vitest'
import { THEME_STORAGE_KEY, initTheme, readThemeChoice, resolveTheme, setThemeChoice } from './theme'

function stubSystem(light: boolean) {
  const listeners = new Set<() => void>()
  const media = {
    matches: light,
    addEventListener: (_: string, fn: () => void) => listeners.add(fn),
    removeEventListener: (_: string, fn: () => void) => listeners.delete(fn),
  }
  vi.stubGlobal('matchMedia', vi.fn(() => media))
  return {
    media,
    listeners,
    flip(next: boolean) {
      media.matches = next
      listeners.forEach((fn) => fn())
    },
  }
}

afterEach(() => {
  vi.unstubAllGlobals()
  localStorage.clear()
  delete document.documentElement.dataset.theme
})

describe('theme', () => {
  it('resolves the stored choice first, then the system, then dark', () => {
    expect(resolveTheme('light', false)).toBe('light')
    expect(resolveTheme('dark', true)).toBe('dark')
    expect(resolveTheme('system', true)).toBe('light')
    expect(resolveTheme('system', false)).toBe('dark')
  })

  it('treats a missing or unknown stored value as system', () => {
    expect(readThemeChoice(localStorage)).toBe('system')
    localStorage.setItem(THEME_STORAGE_KEY, 'neon')
    expect(readThemeChoice(localStorage)).toBe('system')
    expect(readThemeChoice(undefined)).toBe('system')
  })

  it('follows the system when nothing is stored, and its changes', () => {
    const sys = stubSystem(true)
    const stop = initTheme()
    expect(document.documentElement.dataset.theme).toBe('light')
    sys.flip(false)
    expect(document.documentElement.dataset.theme).toBe('dark')
    stop()
    expect(sys.listeners.size).toBe(0)
  })

  it('defaults to dark when the system expresses no preference', () => {
    vi.stubGlobal('matchMedia', undefined)
    initTheme()
    expect(document.documentElement.dataset.theme).toBe('dark')
  })

  it('keeps a stored choice over the system', () => {
    stubSystem(true)
    localStorage.setItem(THEME_STORAGE_KEY, 'dark')
    initTheme()
    expect(document.documentElement.dataset.theme).toBe('dark')
    setThemeChoice('system')
    expect(localStorage.getItem(THEME_STORAGE_KEY)).toBeNull()
    expect(document.documentElement.dataset.theme).toBe('light')
  })

  it('still applies a theme when reading localStorage itself throws', () => {
    stubSystem(true)
    const win = Object.create(window, {
      localStorage: { get: () => { throw new DOMException('blocked', 'SecurityError') } },
    }) as Window
    expect(() => initTheme(win)).not.toThrow()
    expect(document.documentElement.dataset.theme).toBe('light')
    expect(() => setThemeChoice('dark', win)).not.toThrow()
    expect(document.documentElement.dataset.theme).toBe('dark')
  })

  it('stores an explicit choice and clears it for system', () => {
    stubSystem(false)
    setThemeChoice('light')
    expect(localStorage.getItem(THEME_STORAGE_KEY)).toBe('light')
    setThemeChoice('system')
    expect(localStorage.getItem(THEME_STORAGE_KEY)).toBeNull()
    expect(document.documentElement.dataset.theme).toBe('dark')
  })
})
