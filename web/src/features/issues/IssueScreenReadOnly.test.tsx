// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { IssueScreen } from './IssueScreen'

// FR-10: a read-only user reads an issue with no Edit, no status
// menu or S shortcut, no Save version (⌘S) and no linked-page changes.
const fixture = vi.hoisted(() => {
  const current = { createdBy: 'ana', id: 'i1', projectId: 'p1', key: 'PRJ-1', title: 'First', statusId: 's1', typeId: 't1', priority: 'high' }
  const project = {
    id: 'p1', workspaceId: 'w1', keyPrefix: 'PRJ', name: 'Project', statuses: [{ id: 's1', name: 'Todo', category: 'todo' }],
    types: [{ id: 't1', name: 'Task', rank: 'a0' }, { id: 't2', name: 'Bug', rank: 'a1' }],
  }
  const query = { data: { loaded: true, nextCursor: undefined, loadingMore: false, loadError: '' }, isError: false, isFetching: false, refetch: vi.fn() }
  const issues = {
    issueByKeyQuery: vi.fn(() => ({})),
    issue: vi.fn(() => current),
    loadMore: vi.fn(async () => {}),
    onEvent: vi.fn(() => () => {}),
    staleOf: vi.fn(), incomingOf: vi.fn(), keptNoticeOf: vi.fn(),
    registerEditorSnapshot: vi.fn(() => () => {}), savingOf: vi.fn(() => false),
    saveErrorOf: vi.fn(), failedFor: vi.fn(),
    setType: vi.fn(), setPriority: vi.fn(),
  }
  return {
    current, project, query, issues,
    canEdit: true,
    canAdmin: false,
    userId: 'bo',
    singleKeys: true,
    shortcuts: {} as Record<string, () => void>,
    editOpts: undefined as undefined | { canEnter?: () => boolean },
    versioningOpts: undefined as undefined | { readOnly?: boolean },
    linkedCanEdit: undefined as undefined | boolean,
    content: [] as unknown[],
    enter: vi.fn(),
  }
})

vi.mock('@tanstack/react-query', () => ({ useQuery: () => ({ data: { id: 'i1', projectId: 'p1' }, isPending: false, isFetching: false, isError: false, refetch: vi.fn() }) }))
vi.mock('@tanstack/react-router', () => ({ useNavigate: () => vi.fn(), useRouterState: () => undefined, Link: ({ children }: { children: ReactNode }) => <a href="#project">{children}</a> }))
vi.mock('../../ui/contentBox', async (original) => ({ ...(await original<object>()), useReturnToPlace: () => false }))
vi.mock('../../data/access', () => ({ useCan: () => fixture.canAdmin, useCanDecided: () => fixture.canEdit }))
vi.mock('../../data/issuesHooks', () => ({
  useIssues: () => fixture.issues,
  useIssuesVersion: () => 0,
  useIssuePlace: () => ({ data: undefined, isError: false, refetch: vi.fn() }),
  useIssueList: () => ({ query: fixture.query, model: { order: ['i1'] } }),
  useIssueRow: () => fixture.current,
  useProjectRow: () => fixture.project,
  useIssueDetail: () => ({ description: { schemaVersion: 1, content: fixture.content } }),
}))
vi.mock('../../data/linksHooks', () => ({ useIssueLinks: () => ({ data: undefined }) }))
vi.mock('../../data/preferences', () => ({ useSingleKeysOn: () => fixture.singleKeys }))
vi.mock('../../data/queries', () => ({ useSession: () => ({ data: { user: { id: fixture.userId } } }) }))
vi.mock('../../data/kbContext', async (original) => ({ ...(await original<object>()), useKbContext: () => ({ orgId: 'org' }) }))
vi.mock('../../data/kbHooks', () => ({ useKb: () => ({}) }))
vi.mock('../undo', () => ({ useOfferUndo: () => (change: () => void) => change() }))
vi.mock('../../ui/topBar', () => ({ useTopBar: () => ({ start: document.body, end: document.body, side: document.body, banner: null }) }))
vi.mock('../../ui/useIsPhone', () => ({ useIsPhone: () => false }))
vi.mock('../../ui/usePanelShown', () => ({ usePanelShown: () => [true, vi.fn()] }))
vi.mock('../../ui/commands/registry', () => ({
  // The bound handlers, by key letter as the user presses them (an unbound command is absent).
  useCommands: (map: Record<string, (() => void) | false | undefined>) => {
    for (const [id, fn] of Object.entries(map)) if (fn && id.startsWith('issue.')) fixture.shortcuts[LETTERS[id] ?? id] = fn
  },
}))
const LETTERS: Record<string, string> = { 'issue.status': 's', 'issue.type': 't', 'issue.priority': 'p', 'issue.assignee': 'a', 'issue.labels': 'l', 'issue.due': 'd' }
vi.mock('../history/useVersioning', () => ({
  useVersioning: (opts: { readOnly?: boolean }) => {
    fixture.versioningOpts = opts
    return { open: false, readOnly: !!opts.readOnly }
  },
  inSidePanel: (v: unknown) => v,
  useOpenVersion: () => {},
}))
vi.mock('../history/HistoryPanel', () => ({ HistoryPanel: () => null }))
vi.mock('../edit/useEditMode', () => ({
  useEditMode: (opts: { canEnter?: () => boolean }) => {
    fixture.editOpts = opts
    return { editing: false, enter: fixture.enter }
  },
}))
vi.mock('../edit/EditButton', () => ({ EditButton: () => <button type="button">Edit</button> }))
vi.mock('../edit/ItemTitle', () => ({ ItemTitle: () => <h1>First</h1> }))
vi.mock('../links/editorLinks', () => ({ useEditorLinksFor: () => ({}) }))
vi.mock('../links/LinkedPages', () => ({
  LinkedPages: ({ canEdit }: { canEdit: boolean }) => {
    fixture.linkedCanEdit = canEdit
    return null
  },
}))
vi.mock('./SubIssues', () => ({ SubIssues: () => null }))
vi.mock('./Timeline', () => ({ CommentComposer: () => null, Timeline: () => null }))
vi.mock('./IssueLinks', () => ({ IssueLinks: () => null }))
vi.mock('../meta/ItemMeta', () => ({ ItemMeta: () => null }))
vi.mock('../../editor/Editor', () => ({ NucleusEditor: () => null }))
vi.mock('./status', () => ({ changeStatus: vi.fn(), useCelebrating: () => false }))
vi.mock('../../ui/StatusMenu', () => ({ StatusMenu: ({ open }: { open: boolean }) => <button type="button" data-testid="issue-status" data-open={open || undefined}>Status</button> }))

beforeEach(() => {
  for (const k of Object.keys(fixture.shortcuts)) delete fixture.shortcuts[k]
  fixture.singleKeys = true
  fixture.editOpts = undefined
  fixture.versioningOpts = undefined
  fixture.linkedCanEdit = undefined
  fixture.content = []
})
afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

describe('issue screen roles (FR-10)', () => {
  it('a read-only user reads the issue and sees no editing controls', () => {
    fixture.canEdit = false
    render(<IssueScreen issueKey="PRJ-1" />)
    expect(screen.getByRole('heading', { name: 'First' })).toBeTruthy()
    expect(screen.queryByRole('button', { name: 'Edit' })).toBeNull()
    expect(screen.queryByTestId('issue-status')).toBeNull()
    expect(screen.getAllByTestId('issue-status-readonly').length).toBeGreaterThan(0)
    // E cannot enter edit mode, S opens no status menu, ⌘S saves nothing.
    expect(fixture.editOpts?.canEnter?.()).toBe(false)
    fixture.shortcuts.s?.()
    expect(screen.queryByTestId('issue-status')).toBeNull()
    expect(fixture.versioningOpts?.readOnly).toBe(true)
    expect(fixture.linkedCanEdit).toBe(false)
    // Type and priority are shown, never offered for change.
    expect(screen.getByTestId('issue-type-readonly').textContent).toContain('Task')
    expect(screen.getByTestId('issue-priority-readonly').textContent).toContain('High')
    act(() => {
      fixture.shortcuts.t?.()
      fixture.shortcuts.p?.()
    })
    expect(screen.queryByTestId('issue-type')).toBeNull()
    expect(screen.queryByTestId('issue-priority')).toBeNull()
    expect(screen.queryByTestId('type-menu')).toBeNull()
    expect(screen.queryByTestId('priority-menu')).toBeNull()
  })

  it('an editor opens the type picker with T and the priority picker with P, and chooses', () => {
    fixture.canEdit = true
    render(<IssueScreen issueKey="PRJ-1" />)
    expect(screen.getByTestId('issue-type').getAttribute('aria-keyshortcuts')).toBe('T')
    expect(screen.getByTestId('issue-priority').getAttribute('aria-label')).toBe('Priority: High, change priority')
    act(() => fixture.shortcuts.t?.())
    expect(screen.getByTestId('type-menu')).toBeTruthy()
    act(() => screen.getByRole('menuitemradio', { name: 'Bug' }).click())
    expect(fixture.issues.setType).toHaveBeenCalledWith('org', 'i1', 't2')
    act(() => fixture.shortcuts.p?.())
    const items = screen.getAllByRole('menuitemradio').map((el) => el.textContent)
    expect(items).toEqual(['No priority', 'Urgent', 'High', 'Medium', 'Low'])
    act(() => screen.getByRole('menuitemradio', { name: 'Urgent' }).click())
    expect(fixture.issues.setPriority).toHaveBeenCalledWith('org', 'i1', 'urgent')
  })

  it('removes character-key attributes and hints when single keys are off', () => {
    fixture.canEdit = true
    const view = render(<IssueScreen issueKey="PRJ-1" />)
    expect(screen.getByRole('button', { name: 'Previous issue' }).getAttribute('aria-keyshortcuts')).toBe('K')
    expect(screen.getByRole('button', { name: 'Next issue' }).getAttribute('aria-keyshortcuts')).toBe('J')
    expect(screen.getByTestId('issue-type').getAttribute('aria-keyshortcuts')).toBe('T')
    expect(screen.getByTestId('attr-hint')).toBeTruthy()
    fixture.singleKeys = false
    view.rerender(<IssueScreen issueKey="PRJ-1" />)
    expect(screen.getByRole('button', { name: 'Previous issue' }).hasAttribute('aria-keyshortcuts')).toBe(false)
    expect(screen.getByRole('button', { name: 'Next issue' }).hasAttribute('aria-keyshortcuts')).toBe(false)
    expect(screen.getByTestId('issue-type').hasAttribute('aria-keyshortcuts')).toBe(false)
    expect(screen.queryByTestId('attr-hint')).toBeNull()
    // No Back on the computer: the path and Esc do the same (FEN-310).
    expect(screen.queryByTestId('item-back')).toBeNull()
    expect(screen.getByRole('link', { name: 'Project' })).toBeTruthy()
  })

  it('folds the empty fields, and the key of one opens them', () => {
    fixture.canEdit = true
    render(<IssueScreen issueKey="PRJ-1" />)
    const fold = screen.getByRole('button', { name: '3 empty fields' })
    expect(fold.getAttribute('aria-expanded')).toBe('false')
    // Nobody is assigned, and it shows all the same.
    expect(screen.getByTestId('issue-assignee')).toBeTruthy()
    for (const id of ['issue-labels', 'issue-due', 'issue-parent']) expect(screen.queryByTestId(id)).toBeNull()
    act(() => fixture.shortcuts.l?.())
    expect(screen.getByTestId('labels-picker')).toBeTruthy()
    expect(screen.getByTestId('issue-labels')).toBeTruthy()
    expect(fold.getAttribute('aria-expanded')).toBe('true')
  })

  it('shows no empty fields to who may only read', () => {
    fixture.canEdit = false
    render(<IssueScreen issueKey="PRJ-1" />)
    expect(screen.queryByTestId('empty-fields')).toBeNull()
    expect(screen.queryByTestId('add-line')).toBeNull()
    expect(screen.getByTestId('issue-assignee-readonly').textContent).toContain('Unassigned')
    for (const id of ['labels', 'due', 'parent']) expect(screen.queryByTestId(`issue-${id}-readonly`)).toBeNull()
  })

  it('an editor gets Edit, the status menu and linked-page changes', () => {
    fixture.canEdit = true
    render(<IssueScreen issueKey="PRJ-1" />)
    expect(screen.getAllByRole('button', { name: 'Edit' }).length).toBeGreaterThan(0)
    expect(screen.getAllByTestId('issue-status').length).toBeGreaterThan(0)
    expect(fixture.editOpts?.canEnter?.()).toBe(true)
    expect(fixture.versioningOpts?.readOnly).toBe(false)
    expect(fixture.linkedCanEdit).toBe(true)
  })

  it('offers the next status to an editor, once the server has the issue', () => {
    const { statuses } = fixture.project
    fixture.project.statuses = [{ id: 's1', name: 'Todo', category: 'unstarted' }, { id: 's2', name: 'In progress', category: 'started' }]
    const current = { ...fixture.current }
    fixture.canEdit = true
    const offered = () => screen.queryByTestId('next-step')?.textContent
    const view = render(<IssueScreen issueKey="PRJ-1" />)
    expect(offered()).toBe('Start')
    fixture.canEdit = false
    view.rerender(<IssueScreen issueKey="PRJ-1" />)
    expect(offered()).toBeUndefined()
    fixture.canEdit = true
    Object.assign(fixture.current, { pending: true })
    view.unmount()
    render(<IssueScreen issueKey="PRJ-1" />)
    expect(screen.getByTestId('status-step')).toBeTruthy()
    expect(offered()).toBeUndefined()
    Object.assign(fixture.current, { ...current, pending: undefined })
    fixture.project.statuses = statuses
  })

  it('an empty description invites an editor to add one, and nobody else (FEN-264)', () => {
    fixture.canEdit = true
    const view = render(<IssueScreen issueKey="PRJ-1" />)
    act(() => screen.getByRole('button', { name: 'Add a description' }).click())
    expect(fixture.enter).toHaveBeenCalledOnce()
    fixture.canEdit = false
    view.rerender(<IssueScreen issueKey="PRJ-1" />)
    expect(screen.queryByRole('button', { name: 'Add a description' })).toBeNull()
    fixture.canEdit = true
    fixture.content = [{ type: 'paragraph', content: [{ type: 'text', text: 'Written' }] }]
    view.rerender(<IssueScreen issueKey="PRJ-1" />)
    expect(screen.queryByRole('button', { name: 'Add a description' })).toBeNull()
  })

  it.each([
    { who: 'an admin', canEdit: true, canAdmin: true, userId: 'bo', offered: true },
    { who: 'the editor who created the issue', canEdit: true, canAdmin: false, userId: 'ana', offered: true },
    { who: 'another editor', canEdit: true, canAdmin: false, userId: 'bo', offered: false },
    { who: 'its creator, now read-only', canEdit: false, canAdmin: false, userId: 'ana', offered: false },
  ])('offers Move to trash to $who: $offered', ({ canEdit, canAdmin, userId, offered }) => {
    Object.assign(fixture, { canEdit, canAdmin, userId })
    render(<IssueScreen issueKey="PRJ-1" />)
    // Who may edit has the menu for Save version as well.
    const menu = screen.queryByRole('button', { name: 'More actions' })
    expect(menu !== null).toBe(canEdit)
    if (menu) act(() => void fireEvent.keyDown(menu, { key: 'Enter' }))
    expect(screen.queryByRole('menuitem', { name: 'Move to trash…' }) !== null).toBe(offered)
    Object.assign(fixture, { canAdmin: false, userId: 'bo' })
  })
})
