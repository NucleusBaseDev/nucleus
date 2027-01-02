import { describe, expect, it } from 'vitest'
import type { TodayChange } from '../../data/today'
import { changeWords } from './changeWords'
import { summaryWords } from './summaryWords'

const AT = '2026-12-31T09:40:00.000Z'

type Last = Partial<TodayChange['last']>
const change = (last: Last, over: Partial<TodayChange> = {}): TodayChange => ({
  itemKind: 'page', itemId: 'i', itemName: 'Build order', workspace: { id: 'w', name: 'W' }, issue: null, changes: 1,
  last: { at: AT, actorId: 'u', actorLabel: 'reader (Claude Code)', actorKind: 'agent', client: 'Claude Code', command: 'kb.UpdatePageContent', action: 'update', changedFields: ['content'], ...last },
  ...over,
})
const issue = (statusId: string, updatedAt: string) =>
  ({ issue: { statusId, updatedAt }, statuses: [{ id: 'r', name: 'Review' }, { id: 'd', name: 'Done' }] }) as unknown as TodayChange['issue'] // The fields the words read.

describe('what changed since the user last looked', () => {
  it.each<[string, Last]>([
    ['Claude Code changed the text', {}],
    ['Claude Code changed a section', { command: 'kb.UpdatePageSection' }],
    ['Claude Code created it', { command: 'kb.CreatePage', action: 'create' }],
    ['reader commented', { command: 'issues.AddComment', actorKind: 'user', client: '', actorLabel: 'reader' }],
    ['reader changed the due date', { command: 'issues.SetDueDate', changedFields: ['dueDate'], actorKind: 'user', client: '', actorLabel: 'reader' }],
    ['Claude Code changed the Team', { command: 'issues.SetAttribute', changedFields: ['custom:Team'] }],
    ['Claude Code ticked a criterion', { command: 'issues.CheckCriteria', changedFields: ['description'] }], // Before they were counted.
    ['Claude Code ticked 2 criteria', { command: 'issues.CheckCriteria', changedFields: ['criteria'], changes: [{ field: 'criteria', from: { text: '0' }, to: { text: '2' } }] }],
    ['Claude Code unticked 1 criterion and changed the description', { command: 'issues.UpdateDescriptionSection', changedFields: ['description', 'criteria'], changes: [{ field: 'criteria', from: { text: '1' }, to: { text: '0' } }] }],
    ['Claude Code changed it', { command: 'new.Command', changedFields: [] }],
    // An agent that gives no client name is named by its user.
    ['reader released it', { command: 'issues.ReleaseIssue', client: '', actorLabel: 'reader' }],
  ])('%s', (words, last) => expect(changeWords(change(last))).toBe(words))

  it('names the status only when it is still the one the change gave', () => {
    const moved = { command: 'issues.SetStatus', changedFields: ['status'] }
    expect(changeWords(change(moved, { issue: issue('r', AT) }))).toBe('Claude Code moved it to Review')
    expect(changeWords(change(moved, { issue: issue('d', AT), changes: 6 }))).toBe('6 changes, last: Claude Code moved it to Done')
    expect(changeWords(change(moved, { issue: issue('d', '2026-12-31T09:45:00.000Z') }))).toBe('Claude Code changed the status')
  })
})

it('sums up the day', () => {
  expect([[0, 0], [2, 0], [2, 1], [1, 1], [3, 3]].map(([due, late]) => summaryWords(due, late)))
    .toEqual(['Nothing due', '2 due', '2 due, 1 of them overdue', '1 overdue', '3 overdue'])
})
