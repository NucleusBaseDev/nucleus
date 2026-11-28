import { useQuery } from '@tanstack/react-query'
import { command, getJSON } from './client'

export type PointerFocus = { enabled: boolean }
export const pointerFocusKey = (userId: string) => ['pointer-focus', userId] as const
export function usePointerFocus(userId?: string) {
  return useQuery({ queryKey: pointerFocusKey(userId ?? ''), queryFn: ({ signal }) => getJSON<PointerFocus>('/api/v1/settings/pointer-focus', signal), enabled: !!userId, retry: false })
}
export async function savePointerFocus(enabled: boolean) {
  return (await command<PointerFocus>('settings.SetPointerFocus', { enabled })).result
}
