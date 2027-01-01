import { QueryClient, QueryObserver } from '@tanstack/react-query'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Doc } from '../editor/schema/model'
import * as client from './client'
import { issuesKeys, type IssueDetail } from './issues'
import { KbData, kbKeys, type PageContent } from './kb'
import { refreshLive } from './live'
import { MemoryOutbox } from './outbox'
import { createQueryClient } from './queries'
import { TODAY_SCREEN, todayKey } from './today'

const org = 'organization'
const item = 'item'
const doc = (text: string): Doc => ({ schemaVersion: 1, content: [{ type: 'paragraph', attrs: { id: 'block' }, content: [{ type: 'text', text }] }] })
afterEach(() => vi.restoreAllMocks())

describe('live invalidations', () => {
  it('skips the originating tab, unrelated scopes and unrelated project lists', async () => {
    const qc = new QueryClient()
    const keys = [issuesKeys.issueList(org, 'project'), issuesKeys.issueList(org, 'other'), ['today', 'other'], ['today', org]]
    for (const key of keys) qc.setQueryData(key, {})
    const invalidated = () => keys.map((key) => qc.getQueryState(key)?.isInvalidated)
    await refreshLive(qc, org, [{ kind: 'issue', originTab: client.tabId, newContainer: { kind: 'project', id: 'project' } }])
    expect(invalidated()).toEqual([false, false, false, false])
    await refreshLive(qc, org, [{ kind: 'issue', newContainer: { kind: 'project', id: 'project' } }])
    expect(invalidated()).toEqual([true, false, false, true])
    await refreshLive(qc, org, [{ kind: 'resync' }])
    expect(invalidated()).toEqual([true, true, false, true])
  })

  it('reads Today again for a changed page only while its screen is open', async () => {
    const qc = new QueryClient()
    const queryKey = todayKey(org, 'ws')
    qc.setQueryData(queryKey, {})
    const observe = (meta?: Record<string, unknown>) => new QueryObserver(qc, { queryKey, queryFn: () => ({}), staleTime: Infinity, meta }).subscribe(() => {})
    const reads = vi.fn()
    qc.getQueryCache().subscribe((e) => { if (e.type === 'updated' && e.action.type === 'fetch') reads() })
    const page = { kind: 'page', id: item, workspaceId: 'ws', fields: ['content'] }
    const rail = observe()
    await refreshLive(qc, org, [page])
    expect(reads).not.toHaveBeenCalled()
    const screen = observe({ [TODAY_SCREEN]: true })
    await refreshLive(qc, org, [{ ...page, workspaceId: 'other' }])
    expect(reads).not.toHaveBeenCalled()
    await refreshLive(qc, org, [page])
    expect(reads).toHaveBeenCalledOnce()
    rail()
    screen()
  })

  it('reads a project’s counts and places again when an agent changes its issues', async () => {
    const qc = new QueryClient()
    const keys = [issuesKeys.issueOverview(org, 'project', 'all'), issuesKeys.issueOverview(org, 'other', 'all'), issuesKeys.projects(org, 'ws'), issuesKeys.projects(org, 'ws2')]
    for (const key of keys) qc.setQueryData(key, {})
    const invalidated = () => keys.map((key) => qc.getQueryState(key)?.isInvalidated)
    const change = { kind: 'issue', id: item, workspaceId: 'ws', newContainer: { kind: 'project', id: 'project' } }
    await refreshLive(qc, org, [{ ...change, fields: ['priority'] }])
    expect(invalidated()).toEqual([true, false, false, false])
    await refreshLive(qc, org, [{ ...change, fields: ['status'] }])
    expect(invalidated()).toEqual([true, false, true, false])
  })

  it('reads an open page again when a folder’s tag or place changes, which can change its AI note', async () => {
    const qc = new QueryClient()
    const key = kbKeys.pageContent(org, item)
    for (const [change, again] of [
      [{ kind: 'folder', id: 'f', fields: ['tag'] }, true],
      [{ kind: 'folder', id: 'f', fields: ['folder'] }, true],
      [{ kind: 'page', id: item, fields: ['tag'] }, true],
      [{ kind: 'folder', id: 'f', fields: ['name'] }, false],
      [{ kind: 'page', id: 'other', fields: ['tag'] }, false],
    ] as const) {
      qc.setQueryData(key, {})
      await refreshLive(qc, org, [{ ...change, fields: [...change.fields] }])
      expect(qc.getQueryState(key)?.isInvalidated, JSON.stringify(change)).toBe(again)
    }
  })

  // Each workspace change used to read a gone version again, and the read
  // (retried after a second) cleared the notice that it is gone.
  it('asks once for a version that is gone, and not again when others change things', async () => {
    const qc = createQueryClient()
    const kb = new KbData(qc, { outbox: new MemoryOutbox(), locks: null })
    const fetch = vi.spyOn(globalThis, 'fetch').mockImplementation(async () => Response.json({ code: 'not_found', message: 'gone' }, { status: 404 }))
    const observer = new QueryObserver(qc, kb.history.versionQuery(org, 'issue', item, 'v1'))
    const stop = observer.subscribe(() => {})
    await vi.waitFor(() => expect(observer.getCurrentResult().isError).toBe(true), { timeout: 500 })
    expect(fetch).toHaveBeenCalledTimes(1)
    await refreshLive(qc, org, [{ kind: 'workspace', id: 'other' }, { kind: 'org' }, { kind: 'issue', id: item }])
    expect(fetch).toHaveBeenCalledTimes(1)
    expect(observer.getCurrentResult().isError).toBe(true)
    // Access may have changed: that is read again.
    await refreshLive(qc, org, [{ kind: 'access_changed' }])
    expect(fetch).toHaveBeenCalledTimes(2)
    stop()
  })

  it('reads again when an active request started before the event', async () => {
    const qc = new QueryClient()
    const key = kbKeys.pageContent(org, item)
    let resolve!: (content: PageContent) => void
    const earlier = new Promise<PageContent>((r) => { resolve = r })
    const queryFn = vi.fn()
      .mockReturnValueOnce(earlier)
      .mockResolvedValue({ content: doc('current'), contentRevision: 2 })
    const observer = new QueryObserver(qc, { queryKey: key, queryFn, staleTime: Infinity })
    const stop = observer.subscribe(() => {})
    const refresh = refreshLive(qc, org, [{ kind: 'page', id: item }])
    resolve({ content: doc('old'), contentRevision: 1 })
    await refresh
    expect(queryFn).toHaveBeenCalledTimes(2)
    expect(qc.getQueryData(key)).toEqual({ content: doc('current'), contentRevision: 2 })
    stop()
  })

  it.each(['page', 'issue'] as const)('holds an open %s through live changes and retry, then reloads the newest tree', async (kind) => {
    const qc = new QueryClient()
    const transport = vi.fn().mockRejectedValueOnce(new client.ApiError(400, 'validation', 'try again'))
      .mockResolvedValueOnce({ version: { number: 4 } })
    const kb = new KbData(qc, { outbox: new MemoryOutbox(), locks: null, transport })
    await kb.start('user')
    let revision = 1
    const row = () => ({ id: item, key: 'TEST-1', projectId: 'project', contentRevision: revision, revision })
    vi.spyOn(globalThis, 'fetch').mockImplementation(async () => Response.json(kind === 'page'
      ? { ...row(), content: doc(String(revision)) }
      : { issue: { ...row(), description: doc(String(revision)) }, project: { id: 'project' }, statuses: [], types: [] }))
    const data = kind === 'page' ? kb : kb.issues
    const observer = kind === 'page'
      ? new QueryObserver(qc, kb.pageQuery(org, item))
      : new QueryObserver(qc, kb.issues.issueByKeyQuery(org, 'TEST-1'))
    const stop = observer.subscribe(() => {})
    await observer.refetch()
    const held = () => kind === 'page'
      ? qc.getQueryData<PageContent>(kbKeys.pageContent(org, item))?.content
      : qc.getQueryData<IssueDetail>(issuesKeys.issueDetail(org, item))?.description
    const unregister = data.registerEditorSnapshot(item, () => doc('my draft'))
    revision = 2
    await refreshLive(qc, org, [{ kind, id: item }], kb)
    expect(held()).toEqual(doc('1'))
    expect(data.staleOf(item)).toMatchObject({ latest: doc('2'), local: doc('my draft'), baseRevision: 1 })
    expect(data.keepStale(org, item)).toBe(true)
    await vi.waitFor(() => expect(data.staleOf(item)?.keepFailed).toBe(true))
    expect(data.staleOf(item)?.local).toEqual(doc('my draft'))
    revision = 3
    await refreshLive(qc, org, [{ kind: 'resync' }], kb)
    expect(data.staleOf(item)?.latest).toEqual(doc('3'))
    expect(data.keepStale(org, item)).toBe(true)
    await vi.waitFor(() => expect(data.staleOf(item)?.kept).toBe(4))
    data.reloadStale(org, item)
    expect(held()).toEqual(doc('3'))
    expect(data.keptNoticeOf(item)).toBe(4)
    expect(transport.mock.calls.map(([name]) => name)).toEqual(['history.KeepAsVersion', 'history.KeepAsVersion'])
    unregister()
    stop()
    await kb.queue.idle()
  })
})
