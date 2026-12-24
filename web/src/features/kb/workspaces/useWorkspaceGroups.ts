import { useQueries } from '@tanstack/react-query'
import { useMemo } from 'react'
import { useKbContext } from '../../../data/kbContext'
import { orgQuery, useOrgs } from '../../../data/queries'

/**
 * The workspaces the user can switch to, under their organizations, with only
 * those whose name has `needle` (lower case) in it. Other organizations'
 * workspaces load once `open`.
 */
export function useWorkspaceGroups(open: boolean, needle: string) {
  const { orgId, org } = useKbContext()
  const orgList = useOrgs().data
  // Every organization the user belongs to, the current one from its loaded detail.
  const others = useMemo(() => (orgList ?? []).filter((o) => o.id !== orgId), [orgList, orgId])
  const details = useQueries({ queries: others.map((o) => ({ ...orgQuery(o.id), enabled: open })) })
  const order = orgList?.length ? orgList : [{ id: orgId, name: org.name }]
  return order.map((o) => {
    const q = o.id === orgId ? undefined : details[others.findIndex((x) => x.id === o.id)]
    const detail = o.id === orgId ? org : q?.data
    const workspaces = (detail?.workspaces ?? []).filter((w) => !needle || w.name.toLowerCase().includes(needle))
    return { id: o.id, name: detail?.name ?? o.name, workspaces, loading: !detail && !q?.isError, failed: !detail && !!q?.isError }
  }).filter((g) => g.workspaces.length || (!needle && (g.loading || g.failed)))
}
