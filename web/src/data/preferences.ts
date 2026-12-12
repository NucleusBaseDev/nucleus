import { useQuery } from '@tanstack/react-query'
import { command, getJSON } from './client'
import { useSession } from './queries'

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
