/**
 * Theme selection: sets data-theme on <html> so tokens.css picks Nucleus
 * Light or Nucleus Dark. Order: the stored choice, else the system
 * (prefers-color-scheme), else dark (DESIGN: dark is the default).
 * The per-user Appearance setting (FR-76) will replace localStorage later.
 */
export type ThemeChoice = 'light' | 'dark' | 'system'
export type Theme = 'light' | 'dark'

export const THEME_STORAGE_KEY = 'nucleus.theme'
const LIGHT_QUERY = '(prefers-color-scheme: light)'

export function readThemeChoice(storage: Pick<Storage, 'getItem'> | undefined): ThemeChoice {
  let v: string | null = null
  try {
    v = storage?.getItem(THEME_STORAGE_KEY) ?? null
  } catch {
    // Storage can throw (privacy modes); fall back to the system.
  }
  return v === 'light' || v === 'dark' ? v : 'system'
}

/** The window's localStorage, or undefined where even reading it throws (blocked site data, sandboxed frames). */
function storageOf(win: Window): Storage | undefined {
  try {
    return win.localStorage
  } catch {
    return undefined
  }
}

/** Dark unless the choice or the system says light. */
export function resolveTheme(choice: ThemeChoice, systemLight: boolean): Theme {
  if (choice !== 'system') return choice
  return systemLight ? 'light' : 'dark'
}

/** Applies the theme now and follows system changes while the choice is "system". */
export function initTheme(win: Window = window): () => void {
  const root = win.document.documentElement
  const media = typeof win.matchMedia === 'function' ? win.matchMedia(LIGHT_QUERY) : undefined
  const apply = () => {
    root.dataset.theme = resolveTheme(readThemeChoice(storageOf(win)), media?.matches ?? false)
  }
  apply()
  media?.addEventListener('change', apply)
  return () => media?.removeEventListener('change', apply)
}

/** Stores the user's choice and re-applies it. */
export function setThemeChoice(choice: ThemeChoice, win: Window = window) {
  try {
    const storage = storageOf(win)
    if (choice === 'system') storage?.removeItem(THEME_STORAGE_KEY)
    else storage?.setItem(THEME_STORAGE_KEY, choice)
  } catch {
    // Not persisted; still applied for this page.
  }
  const systemLight = typeof win.matchMedia === 'function' && win.matchMedia(LIGHT_QUERY).matches
  win.document.documentElement.dataset.theme = resolveTheme(choice, systemLight)
}
