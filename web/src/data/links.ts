// Links in the AD-16 data layer (story 8): the client title index (AD-24)
// for pickers and chips, a page's backlinks and an issue's linked pages, and
// the explicit link commands through the one queue (optimistic, rolled back
// on refusal). There is no SSE in v0: after this tab's own writes the
// affected reads are invalidated here (content writes refresh backlinks and
// linked pages; renames, moves, creates and status changes refresh the
// title index).

import { queryOptions, type QueryClient } from '@tanstack/react-query'
import {
  ApiError,
  getBacklinks,
  getIssueLinks,
  getTitles,
  newId,
  type BacklinksJSON,
  type IssueLinksJSON,
  type IssueTitleJSON,
  type LinkedPageJSON,
  type PageSummaryJSON,
  type TitlesJSON,
} from './client'
import type { OutboxEntry } from './outbox'
import type { CommandQueue } from './queue'

export const linksKeys = {
  all: (orgId: string) => ['links', orgId] as const,
  titles: (orgId: string) => ['links', orgId, 'titles'] as const,
  backlinksAll: (orgId: string) => ['links', orgId, 'backlinks'] as const,
  backlinks: (orgId: string, pageId: string) => ['links', orgId, 'backlinks', pageId] as const,
  issueLinksAll: (orgId: string) => ['links', orgId, 'issueLinks'] as const,
  issueLinks: (orgId: string, issueId: string) => ['links', orgId, 'issueLinks', issueId] as const,
}

/**
 * Content writes: their result names the items whose link rows changed
 * (`linksChanged`), and only those items' backlinks and linked pages
 * refresh; a save that changed no link refreshes nothing.
 */
const CONTENT_WRITES = new Set(['kb.CreatePage', 'kb.UpdatePageContent', 'issues.CreateIssue', 'issues.UpdateDescription'])

/** Commands whose acknowledgement changes a title, key, status or path: the title index refreshes. */
const TITLE_WRITES = new Set([
  'kb.CreatePage',
  'kb.RenamePage',
  'kb.MovePage',
  'kb.CreateFolder',
  'kb.RenameFolder',
  'kb.MoveFolder',
  'issues.CreateProject',
  'issues.CreateIssue',
  'issues.SetTitle',
  'issues.SetStatus',
])

/** Backlink cards and linked-page chips show issue titles and statuses and page names: changes to those refresh every link read. */
const ISSUE_FIELDS = new Set(['issues.SetTitle', 'issues.SetStatus', 'kb.RenamePage', 'kb.MovePage'])

export type LinksEvent = { kind: 'rejected'; orgId: string; issueId: string; pageId: string; name: string; message: string; unlink: boolean }

type LinkP = { orgId: string; linkId: string; issueId: string; pageId: string }
type UnlinkP = { orgId: string; issueId: string; pageId: string }

/** UI copy for a refused link command (Conventions: Copy). */
export function linksErrorCopy(err: { code: string; details?: Record<string, unknown> }): string {
  switch (err.code) {
    case 'not_found':
      return 'Not found or no access.'
    case 'forbidden':
      return 'You don’t have access to change this.'
    case 'conflict':
      return 'That link conflicts with another one.'
    case 'validation':
      return 'That link isn’t valid.'
    default:
      return 'Couldn’t save. Try again.'
  }
}

// ---- pure helpers (tested) ----------------------------------------------------

export type SortOrder = 'newest' | 'oldest'

/** Items with a link date, newest or oldest first (ties by id, so the order is stable). */
export function sortByLinked<T extends { linkedAt: string; id: string }>(items: T[], order: SortOrder): T[] {
  const sign = order === 'newest' ? -1 : 1
  return [...items].sort((a, b) => sign * (Date.parse(a.linkedAt) - Date.parse(b.linkedAt)) || a.id.localeCompare(b.id))
}

const fold = (s: string) => s.normalize('NFKD').replace(/\p{M}/gu, '').toLowerCase()

function rank(text: string, q: string): number {
  const t = fold(text)
  if (!q) return 1
  if (t.startsWith(q)) return 3
  if (t.split(/[\s/–—-]+/).some((w) => w.startsWith(q))) return 2
  return t.includes(q) ? 1 : 0
}

/** Pages matching the query: name prefix first, then word starts, then anywhere; then by name. */
export function filterPages(pages: PageSummaryJSON[], query: string, limit = 50): PageSummaryJSON[] {
  const q = fold(query.trim())
  return pages
    .map((p) => ({ p, r: Math.max(rank(p.name, q), q ? rank(p.path, q) - 1 : 0) }))
    .filter((x) => x.r > 0)
    .sort((a, b) => b.r - a.r || a.p.name.localeCompare(b.p.name, undefined, { sensitivity: 'base' }) || a.p.id.localeCompare(b.p.id))
    .slice(0, limit)
    .map((x) => x.p)
}

function keyNumber(key: string) {
  const n = Number(key.slice(key.lastIndexOf('-') + 1))
  return Number.isFinite(n) ? n : 0
}

/**
 * Issues matching the query (by key or title) for the issue picker: every
 * project of the org, open issues first and done issues last; within each,
 * the best match, then newest first.
 */
export function filterIssues(issues: IssueTitleJSON[], query: string, limit = 50): IssueTitleJSON[] {
  const q = fold(query.trim())
  const done = (i: IssueTitleJSON) => (i.statusCategory === 'done' ? 1 : 0)
  return issues
    .map((i) => ({ i, r: Math.max(rank(i.key, q) + (q && fold(i.key) === q ? 2 : 0), rank(i.title, q)) }))
    .filter((x) => x.r > 0)
    .sort((a, b) => done(a.i) - done(b.i) || b.r - a.r || keyNumber(b.i.key) - keyNumber(a.i.key) || a.i.key.localeCompare(b.i.key))
    .slice(0, limit)
    .map((x) => x.i)
}

/** Headings of a tree for the section picker: [{id, level, text}] in document order. */
export function treeHeadings(doc: { content?: unknown[] } | undefined): { id: string; level: number; text: string }[] {
  const out: { id: string; level: number; text: string }[] = []
  type N = { type?: string; attrs?: Record<string, unknown>; content?: N[]; text?: string }
  const inline = (ns: N[] | undefined): string => (ns ?? []).map((n) => (n.type === 'text' ? (n.text ?? '') : String(n.attrs?.text ?? ''))).join('')
  const walk = (ns: N[] | undefined) => {
    for (const n of ns ?? []) {
      if (n.type === 'heading' && typeof n.attrs?.id === 'string') {
        out.push({ id: n.attrs.id, level: Number(n.attrs.level ?? 1), text: inline(n.content).trim() || 'Untitled heading' })
      } else if (n.content && n.type !== 'paragraph') walk(n.content)
    }
  }
  walk(doc?.content as N[] | undefined)
  return out
}

/** An issue's linked pages with an explicit link to page added (optimistic Link page). */
export function withExplicit(links: IssueLinksJSON, page: PageSummaryJSON, linkId: string, at: string): IssueLinksJSON {
  const cur = links.outgoing.find((p) => p.id === page.id)
  const outgoing = cur
    ? links.outgoing.map((p) => (p.id === page.id ? { ...p, explicit: true, linkId: p.linkId ?? linkId } : p))
    : [{ ...page, linkedAt: at, content: false, explicit: true, linkId }, ...links.outgoing]
  return { ...links, outgoing }
}

/** An issue's linked pages with its explicit link to pageId removed (optimistic ×). */
export function withoutExplicit(links: IssueLinksJSON, pageId: string): IssueLinksJSON {
  const outgoing = links.outgoing
    .map((p) => (p.id === pageId ? { ...p, explicit: false, linkId: undefined } : p))
    .filter((p) => p.content || p.explicit)
  return { ...links, outgoing }
}

// ---- the data layer ---------------------------------------------------------

export class LinksData {
  private readonly qc: QueryClient
  private readonly queue: CommandQueue
  private eventListeners = new Set<(e: LinksEvent) => void>()

  constructor(qc: QueryClient, queue: CommandQueue) {
    this.qc = qc
    this.queue = queue
    this.registerHandlers()
    queue.onAcked((e, result) => this.acked(e, result))
  }

  onEvent(fn: (e: LinksEvent) => void) {
    this.eventListeners.add(fn)
    return () => {
      this.eventListeners.delete(fn)
    }
  }
  private emit(e: LinksEvent) {
    for (const l of this.eventListeners) l(e)
  }

  /** This tab's own writes refresh the reads they change (no SSE in v0). Link commands refresh their own two ends. */
  private acked(e: OutboxEntry, result: unknown) {
    if (CONTENT_WRITES.has(e.name)) {
      const changed = (result as { linksChanged?: { kind: string; id: string }[] } | null)?.linksChanged ?? []
      for (const it of changed) {
        if (it.kind === 'page') void this.qc.invalidateQueries({ queryKey: linksKeys.backlinks(e.orgId, it.id) })
        else if (it.kind === 'issue') void this.qc.invalidateQueries({ queryKey: linksKeys.issueLinks(e.orgId, it.id) })
      }
    }
    if (ISSUE_FIELDS.has(e.name)) {
      void this.qc.invalidateQueries({ queryKey: linksKeys.backlinksAll(e.orgId) })
      void this.qc.invalidateQueries({ queryKey: linksKeys.issueLinksAll(e.orgId) })
    }
    if (TITLE_WRITES.has(e.name)) void this.qc.invalidateQueries({ queryKey: linksKeys.titles(e.orgId) })
  }

  // ---- queries ----------------------------------------------------------------

  /** The org's title index: every accessible page and issue, for pickers and chips. */
  titlesQuery(orgId: string) {
    return queryOptions({
      queryKey: linksKeys.titles(orgId),
      queryFn: ({ signal }): Promise<TitlesJSON> => getTitles(orgId, signal),
      staleTime: 30_000,
    })
  }

  backlinksQuery(orgId: string, pageId: string) {
    return queryOptions({
      queryKey: linksKeys.backlinks(orgId, pageId),
      queryFn: ({ signal }): Promise<BacklinksJSON> => getBacklinks(orgId, pageId, signal),
      staleTime: 30_000,
      retry: (n, err) => !(err instanceof ApiError && err.status > 0 && err.status < 500) && n < 1,
    })
  }

  issueLinksQuery(orgId: string, issueId: string) {
    return queryOptions({
      queryKey: linksKeys.issueLinks(orgId, issueId),
      queryFn: async ({ signal }): Promise<IssueLinksJSON> => {
        const l = await getIssueLinks(orgId, issueId, signal)
        // The server's links plus what queued link commands change.
        this.qc.setQueryData(linksKeys.issueLinks(orgId, issueId), l)
        this.queue.reapply((e) => e.orgId === orgId && e.target === issueId && e.name.startsWith('links.'))
        return this.qc.getQueryData<IssueLinksJSON>(linksKeys.issueLinks(orgId, issueId)) ?? l
      },
      staleTime: 30_000,
      retry: (n, err) => !(err instanceof ApiError && err.status > 0 && err.status < 500) && n < 1,
    })
  }

  // ---- actions ----------------------------------------------------------------

  /** links.LinkIssuePage: the page shows at once on the issue's Linked pages. */
  linkIssuePage(orgId: string, issueId: string, page: PageSummaryJSON) {
    const linkId = newId()
    this.pageNames.set(page.id, page)
    this.queue.enqueue({
      orgId,
      name: 'links.LinkIssuePage',
      target: issueId,
      deps: [page.id],
      payload: { orgId, linkId, issueId, pageId: page.id } satisfies LinkP,
    })
    return linkId
  }

  /** links.UnlinkIssuePage: the explicit link goes at once (a content link stays). */
  unlinkIssuePage(orgId: string, issueId: string, pageId: string) {
    this.queue.enqueue({ orgId, name: 'links.UnlinkIssuePage', target: issueId, payload: { orgId, issueId, pageId } satisfies UnlinkP })
  }

  /** Pages linked from this tab, for the optimistic row (the queue stores only ids). */
  private pageNames = new Map<string, PageSummaryJSON>()

  private pageSummary(orgId: string, pageId: string): PageSummaryJSON | undefined {
    return this.pageNames.get(pageId) ?? this.qc.getQueryData<TitlesJSON>(linksKeys.titles(orgId))?.pages.find((p) => p.id === pageId)
  }

  private patchLinks(orgId: string, issueId: string, fn: (l: IssueLinksJSON) => IssueLinksJSON) {
    const key = linksKeys.issueLinks(orgId, issueId)
    const l = this.qc.getQueryData<IssueLinksJSON>(key)
    if (l) this.qc.setQueryData<IssueLinksJSON>(key, fn(l))
  }

  private refetchLinks(orgId: string, issueId: string, pageId: string) {
    void this.qc.invalidateQueries({ queryKey: linksKeys.issueLinks(orgId, issueId) })
    void this.qc.invalidateQueries({ queryKey: linksKeys.backlinks(orgId, pageId) })
  }

  private registerHandlers() {
    const q = this.queue
    const before = (orgId: string, issueId: string, pageId: string): LinkedPageJSON | null =>
      this.qc.getQueryData<IssueLinksJSON>(linksKeys.issueLinks(orgId, issueId))?.outgoing.find((p) => p.id === pageId) ?? null
    const restore = (p: { orgId: string; issueId: string; pageId: string }, prev: unknown) => {
      this.patchLinks(p.orgId, p.issueId, (l) => {
        const rest = l.outgoing.filter((x) => x.id !== p.pageId)
        return { ...l, outgoing: prev ? [prev as LinkedPageJSON, ...rest] : rest }
      })
    }

    q.register('links.LinkIssuePage', {
      apply: (e) => {
        const p = e.payload as LinkP
        const prev = before(p.orgId, p.issueId, p.pageId)
        const page = this.pageSummary(p.orgId, p.pageId)
        if (page) this.patchLinks(p.orgId, p.issueId, (l) => withExplicit(l, page, p.linkId, new Date().toISOString()))
        return prev
      },
      acked: (e) => {
        const p = e.payload as LinkP
        this.refetchLinks(p.orgId, p.issueId, p.pageId)
      },
      rejected: (e, err) => {
        const p = e.payload as LinkP
        restore(p, e.prev)
        this.refetchLinks(p.orgId, p.issueId, p.pageId)
        const name = this.pageSummary(p.orgId, p.pageId)?.name ?? 'page'
        this.emit({ kind: 'rejected', orgId: p.orgId, issueId: p.issueId, pageId: p.pageId, name, message: linksErrorCopy(err), unlink: false })
      },
    })

    q.register('links.UnlinkIssuePage', {
      apply: (e) => {
        const p = e.payload as UnlinkP
        const prev = before(p.orgId, p.issueId, p.pageId)
        this.patchLinks(p.orgId, p.issueId, (l) => withoutExplicit(l, p.pageId))
        return prev
      },
      acked: (e) => {
        const p = e.payload as UnlinkP
        this.refetchLinks(p.orgId, p.issueId, p.pageId)
      },
      rejected: (e, err) => {
        const p = e.payload as UnlinkP
        restore(p, e.prev)
        this.refetchLinks(p.orgId, p.issueId, p.pageId)
        const name = this.pageSummary(p.orgId, p.pageId)?.name ?? 'page'
        this.emit({ kind: 'rejected', orgId: p.orgId, issueId: p.issueId, pageId: p.pageId, name, message: linksErrorCopy(err), unlink: true })
      },
    })
  }

  /** Sign-out: nothing of this layer outlives the session (the query cache is cleared by the caller). */
  clear() {
    this.pageNames.clear()
  }
}
