import { describe, expect, it } from 'vitest'
import type { StatusJSON } from './client'
import type { IssueRow, ProjectRow } from './issues'
import { arrange, clearFilters, DEFAULT_VIEW, filterCount, groupRows, groupValues, matchesView, sanitizeView, searchOfView, validateViewSearch, viewFromSearch, viewKey, viewOrder, viewParams, type ListView } from './issueView'

const statuses: StatusJSON[] = [
  { id: 'todo', projectId: 'p', name: 'Todo', category: 'unstarted', rank: 'a', waitsForPerson: false },
  { id: 'done', projectId: 'p', name: 'Done', category: 'done', rank: 'a', waitsForPerson: false },
  { id: 'back', projectId: 'p', name: 'Backlog', category: 'backlog', rank: 'a', waitsForPerson: false },
]
const project: ProjectRow = {
  id: 'p', workspaceId: 'w', name: 'Build', keyPrefix: 'BLD', revision: 1, createdBy: 'u', createdAt: '', updatedAt: '', openCount: 0,
  statuses, types: [{ id: 'task', projectId: 'p', name: 'Task', rank: 'a' }],
  labels: [{ id: 'bug', projectId: 'p', name: 'Bug', color: 'red' }, { id: 'docs', projectId: 'p', name: 'Docs', color: 'sky' }, { id: 'ui', projectId: 'p', name: 'UI', color: 'jade' }],
  members: [{ userId: 'ana', username: 'ana' }, { userId: 'bo', username: 'bo' }],
}
const row = (n: number, over: Partial<IssueRow> = {}): IssueRow => ({
  id: `i${n}`, projectId: 'p', number: n, key: `BLD-${n}`, title: `Issue ${n}`, statusId: 'todo', typeId: 'task', priority: 'none',
  assigneeId: '', labelIds: [], dueDate: '', revision: 1, contentRevision: 1, ...over, updatedAt: over.updatedAt ?? '',
})
const view = (v: Partial<ListView>): ListView => ({ ...DEFAULT_VIEW, ...v })
const TODAY = '2026-12-10'

describe('the view in search params', () => {
  it('keeps only what differs from the default, and drops unknown values', () => {
    expect(validateViewSearch({})).toEqual({})
    expect(validateViewSearch({ status: 'todo', sort: 'due', dir: 'asc', group: 'label', due: ['overdue', 'soon'], q: 'x', junk: 1 })).toEqual({ status: ['todo'], sort: 'due', group: 'label', due: ['overdue'], q: 'x' })
    expect(validateViewSearch({ sort: 'colour', group: 'colour' })).toEqual({})
    const v = viewFromSearch({ label: ['bug'], sort: 'title', dir: 'desc' })
    expect(searchOfView(v)).toEqual({ label: ['bug'], sort: 'title', dir: 'desc' })
  })
  it('names the plain list "all" and sends the rest to the server', () => {
    expect(viewKey(DEFAULT_VIEW)).toBe('all')
    expect(viewKey(view({ q: '  ' }))).toBe('all')
    expect(viewKey(view({ group: 'label' }))).not.toBe('all')
    expect(viewParams(view({ due: ['today'], sort: 'due', label: ['none'] }), TODAY)).toMatchObject({ due: ['today'], sort: 'due', today: TODAY, label: ['none'], group: 'status' })
    expect(filterCount(view({ status: ['todo', 'done'], q: 'a' }))).toBe(3)
    expect(filterCount(clearFilters(view({ status: ['todo'], sort: 'title' })))).toBe(0)
  })
  it('keeps a filter by a deactivated person, and marks and closes their group', () => {
    const p: ProjectRow = { ...project, deactivatedMembers: [{ userId: 'dana', username: 'dana' }] }
    const v = view({ assignee: ['dana', 'gone'] })
    expect(sanitizeView(v, p).assignee).toEqual(['dana'])
    // Without a role either, the server still says the account is deactivated.
    const rows = [row(1, { assigneeId: 'dana', assigneeName: 'dana' }), row(2, { assigneeId: 'eve', assigneeName: 'eve', assigneeDeactivated: true }), row(3, { assigneeId: 'zed', assigneeName: 'zed' })]
    expect(groupRows(p, rows, 'assignee').map((g) => [g.name, !!g.left, !!g.deactivated])).toEqual([
      ['ana', false, false], ['bo', false, false], ['dana (deactivated)', true, true], ['eve (deactivated)', true, true], ['zed', true, false], ['Unassigned', false, false],
    ])
  })
  it('drops filter values the project no longer has', () => {
    const v = sanitizeView(view({ label: ['gone', 'bug', 'none'], assignee: ['left', 'ana'] }), project)
    expect([v.label, v.assignee]).toEqual([['bug', 'none'], ['ana']])
  })
})

describe('sorted by hand', () => {
  it('has one direction', () => {
    expect(validateViewSearch({ sort: 'manual', dir: 'desc' })).toEqual({ sort: 'manual' })
    expect(viewParams(viewFromSearch({ sort: 'manual', dir: 'desc' }), TODAY)).toMatchObject({ sort: 'manual', dir: undefined })
  })
})

describe('the server rules on cached rows', () => {
  it('combines filters: any value within one, every filter', () => {
    const rows = [
      row(1, { title: 'Fix login', labelIds: ['bug'] }),
      row(2, { title: 'LOGIN fast', labelIds: ['bug', 'ui'], statusId: 'done' }),
      row(3, { title: 'login docs', labelIds: ['docs'] }),
      row(4, { title: 'Paint', labelIds: ['bug'] }),
    ]
    const v = view({ status: ['todo'], label: ['bug'], q: 'login' })
    expect(rows.filter((r) => matchesView(r, v, project, TODAY)).map((r) => r.id)).toEqual(['i1'])
    expect(rows.filter((r) => matchesView(r, view({ label: ['none'] }), project, TODAY))).toEqual([])
  })
  it('filters by due date against today, done never overdue', () => {
    const rows = [row(1, { dueDate: '2026-12-09' }), row(2, { dueDate: '2026-12-09', statusId: 'done' }), row(3, { dueDate: TODAY }), row(4, { dueDate: '2026-12-16' }), row(5, { dueDate: '2026-12-17' }), row(6)]
    const ids = (due: ListView['due']) => rows.filter((r) => matchesView(r, view({ due }), project, TODAY)).map((r) => r.number)
    expect(ids(['overdue'])).toEqual([1])
    expect(ids(['week'])).toEqual([3, 4])
    expect(ids(['none'])).toEqual([6])
    expect(ids(['overdue', 'today'])).toEqual([1, 3])
  })
  it('sorts as the server: empty values last, ties newest first, unsaved creates newest', () => {
    const rows = [row(1, { dueDate: '2026-12-20' }), row(2), row(3, { dueDate: '2026-12-01' }), row(4, { dueDate: '2026-12-20' }), row(0, { id: 'new', key: null, pending: true })]
    const order = (v: ListView) => viewOrder(arrange(project, rows, v, TODAY))
    expect(order(view({ sort: 'due', dir: 'asc', group: 'none' }))).toEqual(['i3', 'i4', 'i1', 'new', 'i2'])
    expect(order(view({ sort: 'due', dir: 'desc', group: 'none' }))).toEqual(['i4', 'i1', 'i3', 'new', 'i2'])
    expect(order(view({ group: 'none' }))).toEqual(['new', 'i4', 'i3', 'i2', 'i1'])
  })
  it('groups by any field, every group shown, an issue in each of its labels', () => {
    const rows = [row(1, { labelIds: ['bug', 'ui'], assigneeId: 'bo' }), row(2, { assigneeId: 'gone', assigneeName: 'zed' }), row(3, { priority: 'urgent' })]
    const labels = groupRows(project, rows, 'label')
    expect(labels.map((g) => [g.name, g.issues.map((i) => i.number)])).toEqual([['Bug', [1]], ['Docs', []], ['UI', [1]], ['No label', [2, 3]]])
    expect(viewOrder(labels)).toEqual(['i1', 'i2', 'i3'])
    expect(groupRows(project, rows, 'assignee').map((g) => g.name)).toEqual(['ana', 'bo', 'zed', 'Unassigned'])
    // People who left, in the server's order (TestOverviewMatchesTheList has the same names).
    const left = [row(1, { assigneeId: 'x', assigneeName: 'a_x' }), row(2, { assigneeId: 'y', assigneeName: 'A1' })]
    expect(groupRows(project, left, 'assignee').map((g) => g.name)).toEqual(['ana', 'bo', 'A1', 'a_x', 'Unassigned'])
    expect(groupRows(project, rows, 'priority').map((g) => g.value)).toEqual(['urgent', 'high', 'medium', 'low', 'none'])
    expect(groupRows(project, rows, 'status').map((g) => g.name)).toEqual(['Backlog', 'Todo', 'Done'])
  })
})

describe('the values an issue is counted under', () => {
  it('match the server: one per field, each label, empty for none', () => {
    const r = row(1, { labelIds: ['bug', 'ui'], assigneeId: 'ana', priority: 'high' })
    expect([groupValues(r, 'status'), groupValues(r, 'label'), groupValues(r, 'assignee'), groupValues(r, 'priority')]).toEqual([['todo'], ['bug', 'ui'], ['ana'], ['high']])
    expect([groupValues(row(2), 'label'), groupValues(row(2), 'assignee'), groupValues(row(2), 'none')]).toEqual([[''], [''], []])
  })
})
