import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import type { ReactNode } from 'react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ProjectScreen } from './ProjectScreen'
import { setReturnFocus, takeReturnFocus } from './route'

const fixtures = vi.hoisted(() => {
  const statuses = [
    { id: 's1', name: 'Todo', category: 'unstarted' },
    { id: 's2', name: 'Review', category: 'started' },
  ]
  const project = { id: 'p1', name: 'Project', keyPrefix: 'PRJ', statuses, types: [] }
  const view = { status: [], type: [], assignee: [], priority: [], label: [], due: [], q: '', sort: 'number', dir: 'desc', group: 'status' }
  const issue = (id: string, statusId: string, parentId = '') => ({ id, key: `PRJ-${id}`, title: `Issue ${id}`, statusId, parentId })
  const issues = {
    onEvent: vi.fn(() => () => {}),
    loadMore: vi.fn(async () => {}),
    openCount: vi.fn(() => 2),
    doneThisWeek: vi.fn(() => 0),
    issue: vi.fn((_org: string, id: string): ReturnType<typeof issue> | undefined => result.model.groups.flatMap((g) => g.issues).find((i) => i.id === id)),
    parentKey: vi.fn((_org: string, i: { parentId: string }) => `PRJ-${i.parentId}`),
  }
  const result = {
    query: { data: { loaded: true, nextCursor: 'next', loadingMore: false, loadError: '' }, isError: false, isFetching: false },
    model: { groups: [{ value: 's1', name: 'Todo', status: statuses[0], issues: [issue('1', 's1')] }, { value: 's2', name: 'Review', status: statuses[1], issues: [issue('2', 's2')] }] },
    project,
    view,
  }
  const counts = { current: undefined as Map<string, number> | undefined }
  return {
    statuses,
    project,
    issue,
    issues,
    result,
    counts,
  }
})

vi.mock('@tanstack/react-router', () => ({
  useNavigate: () => () => {},
  Link: ({ children, className, 'data-issue-opener': opener }: { children: ReactNode; className: string; 'data-issue-opener'?: string }) => <a href="#issue" className={className} data-issue-opener={opener}>{children}</a>,
}))
vi.mock('../../data/issuesHooks', () => ({
  useIssues: () => fixtures.issues,
  useIssuesVersion: () => 0,
  useIssueList: () => fixtures.result,
  useGroupCounts: () => fixtures.counts.current,
}))
const role = vi.hoisted(() => ({ canEdit: true, userId: 'reader', singleKeys: true }))
vi.mock('../../data/preferences', () => ({ useSingleKeysOn: () => role.singleKeys }))
vi.mock('../../data/queries', () => ({ useSession: () => ({ data: { user: { id: role.userId } } }) }))
vi.mock('../../data/access', () => ({ useCan: () => role.canEdit }))
vi.mock('../../data/kbContext', async (original) => ({ ...(await original<object>()), useKbContext: () => ({ orgId: 'org' }) }))
vi.mock('../undo', () => ({ useOfferUndo: () => (change: () => void) => change() }))
vi.mock('./hooks', () => ({ useProjectByKey: () => ({ project: fixtures.project, pending: false }) }))
vi.mock('../../ui/ProjectTile', () => ({ ProjectTile: () => null }))
vi.mock('../../ui/StatusMenu', () => ({ StatusMenu: ({ children }: { children: ReactNode }) => <span>{children}</span> }))
vi.mock('../../ui/focus', async (original) => ({ ...(await original<typeof import('../../ui/focus')>()), useHeadingFocus: () => {} }))

beforeEach(() => {
  vi.clearAllMocks()
  localStorage.clear()
  role.canEdit = true
  role.singleKeys = true
  role.userId = 'reader'
  fixtures.project.id = 'p1'
  takeReturnFocus()
  fixtures.result.query.isFetching = false
  fixtures.result.query.data = { loaded: true, nextCursor: 'next', loadingMore: false, loadError: '' }
  fixtures.result.model.groups = [
    { value: 's1', name: 'Todo', status: fixtures.statuses[0], issues: [fixtures.issue('1', 's1')] },
    { value: 's2', name: 'Review', status: fixtures.statuses[1], issues: [fixtures.issue('2', 's2')] },
  ]
})

afterEach(cleanup)

it('advertises the quick-add character key only when enabled', () => {
  const view = render(<ProjectScreen projectKey="PRJ" />)
  const input = screen.getByTestId('quick-add')
  expect(input.getAttribute('aria-keyshortcuts')).toBe('C')
  expect(screen.getByTestId('quick-add-caps').textContent).toBe('C↵')
  role.singleKeys = false
  view.rerender(<ProjectScreen projectKey="PRJ" />)
  expect(input.hasAttribute('aria-keyshortcuts')).toBe(false)
  expect(screen.getByTestId('quick-add-caps').textContent).toBe('↵')
})

describe('groups and columns without issues', () => {
  const board = () => fireEvent.click(screen.getByRole('radio', { name: 'Board' }))
  const names = (testId: string) => screen.queryAllByTestId(testId).map((e) => e.textContent)
  const strips = () => screen.getAllByTestId('board-column').filter((c) => c.hasAttribute('data-folded')).map((c) => c.dataset.drop)
  afterEach(() => { fixtures.counts.current = undefined })

  it('leaves out an empty group, but not one whose issues are still to be loaded or counted', () => {
    fixtures.result.model.groups[1].issues = []
    const view = render(<ProjectScreen projectKey="PRJ" />)
    expect(names('group-name')).toEqual(['Todo', 'Review'])
    fixtures.counts.current = new Map([['s1', 1], ['s2', 40]])
    view.rerender(<ProjectScreen projectKey="PRJ" search={{ sort: 'title' }} />)
    expect(names('group-name')).toEqual(['Todo', 'Review'])
    board()
    expect(strips()).toEqual([])
    fixtures.counts.current = new Map([['s1', 1]])
    view.rerender(<ProjectScreen projectKey="PRJ" search={{ sort: 'due' }} />)
    expect(strips()).toEqual(['s2'])
  })

  it('shows nothing half counted while the list is read', () => {
    fixtures.result.query = { ...fixtures.result.query, data: { ...fixtures.result.query.data, loaded: false }, isFetching: true }
    const view = render(<ProjectScreen projectKey="PRJ" />)
    expect(names('group-name')).toEqual([])
    // Offline nothing is read: what this tab knows shows.
    fixtures.result.query = { ...fixtures.result.query, isFetching: false }
    view.rerender(<ProjectScreen projectKey="PRJ" search={{ sort: 'title' }} />)
    expect(names('group-name')).toEqual(['Todo', 'Review'])
  })

  it('keeps a column folded by hand a strip when it empties and fills again', () => {
    fixtures.result.query.data.nextCursor = ''
    render(<ProjectScreen projectKey="PRJ" />)
    board()
    fireEvent.click(screen.getByRole('button', { name: 'Fold column, Review' }))
    cleanup()
    const issues = fixtures.result.model.groups[1].issues
    fixtures.result.model.groups[1].issues = []
    const view = render(<ProjectScreen projectKey="PRJ" />)
    expect(screen.getByRole('button', { name: 'Review, empty. Open' })).toBeTruthy()
    fixtures.result.model.groups[1].issues = issues
    view.rerender(<ProjectScreen projectKey="PRJ" search={{ sort: 'title' }} />)
    expect(screen.getByRole('button', { name: 'Show Review, 1 issue' })).toBeTruthy()
  })

  it('folds an empty column for now only', () => {
    fixtures.result.query.data.nextCursor = ''
    const issues = fixtures.result.model.groups[1].issues
    fixtures.result.model.groups[1].issues = []
    const view = render(<ProjectScreen projectKey="PRJ" />)
    board()
    fireEvent.click(screen.getByRole('button', { name: 'Review, empty. Open' }))
    fireEvent.click(screen.getByRole('button', { name: 'Fold column, Review' }))
    expect(strips()).toEqual(['s2'])
    fixtures.result.model.groups[1].issues = issues
    view.rerender(<ProjectScreen projectKey="PRJ" search={{ sort: 'title' }} />)
    expect(strips()).toEqual([])
  })

  it('gives readers no + and no advice to write the first issue', () => {
    role.canEdit = false
    fixtures.result.query.data.nextCursor = ''
    const view = render(<ProjectScreen projectKey="PRJ" />)
    board()
    expect(screen.getAllByTestId('board-column')).toHaveLength(2)
    expect(screen.queryByTestId('column-add')).toBeNull()
    for (const g of fixtures.result.model.groups) g.issues = []
    view.rerender(<ProjectScreen projectKey="PRJ" search={{ sort: 'title' }} />)
    expect(screen.getByTestId('no-issues').textContent).toBe('No issues yet')
  })
})

/** From the Group menu. */
const foldAll = (name: string) => {
  fireEvent.keyDown(screen.getByTestId('group-button'), { key: 'Enter' })
  fireEvent.click(screen.getByRole('menuitem', { name }))
}

it('remembers collapsed groups separately for each person and project', () => {
  const view = render(<ProjectScreen projectKey="PRJ" />)
  foldAll('Collapse all')
  expect(screen.queryAllByTestId('issue-row')).toHaveLength(0)
  role.userId = 'other'
  view.rerender(<ProjectScreen projectKey="PRJ" />)
  expect(screen.getAllByTestId('issue-row')).toHaveLength(2)
  role.userId = 'reader'
  fixtures.project.id = 'p2'
  view.rerender(<ProjectScreen projectKey="PRJ" />)
  expect(screen.getAllByTestId('issue-row')).toHaveLength(2)
  fixtures.project.id = 'p1'
  view.rerender(<ProjectScreen projectKey="PRJ" />)
  expect(screen.queryAllByTestId('issue-row')).toHaveLength(0)
  foldAll('Expand all')
  expect(screen.getAllByTestId('issue-row')).toHaveLength(2)
})

it('adds what was done this week to the open count, only when there is any', () => {
  const view = render(<ProjectScreen projectKey="PRJ" />)
  expect(screen.getByTestId('project-open-count').textContent).toBe('2 open')
  fixtures.issues.doneThisWeek.mockReturnValueOnce(27)
  view.rerender(<ProjectScreen projectKey="PRJ" search={{ sort: 'title' }} />)
  expect(screen.getByTestId('project-open-count').textContent).toBe('2 open, 27 done this week')
})

describe('incremental issue navigation', () => {
  it('does not load more when moving backward from the first row', () => {
    render(<div id="content"><ProjectScreen projectKey="PRJ" /></div>)
    const first = screen.getByRole('link', { name: /Issue 1/ })
    first.focus()
    fireEvent.keyDown(first, { key: 'k' })
    expect(fixtures.issues.loadMore).not.toHaveBeenCalled()
    expect(document.activeElement).toBe(first)
  })
  it('loads more at a status boundary before moving focus', () => {
    const view = render(<div id="content"><ProjectScreen projectKey="PRJ" /></div>)
    const first = screen.getByRole('link', { name: /Issue 1/ })
    first.focus()
    fireEvent.keyDown(first, { key: 'j' })
    expect(fixtures.issues.loadMore).toHaveBeenCalledExactlyOnceWith('org', 'p1', fixtures.result.view)
    expect(document.activeElement).toBe(first)
    expect(screen.getByTestId('project-open-count').textContent).toBe('2 open')

    fixtures.result.model.groups[0].issues.push(fixtures.issue('3', 's1'))
    fixtures.result.model = { ...fixtures.result.model }
    view.rerender(<div id="content"><ProjectScreen projectKey="PRJ" /></div>)
    expect(document.activeElement).toBe(screen.getByRole('link', { name: /Issue 3/ }))
  })

  it('shows the server’s count of each group while pages are missing, and none as final before it is known', () => {
    const counts = () => screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)
    const view = render(<ProjectScreen projectKey="PRJ" />)
    expect(counts()).toEqual([expect.stringContaining('1+'), expect.stringContaining('1+')])
    fixtures.counts.current = new Map([['s1', 1150]])
    view.rerender(<ProjectScreen projectKey="PRJ" />)
    expect(counts()).toEqual([expect.stringContaining('1150'), expect.stringContaining('0')])
    fixtures.counts.current = undefined
  })

  it('resumes the requested movement after a failed page is retried', () => {
    const view = render(<div id="content"><ProjectScreen projectKey="PRJ" /></div>)
    const first = screen.getByRole('link', { name: /Issue 1/ })
    first.focus()
    fireEvent.keyDown(first, { key: 'j' })
    fixtures.result.query.data = { ...fixtures.result.query.data, loadError: 'More issues could not be loaded.' }
    view.rerender(<div id="content"><ProjectScreen projectKey="PRJ" /></div>)
    const retry = screen.getByRole('button', { name: 'Retry loading more' })
    retry.focus()
    fireEvent.click(retry)
    fixtures.result.model.groups[0].issues.push(fixtures.issue('3', 's1'))
    fixtures.result.model = { ...fixtures.result.model }
    fixtures.result.query.data = { ...fixtures.result.query.data, loadError: '' }
    view.rerender(<div id="content"><ProjectScreen projectKey="PRJ" /></div>)
    expect(document.activeElement).toBe(screen.getByRole('link', { name: /Issue 3/ }))
  })

  it('resumes backward movement across groups after a failed page is retried', () => {
    const view = render(<div id="content"><ProjectScreen projectKey="PRJ" /></div>)
    const second = screen.getByRole('link', { name: /Issue 2/ })
    second.focus()
    fireEvent.keyDown(second, { key: 'k' })
    expect(fixtures.issues.loadMore).toHaveBeenCalledExactlyOnceWith('org', 'p1', fixtures.result.view)
    fixtures.result.query.data = { ...fixtures.result.query.data, loadError: 'Failed' }
    view.rerender(<div id="content"><ProjectScreen projectKey="PRJ" /></div>)
    const retry = screen.getByRole('button', { name: 'Retry loading more' })
    retry.focus()
    fireEvent.click(retry)
    fixtures.result.model.groups[0].issues.push(fixtures.issue('3', 's1'))
    fixtures.result.model = { ...fixtures.result.model }
    fixtures.result.query.data = { ...fixtures.result.query.data, loadError: '', nextCursor: '' }
    view.rerender(<div id="content"><ProjectScreen projectKey="PRJ" /></div>)
    expect(document.activeElement).toBe(screen.getByRole('link', { name: /Issue 3/ }))
  })

  it('retains the loaded rows and retries a failed next page', () => {
    fixtures.result.query.data.loadError = 'More issues could not be loaded.'
    render(<div id="content"><ProjectScreen projectKey="PRJ" /></div>)
    expect(screen.getByRole('link', { name: /Issue 1/ })).toBeTruthy()
    expect(screen.getByRole('link', { name: /Issue 2/ })).toBeTruthy()
    fireEvent.click(screen.getByRole('button', { name: 'Retry loading more' }))
    expect(fixtures.issues.loadMore).toHaveBeenCalledExactlyOnceWith('org', 'p1', fixtures.result.view)
  })

  it('loads a missing return-focus row before restoring focus', () => {
    fixtures.result.model.groups[1].issues = []
    setReturnFocus('2')
    const view = render(<div id="content"><ProjectScreen projectKey="PRJ" /></div>)
    expect(fixtures.issues.loadMore).toHaveBeenCalledExactlyOnceWith('org', 'p1', fixtures.result.view)

    fixtures.result.model.groups[1].issues = [fixtures.issue('2', 's2')]
    fixtures.result.model = { ...fixtures.result.model }
    view.rerender(<div id="content"><ProjectScreen projectKey="PRJ" /></div>)
    expect(document.activeElement).toBe(screen.getByRole('link', { name: /Issue 2/ }))
  })

  it('does not restore return focus after the user moves focus while loading', () => {
    fixtures.result.model.groups[1].issues = []
    setReturnFocus('2')
    const view = render(<div id="content"><ProjectScreen projectKey="PRJ" /></div>)
    const first = screen.getByRole('link', { name: /Issue 1/ })
    first.focus()
    fixtures.result.model.groups[1].issues = [fixtures.issue('2', 's2')]
    fixtures.result.model = { ...fixtures.result.model }
    view.rerender(<div id="content"><ProjectScreen projectKey="PRJ" /></div>)
    expect(document.activeElement).toBe(first)
    expect(takeReturnFocus()).toBeUndefined()
  })
})

describe('sub-issues under their parent (FR-42)', () => {
  const show = () => <div id="content"><ProjectScreen projectKey="PRJ" /></div>
  const setGroups = (todo: [string, string?][], review: [string, string?][] = []) => {
    const [a, b] = fixtures.result.model.groups
    fixtures.result.model = { groups: [
      { ...a, issues: todo.map(([id, parent]) => fixtures.issue(id, 's1', parent)) },
      { ...b, issues: review.map(([id, parent]) => fixtures.issue(id, 's2', parent)) },
    ] }
  }
  const keys = () => screen.getAllByTestId('issue-row').map((r) => `${r.getAttribute('aria-level')} ${r.dataset.issueId}`)
  const link = (id: string) => screen.getByRole('link', { name: new RegExp(`Issue ${id}`) })
  const press = (key: string) => fireEvent.keyDown(document.activeElement!, { key })
  beforeEach(() => { fixtures.result.query.data.nextCursor = '' })

  it('nests in the same group only; elsewhere the row names its parent', () => {
    setGroups([['3', '1'], ['2'], ['1']], [['4', '1']])
    render(show())
    expect(keys()).toEqual(['1 2', '1 1', '2 3', '1 4'])
    expect(screen.getAllByTestId('row-parent').map((e) => e.textContent)).toEqual(['↳ sub-issue of PRJ-1'])
    expect(link('3').textContent).toContain('sub-issue of PRJ-1')
    // J follows the nested order.
    link('1').focus()
    press('j')
    expect(document.activeElement).toBe(link('3'))
    press('j')
    expect(document.activeElement).toBe(link('4'))
  })

  it('closes and opens a parent with its arrow and the arrow keys, and remembers it', () => {
    setGroups([['1'], ['3', '1'], ['5', '3'], ['2']])
    const view = render(show())
    const toggle = screen.getByRole('button', { name: 'Sub-issues of PRJ-1' })
    expect(toggle.getAttribute('aria-expanded')).toBe('true')
    link('1').focus()
    press('ArrowLeft')
    expect(keys()).toEqual(['1 1', '1 2'])
    expect(toggle.getAttribute('aria-expanded')).toBe('false')
    expect(screen.getByTestId('hidden-sub-issues').textContent).toBe('0/22 sub-issues hidden, 0 done')
    expect(document.activeElement).toBe(link('1'))
    view.unmount()
    render(show())
    expect(keys()).toEqual(['1 1', '1 2'])
    link('1').focus()
    press('ArrowRight')
    expect(keys()).toEqual(['1 1', '2 3', '3 5', '1 2'])
    fireEvent.click(screen.getByRole('button', { name: 'Sub-issues of PRJ-3' }))
    expect(keys()).toEqual(['1 1', '2 3', '1 2'])
  })

  it('leaves the arrow keys to the page where there is nothing to show or hide', () => {
    setGroups([['1'], ['3', '1']])
    render(show())
    link('3').focus()
    expect(press('ArrowLeft')).toBe(true)
    link('1').focus()
    expect(press('ArrowRight')).toBe(true)
    expect(press('ArrowLeft')).toBe(false)
  })

  it('moves focus from a row hidden by closing to the parent above it', () => {
    setGroups([['1'], ['3', '1'], ['5', '3']])
    render(show())
    link('5').focus()
    fireEvent.click(screen.getByRole('button', { name: 'Sub-issues of PRJ-1' }))
    expect(document.activeElement).toBe(link('1'))
  })

  it('keeps focus on a row that moves under a parent, or to another group', () => {
    setGroups([['1'], ['2'], ['3']])
    const view = render(show())
    link('3').focus()
    setGroups([['1'], ['3', '1'], ['2']])
    view.rerender(show())
    expect(keys()).toEqual(['1 1', '2 3', '1 2'])
    expect(document.activeElement).toBe(link('3'))
    setGroups([['1'], ['2']], [['3', '1']])
    view.rerender(show())
    expect(document.activeElement).toBe(link('3'))
  })

  it('opens a closed parent over the issue being returned to', () => {
    setGroups([['1'], ['3', '1']])
    const view = render(show())
    fireEvent.click(screen.getByRole('button', { name: 'Sub-issues of PRJ-1' }))
    view.unmount()
    setReturnFocus('3')
    render(show())
    expect(document.activeElement).toBe(link('3'))
  })

  it('has no arrow column in a list without sub-issues', () => {
    setGroups([['1'], ['2']])
    render(show())
    expect(screen.queryByTestId('sub-issues-toggle')).toBeNull()
    expect(screen.getAllByTestId('issue-row')[0].hasAttribute('aria-level')).toBe(false)
  })
})

describe('read-only role (FR-10)', () => {
  it('shows the issues without quick add or status menus', () => {
    role.canEdit = false
    render(<div id="content"><ProjectScreen projectKey="PRJ" /></div>)
    expect(screen.getByRole('link', { name: /Issue 1/ })).toBeTruthy()
    expect(screen.queryByTestId('quick-add')).toBeNull()
    expect(screen.queryByTestId('status-button')).toBeNull()
    expect(screen.getAllByTestId('status-readonly')).toHaveLength(2)
  })
})
