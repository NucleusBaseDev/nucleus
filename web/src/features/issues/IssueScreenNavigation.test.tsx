// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { IssueScreen } from './IssueScreen'

const fixture = vi.hoisted(() => {
  const current = { id: 'i1', projectId: 'p1', key: 'PRJ-1', title: 'First', statusId: 's1' }
  const next = { id: 'i2', projectId: 'p1', key: 'PRJ-2', title: 'Second', statusId: 's1' }
  const project = { id: 'p1', keyPrefix: 'PRJ', name: 'Project', statuses: [], types: [] }
  const query = { data: { loaded: true, nextCursor: 'page-2' as string | undefined, loadingMore: false, loadError: 'Failed' }, isError: false, isFetching: false, refetch: vi.fn() }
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
  return { current, next, project, query, model, issues, navigate: vi.fn() }
})

vi.mock('@tanstack/react-query', () => ({ useQuery: () => ({ data: { id: 'i1', projectId: 'p1' }, isPending: false, isFetching: false, isError: false, refetch: vi.fn() }) }))
vi.mock('@tanstack/react-router', () => ({ useNavigate: () => fixture.navigate, useRouterState: () => undefined }))
vi.mock('../../data/access', () => ({ useCan: () => false, useCanDecided: () => true }))
vi.mock('../../data/issuesHooks', () => ({
  useIssues: () => fixture.issues,
  useIssuesVersion: () => 0,
  useIssueList: () => ({ query: fixture.query, model: fixture.model }),
  useIssueRow: () => fixture.current,
  useProjectRow: () => fixture.project,
  useIssueDetail: () => ({ description: { schemaVersion: 1, content: [] } }),
}))
vi.mock('../../data/preferences', () => ({ useSingleKeysOn: () => true }))
vi.mock('../../data/queries', () => ({ useSession: () => ({ data: undefined }) }))
vi.mock('../../data/kbContext', async (original) => ({ ...(await original<object>()), useKbContext: () => ({ orgId: 'org' }) }))
vi.mock('../../ui/topBar', () => ({ useTopBar: () => undefined }))
vi.mock('../../ui/useIsPhone', () => ({ useIsPhone: () => false }))
vi.mock('../../ui/usePanelShown', () => ({ usePanelShown: () => [true, vi.fn()] }))
vi.mock('../../ui/commands/registry', () => ({ useCommands: () => {} }))
vi.mock('../history/useVersioning', () => ({ useVersioning: () => ({ open: false }), inSidePanel: (v: unknown) => v, useOpenVersion: () => {} }))
vi.mock('../history/HistoryPanel', () => ({ HistoryPanel: () => null, VersionControls: () => null }))
vi.mock('../edit/useEditMode', () => ({ useEditMode: () => ({ editing: false }) }))
vi.mock('../edit/EditButton', () => ({ EditButton: () => null }))
vi.mock('../edit/ItemTitle', () => ({ ItemTitle: () => <h1>First</h1> }))
vi.mock('../links/editorLinks', () => ({ useEditorLinksFor: () => ({}) }))
vi.mock('../links/LinkedPages', () => ({ LinkedPages: () => null }))
vi.mock('./SubIssues', () => ({ SubIssues: () => null }))
vi.mock('./Timeline', () => ({ Timeline: () => null }))
vi.mock('./IssueLinks', () => ({ IssueLinks: () => null }))
vi.mock('../meta/ItemMeta', () => ({ ItemMeta: () => null }))
vi.mock('../../editor/Editor', () => ({ NucleusEditor: () => null }))
vi.mock('./status', () => ({ changeStatus: vi.fn(), useCelebrating: () => false }))

afterEach(() => { cleanup(); vi.clearAllMocks() })

it('retries a failed later issue page and enables navigation when it loads', async () => {
  const view = render(<IssueScreen issueKey="PRJ-1" />)
  expect(screen.getByRole('button', { name: 'Next issue' }).getAttribute('aria-disabled')).toBe('true')
  fireEvent.click(screen.getByRole('button', { name: 'Retry loading issue navigation' }))
  expect(fixture.issues.loadMore).toHaveBeenCalledExactlyOnceWith('org', 'p1')
  expect(fixture.query.refetch).not.toHaveBeenCalled()

  // The next page succeeds and the list hook reports its new complete order.
  fixture.query.data = { ...fixture.query.data, nextCursor: undefined, loadError: '' }
  fixture.model.order = ['i1', 'i2']
  view.rerender(<IssueScreen issueKey="PRJ-1" />)
  await waitFor(() => expect(screen.getByRole('button', { name: 'Next issue' }).hasAttribute('aria-disabled')).toBe(false))
  fireEvent.click(screen.getByRole('button', { name: 'Next issue' }))
  expect(fixture.navigate).toHaveBeenCalledWith({ to: '/o/$orgId/issue/$issueKey', params: { orgId: 'org', issueKey: 'PRJ-2' } })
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
