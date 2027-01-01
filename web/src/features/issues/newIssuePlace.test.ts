import { expect, it, vi } from 'vitest'
import type { IssuesData } from '../../data/issues'
import type { GroupField, ListGroup } from '../../data/issueView'
import { createIssueIn, newIssuePlace } from './newIssuePlace'

const group = (value: string, name: string, more: Partial<ListGroup> = {}): ListGroup => ({ value, name, issues: [], ...more })

const CASES: [GroupField, ListGroup, string][] = [
  ['status', group('s1', 'Review'), 'in Review'],
  ['type', group('t1', 'Bug'), 'of type Bug'],
  ['assignee', group('u1', 'Ada'), 'for Ada'],
  ['assignee', group('', 'Unassigned'), 'without an assignee'],
  ['priority', group('high', 'High'), 'with High priority'],
  ['priority', group('none', 'No priority'), 'without a priority'],
  ['label', group('l1', 'Docs'), 'with label Docs'],
  ['label', group('', 'No label'), 'without a label'],
]

it('names the place of a new issue in each grouping', () => {
  for (const [field, g, words] of CASES) expect(newIssuePlace(field, g)?.words).toBe(words)
  expect(newIssuePlace('none', group('', 'All issues'))).toBeUndefined()
  expect(newIssuePlace('assignee', group('u2', 'Dana', { left: true }))).toBeUndefined()
})

it('creates the issue with the value of its column', () => {
  const issues = { createIssue: vi.fn(() => 'new'), setAssignee: vi.fn(), changeLabels: vi.fn() }
  const create = ([field, g]: [GroupField, ListGroup, string]) => {
    vi.clearAllMocks()
    expect(createIssueIn(issues as unknown as IssuesData, 'org', 'p', 'Title', newIssuePlace(field, g))).toBe('new')
    return [(issues.createIssue.mock.lastCall as unknown[]).at(-1), [...issues.setAssignee.mock.calls], [...issues.changeLabels.mock.calls]]
  }
  expect(CASES.map(create)).toEqual([
    [{ statusId: 's1' }, [], []],
    [{ typeId: 't1' }, [], []],
    [undefined, [['org', 'new', 'u1']], []],
    [undefined, [], []],
    [{ priority: 'high' }, [], []],
    [{ priority: 'none' }, [], []],
    [undefined, [], [['org', 'new', ['l1'], []]]],
    [undefined, [], []],
  ])
})
