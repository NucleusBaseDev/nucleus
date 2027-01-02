// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, expect, it, vi } from 'vitest'
import { IssueScreen } from './IssueScreen'

const fixture = vi.hoisted(() => {
  const current = { id: 'i1', projectId: 'p1', key: 'PRJ-1', title: 'First', statusId: 's1' }
  const next = { id: 'i2', projectId: 'p1', key: 'PRJ-2', title: 'Second', statusId: 's1' }
  const project = { id: 'p1', keyPrefix: 'PRJ', name: 'Project', statuses: [], types: [] }
  const query = { data: { loaded: true, nextCursor: 'page-2' as string | undefined, loadingMore: false, loadError: '' }, isError: false, isFetching: false, refetch: vi.fn() }
  const place = { data: undefined as undefined | { position: number; total: number; previous: { key: string } | null; next: { key: string } | null }, isError: false, refetch: vi.fn() }
  const model = { order: ['i1'] }
  const issues = {
    issueByKeyQuery: vi.fn(() => ({})),
    issue: vi.fn((_org: string, id: string) => id === 'i1' ? current : next),
    loadMore: vi.fn(async () => {}),
    onEvent: vi.fn(() => () => {}),
    staleOf: vi.fn(), incomingOf: vi.fn(), keptNoticeOf: vi.fn(),
    registerEditorSnapshot: vi.fn(() => () => {}), savingOf: vi.fn(() => false),
    saveErrorOf: vi.fn(), failedFor: vi.fn(),
  }
  return { current, next, project, query, place, model, issues, navigate: vi.fn() }
})

vi.mock('@tanstack/react-query', () => ({ useQuery: () => ({ data: { id: 'i1', projectId: 'p1' }, isPending: false, isFetching: false, isError: false, refetch: vi.fn() }) }))
vi.mock('@tanstack/react-router', () => ({ useNavigate: () => fixture.navigate, useRouterState: () => undefined, Link: ({ children }: { children: ReactNode }) => <a href="#project">{children}</a> }))
vi.mock('../../ui/contentBox', async (original) => ({ ...(await original<object>()), useReturnToPlace: () => false }))
vi.mock('../../data/access', () => ({ useCan: () => false, useCanDecided: () => true }))
vi.mock('../../data/issuesHooks', () => ({
  useIssues: () => fixture.issues,
  useIssuesVersion: () => 0,
  useIssueList: () => ({ query: fixture.query, model: fixture.model }),
  useIssuePlace: () => fixture.place,
  useIssueRow: () => fixture.current,
  useProjectRow: () => fixture.project,
  useIssueDetail: () => ({ description: { schemaVersion: 1, content: [] } }),
}))
vi.mock('../../data/linksHooks', () => ({ useIssueLinks: () => ({ data: undefined }) }))
vi.mock('../../data/preferences', () => ({ useSingleKeysOn: () => true }))
vi.mock('../../data/queries', () => ({ useSession: () => ({ data: undefined }) }))
vi.mock('../../data/kbContext', async (original) => ({ ...(await original<object>()), useKbContext: () => ({ orgId: 'org' }) }))
vi.mock('../../data/kbHooks', () => ({ useKb: () => ({}) }))
vi.mock('../undo', () => ({ useOfferUndo: () => (change: () => void) => change() }))
vi.mock('../../ui/topBar', () => ({ useTopBar: () => ({ start: document.body, end: document.body, side: document.body, banner: null }) }))
vi.mock('../../ui/useIsPhone', () => ({ useIsPhone: () => false }))
vi.mock('../../ui/usePanelShown', () => ({ usePanelShown: () => [true, vi.fn()] }))
vi.mock('../../ui/commands/registry', () => ({ useCommands: () => {} }))
vi.mock('../history/useVersioning', () => ({ useVersioning: () => ({ open: false }), inSidePanel: (v: unknown) => v, useOpenVersion: () => {} }))
vi.mock('../history/HistoryPanel', () => ({ HistoryPanel: () => null }))
vi.mock('../edit/useEditMode', () => ({ useEditMode: () => ({ editing: false }) }))
vi.mock('../edit/EditButton', () => ({ EditButton: () => null }))
vi.mock('../edit/ItemTitle', () => ({ ItemTitle: () => <h1>First</h1> }))
vi.mock('../links/editorLinks', () => ({ useEditorLinksFor: () => ({}) }))
vi.mock('../links/LinkedPages', () => ({ LinkedPages: () => null }))
vi.mock('./SubIssues', () => ({ SubIssues: () => null }))
vi.mock('./Timeline', () => ({ CommentComposer: () => null, Timeline: () => null }))
vi.mock('./IssueLinks', () => ({ IssueLinks: () => null }))
vi.mock('../meta/ItemMeta', () => ({ ItemMeta: () => null }))
vi.mock('../../editor/Editor', () => ({ NucleusEditor: () => null }))
vi.mock('./status', () => ({ changeStatus: vi.fn(), useCelebrating: () => false }))

afterEach(() => { cleanup(); vi.clearAllMocks() })

const button = (name: string) => screen.getByRole('button', { name })
const opened = (issueKey: string) => ({ to: '/o/$orgId/issue/$issueKey', params: { orgId: 'org', issueKey } })

it('steps by the server’s place while the list is not all loaded', () => {
  fixture.place = { ...fixture.place, data: undefined, isError: false }
  const view = render(<IssueScreen issueKey="PRJ-1" />)
  expect(screen.getByRole('status').textContent).toContain('Loading issue navigation')
  expect(button('Next issue').getAttribute('aria-disabled')).toBe('true')

  fixture.place = { ...fixture.place, data: { position: 600, total: 1200, previous: { key: 'PRJ-601' }, next: { key: 'PRJ-599' } } }
  view.rerender(<IssueScreen issueKey="PRJ-1" />)
  expect(screen.queryByText('Loading issue navigation…')).toBeNull()
  expect(screen.getByTestId('issue-position').textContent).toBe('600 of 1200')
  fireEvent.click(button('Next issue'))
  expect(fixture.navigate).toHaveBeenLastCalledWith(opened('PRJ-599'))
  fireEvent.click(button('Previous issue'))
  expect(fixture.navigate).toHaveBeenLastCalledWith(opened('PRJ-601'))
})

it('says when the view leaves the issue out, and continues from the view’s first issue', () => {
  fixture.place = { ...fixture.place, data: { position: 0, total: 1200, previous: null, next: { key: 'PRJ-1200' } } }
  render(<IssueScreen issueKey="PRJ-1" />)
  expect(screen.getByTestId('issue-position').textContent).toBe('Not in this view')
  for (const name of ['Next issue', 'Previous issue']) {
    fixture.navigate.mockClear()
    fireEvent.click(button(name))
    expect(fixture.navigate).toHaveBeenCalledExactlyOnceWith(opened('PRJ-1200'))
  }
})

it('offers a retry when the place could not be read', () => {
  fixture.place = { ...fixture.place, data: undefined, isError: true }
  render(<IssueScreen issueKey="PRJ-1" />)
  fireEvent.click(button('Retry loading issue navigation'))
  expect(fixture.place.refetch).toHaveBeenCalledOnce()
})

it('asks again for a page of the project’s issues that failed to load', () => {
  vi.useFakeTimers()
  try {
    fixture.query.data = { ...fixture.query.data, loadError: 'Failed' }
    render(<IssueScreen issueKey="PRJ-1" />)
    expect(fixture.issues.loadMore).not.toHaveBeenCalled()
    vi.advanceTimersByTime(5000)
    expect(fixture.issues.loadMore).toHaveBeenCalledExactlyOnceWith('org', 'p1')
    // The first page, too.
    cleanup()
    Object.assign(fixture.query, { data: undefined, isError: true })
    render(<IssueScreen issueKey="PRJ-1" />)
    vi.advanceTimersByTime(5000)
    expect(fixture.query.refetch).toHaveBeenCalledOnce()
  } finally {
    Object.assign(fixture.query, { data: { loaded: true, nextCursor: undefined, loadingMore: false, loadError: '' }, isError: false })
    vi.useRealTimers()
  }
})

it('steps in the order of the list, or of the board when the project shows that', () => {
  fixture.query.data = { ...fixture.query.data, nextCursor: undefined, loadError: '' }
  Object.assign(fixture.model, { order: ['i1', 'i2'], boardOrder: ['i2', 'i1'] })
  const view = render(<IssueScreen issueKey="PRJ-1" />)
  expect(screen.getByRole('button', { name: 'Next issue' }).hasAttribute('aria-disabled')).toBe(false)
  view.unmount()
  localStorage.setItem('nucleus.issues.mode.org.p1', 'board')
  render(<IssueScreen issueKey="PRJ-1" />)
  expect(screen.getByRole('button', { name: 'Next issue' }).getAttribute('aria-disabled')).toBe('true')
  localStorage.clear()
})
