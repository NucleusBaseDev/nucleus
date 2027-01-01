// Reading a filtered list and one issue, through the data layer's own queries.
import { QueryClient, QueryObserver } from '@tanstack/react-query'
import { afterEach, expect, it, vi } from 'vitest'
import type { Doc } from '../editor/schema/model'
import * as client from './client'
import { ApiError, type IssueJSON } from './client'
import { issuesKeys, type IdList, type IssueDetail } from './issues'
import { DEFAULT_VIEW, viewKey } from './issueView'
import { KbData } from './kb'
import { refreshLive, type LiveChange } from './live'
import { MemoryOutbox } from './outbox'
import type { Transport } from './queue'

const ORG = 'org'
const P = 'project-1'
const now = '2026-11-27T10:00:00Z'

const project = { id: P, workspaceId: 'ws', name: 'Build', keyPrefix: 'BLD', revision: 1, createdBy: 'u', createdAt: now, updatedAt: now, openCount: 0 }
const listed = { project, statuses: [], types: [], labels: [], members: [], attributes: [], doneThisWeek: 0 }
const issue = (id: string, n: number, over: Partial<IssueJSON> = {}): IssueJSON => ({
  id, projectId: P, number: n, key: `BLD-${n}`, title: id, statusId: 'todo', typeId: 'task', priority: 'none', assigneeId: '', labelIds: [], dueDate: '',
  parentId: '', claim: null, rank: String(n), custom: {}, revision: 1, contentRevision: 1, createdBy: 'u', createdAt: now, updatedAt: now, statusChangedAt: null, doneAt: null, ...over,
})
const text = (t: string): Doc => ({ schemaVersion: 1, content: [{ type: 'paragraph', content: [{ type: 'text', text: t }] }] })

async function setup() {
  const qc = new QueryClient()
  const answers: ((e: unknown) => void)[] = []
  const transport: Transport = () => new Promise((_, reject) => answers.push(reject))
  const kb = new KbData(qc, { transport, outbox: new MemoryOutbox(), tabId: 'tab', locks: null })
  await kb.start('u')
  return { qc, kb, issues: kb.issues, answers }
}

afterEach(() => vi.restoreAllMocks())

const view = { ...DEFAULT_VIEW, status: ['todo'] }
const listKey = issuesKeys.issueList(ORG, P, viewKey(view))

it('reads a filtered list page by page, refreshes the pages it showed, and keeps queued changes', async () => {
  const { qc, issues } = await setup()
  const get = vi.spyOn(client, 'getIssues').mockImplementation(async (_org, _project, cursor) =>
    cursor === 'c3' ? { ...listed, issues: [issue('c', 1)] }
      : cursor === 'c2' ? { ...listed, issues: [issue('b', 2)], nextCursor: 'c3' }
        : { ...listed, issues: [issue('a', 3)], nextCursor: 'c2' })
  await qc.fetchQuery(issues.issueListQuery(ORG, P, view))
  expect(qc.getQueryData<IdList>(listKey)).toMatchObject({ ids: ['a'], pagesLoaded: 1, nextCursor: 'c2' })
  await issues.loadMore(ORG, P, view)
  expect(qc.getQueryData<IdList>(listKey)).toMatchObject({ ids: ['a', 'b'], pagesLoaded: 2, nextCursor: 'c3' })

  issues.setPriority(ORG, 'a', 'high')
  get.mockClear()
  await qc.fetchQuery({ ...issues.issueListQuery(ORG, P, view), staleTime: 0 })
  expect(get.mock.calls.map((c) => c[2])).toEqual([undefined, 'c2'])
  expect(get.mock.calls[0][4]).toMatchObject({ status: ['todo'] })
  expect(qc.getQueryData<IdList>(listKey)).toMatchObject({ ids: ['a', 'b'], pagesLoaded: 2, nextCursor: 'c3' })
  // The server doesn't know the change yet: the read must not undo it.
  expect(issues.issue(ORG, 'a')?.priority).toBe('high')
})

it('reads every page of a workspace’s projects', async () => {
  const { qc, issues } = await setup()
  vi.spyOn(client, 'getProjects').mockImplementation(async (_org, _ws, cursor) =>
    cursor ? { projects: [{ ...project, id: 'project-2' }] } : { projects: [project], nextCursor: 'more' })
  expect(await qc.fetchQuery(issues.projectsQuery(ORG, 'ws'))).toEqual({ ids: [P, 'project-2'] })
  expect(issues.project(ORG, 'project-2')?.name).toBe('Build')
})

it('reads the statuses of a project with one issue of its list, and again when the project changes', async () => {
  const { qc, kb, issues } = await setup()
  const review = { id: 'review', projectId: P, name: 'Review', category: 'started' as const, rank: 'a', waitsForPerson: false }
  const get = vi.spyOn(client, 'getIssues').mockResolvedValue({ ...listed, statuses: [review], issues: [] })
  const stop = new QueryObserver(qc, issues.catalogQuery(ORG, P)).subscribe(() => {})
  await vi.waitFor(() => expect(issues.project(ORG, P)?.statuses).toEqual([review]))
  expect(get.mock.calls[0][4]).toEqual({ limit: '1' })
  get.mockResolvedValue({ ...listed, statuses: [{ ...review, waitsForPerson: true }], issues: [] })
  await refreshLive(qc, ORG, [{ kind: 'project', id: P, originTab: 'another' } as LiveChange], kb)
  expect(issues.project(ORG, P)?.statuses?.[0].waitsForPerson).toBe(true)
  stop()
})

it('replaces the description and its error with the server’s after a restore', async () => {
  const { qc, issues, answers } = await setup()
  const read = vi.spyOn(client, 'getIssueByKey').mockResolvedValue({ ...listed, issue: { ...issue('a', 1), description: text('first'), choicesDone: null }, parent: null, subIssues: [] })
  await qc.fetchQuery(issues.issueByKeyQuery(ORG, 'BLD-1'))
  issues.updateDescription(ORG, 'a', text('too long'))
  await vi.waitFor(() => expect(answers).toHaveLength(1))
  answers[0](new ApiError(413, 'too_large', 'no'))
  await vi.waitFor(() => expect(issues.saveErrorOf('a')).toBe('This description is too large to save.'))

  read.mockResolvedValue({ ...listed, issue: { ...issue('a', 1, { title: 'restored', revision: 2, contentRevision: 2 }), description: text('second'), choicesDone: null }, parent: null, subIssues: [] })
  await issues.reloadFromServer(ORG, 'a')
  expect(qc.getQueryData<IssueDetail>(issuesKeys.issueDetail(ORG, 'a'))).toEqual({ description: text('second'), contentRevision: 2 })
  expect(issues.issue(ORG, 'a')?.title).toBe('restored')
  expect(issues.saveErrorOf('a')).toBeUndefined()
})

it('has every issue read again when the restored one is not cached', async () => {
  const { qc, issues } = await setup()
  const read = vi.spyOn(client, 'getIssueByKey')
  qc.setQueryData<IdList>(listKey, { ids: [] })
  await issues.reloadFromServer(ORG, 'unknown')
  expect(read).not.toHaveBeenCalled()
  expect(qc.getQueryState(listKey)?.isInvalidated).toBe(true)
})
