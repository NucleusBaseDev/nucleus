// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, cleanup, renderHook, waitFor } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import * as client from './client'
import { issuesKeys, type IdList, type IssueRow, type ProjectRow } from './issues'
import { useGroupCounts, useIssuePlace } from './issuesHooks'
import { DEFAULT_VIEW, type ListView } from './issueView'
import { kbFor } from './kb'

const ORG = 'org'
const P = 'p'
const status = (id: string, category: 'unstarted' | 'done', rank: string) => ({ id, projectId: P, name: id, category, rank })
const project = {
  id: P, workspaceId: 'w', name: 'Build', keyPrefix: 'BLD', revision: 1, createdBy: 'u', createdAt: '', updatedAt: '', openCount: 1100,
  statuses: [status('todo', 'unstarted', 'a'), status('done', 'done', 'b')], types: [{ id: 'task', projectId: P, name: 'Task', rank: 'a' }],
} as ProjectRow
const issue = (id: string, statusId = 'todo') => ({ id, projectId: P, number: 1, key: 'BLD-1', title: id, statusId, typeId: 'task', priority: 'none', revision: 1, contentRevision: 1, updatedAt: '' }) as IssueRow
const overview = (over: Partial<client.IssueOverviewJSON> = {}): client.IssueOverviewJSON => ({ open: 1100, doneThisWeek: 0, total: 1200, position: 0, previous: null, next: null, ...over })
/** The first page of 1,200 issues. */
const list: IdList = { ids: ['a', 'b'], loaded: true, nextCursor: 'next', countedAt: 0, groups: [{ value: 'todo', count: 1100 }, { value: 'done', count: 100 }] }

let qc: QueryClient
const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={qc}>{children}</QueryClientProvider>
const read = vi.spyOn(client, 'getIssueOverview')

beforeEach(async () => {
  qc = new QueryClient({ defaultOptions: { queries: { retry: false } } })
  qc.setQueryData(issuesKeys.project(ORG, P), project)
  for (const id of ['a', 'b']) qc.setQueryData(issuesKeys.issueRow(ORG, id), issue(id))
  read.mockReset().mockReturnValue(new Promise(() => {}))
  // Commands are never answered: every change stays this tab's own.
  vi.spyOn(globalThis, 'fetch').mockReturnValue(new Promise(() => {}))
  await kbFor(qc).start('u')
})
afterEach(() => {
  cleanup()
  vi.mocked(globalThis.fetch).mockRestore()
})

const counts = (view: ListView = DEFAULT_VIEW, l = list) => renderHook(() => useGroupCounts(ORG, P, view, l), { wrapper }).result

it('counts whole groups, and moves them at once for a move, a create and an issue on no page yet', () => {
  const result = counts()
  const { issues } = kbFor(qc)
  expect([...result.current!]).toEqual([['todo', 1100], ['done', 100]])
  act(() => issues.setStatus(ORG, 'a', 'done'))
  expect([...result.current!]).toEqual([['todo', 1099], ['done', 101]])
  act(() => void issues.createIssue(ORG, P, 'New'))
  expect(result.current!.get('todo')).toBe(1100)
  qc.setQueryData(issuesKeys.issueRow(ORG, 'far'), issue('far', 'done'))
  act(() => issues.setStatus(ORG, 'far', 'todo'))
  expect([...result.current!]).toEqual([['todo', 1101], ['done', 100]])
})

it('leaves out what the filters leave out', () => {
  const result = counts({ ...DEFAULT_VIEW, status: ['todo'] }, { ...list, groups: [{ value: 'todo', count: 1100 }] })
  act(() => kbFor(qc).issues.setStatus(ORG, 'a', 'done'))
  expect([...result.current!]).toEqual([['todo', 1099]])
})

it('takes the total for a list without groups, and says nothing before it knows it', async () => {
  let answer!: (o: client.IssueOverviewJSON) => void
  read.mockReturnValue(new Promise((resolve) => { answer = resolve }))
  const view: ListView = { ...DEFAULT_VIEW, group: 'none' }
  const result = counts(view, { ...list, groups: undefined })
  expect(result.current).toBeUndefined()
  await waitFor(() => expect(read).toHaveBeenCalledOnce())
  await act(async () => answer(overview()))
  await waitFor(() => expect([...result.current!]).toEqual([['', 1200]]))
})

it('does not count for a list that is all loaded', () => {
  expect(counts(DEFAULT_VIEW, { ...list, nextCursor: undefined }).current).toBeUndefined()
  expect(read).not.toHaveBeenCalled()
})

it('reads the places of the neighbours ahead', async () => {
  const brief = (id: string) => ({ id, key: id, title: id, statusId: 'todo' })
  read.mockImplementation(async (_org, _project, params) => (params.issue === 'b' ? overview({ position: 600, previous: brief('a'), next: brief('c') }) : overview({ position: 1 })))
  const { result } = renderHook(() => useIssuePlace(ORG, P, DEFAULT_VIEW, { issueId: 'b', layout: 'board' }, true), { wrapper })
  await waitFor(() => expect(result.current.data?.position).toBe(600))
  await waitFor(() => expect(read.mock.calls.map(([, , params]) => [params.issue, params.layout])).toEqual([['b', 'board'], ['a', 'board'], ['c', 'board']]))
})
