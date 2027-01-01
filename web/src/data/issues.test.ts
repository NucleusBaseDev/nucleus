import { QueryClient } from '@tanstack/react-query'
import { describe, expect, it, vi } from 'vitest'
import type { Doc } from '../editor/schema/model'
import * as client from './client'
import { ApiError, type IssueJSON, type StatusJSON } from './client'
import { HTML_BLOCK_TOO_LARGE, isIncomplete, issuesErrorCopy, issuesKeys, prefixProblem, suggestPrefix, titleProblem, type IdList, type IssueDetail, type IssueRow, type ProjectRow } from './issues'
import { arrange, DEFAULT_VIEW } from './issueView'
import { KbData } from './kb'
import { MemoryOutbox } from './outbox'
import type { Transport } from './queue'

const ORG = '0198c9a0-0000-7000-8000-0000000000aa'
const P = 'project-1'
const now = '2026-11-27T10:00:00.000000000Z'

type Call = { name: string; payload: Record<string, unknown>; commandId: string; resolve: (v: unknown) => void; reject: (e: unknown) => void }

const tick = () => new Promise((r) => setTimeout(r, 0))

const statuses: StatusJSON[] = [
  { id: 'st-backlog', projectId: P, name: 'Backlog', category: 'backlog', rank: 'a0', waitsForPerson: false },
  { id: 'st-todo', projectId: P, name: 'Todo', category: 'unstarted', rank: 'a1', waitsForPerson: false },
  { id: 'st-prog', projectId: P, name: 'In progress', category: 'started', rank: 'a2', waitsForPerson: false },
  { id: 'st-review', projectId: P, name: 'Review', category: 'started', rank: 'a3', waitsForPerson: false },
  { id: 'st-done', projectId: P, name: 'Done', category: 'done', rank: 'a4', waitsForPerson: false },
]

const project: ProjectRow = {
  id: P,
  workspaceId: 'ws',
  name: 'Build',
  keyPrefix: 'BLD',
  revision: 1,
  createdBy: 'u',
  createdAt: now,
  updatedAt: now,
  openCount: 0,
  statuses,
  types: [{ id: 'ty-task', projectId: P, name: 'Task', rank: 'a0' }],
}

/** What a list and the issue view send besides the issues. */
const listed = { project, statuses, types: project.types!, labels: [], members: [], attributes: [], doneThisWeek: 0 }

const issueJSON = (id: string, n: number, title: string, statusId = 'st-todo'): IssueJSON => ({
  id,
  projectId: P,
  number: n,
  key: `BLD-${n}`,
  title,
  statusId,
  typeId: 'ty-task',
  priority: 'none',
  assigneeId: '',
  labelIds: [],
  dueDate: '',
  parentId: '', claim: null,
  // As the server starts them: newest on top.
  rank: String(500_000_000_000 - n),
  custom: {},
  revision: 1,
  contentRevision: 1,
  createdBy: 'u',
  createdAt: now,
  updatedAt: now,
  statusChangedAt: null,
  doneAt: null,
})

function setup(outbox = new MemoryOutbox()) {
  const qc = new QueryClient()
  const calls: Call[] = []
  const transport: Transport = (name, payload, commandId) => new Promise((resolve, reject) => calls.push({ name, payload, commandId, resolve, reject }))
  const kb = new KbData(qc, { transport, outbox, retryDelays: [5], tabId: 'tab', locks: null })
  qc.setQueryData(issuesKeys.project(ORG, P), project)
  qc.setQueryData<IdList>(issuesKeys.issueList(ORG, P), { ids: [] })
  const events: unknown[] = []
  kb.issues.onEvent((e) => events.push(e))
  return { qc, kb, issues: kb.issues, calls, events, outbox }
}

const row = (s: ReturnType<typeof setup>, id: string) => s.qc.getQueryData<IssueRow>(issuesKeys.issueRow(ORG, id))
const incomplete = (s: ReturnType<typeof setup>) => isIncomplete(s.qc.getQueryData<IdList>(issuesKeys.issueList(ORG, P)))
const ids = (s: ReturnType<typeof setup>) => s.qc.getQueryData<IdList>(issuesKeys.issueList(ORG, P))?.ids

describe('the order by hand', () => {
  /** Cached issues a, b, c, top to bottom. */
  const ordered = async () => {
    const s = setup()
    await s.kb.start('u')
    for (const [id, n] of [['a', 3], ['b', 2], ['c', 1]] as const) s.qc.setQueryData(issuesKeys.issueRow(ORG, id), issueJSON(id, n, id))
    s.qc.setQueryData<IdList>(issuesKeys.issueList(ORG, P), { ids: ['a', 'b', 'c'], loaded: true })
    const order = () => arrange(project, ids(s)!.map((id) => row(s, id)!), { ...DEFAULT_VIEW, sort: 'manual', dir: 'asc', group: 'none' }, '2026-11-27')[0].issues.map((i) => i.id)
    return { ...s, s, order }
  }

  it('moves a card at once, keeps the place on another change, and takes the server’s rank', async () => {
    const { s, issues, calls, order } = await ordered()
    issues.setStatus(ORG, 'c', 'st-done')
    issues.reorder(ORG, 'c', { after: 'a', before: 'b' })
    expect(order()).toEqual(['a', 'c', 'b'])
    await tick()
    calls[0].resolve({ ...issueJSON('c', 1, 'c', 'st-done'), revision: 2 })
    await tick()
    expect(order()).toEqual(['a', 'c', 'b'])
    expect(calls[1]).toMatchObject({ name: 'issues.Reorder', payload: { orgId: ORG, issueId: 'c', after: 'a', before: 'b' } })
    calls[1].resolve({ ...issueJSON('c', 1, 'c', 'st-done'), revision: 3, rank: '499999999997V' })
    await tick()
    expect(row(s, 'c')?.rank).toBe('499999999997V')
    expect(order()).toEqual(['a', 'c', 'b'])
  })

  it('puts the card back when the move is refused, and says why', async () => {
    const { s, issues, calls, events, order } = await ordered()
    issues.reorder(ORG, 'a', { after: 'c' })
    expect(order()).toEqual(['b', 'c', 'a'])
    await tick()
    calls[0].reject(new ApiError(404, 'not_found', 'gone', { reason: 'place' }))
    await tick()
    expect(order()).toEqual(['a', 'b', 'c'])
    expect(s.qc.getQueryState(issuesKeys.issueList(ORG, P))?.isInvalidated).toBe(true)
    expect(events).toContainEqual(expect.objectContaining({ kind: 'rejected', id: 'a', field: 'rank', message: 'That place isn’t there any more. Try again.' }))
  })

  it('drops the place in another column when the change of column is refused', async () => {
    const { s, issues, calls, order } = await ordered()
    const status = row(s, 'c')?.statusId
    issues.setStatus(ORG, 'c', 'st-done')
    issues.reorder(ORG, 'c', { before: 'a' }, true)
    expect(order()).toEqual(['c', 'a', 'b'])
    await tick()
    calls[0].reject(new ApiError(403, 'forbidden', 'no'))
    await tick()
    expect(calls.map((c) => c.name)).toEqual(['issues.SetStatus'])
    expect(row(s, 'c')?.statusId).toBe(status)
    expect(order()).toEqual(['a', 'b', 'c'])
  })

  it('keeps a move of its own when an earlier change is refused', async () => {
    const { issues, calls, order } = await ordered()
    issues.setStatus(ORG, 'c', 'st-done')
    issues.reorder(ORG, 'c', { before: 'a' })
    await tick()
    calls[0].reject(new ApiError(403, 'forbidden', 'no'))
    await tick()
    expect(calls.map((c) => c.name)).toEqual(['issues.SetStatus', 'issues.Reorder'])
    expect(order()).toEqual(['c', 'a', 'b'])
  })

  it('sends a project’s moves one at a time, as they were made', async () => {
    const { issues, calls, order } = await ordered()
    issues.reorder(ORG, 'c', { before: 'a' })
    issues.reorder(ORG, 'b', { after: 'c', before: 'a' })
    expect(order()).toEqual(['c', 'b', 'a'])
    await tick()
    expect(calls.map((c) => c.payload.issueId)).toEqual(['c'])
    calls[0].resolve({ ...issueJSON('c', 1, 'c'), revision: 2, rank: '499999999996' })
    await tick()
    expect(calls.map((c) => c.payload.issueId)).toEqual(['c', 'b'])
    expect(order()).toEqual(['c', 'b', 'a'])
  })

  it('reads the lists again when the server gave the whole project new ranks', async () => {
    const { s, issues, calls, order } = await ordered()
    issues.reorder(ORG, 'c', { after: 'a', before: 'b' })
    await tick()
    calls[0].resolve({ ...issueJSON('c', 1, 'c'), revision: 2, rank: '500000000001V', respread: true })
    await tick()
    expect(order()).toEqual(['a', 'c', 'b'])
    expect(s.qc.getQueryState(issuesKeys.issueList(ORG, P))?.isInvalidated).toBe(true)
  })

  it('shows new issues on top before the server answers', async () => {
    const { issues, order } = await ordered()
    const first = issues.createIssue(ORG, P, 'First')
    const second = issues.createIssue(ORG, P, 'Second')
    expect(order()).toEqual([second, first, 'a', 'b', 'c'])
  })
})

describe('issues data layer', () => {
  it('keeps optimistic fields when a later refresh page fails', async () => {
    const s = setup()
    await s.kb.start('u')
    const first = issueJSON('i2', 2, 'Second')
    s.qc.setQueryData(issuesKeys.issueRow(ORG, 'i2'), first)
    s.qc.setQueryData<IdList>(issuesKeys.issueList(ORG, P), { ids: ['i2', 'i1'], loaded: true, pagesLoaded: 2 })
    s.issues.setStatus(ORG, 'i2', 'st-done')
    const get = vi.spyOn(client, 'getIssues')
      .mockResolvedValueOnce({ ...listed, issues: [first], nextCursor: 'next' })
      .mockRejectedValue(new ApiError(400, 'validation', 'failed'))
    try {
      await expect(s.qc.fetchQuery({ ...s.issues.issueListQuery(ORG, P), staleTime: 0 })).rejects.toThrow()
      expect(row(s, 'i2')?.statusId).toBe('st-done')
      expect(ids(s)).toEqual(['i2', 'i1'])
    } finally { get.mockRestore() }
  })
  it('names a parent that is not on a loaded page (FR-42)', async () => {
    const s = setup()
    await s.kb.start('u')
    s.qc.removeQueries({ queryKey: issuesKeys.issueList(ORG, P) })
    const sub = { ...issueJSON('i2', 2, 'Second'), parentId: 'i1' }
    const get = vi.spyOn(client, 'getIssues').mockResolvedValue({ ...listed, issues: [sub], parents: [{ id: 'i1', key: 'BLD-1', title: 'First', statusId: 'st-todo' }], nextCursor: 'next' })
    try {
      await s.qc.fetchQuery(s.issues.issueListQuery(ORG, P))
      expect(s.issues.parentKey(ORG, row(s, 'i2')!)).toBe('BLD-1')
      s.issues.setParent(ORG, 'i2', '')
      expect(s.issues.parentKey(ORG, row(s, 'i2')!)).toBeUndefined()
    } finally { get.mockRestore() }
  })
  it('loads incrementally, retains optimistic rows on errors, and retries the same cursor', async () => {
    const s = setup()
    await s.kb.start('u')
    s.qc.removeQueries({ queryKey: issuesKeys.issueList(ORG, P) })
    const get = vi.spyOn(client, 'getIssues')
      .mockResolvedValueOnce({ ...listed, issues: [issueJSON('i2', 2, 'Second')], nextCursor: 'next' })
      .mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValueOnce({ ...listed, issues: [issueJSON('i1', 1, 'First')] })
    try {
      await s.qc.fetchQuery(s.issues.issueListQuery(ORG, P))
      expect(ids(s)).toEqual(['i2'])
      expect(incomplete(s)).toBe(true)
      const pending = s.issues.createIssue(ORG, P, 'Pending')
      await s.issues.loadMore(ORG, P)
      expect(ids(s)).toEqual([pending, 'i2'])
      expect(s.qc.getQueryData<IdList>(issuesKeys.issueList(ORG, P))).toMatchObject({ nextCursor: 'next', loadError: 'More issues could not be loaded.' })
      await s.issues.loadMore(ORG, P)
      expect(ids(s)).toEqual([pending, 'i2', 'i1'])
      expect(incomplete(s)).toBe(false)
      expect(get.mock.calls.map((call) => call[2])).toEqual([undefined, 'next', 'next'])
    } finally {
      get.mockRestore()
    }
  })

  it.each([['the default view', undefined], ['a filtered view', { ...DEFAULT_VIEW, q: 'i' }]])('goes on saying that the next page failed after a refresh, in %s', async (_, view) => {
    const s = setup()
    await s.kb.start('u')
    const query = s.issues.issueListQuery(ORG, P, view)
    s.qc.removeQueries({ queryKey: query.queryKey })
    const first = { ...listed, issues: [issueJSON('i2', 2, 'Second')], nextCursor: 'next' }
    const get = vi.spyOn(client, 'getIssues')
      .mockResolvedValueOnce(first)
      .mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValueOnce(first)
      .mockResolvedValueOnce({ ...listed, issues: [issueJSON('i1', 1, 'First')] })
    try {
      await s.qc.fetchQuery(query)
      await s.issues.loadMore(ORG, P, view)
      await s.qc.fetchQuery({ ...query, staleTime: 0 })
      expect(s.qc.getQueryData<IdList>(query.queryKey)).toMatchObject({ nextCursor: 'next', loadError: 'More issues could not be loaded.' })
      await s.issues.loadMore(ORG, P, view)
      expect(s.qc.getQueryData<IdList>(query.queryKey)?.loadError).toBeUndefined()
    } finally { get.mockRestore() }
  })

  it('keeps a create acknowledged while the first page is still in flight', async () => {
    const s = setup()
    await s.kb.start('u')
    s.qc.removeQueries({ queryKey: issuesKeys.issueList(ORG, P) })
    let finish!: (value: Awaited<ReturnType<typeof client.getIssues>>) => void
    const get = vi.spyOn(client, 'getIssues').mockImplementationOnce(() => new Promise((resolve) => { finish = resolve }))
    try {
      const loading = s.qc.fetchQuery(s.issues.issueListQuery(ORG, P))
      await tick()
      const id = s.issues.createIssue(ORG, P, 'New while loading')
      await tick()
      s.calls[0].resolve(issueJSON(id, 3, 'New while loading'))
      await tick()
      finish({ ...listed, issues: [issueJSON('i2', 2, 'Second')], nextCursor: 'next' })
      await loading
      expect(ids(s)).toEqual([id, 'i2'])
      expect(row(s, id)?.key).toBe('BLD-3')
      expect(incomplete(s)).toBe(true)
    } finally {
      get.mockRestore()
    }
  })

  it('refreshes every previously loaded page and removes rows no longer returned', async () => {
    const s = setup()
    await s.kb.start('u')
    s.qc.removeQueries({ queryKey: issuesKeys.issueList(ORG, P) })
    const get = vi.spyOn(client, 'getIssues')
      .mockResolvedValueOnce({ ...listed, issues: [issueJSON('i3', 3, 'Removed'), issueJSON('i2', 2, 'Second')], nextCursor: 'next' })
      .mockResolvedValueOnce({ ...listed, issues: [issueJSON('i1', 1, 'First')] })
      .mockResolvedValueOnce({ ...listed, issues: [issueJSON('i2', 2, 'Second')], nextCursor: 'next2' })
      .mockResolvedValueOnce({ ...listed, project: { ...project, openCount: 1 }, issues: [{ ...issueJSON('i1', 1, 'First', 'st-done'), revision: 2 }] })
    try {
      await s.qc.fetchQuery(s.issues.issueListQuery(ORG, P))
      await s.issues.loadMore(ORG, P)
      expect(ids(s)).toEqual(['i3', 'i2', 'i1'])
      await s.qc.fetchQuery({ ...s.issues.issueListQuery(ORG, P), staleTime: 0 })
      expect(ids(s)).toEqual(['i2', 'i1'])
      expect(row(s, 'i1')?.statusId).toBe('st-done')
      expect(s.issues.openCount(ORG, P)).toBe(1)
      expect(incomplete(s)).toBe(false)
      expect(get.mock.calls.map((call) => call[2])).toEqual([undefined, 'next', undefined, 'next2'])
    } finally {
      get.mockRestore()
    }
  })

  it('waits for an in-flight next page before refreshing the loaded list', async () => {
    const s = setup()
    await s.kb.start('u')
    s.qc.removeQueries({ queryKey: issuesKeys.issueList(ORG, P) })
    let finish!: (value: Awaited<ReturnType<typeof client.getIssues>>) => void
    const get = vi.spyOn(client, 'getIssues')
      .mockResolvedValueOnce({ ...listed, issues: [issueJSON('i2', 2, 'Second')], nextCursor: 'next' })
      .mockImplementationOnce(() => new Promise((resolve) => { finish = resolve }))
      .mockResolvedValueOnce({ ...listed, issues: [issueJSON('i2', 2, 'Second')], nextCursor: 'next' })
      .mockResolvedValueOnce({ ...listed, issues: [issueJSON('i1', 1, 'First')] })
    try {
      await s.qc.fetchQuery(s.issues.issueListQuery(ORG, P))
      const more = s.issues.loadMore(ORG, P)
      await tick()
      const refresh = s.qc.fetchQuery({ ...s.issues.issueListQuery(ORG, P), staleTime: 0 })
      await tick()
      expect(get).toHaveBeenCalledTimes(2)
      finish({ ...listed, issues: [issueJSON('i1', 1, 'First')] })
      await Promise.all([more, refresh])
      expect(ids(s)).toEqual(['i2', 'i1'])
      expect(s.qc.getQueryData<IdList>(issuesKeys.issueList(ORG, P))?.loadingMore).toBeFalsy()
      expect(incomplete(s)).toBe(false)
    } finally {
      get.mockRestore()
    }
  })

  it('keeps already loaded rows when new issues shift page boundaries', async () => {
    const s = setup()
    await s.kb.start('u')
    s.qc.removeQueries({ queryKey: issuesKeys.issueList(ORG, P) })
    const get = vi.spyOn(client, 'getIssues')
      .mockResolvedValueOnce({ ...listed, issues: [issueJSON('i3', 3, 'Third')], nextCursor: 'a' })
      .mockResolvedValueOnce({ ...listed, issues: [issueJSON('i2', 2, 'Second')], nextCursor: 'b' })
      .mockResolvedValueOnce({ ...listed, issues: [issueJSON('i4', 4, 'Fourth')], nextCursor: 'new-a' })
      .mockResolvedValueOnce({ ...listed, issues: [issueJSON('i3', 3, 'Third')], nextCursor: 'new-b' })
      .mockResolvedValueOnce({ ...listed, issues: [issueJSON('i2', 2, 'Second')], nextCursor: 'new-c' })
    try {
      await s.qc.fetchQuery(s.issues.issueListQuery(ORG, P))
      await s.issues.loadMore(ORG, P)
      await s.qc.fetchQuery({ ...s.issues.issueListQuery(ORG, P), staleTime: 0 })
      expect(ids(s)).toEqual(['i4', 'i3', 'i2'])
      expect(s.qc.getQueryData<IdList>(issuesKeys.issueList(ORG, P))?.nextCursor).toBe('new-c')
      expect(incomplete(s)).toBe(true)
    } finally {
      get.mockRestore()
    }
  })

  it('shows a quick-added issue before the server answers, then fills in its key', async () => {
    const s = setup()
    await s.kb.start('u')
    const id = s.issues.createIssue(ORG, P, '  Fix login ')
    // Visible at once, with a pending key, in the default status.
    expect(ids(s)).toEqual([id])
    expect(row(s, id)).toMatchObject({ title: 'Fix login', key: null, number: 0, pending: true, statusId: 'st-todo', typeId: 'ty-task' })
    await tick()
    expect(s.calls).toHaveLength(1)
    expect(s.calls[0]).toMatchObject({ name: 'issues.CreateIssue', payload: { orgId: ORG, issueId: id, projectId: P, title: 'Fix login' } })

    s.calls[0].resolve(issueJSON(id, 1, 'Fix login'))
    await tick()
    expect(row(s, id)).toMatchObject({ key: 'BLD-1', number: 1, pending: false })
    // The by-key read is not seeded by rows: opening the issue fetches its description.
    expect(s.qc.getQueryData(issuesKeys.issueKey(ORG, 'bld-1'))).toBeUndefined()
    expect(s.events).toContainEqual({ kind: 'created', orgId: ORG, id, key: 'BLD-1', title: 'Fix login' })
    expect(s.kb.queue.entries()).toHaveLength(0)
  })

  it('keeps a Today create and a pending status change through a Today refresh', async () => {
    const s = setup()
    await s.kb.start('u')
    const id = s.issues.createIssue(ORG, P, 'Today issue', undefined, '2026-12-12', 'ws')
    expect(row(s, id)).toMatchObject({ pending: true, assigneeId: 'u', dueDate: '2026-12-12' })
    await tick()
    expect(s.calls[0].payload).toMatchObject({ today: true })
    expect(s.kb.queue.entries()[0].meta).toMatchObject({ todayDate: '2026-12-12', todayWorkspaceId: 'ws' })
    s.calls[0].reject(new ApiError(400, 'validation', 'refused'))
    await tick()
    const failed = s.issues.failedFor(id)!
    expect(row(s, id)).toMatchObject({ failed: expect.any(String), dueDate: '2026-12-12' })
    s.issues.retry(failed.commandId)
    await tick()
    expect(s.calls[1].commandId).toBe(s.calls[0].commandId)
    s.calls[1].resolve({ ...issueJSON(id, 1, 'Today issue'), assigneeId: 'u', dueDate: '2026-12-12' })
    await tick()
    s.issues.setStatus(ORG, id, 'st-done')
    s.issues.applyToday(ORG, [{ workspace: { id: 'ws', name: 'Space' }, project, statuses, issue: { ...issueJSON(id, 1, 'Today issue'), assigneeId: 'u', dueDate: '2026-12-12' } }])
    expect(row(s, id)?.statusId).toBe('st-done')
    await tick()
    s.calls[2].reject(new ApiError(400, 'validation', 'refused', { reason: 'status' }))
    await tick()
    expect(row(s, id)?.statusId).toBe('st-todo')
  })

  it('starts a new issue with the values it is given, and a label once it exists', async () => {
    const s = setup()
    await s.kb.start('u')
    const id = s.issues.createIssue(ORG, P, 'Ready', undefined, undefined, undefined, { statusId: 'st-done', priority: 'high' })
    s.issues.changeLabels(ORG, id, ['l-bug'], [])
    expect(row(s, id)).toMatchObject({ pending: true, statusId: 'st-done', typeId: 'ty-task', priority: 'high', labelIds: ['l-bug'] })
    await tick()
    expect(s.calls).toHaveLength(1)
    expect(s.calls[0]).toMatchObject({ name: 'issues.CreateIssue', payload: { issueId: id, statusId: 'st-done', priority: 'high' } })
    s.calls[0].resolve({ ...issueJSON(id, 1, 'Ready'), statusId: 'st-done', priority: 'high' })
    await tick()
    expect(row(s, id)).toMatchObject({ key: 'BLD-1', labelIds: ['l-bug'] })
    expect(s.calls[1]).toMatchObject({ name: 'issues.ChangeLabels', payload: { issueId: id, add: ['l-bug'] } })
  })

  it('adds a sub-issue under its parent at once and sends the parent (FR-42)', async () => {
    const s = setup()
    await s.kb.start('u')
    s.qc.setQueryData(issuesKeys.issueRow(ORG, 'i1'), issueJSON('i1', 1, 'Parent'))
    const id = s.issues.createIssue(ORG, P, 'Child', 'i1')
    expect(row(s, id)).toMatchObject({ title: 'Child', parentId: 'i1', pending: true })
    await tick()
    expect(s.calls[0]).toMatchObject({ name: 'issues.CreateIssue', payload: { issueId: id, parent: 'i1' } })
  })

  it('sets a parent at once and puts the old one back when refused as a cycle', async () => {
    const s = setup()
    await s.kb.start('u')
    s.qc.setQueryData(issuesKeys.issueRow(ORG, 'i1'), { ...issueJSON('i1', 1, 'A'), parentId: 'i0' })
    s.issues.setParent(ORG, 'i1', 'i2')
    expect(row(s, 'i1')?.parentId).toBe('i2')
    await tick()
    expect(s.calls[0]).toMatchObject({ name: 'issues.SetParent', payload: { orgId: ORG, issueId: 'i1', parentId: 'i2' } })
    s.calls[0].reject(new ApiError(422, 'validation', 'cycle', { reason: 'cycle' }))
    await tick()
    expect(row(s, 'i1')?.parentId).toBe('i0')
  })

  it('shows issues by the keys the server gave them', async () => {
    const s = setup()
    await s.kb.start('u')
    const a = s.issues.createIssue(ORG, P, 'A')
    const b = s.issues.createIssue(ORG, P, 'B')
    await tick()
    expect(ids(s)).toEqual([b, a])
    s.calls[0].resolve(issueJSON(a, 2, 'A'))
    await tick()
    s.calls[1].resolve(issueJSON(b, 1, 'B'))
    await tick()
    expect([row(s, a)?.key, row(s, b)?.key]).toEqual(['BLD-2', 'BLD-1'])
    const [todo] = arrange({ statuses } as ProjectRow, [row(s, a)!, row(s, b)!], DEFAULT_VIEW, '2026-12-11').filter((g) => g.issues.length)
    expect(todo.issues.map((i) => i.key)).toEqual(['BLD-2', 'BLD-1'])
  })

  it('sends a project\'s new issues one at a time, in the order they were added', async () => {
    const s = setup()
    await s.kb.start('u')
    const titles = () => s.calls.map((c) => c.payload.title)
    const a = s.issues.createIssue(ORG, P, 'A')
    s.issues.createIssue(ORG, P, 'B')
    const c = s.issues.createIssue(ORG, P, 'C')
    s.issues.createIssue(ORG, 'project-2', 'Other project')
    await tick()
    expect(titles()).toEqual(['A', 'Other project'])
    s.calls[0].resolve(issueJSON(a, 1, 'A'))
    await tick()
    expect(titles()).toEqual(['A', 'Other project', 'B'])
    // A refused create stays as a failed row and lets the next one go.
    s.calls[2].reject(new ApiError(403, 'forbidden', 'no'))
    await tick()
    expect(titles()).toEqual(['A', 'Other project', 'B', 'C'])
    s.calls[3].resolve(issueJSON(c, 2, 'C'))
    await tick()
    expect(row(s, c)?.key).toBe('BLD-2')
  })

  it('sends new issues past a sub-issue that waits on its parent\'s failed change', async () => {
    const s = setup()
    await s.kb.start('u')
    s.qc.setQueryData(issuesKeys.issueRow(ORG, 'i1'), issueJSON('i1', 1, 'Parent'))
    s.issues.setStatus(ORG, 'i1', 'st-prog')
    s.issues.createIssue(ORG, P, 'Child', 'i1')
    s.issues.createIssue(ORG, P, 'Next')
    await tick()
    // The parent's change is still on its way: the order holds.
    expect(s.calls.map((c) => c.name)).toEqual(['issues.SetStatus'])
    s.kb.queue.entries()[0].state = 'failed'
    s.kb.queue.flush()
    await tick()
    expect(s.calls.slice(1).map((c) => c.payload.title)).toEqual(['Next'])
  })

  it('keeps a refused create as a failed row with Retry and Discard', async () => {
    const s = setup()
    await s.kb.start('u')
    const id = s.issues.createIssue(ORG, P, 'Fix login')
    // A status change on the unconfirmed issue waits for it.
    s.issues.setStatus(ORG, id, 'st-prog')
    await tick()
    expect(s.calls).toHaveLength(1)
    s.calls[0].reject(new ApiError(403, 'forbidden', 'no'))
    await tick()
    expect(row(s, id)).toMatchObject({ pending: false, failed: 'You don’t have access to change this.' })
    expect(s.events).toContainEqual(expect.objectContaining({ kind: 'rejected', id, title: 'Fix login', create: true }))
    const failed = s.issues.failedFor(id)!
    expect(failed.state).toBe('failed')

    // Retry resends under the same commandId.
    s.issues.retry(failed.commandId)
    await tick()
    expect(s.calls).toHaveLength(2)
    expect(s.calls[1].commandId).toBe(s.calls[0].commandId)
    expect(row(s, id)?.pending).toBe(true)
    s.calls[1].reject(new ApiError(403, 'forbidden', 'no'))
    await tick()

    // Discard removes the row and the status change queued behind it.
    s.issues.discard(s.issues.failedFor(id)!.commandId)
    await tick()
    expect(ids(s)).toEqual([])
    expect(row(s, id)).toBeUndefined()
    expect(s.kb.queue.entries()).toHaveLength(0)
    expect(s.calls).toHaveLength(2)
  })

  it('reports a field saved only after the server accepts a retry', async () => {
    const s = setup()
    await s.kb.start('u')
    const issue = issueJSON('i1', 1, 'Fix login')
    s.qc.setQueryData(issuesKeys.issueRow(ORG, issue.id), issue)
    s.issues.setStatus(ORG, issue.id, 'st-done')
    await tick()
    s.calls[0].reject(new ApiError(0, 'unavailable', 'network error'))
    await vi.waitFor(() => expect(s.calls).toHaveLength(2))
    expect(s.events).toEqual([])
    s.calls[1].resolve({ ...issue, statusId: 'st-done' })
    await tick()
    expect(s.events).toEqual([{ kind: 'saved', orgId: ORG, id: issue.id, field: 'status' }])
  })

  it('snaps a refused status change back and says why', async () => {
    const s = setup()
    await s.kb.start('u')
    s.qc.setQueryData(issuesKeys.issueRow(ORG, 'i1'), { ...issueJSON('i1', 1, 'Fix login') })
    s.issues.setStatus(ORG, 'i1', 'st-done')
    expect(row(s, 'i1')?.statusId).toBe('st-done')
    await tick()
    s.calls[0].reject(new ApiError(400, 'validation', 'bad', { reason: 'status', valid: [] }))
    await tick()
    expect(row(s, 'i1')?.statusId).toBe('st-todo')
    expect(s.events).toContainEqual(expect.objectContaining({ kind: 'rejected', id: 'i1', field: 'status', create: false, message: 'That status isn’t one of this project’s.' }))
  })

  it('changes type and priority at once and snaps each back when refused', async () => {
    const s = setup()
    await s.kb.start('u')
    s.qc.setQueryData(issuesKeys.issueRow(ORG, 'i1'), { ...issueJSON('i1', 1, 'Fix login') })
    const before = row(s, 'i1')!
    s.issues.setType(ORG, 'i1', 'ty-bug')
    s.issues.setPriority(ORG, 'i1', 'urgent')
    expect(row(s, 'i1')).toMatchObject({ typeId: 'ty-bug', priority: 'urgent' })
    await tick()
    expect(s.calls[0]).toMatchObject({ name: 'issues.SetType', payload: { orgId: ORG, issueId: 'i1', typeId: 'ty-bug' } })
    s.calls[0].reject(new ApiError(400, 'validation', 'bad', { reason: 'type', valid: [] }))
    await tick()
    expect(row(s, 'i1')?.typeId).toBe(before.typeId)
    expect(s.events).toContainEqual(expect.objectContaining({ kind: 'rejected', id: 'i1', field: 'type', message: 'That type isn’t one of this project’s.' }))
    expect(s.calls[1]).toMatchObject({ name: 'issues.SetPriority', payload: { orgId: ORG, issueId: 'i1', priority: 'urgent' } })
    s.calls[1].reject(new ApiError(400, 'validation', 'bad', { reason: 'priority', valid: [] }))
    await tick()
    expect(row(s, 'i1')?.priority).toBe('none')
    expect(s.events).toContainEqual(expect.objectContaining({ kind: 'rejected', id: 'i1', field: 'priority', message: 'That priority isn’t valid.' }))
  })

  it('assigns, changes labels and sets a due date at once, snapping each back when refused', async () => {
    const s = setup()
    await s.kb.start('u')
    s.qc.setQueryData(issuesKeys.issueRow(ORG, 'i1'), { ...issueJSON('i1', 1, 'Fix login'), labelIds: ['l-ui'] })
    s.issues.setAssignee(ORG, 'i1', 'u-ana')
    s.issues.changeLabels(ORG, 'i1', ['l-bug'], ['l-ui'])
    s.issues.setDueDate(ORG, 'i1', '2026-12-31')
    expect(row(s, 'i1')).toMatchObject({ assigneeId: 'u-ana', labelIds: ['l-bug'], dueDate: '2026-12-31' })
    await tick()
    expect(s.calls[0]).toMatchObject({ name: 'issues.SetAssignee', payload: { issueId: 'i1', assigneeId: 'u-ana' } })
    s.calls[0].reject(new ApiError(400, 'validation', 'bad', { reason: 'assignee', valid: [] }))
    await tick()
    expect(row(s, 'i1')?.assigneeId).toBe('')
    expect(s.events).toContainEqual(expect.objectContaining({ kind: 'rejected', field: 'assignee', message: 'That person isn’t a member of this project.' }))
    expect(s.calls[1]).toMatchObject({ name: 'issues.ChangeLabels', payload: { issueId: 'i1', add: ['l-bug'], remove: ['l-ui'] } })
    s.calls[1].reject(new ApiError(400, 'validation', 'bad', { reason: 'label', valid: [] }))
    await tick()
    expect(row(s, 'i1')?.labelIds).toEqual(['l-ui'])
    expect(s.calls[2]).toMatchObject({ name: 'issues.SetDueDate', payload: { issueId: 'i1', dueDate: '2026-12-31' } })
    s.calls[2].reject(new ApiError(400, 'validation', 'bad', { reason: 'due_date' }))
    await tick()
    expect(row(s, 'i1')?.dueDate).toBe('')
    expect(s.events).toContainEqual(expect.objectContaining({ kind: 'rejected', field: 'dueDate', message: 'Use a real date.' }))
  })

  it('sets a custom attribute by id, shows it by name at once and snaps it back when refused (FR-49)', async () => {
    const s = setup()
    await s.kb.start('u')
    s.qc.setQueryData(issuesKeys.project(ORG, P), { ...project, attributes: [{ id: 'a-team', level: 'org', scopeId: ORG, name: 'Team', type: 'select', options: ['Core', 'Web'], createdBy: 'u', createdAt: now }] })
    s.qc.setQueryData(issuesKeys.issueRow(ORG, 'i1'), { ...issueJSON('i1', 1, 'Fix login'), custom: { Team: 'Core' } })
    s.issues.setAttribute(ORG, 'i1', 'a-team', 'Web')
    expect(row(s, 'i1')?.custom).toEqual({ Team: 'Web' })
    await tick()
    expect(s.calls[0]).toMatchObject({ name: 'issues.SetAttribute', payload: { issueId: 'i1', attribute: 'a-team', value: 'Web' } })
    s.calls[0].reject(new ApiError(400, 'validation', 'bad', { reason: 'attribute_value', type: 'select', valid: ['Core'] }))
    await tick()
    expect(row(s, 'i1')?.custom).toEqual({ Team: 'Core' })
    expect(s.events).toContainEqual(expect.objectContaining({ kind: 'rejected', field: 'custom', attribute: 'a-team', message: 'Choose one of its options.' }))
    s.issues.setAttribute(ORG, 'i1', 'a-team', null)
    expect(row(s, 'i1')?.custom).toEqual({})
  })

  it('retries a create lost to the network with the same commandId', async () => {
    const s = setup()
    await s.kb.start('u')
    const id = s.issues.createIssue(ORG, P, 'Offline')
    await tick()
    s.calls[0].reject(new ApiError(0, 'unavailable', 'network error'))
    await new Promise((r) => setTimeout(r, 20))
    expect(s.calls).toHaveLength(2)
    expect(s.calls[1].commandId).toBe(s.calls[0].commandId)
    expect(row(s, id)?.pending).toBe(true)
  })

  it('creates a project through the queue and refuses a taken prefix leaving nothing behind', async () => {
    const s = setup()
    await s.kb.start('u')
    s.qc.setQueryData<IdList>(issuesKeys.projects(ORG, 'ws'), { ids: [P] })
    const taken = s.issues.createProject(ORG, 'ws', 'Again', 'BLD')
    await tick()
    s.calls[0].reject(new ApiError(409, 'conflict', 'taken', { reason: 'prefix_taken' }))
    await expect(taken).rejects.toMatchObject({ code: 'conflict' })
    expect(s.kb.queue.entries()).toHaveLength(0)

    const made = s.issues.createProject(ORG, 'ws', 'Ops', 'OPS')
    await tick()
    const pid = s.calls[1].payload.projectId as string
    s.calls[1].resolve({ ...project, id: pid, name: 'Ops', keyPrefix: 'OPS' })
    await expect(made).resolves.toMatchObject({ id: pid, keyPrefix: 'OPS' })
    expect(s.qc.getQueryData<IdList>(issuesKeys.projects(ORG, 'ws'))?.ids).toEqual([P, pid])
  })

  it('pauses description autosave on a stale write until Reload', async () => {
    const s = setup()
    await s.kb.start('u')
    s.qc.setQueryData(issuesKeys.issueRow(ORG, 'i1'), { ...issueJSON('i1', 1, 'Fix login') })
    ;(s.issues as unknown as { acked: Map<string, number> }).acked.set('i1', 1)
    const d = (t: string): Doc => ({ schemaVersion: 1, content: [{ type: 'paragraph', attrs: { id: '0198c9a0-0000-7000-8000-000000000001' }, content: [{ type: 'text', text: t }] }] })
    s.issues.updateDescription(ORG, 'i1', d('mine'))
    await tick()
    expect(s.calls[0].payload).toMatchObject({ issueId: 'i1', baseContentRevision: 1 })
    s.calls[0].reject(new ApiError(409, 'stale_revision', 'stale', { contentRevision: 3, content: d('theirs') }))
    await tick()
    expect(s.issues.staleOf('i1')).toMatchObject({ latestRevision: 3, local: d('mine') })
    expect((await s.outbox.conflicts()).map((c) => c.pageId)).toEqual(['issue:i1'])
    expect(s.calls[1]).toMatchObject({ name: 'history.KeepAsVersion', payload: { itemKind: 'issue', itemId: 'i1', baseContentRevision: 1, content: d('mine') } })
    s.issues.updateDescription(ORG, 'i1', d('more'))
    await tick()
    expect(s.calls).toHaveLength(2)
    s.calls[1].resolve({ version: { id: 'v', number: 2, kind: 'kept_unsaved' }, latestBy: 'Vipin' })
    await tick()
    expect(await s.outbox.conflicts()).toMatchObject([{ pageId: 'issue:i1', kept: 2 }])
    s.issues.reloadStale(ORG, 'i1')
    expect(s.issues.keptNoticeOf('i1')).toBe(2)
    expect(s.qc.getQueryData<IssueDetail>(issuesKeys.issueDetail(ORG, 'i1'))).toEqual({ description: d('theirs'), contentRevision: 3 })
    s.issues.updateDescription(ORG, 'i1', d('again'))
    await tick()
    expect(s.calls[2].payload).toMatchObject({ baseContentRevision: 3 })
  })
  it('never moves its base to a newer read: the view takes the new tree, or the old one’s save is refused', async () => {
    const s = setup()
    await s.kb.start('u')
    const id = 'issue-9'
    const d = (t: string): Doc => ({ schemaVersion: 1, content: [{ type: 'paragraph', attrs: { id: '0198c9a0-0000-7000-8000-000000000001' }, content: [{ type: 'text', text: t }] }] })
    const detail = () => s.qc.getQueryData<IssueDetail>(issuesKeys.issueDetail(ORG, id))
    let contentRevision = 1
    let description = d('first')
    const fetched = vi.spyOn(client, 'getIssueByKey').mockImplementation(async () => ({
      issue: { ...issueJSON(id, 9, 'Shared'), contentRevision, description, choicesDone: null },
      ...listed,
      parent: null,
      subIssues: [],
    }))
    const read = () => s.qc.fetchQuery({ ...s.issues.issueByKeyQuery(ORG, 'BLD-9'), staleTime: 0 })
    await read()
    expect(detail()).toEqual({ description: d('first'), contentRevision: 1 })

    // Changed elsewhere: the held tree and its base stay together.
    contentRevision = 2
    description = d('theirs')
    await read()
    expect(detail()).toEqual({ description: d('first'), contentRevision: 1 })
    expect(s.issues.incomingOf(id)?.contentRevision).toBe(2)

    // An edit made on the old tree is sent with the old base, so the server can refuse it.
    s.issues.updateDescription(ORG, id, d('mine'))
    await tick()
    expect(s.calls[0]).toMatchObject({ name: 'issues.UpdateDescription', payload: { baseContentRevision: 1 } })
    expect(s.issues.adoptIncoming(ORG, id)).toBe(false)
    s.calls[0].reject(new ApiError(409, 'stale_revision', 'stale', { contentRevision: 2, content: d('theirs') }))
    await tick()
    expect(s.issues.staleOf(id)?.latestRevision).toBe(2)
    s.issues.reloadStale(ORG, id)
    expect(s.issues.incomingOf(id)).toBeUndefined()

    // With nothing of its own waiting, the view takes the newer tree and builds on it.
    contentRevision = 3
    description = d('theirs again')
    await read()
    expect(s.issues.adoptIncoming(ORG, id)).toBe(true)
    expect(detail()).toEqual({ description: d('theirs again'), contentRevision: 3 })

    // A late answer older than what is held changes nothing.
    contentRevision = 2
    description = d('old')
    await read()
    expect(detail()).toEqual({ description: d('theirs again'), contentRevision: 3 })
    expect(s.issues.incomingOf(id)).toBeUndefined()
    s.issues.updateDescription(ORG, id, d('on top'))
    await tick()
    expect(s.calls.at(-1)).toMatchObject({ payload: { baseContentRevision: 3 } })
    fetched.mockRestore()
  })

  it('moves the open count at once for creates and moves into and out of done, never twice', async () => {
    const s = setup()
    await s.kb.start('u')
    // Of 1,200 issues only one is loaded: the count is the server's.
    s.qc.setQueryData(issuesKeys.project(ORG, P), { ...project, openCount: 1000 })
    s.qc.setQueryData<IdList>(issuesKeys.issueList(ORG, P), { ids: ['i1'], loaded: true, nextCursor: 'next' })
    s.qc.setQueryData(issuesKeys.issueRow(ORG, 'i1'), { ...issueJSON('i1', 1, 'One') })
    expect(s.issues.openCount(ORG, P)).toBe(1000)

    const id = s.issues.createIssue(ORG, P, 'Two')
    expect(s.issues.openCount(ORG, P)).toBe(1001)
    await tick()
    s.calls[0].resolve(issueJSON(id, 2, 'Two'))
    await tick()
    expect(s.issues.openCount(ORG, P)).toBe(1001)

    s.issues.setStatus(ORG, 'i1', 'st-done')
    expect(s.issues.openCount(ORG, P)).toBe(1000)
    await tick()
    // Refused: the issue snaps back out of done and counts again.
    s.calls[1].reject(new ApiError(403, 'forbidden', 'no'))
    await tick()
    expect(s.issues.openCount(ORG, P)).toBe(1001)
  })

  it('puts only what a count read by the server may not include on top of it', async () => {
    const s = setup()
    await s.kb.start('u')
    const overview = vi.spyOn(client, 'getIssueOverview')
    const read = async (open: number) => {
      overview.mockResolvedValueOnce({ open, doneThisWeek: 0, total: 0, position: 0, previous: null, next: null })
      await s.qc.fetchQuery({ ...s.issues.overviewQuery(ORG, P, DEFAULT_VIEW), staleTime: 0 })
    }
    try {
      s.qc.setQueryData(issuesKeys.issueRow(ORG, 'i1'), issueJSON('i1', 1, 'One'))
      s.issues.setStatus(ORG, 'i1', 'st-done')
      await tick()
      // Read while the change is on its way: the server had not made it yet.
      await read(1000)
      expect(s.issues.openCount(ORG, P)).toBe(999)
      s.calls[0].resolve({ ...issueJSON('i1', 1, 'One', 'st-done'), revision: 2 })
      await tick()
      expect(s.issues.openCount(ORG, P)).toBe(999)
      expect(s.qc.getQueryState(issuesKeys.issueOverview(ORG, P, 'all'))?.isInvalidated).toBe(true)
      // Read again after it settled: the count has it.
      await read(999)
      expect(s.issues.openCount(ORG, P)).toBe(999)
      // Two changes at once: each counts until its own answer.
      s.issues.setStatus(ORG, 'i1', 'st-todo')
      s.issues.setStatus(ORG, 'i1', 'st-done')
      expect(s.issues.openCount(ORG, P)).toBe(999)
      await tick()
      s.calls[1].resolve({ ...issueJSON('i1', 1, 'One', 'st-todo'), revision: 3 })
      await tick()
      await read(1000)
      expect(s.issues.openCount(ORG, P)).toBe(999)
    } finally {
      overview.mockRestore()
    }
  })

  it('keeps the open count when the cache drops the row of an issue changed here', async () => {
    const s = setup()
    await s.kb.start('u')
    s.qc.setQueryData(issuesKeys.project(ORG, P), { ...project, openCount: 1000 })
    s.qc.setQueryData(issuesKeys.issueRow(ORG, 'i1'), issueJSON('i1', 1, 'One'))
    s.issues.setTitle(ORG, 'i1', 'Renamed')
    await tick()
    s.calls[0].resolve({ ...issueJSON('i1', 1, 'Renamed'), revision: 2 })
    await tick()
    s.qc.removeQueries({ queryKey: issuesKeys.issueRow(ORG, 'i1') })
    expect(s.issues.openCount(ORG, P)).toBe(1000)
  })

  it('counts what was done this week: the server’s number, moved at once by what changes here', async () => {
    const s = setup()
    await s.kb.start('u')
    const days = (n: number) => new Date(Date.now() - n * 86_400_000).toISOString()
    const get = vi.spyOn(client, 'getIssues').mockResolvedValue({ ...listed, doneThisWeek: 5, issues: [
      issueJSON('todo', 1, 'Todo'), { ...issueJSON('recent', 2, 'Recent', 'st-done'), doneAt: days(1) }, { ...issueJSON('old', 3, 'Old', 'st-done'), doneAt: days(8) }] })
    const overview = vi.spyOn(client, 'getIssueOverview').mockResolvedValue({ open: 1, doneThisWeek: 7, total: 3, position: 0, previous: null, next: null })
    const count = () => s.issues.doneThisWeek(ORG, P)
    try {
      expect(count()).toBe(0)
      await s.qc.fetchQuery({ ...s.issues.issueListQuery(ORG, P), staleTime: 0 })
      expect(count()).toBe(5)
      s.issues.setStatus(ORG, 'todo', 'st-done')
      expect(count()).toBe(6)
      s.issues.setStatus(ORG, 'recent', 'st-todo')
      expect(count()).toBe(5)
      // One done long ago was not in the count, so opening it again changes nothing.
      s.issues.setStatus(ORG, 'old', 'st-todo')
      expect(count()).toBe(5)
      await tick()
      const call = (id: string) => s.calls.find((c) => (c.payload as { issueId: string }).issueId === id)!
      call('todo').reject(new ApiError(403, 'forbidden', 'no'))
      await tick()
      expect(count()).toBe(4)
      expect(row(s, 'todo')?.doneAt).toBeNull()
      // A read of the projects alone brings the open count, and leaves this one.
      s.issues.applyProject(ORG, { ...project, openCount: 9 })
      expect(count()).toBe(4)
      call('recent').resolve({ ...issueJSON('recent', 2, 'Recent'), revision: 2 })
      call('old').resolve({ ...issueJSON('old', 3, 'Old'), revision: 2 })
      await tick()
      await s.qc.fetchQuery({ ...s.issues.overviewQuery(ORG, P, DEFAULT_VIEW), staleTime: 0 })
      expect(count()).toBe(7)
    } finally {
      get.mockRestore()
      overview.mockRestore()
    }
  })

  it('keeps the criteria through an answer that didn’t count them, and reads the list again after one that couldn’t', async () => {
    const s = setup()
    await s.kb.start('u')
    const criteria = { done: 1, total: 3 }
    const d = (text: string) => ({ schemaVersion: 1, content: [{ type: 'paragraph', attrs: { id: 'b' }, content: [{ type: 'text', text }] }] }) as Doc
    s.qc.setQueryData(issuesKeys.issueRow(ORG, 'i1'), { ...issueJSON('i1', 1, 'One'), criteria })
    s.issues.applyToday(ORG, [{ project, statuses, workspace: { id: 'ws', name: 'W' }, issue: { ...issueJSON('i1', 1, 'Renamed'), revision: 2 } }])
    expect(row(s, 'i1')).toMatchObject({ title: 'Renamed', criteria })
    const stale = () => s.qc.getQueryState(issuesKeys.issueList(ORG, P))?.isInvalidated
    s.issues.updateDescription(ORG, 'i1', d('ticked'))
    await tick()
    s.calls[0].resolve({ ...issueJSON('i1', 1, 'Renamed'), revision: 3, contentRevision: 2, criteria: { done: 2, total: 3 } })
    await tick()
    expect(row(s, 'i1')?.criteria).toEqual({ done: 2, total: 3 })
    expect(stale()).toBe(false)
    s.issues.updateDescription(ORG, 'i1', d('very long'))
    await tick()
    s.calls[1].resolve({ ...issueJSON('i1', 1, 'Renamed'), revision: 4, contentRevision: 3 })
    await tick()
    expect(stale()).toBe(true)
    expect(row(s, 'i1')?.criteria).toBeUndefined()
    // Written by someone else since: the old count says nothing about it, in an answer to a change of ours too.
    s.qc.setQueryData(issuesKeys.issueRow(ORG, 'i1'), { ...row(s, 'i1')!, criteria })
    s.issues.setDueDate(ORG, 'i1', '2027-01-05')
    await tick()
    s.calls[2].resolve({ ...issueJSON('i1', 1, 'Renamed'), revision: 5, contentRevision: 4, dueDate: '2027-01-05' })
    await tick()
    expect(row(s, 'i1')).toMatchObject({ contentRevision: 4, dueDate: '2027-01-05' })
    expect(row(s, 'i1')?.criteria).toBeUndefined()
    s.qc.setQueryData(issuesKeys.issueRow(ORG, 'i1'), { ...row(s, 'i1')!, criteria })
    s.issues.applyToday(ORG, [{ project, statuses, workspace: { id: 'ws', name: 'W' }, issue: { ...issueJSON('i1', 1, 'Renamed'), revision: 6, contentRevision: 5 } }])
    expect(row(s, 'i1')?.criteria).toBeUndefined()
  })

  it('forgets a refused drag, with the move that followed it', async () => {
    const s = setup()
    await s.kb.start('u')
    s.qc.setQueryData(issuesKeys.project(ORG, P), { ...project, openCount: 1000 })
    for (const [id, n] of [['i1', 1], ['i2', 2]] as const) s.qc.setQueryData(issuesKeys.issueRow(ORG, id), issueJSON(id, n, id))
    s.issues.setStatus(ORG, 'i1', 'st-done')
    s.issues.reorder(ORG, 'i1', { after: 'i2' }, true)
    await tick()
    s.calls[0].reject(new ApiError(403, 'forbidden', 'no'))
    await tick()
    expect(s.issues.openCount(ORG, P)).toBe(1000)
    // An agent closes it: the next read of the count has that, and nothing of the drag comes on top.
    const overview = vi.spyOn(client, 'getIssueOverview').mockResolvedValue({ open: 999, doneThisWeek: 0, total: 0, position: 0, previous: null, next: null })
    try {
      await s.qc.fetchQuery({ ...s.issues.overviewQuery(ORG, P, DEFAULT_VIEW), staleTime: 0 })
      expect(s.issues.changesSince(P, 0)).toHaveLength(1)
      s.qc.setQueryData(issuesKeys.issueRow(ORG, 'i1'), { ...issueJSON('i1', 1, 'i1', 'st-done'), revision: 5 })
      expect(s.issues.openCount(ORG, P)).toBe(999)
    } finally {
      overview.mockRestore()
    }
  })

  it('reads the open counts again after changing or trashing an issue whose row is not here', async () => {
    const s = setup()
    await s.kb.start('u')
    const projects = issuesKeys.projects(ORG, 'ws')
    const stale = () => {
      const was = s.qc.getQueryState(projects)?.isInvalidated
      s.qc.setQueryData<IdList>(projects, { ids: [P] })
      return was
    }
    s.qc.setQueryData<IdList>(projects, { ids: [P] })
    s.issues.setStatus(ORG, 'far', 'st-done')
    await tick()
    s.calls[0].resolve({ ...issueJSON('far', 9, 'Far', 'st-done'), revision: 2 })
    await tick()
    expect(stale()).toBe(true)
    s.qc.setQueryData(issuesKeys.issueRow(ORG, 'i1'), issueJSON('i1', 1, 'One', 'st-done'))
    const trash = vi.spyOn(client, 'command').mockResolvedValue({ result: { items: [{ id: 'i1' }, { id: 'on a later page' }] } } as never)
    try {
      await s.issues.trashIssue(ORG, 'i1', 'trash')
      expect(stale()).toBe(true)
    } finally {
      trash.mockRestore()
    }
  })

  it('takes trashed issues off the open count, but a done one only once', async () => {
    const s = setup()
    await s.kb.start('u')
    s.qc.setQueryData(issuesKeys.project(ORG, P), { ...project, openCount: 1000 })
    for (const [id, status] of [['i1', 'st-todo'], ['i2', 'st-done']]) s.qc.setQueryData(issuesKeys.issueRow(ORG, id), issueJSON(id, 1, id, status))
    const trash = vi.spyOn(client, 'command').mockResolvedValue({ result: { items: [{ id: 'i1' }, { id: 'i2' }] } } as never)
    try {
      s.qc.setQueryData(['today', ORG, 'w'], {})
      await s.issues.trashIssue(ORG, 'i1', 'trash')
      expect(s.issues.openCount(ORG, P)).toBe(999)
      // Today has it still, so it is read again.
      expect(s.qc.getQueryState(['today', ORG, 'w'])?.isInvalidated).toBe(true)
    } finally {
      trash.mockRestore()
    }
  })

  it('reports a project create held on network retries, and forgets a closed dialog', async () => {
    const s = setup()
    await s.kb.start('u')
    let settled = false
    void s.issues.createProject(ORG, 'ws', 'Ops', 'OPS', 'proj-x').then(
      () => (settled = true),
      () => (settled = true),
    )
    await tick()
    expect(s.issues.projectCreate('proj-x')).toEqual({ queued: true, offline: false })
    s.calls[0].reject(new ApiError(0, 'unavailable', 'network error'))
    await tick()
    expect(s.issues.projectCreate('proj-x')).toEqual({ queued: true, offline: true })
    s.issues.retryNow()
    await tick()
    expect(s.calls).toHaveLength(2)
    expect(s.calls[1].commandId).toBe(s.calls[0].commandId)
    s.issues.forgetProjectCreate('proj-x')
    s.calls[1].resolve({ ...project, id: 'proj-x', name: 'Ops', keyPrefix: 'OPS' })
    await tick()
    expect(settled).toBe(false)
    expect(s.issues.projectCreate('proj-x').queued).toBe(false)
  })

  it('keeps a stale description’s local tree until resolved, across a restart', async () => {
    const outbox = new MemoryOutbox()
    const d = (t: string): Doc => ({ schemaVersion: 1, content: [{ type: 'paragraph', attrs: { id: '0198c9a0-0000-7000-8000-000000000001' }, content: [{ type: 'text', text: t }] }] })
    const a = setup(outbox)
    await a.kb.start('u')
    a.qc.setQueryData(issuesKeys.issueRow(ORG, 'i1'), { ...issueJSON('i1', 1, 'Fix login') })
    ;(a.issues as unknown as { acked: Map<string, number> }).acked.set('i1', 2)
    a.issues.updateDescription(ORG, 'i1', d('mine'))
    await tick()
    a.calls[0].reject(new ApiError(409, 'stale_revision', 'stale', { contentRevision: 3, content: d('theirs') }))
    await tick()
    await a.kb.queue.idle()
    expect(outbox.conflictRows.get('issue:i1')?.local).toEqual(d('mine'))

    const b = setup(outbox)
    await b.kb.start('u')
    expect(b.issues.staleOf('i1')).toEqual({ latest: d('theirs'), latestRevision: 3, local: d('mine'), baseRevision: 2 })
    // Not mistaken for a page conflict.
    expect(b.kb.staleOf('issue:i1')).toBeUndefined()
    b.issues.reloadStale(ORG, 'i1')
    await tick()
    expect(outbox.conflictRows.size).toBe(0)
  })
})

describe('issue rules', () => {
  it('suggests and checks key prefixes', () => {
    expect(suggestPrefix('Build')).toBe('BLD')
    expect(suggestPrefix('Home Lab')).toBe('HL')
    expect(suggestPrefix('Life')).toBe('LIF')
    expect(suggestPrefix('Ops')).toBe('OPS')
    expect(suggestPrefix('9 lives')).toMatch(/^[A-Z]/)
    expect(suggestPrefix('')).toBe('')
    for (const p of ['BLD', 'AB', 'B2', 'ABCDEFGHIJ']) expect(prefixProblem(p)).toBeNull()
    for (const p of ['B', 'bld', '1AB', 'AB-C', 'ABCDEFGHIJK']) expect(prefixProblem(p)).not.toBeNull()
    expect(titleProblem('  ')).not.toBeNull()
    expect(titleProblem('x'.repeat(501))).not.toBeNull()
    expect(titleProblem('Fix login')).toBeNull()
    expect(titleProblem('😀'.repeat(50))).toBeNull()
    expect(titleProblem('😀'.repeat(51))).not.toBeNull()
    // Trimmed like the server, U+0085 included.
    expect(titleProblem('\u0085 \u0085')).not.toBeNull()
    expect(issuesErrorCopy({ code: 'forbidden', details: { reason: 'created_by' } })).toContain('Someone else created this issue')
    expect(issuesErrorCopy({ code: 'too_large' })).toBe('This description is too large to save.')
    expect(issuesErrorCopy({ code: 'too_large', details: { reason: 'html_block' } })).toBe(HTML_BLOCK_TOO_LARGE)
  })

  it('groups by status in category order, newest first, pending creates on top', () => {
    const rows: IssueRow[] = [
      { ...issueJSON('a', 1, 'a') },
      { ...issueJSON('b', 3, 'b') },
      { ...issueJSON('c', 2, 'c', 'st-done') },
      { ...issueJSON('d', 0, 'd'), key: null, number: 0, pending: true },
    ]
    const g = arrange({ statuses: [...statuses].reverse() } as ProjectRow, rows, DEFAULT_VIEW, '2026-12-11')
    expect(g.map((x) => x.status?.name)).toEqual(['Backlog', 'Todo', 'In progress', 'Review', 'Done'])
    expect(g[1].issues.map((i) => i.id)).toEqual(['d', 'b', 'a'])
    expect(g[4].issues.map((i) => i.id)).toEqual(['c'])
  })
})
