import { useCallback, useEffect, useState, type ReactNode } from 'react'
import { IconButton } from './Button'
import { announce } from './announce'
import { IS_MAC } from './commands/catalog'
import { useCommands } from './commands/registry'
import { SafeModeContext, useAppearance, usePersonalAppearance, useUpdateAppearance } from '../data/preferences'
import { useSession } from '../data/queries'
import { MoonIcon, SunIcon } from './icons'
import { useResolvedTheme } from './theme'

export function SafeModeProvider({ children }: { children: ReactNode }) {
  const id = useSession().data?.user?.id
  const saved = useAppearance(id)
  const { mutate } = useUpdateAppearance(id)
  const [local, setLocal] = useState<{ id: string; enabled: boolean }>()
  const enabled = local && local.id === id ? local.enabled : saved.data?.safeMode ?? false
  const toggle = useCallback(() => {
    if (!id) return
    const next = { id, enabled: !enabled }
    setLocal(next)
    mutate({ safeMode: next.enabled }, {
      onSuccess: () => setLocal((value) => value === next ? undefined : value),
      // Keep recovery available when the server cannot save the preference.
      onError: () => setLocal((value) => value === next ? { id, enabled: true } : value),
    })
  }, [enabled, id, mutate])
  useCommands({ 'theme.safe': toggle })
  useEffect(() => {
    if (enabled) announce('Safe mode ignores custom themes and images until you turn it off.')
  }, [enabled])
  useEffect(() => {
    // Recovery works even while typing, with a sheet open or single-key shortcuts off.
    const recover = (e: KeyboardEvent) => {
      if (e.isComposing || e.repeat || e.altKey || !e.shiftKey || e.key.toLowerCase() !== 'l') return
      if (IS_MAC ? !e.metaKey || e.ctrlKey : !e.ctrlKey || e.metaKey) return
      e.preventDefault()
      e.stopPropagation()
      toggle()
    }
    window.addEventListener('keydown', recover, true)
    return () => window.removeEventListener('keydown', recover, true)
  }, [toggle])
  return <SafeModeContext.Provider value={{ enabled, suppress: enabled || !saved.data, toggle }}>{children}</SafeModeContext.Provider>
}

/** What the Safe mode switch does (EXPERIENCE Voice and Tone). */
export const SAFE_MODE_NOTE = 'Ignores custom themes and images'

/** Switches between light and dark for the user. */
export function RailThemeButton() {
  const theme = useResolvedTheme(usePersonalAppearance())
  const update = useUpdateAppearance(useSession().data?.user?.id)
  return (
    <IconButton aria-label={`Theme: ${theme === 'dark' ? 'Dark' : 'Light'}`}
      aria-pressed={theme === 'dark'} onClick={() => update.mutate({ appearance: theme === 'dark' ? 'light' : 'dark' })}>
      {theme === 'dark' ? <MoonIcon size={16} /> : <SunIcon size={16} />}
    </IconButton>
  )
}
