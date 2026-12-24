import { createContext, useContext } from 'react'
import type { OrgDetail, Workspace } from './client'

/** The organization and workspace the KB screens show. */
export type KbCtx = { orgId: string; org: OrgDetail; ws: Workspace; todayAll?: boolean; setTodayAll?: (all: boolean) => void }

export const KbContext = createContext<KbCtx | null>(null)

export function useKbContext(): KbCtx {
  const c = useContext(KbContext)
  if (!c) throw new Error('KB screens render inside KbLayout')
  return c
}
