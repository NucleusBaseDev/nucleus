import { describe, expect, it } from 'vitest'
import type { TodayChange, TodayItem, TodayPage } from './api.gen'
import type { IssueRow, ProjectRow } from './issues'
import { groupToday, type TodayGroups, type TodayIssue, type TodayViewer } from './todayGroups'

const TODAY = '2026-12-31'
const workspace = { id: 'w', name: 'W' }
const statuses = [
  { id: 'todo', name: 'Todo', category: 'unstarted', waitsForPerson: false },
  { id: 'check', name: 'To check', category: 'started', waitsForPerson: true },
  { id: 'done', name: 'Done', category: 'done', waitsForPerson: false },
]
const project = { id: 'p', workspaceId: 'w', name: 'Build', keyPrefix: 'BLD', statuses } as unknown as ProjectRow // The fields the groups read.
const claim = (claimedAt: string) => ({ holder: 'MACHINE-A', claimedAt }) as IssueRow['claim']
const row = (id: string, over: Partial<IssueRow> = {}) => ({ id, projectId: 'p', key: `BLD-${id}`, title: id, statusId: 'todo', assigneeId: '', claim: null, ...over }) as IssueRow

const mine = { assigneeId: 'me', dueDate: TODAY }
const item = (issue: IssueRow, since?: string) => ({ workspace, project, statuses, issue, since }) as unknown as TodayItem & TodayIssue
const changed = (issue: IssueRow) => ({ itemKind: 'issue', itemId: issue.id, issue: item(issue), changes: 1 }) as unknown as TodayChange

function read(over: Partial<TodayPage> = {}): TodayPage {
  return { today: TODAY, items: [], needsYou: { count: 0, items: [] }, agentsAtWork: { count: 0, items: [] }, changed: { since: TODAY, count: 0, partial: false, items: [] }, ...over } as unknown as TodayPage
}
const viewer = (local: IssueRow[] = [], canEdit = true): TodayViewer =>
  ({ userId: 'me', canEdit: () => canEdit, issue: (id) => local.find((i) => i.id === id), project: () => undefined })

const shown = (g: TodayGroups) => ({
  due: g.due.map((i) => i.issue.id),
  needsYou: [g.needsYou.count, g.needsYou.items.map((i) => i.issue.id)],
  agentsAtWork: [g.agentsAtWork.count, g.agentsAtWork.items.map((i) => i.issue.id)],
  changed: [g.changed.count, g.changed.items.map((c) => c.change.itemId)],
})
const none = { due: [], needsYou: [0, []], agentsAtWork: [0, []], changed: [0, []] }

describe('the groups of Today', () => {
  it('shows the server’s groups, overdue first', () => {
    const page = read({
      items: [item(row('b', mine)), item(row('a', { ...mine, dueDate: '2026-12-30' }))],
      needsYou: { count: 30, items: [item(row('c', { statusId: 'check' }), '2026-12-31T09:40:00Z')], nextCursor: 'next' },
      agentsAtWork: { count: 1, items: [item(row('d', { claim: claim('2026-12-31T09:00:00Z') }))] },
      changed: { since: TODAY, count: 2, partial: true, items: [changed(row('e')), { itemKind: 'page', itemId: 'page', issue: null } as unknown as TodayChange] },
    })
    const groups = groupToday(page, [], viewer())
    expect(shown(groups)).toEqual({ due: ['a', 'b'], needsYou: [30, ['c']], agentsAtWork: [1, ['d']], changed: [2, ['e', 'page']] })
    expect(groups.needsYou).toMatchObject({ more: true, items: [{ since: '2026-12-31T09:40:00Z' }] })
    expect(groups.changed.partial).toBe(true)
  })

  it.each<[string, IssueRow, IssueRow, object]>([
    ['done leaves Due', row('a', mine), row('a', { ...mine, statusId: 'done' }), {}],
    ['Due comes before what it waits for', row('a', mine), row('a', { ...mine, statusId: 'check' }), { due: ['a'] }],
    ['a later date goes on to Needs you', row('a', mine), row('a', { ...mine, statusId: 'check', dueDate: '2027-01-05' }), { needsYou: [1, ['a']] }],
    ['a claim is next', row('a', mine), row('a', { dueDate: TODAY, assigneeId: 'other', claim: claim(TODAY) }), { agentsAtWork: [1, ['a']] }],
  ])('moves an issue changed here at once: %s', (_, served, now, expected) => {
    expect(shown(groupToday(read({ items: [item(served)] }), [], viewer([now])))).toEqual({ ...none, ...expected })
  })

  it('keeps the count of a group whose issue leaves it, and drops its "since"', () => {
    const page = read({ needsYou: { count: 30, items: [item(row('c', { statusId: 'check' }), 'then')], nextCursor: 'next' } })
    expect(shown(groupToday(page, [], viewer([row('c', { statusId: 'done' })]))).needsYou).toEqual([29, []])
    const again = read({ changed: { since: TODAY, count: 3, partial: false, items: [changed(row('e'))] } })
    const groups = groupToday(again, [], viewer([row('e', { statusId: 'check' })]))
    expect(shown(groups)).toMatchObject({ needsYou: [1, ['e']], changed: [2, []] })
    expect(groups.needsYou.items[0].since).toBeUndefined()
  })

  it('shows an unassigned issue that waits only to who can edit it, and one of somebody else to nobody', () => {
    const local = (assigneeId: string) => [{ item: item(row('n', { statusId: 'check', assigneeId })) }]
    expect(shown(groupToday(read(), local(''), viewer())).needsYou).toEqual([1, ['n']])
    expect(shown(groupToday(read(), local(''), viewer([], false)))).toEqual(none)
    expect(shown(groupToday(read(), local('other'), viewer()))).toEqual(none)
    // While the role isn't known, what the server said stands.
    const page = read({ needsYou: { count: 1, items: [item(row('c', { statusId: 'check' }))] } })
    expect(shown(groupToday(page, [], { ...viewer(), canEdit: () => undefined })).needsYou).toEqual([1, ['c']])
  })

  it('adds what was created or changed here, once, also before the first read', () => {
    const own = { item: item(row('n', { ...mine, pending: true })) }
    expect(shown(groupToday(undefined, [own], viewer())).due).toEqual(['n'])
    expect(shown(groupToday(read({ items: [item(row('n', mine))] }), [own], viewer())).due).toEqual(['n'])
  })

  it('shows an issue once that moved to another group between two pages of the read', () => {
    const page = read({
      needsYou: { count: 2, items: [item(row('c', { statusId: 'check' })), item(row('d', { statusId: 'check' }))] },
      agentsAtWork: { count: 2, items: [item(row('c', { statusId: 'check', claim: claim(TODAY) })), item(row('f', { claim: claim(TODAY) }))] },
      changed: { since: TODAY, count: 2, partial: false, items: [changed(row('d')), changed(row('e'))] },
    })
    expect(shown(groupToday(page, [], viewer()))).toEqual({ ...none, needsYou: [2, ['c', 'd']], agentsAtWork: [1, ['f']], changed: [1, ['e']] })
  })

  it('takes an issue on a page that isn’t loaded off the count when it leaves the group', () => {
    const page = read({ needsYou: { count: 30, items: [], nextCursor: 'next' } })
    const before = row('z', { statusId: 'check' })
    expect(shown(groupToday(page, [{ item: item(row('z', { statusId: 'done' })), before }], viewer())).needsYou).toEqual([29, []])
    expect(shown(groupToday(page, [{ item: item(before), before }], viewer())).needsYou).toEqual([30, []])
  })
})
