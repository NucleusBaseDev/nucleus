// Reading a workspace's projects and a project's issue lists (the list, the
// board and filtered views): whole refreshes, and the next page on request.

import { queryOptions, type QueryClient } from '@tanstack/react-query'
import { getIssueOverview, getIssues, getProjects, type GroupCountJSON, type IssueJSON } from './client'
import type { IssueCache } from './issueCache'
import { issuesKeys, type IdList, type IssueOverview, type IssuePlace, type IssuesEvent } from './issueRows'
import { DEFAULT_VIEW, localDate, viewKey, viewParams, type ListView } from './issueView'
import type { CommandQueue } from './queue'
import { retryOnce, storedEditsKnown } from './reads'
import type { Signals } from './signals'

/** A refresh reads the loaded pages again, not the next one: if that failed to load, the list goes on saying so. */
function stillMissing(before: IdList | undefined, nextCursor: string | undefined): Pick<IdList, 'loadError'> {
  return nextCursor && before?.loadError ? { loadError: before.loadError } : {}
}

type IssuePage = Awaited<ReturnType<typeof getIssues>>

export class IssueLists {
  private readonly qc: QueryClient
  private readonly queue: CommandQueue
  private readonly cache: IssueCache
  private readonly signals: Signals<IssuesEvent>
  /** The next page being read, per list: a refresh waits for it. */
  private readonly pageLoads = new Map<string, Promise<void>>()

  constructor(qc: QueryClient, queue: CommandQueue, cache: IssueCache, signals: Signals<IssuesEvent>) {
    this.qc = qc
    this.queue = queue
    this.cache = cache
    this.signals = signals
  }

  projectsQuery(orgId: string, wsId: string) {
    return queryOptions({
      queryKey: issuesKeys.projects(orgId, wsId),
      queryFn: async ({ signal }): Promise<IdList> => {
        const ids: string[] = []
        let cursor: string | undefined
        do {
          const countedAt = this.cache.changes.mark()
          const page = await getProjects(orgId, wsId, cursor, signal)
          for (const p of page.projects) {
            this.cache.setProject(orgId, p, countedAt)
            ids.push(p.id)
          }
          cursor = page.nextCursor
        } while (cursor)
        return { ids }
      },
      staleTime: 30_000,
    })
  }

  /**
   * A project's statuses, types, labels and members, for a place that shows a
   * few of its issues without its list. Only an issue list carries them: the
   * shortest one is read. They end up in the project's row.
   */
  catalogQuery(orgId: string, projectId: string) {
    return queryOptions({
      queryKey: issuesKeys.catalog(orgId, projectId),
      queryFn: async ({ signal }): Promise<true> => {
        const countedAt = this.cache.changes.mark()
        this.cache.setProjectOf(orgId, await getIssues(orgId, projectId, undefined, signal, { limit: '1' }), countedAt)
        return true
      },
      staleTime: 30_000,
      retry: retryOnce,
    })
  }

  issueListQuery(orgId: string, projectId: string, view: ListView = DEFAULT_VIEW) {
    const k = viewKey(view)
    if (k !== 'all') return this.viewListQuery(orgId, projectId, view, k)
    const key = issuesKeys.issueList(orgId, projectId)
    const params = viewParams(DEFAULT_VIEW, localDate())
    return queryOptions({
      queryKey: key,
      queryFn: async ({ signal }): Promise<IdList> => {
        await storedEditsKnown(this.queue)
        const previous = this.qc.getQueryData<IdList>(key)
        const loadingPage = this.pageLoads.get(`${orgId}:${projectId}:all`)
        if (loadingPage) await loadingPage
        const before = this.qc.getQueryData<IdList>(key) ?? previous
        const beforeIds = new Set(before?.ids ?? [])
        const optimistic = new Set((before?.ids ?? []).filter((id) => {
          const row = this.cache.issue(orgId, id)
          return !!row && (!!row.pending || !!row.failed || !!row.commandId)
        }))
        // Newer issues can shift a previously loaded row onto the next page.
        // Keep fetching until those rows are found or the list is exhausted.
        const remaining = new Set([...beforeIds].filter((id) => !optimistic.has(id)))
        const ids: string[] = []
        const refreshed: IssueJSON[] = []
        let last: IssuePage | undefined
        let nextCursor: string | undefined
        let groups: GroupCountJSON[] | undefined
        let pagesLoaded = 0
        let countedAt = 0
        const loadedPages = before?.loaded ? (before.pagesLoaded ?? 1) : 1
        const wasComplete = !!before?.loaded && !before.nextCursor
        do {
          countedAt = this.cache.changes.mark()
          const page = await getIssues(orgId, projectId, nextCursor, signal, params)
          last = page
          this.cache.noteParents(page.parents)
          for (const i of page.issues) { refreshed.push(i); ids.push(i.id); remaining.delete(i.id) }
          nextCursor = page.nextCursor
          groups = page.groups ?? groups
          pagesLoaded++
        } while (nextCursor && (wasComplete || pagesLoaded < loadedPages || remaining.size > 0))
        this.cache.setProjectOf(orgId, last, countedAt)
        for (const i of refreshed) this.cache.setIssue(orgId, { ...i })
        // Preserve creates acknowledged while the request was in flight, but
        // discard server rows no longer present in the refreshed pages.
        const current = this.qc.getQueryData<IdList>(key)
        for (const id of current?.ids ?? []) if (!beforeIds.has(id) || optimistic.has(id)) ids.unshift(id)
        this.qc.setQueryData<IdList>(key, { ids: [...new Set(ids)], nextCursor, loaded: true, pagesLoaded, groups, countedAt, ...stillMissing(before, nextCursor) })
        this.signals.notify()
        this.cache.reapplyOrg(orgId)
        return this.qc.getQueryData<IdList>(key) ?? { ids }
      },
      staleTime: (query) => query.state.data?.loaded === false ? 0 : 30_000,
      retry: retryOnce,
    })
  }

  /** A filtered or sorted view's server list: as many pages as were loaded before, then more on request. */
  private viewListQuery(orgId: string, projectId: string, view: ListView, k: string) {
    const key = issuesKeys.issueList(orgId, projectId, k)
    return queryOptions({
      queryKey: key,
      queryFn: async ({ signal }): Promise<IdList> => {
        await storedEditsKnown(this.queue)
        const loadingPage = this.pageLoads.get(`${orgId}:${projectId}:${k}`)
        if (loadingPage) await loadingPage
        const before = this.qc.getQueryData<IdList>(key)
        const loadedPages = before?.loaded ? (before.pagesLoaded ?? 1) : 1
        const params = viewParams(view, localDate())
        const ids: string[] = []
        let nextCursor: string | undefined
        let groups: GroupCountJSON[] | undefined
        let pagesLoaded = 0
        let countedAt = 0
        do {
          countedAt = this.cache.changes.mark()
          const page = await getIssues(orgId, projectId, nextCursor, signal, params)
          this.storePage(orgId, page, countedAt)
          for (const i of page.issues) ids.push(i.id)
          nextCursor = page.nextCursor
          groups = page.groups ?? groups
          pagesLoaded++
        } while (nextCursor && pagesLoaded < loadedPages)
        const out: IdList = { ids: [...new Set(ids)], nextCursor, loaded: true, pagesLoaded, groups, countedAt, ...stillMissing(before, nextCursor) }
        this.qc.setQueryData<IdList>(key, out)
        this.signals.notify()
        this.cache.reapplyOrg(orgId)
        return out
      },
      staleTime: 30_000,
      retry: retryOnce,
    })
  }

  /**
   * The server's counts of the view, for a list that isn't all loaded, and with `place` where one issue
   * stands in it. The project's open count comes with them.
   */
  overviewQuery(orgId: string, projectId: string, view: ListView, place?: IssuePlace) {
    return queryOptions({
      queryKey: issuesKeys.issueOverview(orgId, projectId, viewKey(view), place),
      queryFn: async ({ signal }): Promise<IssueOverview> => {
        await storedEditsKnown(this.queue)
        const countedAt = this.cache.changes.mark()
        const params = { ...viewParams(view, localDate()), issue: place?.issueId, layout: place?.layout }
        const overview = await getIssueOverview(orgId, projectId, params, signal)
        this.cache.setCounts(orgId, projectId, { openCount: overview.open, doneThisWeek: overview.doneThisWeek }, countedAt)
        return { ...overview, countedAt }
      },
      staleTime: 30_000,
      retry: retryOnce,
    })
  }

  /** The rows a page brought: its project, the parents it names, and its issues. */
  private storePage(orgId: string, page: IssuePage, countedAt: number) {
    this.cache.setProjectOf(orgId, page, countedAt)
    this.cache.noteParents(page.parents)
    for (const i of page.issues) this.cache.setIssue(orgId, { ...i })
  }

  async loadMore(orgId: string, projectId: string, view: ListView = DEFAULT_VIEW) {
    const k = viewKey(view)
    const key = issuesKeys.issueList(orgId, projectId, k)
    const loadKey = `${orgId}:${projectId}:${k}`
    if (this.pageLoads.has(loadKey) || this.qc.isFetching({ queryKey: key, exact: true })) return
    const list = this.qc.getQueryData<IdList>(key)
    if (!list?.nextCursor || list.loadingMore) return
    const cursor = list.nextCursor
    const params = viewParams(view, localDate())
    this.qc.setQueryData<IdList>(key, { ...list, loadingMore: true, loadError: undefined })
    this.signals.notify()
    const run = async () => {
      const countedAt = this.cache.changes.mark()
      try {
        const page = await this.qc.fetchQuery({
          queryKey: ['issues', orgId, 'issuePage', projectId, k, cursor],
          queryFn: ({ signal }) => getIssues(orgId, projectId, cursor, signal, params),
          staleTime: 0,
          retry: false,
        })
        const current = this.qc.getQueryData<IdList>(key)
        if (!current || current.nextCursor !== cursor) return
        this.storePage(orgId, page, countedAt)
        this.qc.setQueryData<IdList>(key, { ...current, ids: [...new Set([...current.ids, ...page.issues.map((i) => i.id)])], nextCursor: page.nextCursor, pagesLoaded: (current.pagesLoaded ?? 1) + 1, loadingMore: false, ...(page.groups ? { groups: page.groups, countedAt } : {}) })
        this.cache.reapplyOrg(orgId)
      } catch {
        const current = this.qc.getQueryData<IdList>(key)
        if (current?.nextCursor === cursor) this.qc.setQueryData<IdList>(key, { ...current, loadingMore: false, loadError: 'More issues could not be loaded.' })
      } finally {
        this.signals.notify()
      }
    }
    const task = run()
    this.pageLoads.set(loadKey, task)
    try { await task } finally { if (this.pageLoads.get(loadKey) === task) this.pageLoads.delete(loadKey) }
  }
}
