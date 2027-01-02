import { useQueries } from '@tanstack/react-query'
import { useMemo } from 'react'
import { orgQuery, useOrgs } from '../../../data/queries'

/** The workspaces of the user's other organizations, each with its organization; they load once `wanted`. */
export function useOtherWorkspaces(orgId: string, wanted: boolean) {
  const orgs = useOrgs().data
  const others = useMemo(() => (orgs ?? []).filter((o) => o.id !== orgId), [orgs, orgId])
  const details = useQueries({ queries: others.map((o) => ({ ...orgQuery(o.id), enabled: wanted })) })
  return details.flatMap(({ data }) => (data?.workspaces ?? []).map((w) => ({ id: w.id, name: w.name, orgId: data!.id, orgName: data!.name })))
}
