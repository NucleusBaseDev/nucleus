import '@fontsource-variable/inter'
import '@fontsource-variable/source-sans-3'
import '@fontsource/ibm-plex-mono/400.css'
import { useLayoutEffect } from 'react'
import { useThemeValue, type SettingsAt } from '../data/settings'
import { bindTheme, type ContextTheme } from './contextTheme'

/** The instance theme alone is readable without instance settings access. */
export function ThemeBinding({ at }: { at?: SettingsAt }) {
  const value = useThemeValue(at)
  useLayoutEffect(() => {
    if (value && typeof value === 'object') return bindTheme(document.documentElement, value as ContextTheme)
  }, [value])
  return null
}
