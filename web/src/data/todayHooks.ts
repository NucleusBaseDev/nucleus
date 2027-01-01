// Today for the screens: the read, this tab's changes on top of it, and what
// opening the screen does. The groups themselves are in todayGroups.

import { useMutation, useQuery, useQueryClient, type QueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { atLeast, roleFor, useAccess } from './access'
import type { ProjectRow } from './issues'
import { useIssues, useIssuesVersion, useOrgProjects } from './issuesHooks'
import { useKbContext } from './kbContext'
import type { QueueEntry } from './queue'
import { useSession } from './queries'
import { getMoreToday, getToday, issuesOf, openToday, TODAY_SCREEN, todayKey, withMore, type PagedGroup, type TodayRead } from './today'
import { groupToday, type LocalIssue, type TodayGroups, type TodayIssue } from './todayGroups'

/**
 * Who reads Today: its `screen` every minute, with every change that others
 * make; `light` is for a number or a position elsewhere, every five minutes and
 * when an issue changes.
 */
type Reader = 'screen' | 'light'

function useTodayQuery(orgId: string, workspaceId: string, reader: Reader, enabled: boolean) {
  const qc = useQueryClient()
  const issues = useIssues()
  const light = reader === 'light'
  return useQuery<TodayRead>({
    queryKey: todayKey(orgId, workspaceId),
    enabled,
    meta: light ? undefined : { [TODAY_SCREEN]: true },
    // Long enough to read an issue and come back to the same rows, where no rail keeps them.
    gcTime: 30 * 60_000,
    // Ask the server for its calendar date; the browser's zone may differ.
    refetchInterval: (q) => Math.max(1, Math.min(light ? 300_000 : 60_000, q.state.data?.rolloverInMs ?? 60_000)),
    refetchOnWindowFocus: light ? false : 'always',
    retry: light ? false : 1,
    queryFn: async ({ signal }) => {
      const countedAt = issues.markChanges()
      const read = await getToday(orgId, workspaceId, signal, () => qc.getQueryData<TodayRead>(todayKey(orgId, workspaceId))?.pages)
      issues.applyToday(orgId, issuesOf(read))
      return { ...read, countedAt }
    },
  })
}

export type Today = {
  query: ReturnType<typeof useTodayQuery>
  groups: TodayGroups
  /** Issues added on Today that wait to be saved, in a project that isn't available. They count as due. */
  unsaved: QueueEntry[]
}

/** Today of a workspace ('' for all that the user can see), with this tab's changes applied. */
export function useToday(workspaceId: string, reader: Reader = 'light', enabled = true): Today {
  const { orgId, org } = useKbContext()
  const issues = useIssues()
  useIssuesVersion()
  const user = useSession().data?.user
  const access = useAccess(user?.root ? undefined : orgId).data
  const query = useTodayQuery(orgId, workspaceId, reader, enabled)
  const projects = useOrgProjects(orgId, org.workspaces).projects.filter((p) => !workspaceId || p.workspaceId === workspaceId)
  const countedAt = query.data?.countedAt ?? 0

  const itemOf = (project: ProjectRow, issue: TodayIssue['issue'], workspace = org.workspaces.find((w) => w.id === project.workspaceId)): TodayIssue[] =>
    workspace ? [{ workspace, project, statuses: project.statuses ?? [], issue }] : []
  // Unsaved issues come from their project's list, so they survive a refetch, a retry and a reload.
  const local: LocalIssue[] = projects.flatMap((project) => [
    ...(issues.listIds(orgId, project.id) ?? []).flatMap((id) => {
      const issue = issues.issue(orgId, id)
      return issue?.pending || issue?.failed ? itemOf(project, issue).map((item) => ({ item })) : []
    }),
    ...(query.data ? issues.changesSince(project.id, countedAt) : []).flatMap(({ before, after }) =>
      // Without its project's statuses nobody can say where it belongs.
      after && project.statuses?.some((s) => s.id === after.statusId) ? itemOf(project, after).map((item) => ({ item, before })) : []),
  ])
  const groups = groupToday(query.data, local, {
    userId: user?.id,
    canEdit: (p) => (user?.root ? true : access && atLeast(roleFor(access, { workspaceId: p.workspaceId, projectId: p.id }), 'editor')),
    issue: (id) => issues.issue(orgId, id),
    project: (id) => issues.project(orgId, id),
  })
  const shown = new Set(groups.due.map((i) => i.issue.id))
  const unsaved = issues.pendingToday(orgId).filter((e) =>
    (!workspaceId || e.meta?.todayWorkspaceId === workspaceId) && !shown.has(e.target) && !projects.some((p) => p.id === e.payload.projectId))
  return { query, groups, unsaved }
}

/** What waits for the user: due issues and Needs you. The number on Today, in the rail and the tab bar. */
export const waiting = ({ groups, unsaved }: Today) => groups.due.length + unsaved.length + groups.needsYou.count

/**
 * The issues of a workspace that wait for the user, newest first, as Today
 * lists them under Needs you; undefined until they are read.
 */
export function useNeedsYou(workspaceId: string): TodayGroups['needsYou'] | undefined {
  const { query, groups } = useToday(workspaceId)
  return query.data && groups.needsYou
}

/** Reads the next page of a group. */
export function useMoreToday(workspaceId: string, group: PagedGroup) {
  const { orgId } = useKbContext()
  const qc = useQueryClient()
  const issues = useIssues()
  return useMutation({
    mutationFn: async () => {
      const key = todayKey(orgId, workspaceId)
      const cursor = qc.getQueryData<TodayRead>(key)?.[group]?.nextCursor
      if (!cursor) return
      const next = await getMoreToday(orgId, workspaceId, cursor)
      issues.applyToday(orgId, issuesOf(next))
      let same = false
      qc.setQueryData<TodayRead>(key, (read) => {
        if (!read) return read
        same = read[group]?.nextCursor === cursor
        return { ...(same ? withMore(read, group, next) : read), pages: { ...read.pages, [group]: (read.pages?.[group] ?? 1) + 1 } }
      })
      // Read again meanwhile: the page that was asked for doesn't follow on any more. A read still on its way may leave it out.
      if (!same || qc.isFetching({ queryKey: key, exact: true })) await qc.refetchQueries({ queryKey: key, exact: true })
    },
  })
}

/** As long as the server keeps the Changed group of a visit (issues.TodayAway). Only what shows while it answers depends on it. */
const SAME_VISIT_MS = 30 * 60_000
const opened = new WeakMap<QueryClient, Map<string, number>>()

/**
 * Tells the server once that Today was opened, and reads it again: the first
 * read may still count from the visit before. Returns whether the Changed group
 * is of this visit, so that it isn't drawn and then drawn anew.
 */
export function useOpenToday(workspaceId: string, refetch: () => Promise<unknown>): boolean {
  const { orgId } = useKbContext()
  const qc = useQueryClient()
  const key = `${orgId}/${workspaceId}`
  const [settled, setSettled] = useState<string[]>([])
  const [before] = useState(() => new Map(opened.get(qc)))
  useEffect(() => {
    let left = false
    const visits = opened.get(qc) ?? new Map<string, number>()
    opened.set(qc, visits)
    void (async () => {
      await openToday(orgId, workspaceId)
      visits.set(key, Date.now())
      const has = () => qc.getQueryData(todayKey(orgId, workspaceId)) !== undefined
      // While there is nothing yet, this only waits for the first read.
      if (!left && !has()) await refetch()
      if (!left) await refetch()
      if (!left) setSettled((keys) => [...keys, key])
    })()
    return () => { left = true }
  }, [qc, key, orgId, workspaceId, refetch])
  const [now] = useState(() => Date.now())
  return settled.includes(key) || now - (before.get(key) ?? 0) < SAME_VISIT_MS
}
