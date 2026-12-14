import { createContext } from 'react'
import { useMutation, useMutationState, useQuery, useQueryClient } from '@tanstack/react-query'
import { command, getJSON } from './client'
import type { ThemeChoice } from '../ui/theme'
import { announce } from '../ui/announce'
import { sessionQuery, useSession } from './queries'

export type PointerFocus = { enabled: boolean }
export const pointerFocusKey = (userId: string) => ['pointer-focus', userId] as const
export function usePointerFocus(userId?: string) {
  return useQuery({ queryKey: pointerFocusKey(userId ?? ''), queryFn: ({ signal }) => getJSON<PointerFocus>('/api/v1/settings/pointer-focus', signal), enabled: !!userId, retry: false })
}
export async function savePointerFocus(enabled: boolean) {
  return (await command<PointerFocus>('settings.SetPointerFocus', { enabled })).result
}

/** The personal single-key shortcut switch (FR-55, WCAG 2.1.4): on unless the user turned it off. */
export type SingleKeyShortcuts = { enabled: boolean }
export const singleKeyShortcutsKey = (userId: string) => ['single-key-shortcuts', userId] as const
export function useSingleKeyShortcuts(userId?: string) {
  return useQuery({
    queryKey: singleKeyShortcutsKey(userId ?? ''),
    queryFn: ({ signal }) => getJSON<SingleKeyShortcuts>('/api/v1/settings/single-key-shortcuts', signal),
    enabled: !!userId,
    retry: false,
  })
}
export async function saveSingleKeyShortcuts(enabled: boolean) {
  return (await command<SingleKeyShortcuts>('settings.SetSingleKeyShortcuts', { enabled })).result
}

/** Whether the signed-in user's single-key shortcuts are on: the default, and when the switch can't be read. */
export function useSingleKeysOn(): boolean {
  const pref = useSingleKeyShortcuts(useSession().data?.user?.id)
  return pref.isError || (pref.data?.enabled ?? true)
}

// Suppress contextual visuals while the signed-in preference loads, too.
export const SafeModeContext = createContext({ enabled: false, suppress: false, toggle: () => {} })
export type Appearance = { appearance: ThemeChoice; safeMode: boolean }
export const appearanceKey = (userId: string) => ['appearance', userId] as const

export function useAppearance(userId?: string) {
  return useQuery({
    queryKey: appearanceKey(userId ?? ''),
    queryFn: ({ signal }) => getJSON<Appearance>('/api/v1/settings/appearance', signal),
    enabled: !!userId,
    retry: false,
    staleTime: 30_000,
  })
}

export function useUpdateAppearance(userId?: string) {
  const qc = useQueryClient()
  const key = appearanceKey(userId ?? '')
  const current = () => !!userId && qc.getQueryData(sessionQuery.queryKey)?.user?.id === userId
  return useMutation({
    mutationKey: key,
    scope: { id: 'appearance-' + userId },
    networkMode: 'always',
    mutationFn: async (patch: Partial<Appearance>) => {
      if (!current()) throw new Error('Session changed')
      return (await command<Appearance>('settings.SetAppearance', patch)).result
    },
    onSuccess: async (value) => {
      if (!current()) return
      await qc.cancelQueries({ queryKey: key })
      if (current()) qc.setQueryData(key, value)
    },
    onError: () => {
      if (current()) announce('Couldn’t save appearance settings. Try again.', 'assertive')
    },
  })
}

// Preview the latest choice across the page, rail and menus while writes run
// in order. A rejected write falls back to the last confirmed preference.
export function usePersonalAppearance() {
  const userId = useSession().data?.user?.id
  const saved = useAppearance(userId)
  const pending = useMutationState({
    filters: { mutationKey: appearanceKey(userId ?? ''), status: 'pending' },
    select: (mutation) => (mutation.state.variables as Partial<Appearance>).appearance,
  })
  return pending.findLast((choice) => choice !== undefined) ?? saved.data?.appearance ?? 'system'
}
