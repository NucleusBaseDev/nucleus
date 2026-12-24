import { describe, expect, it, vi } from 'vitest'
import type { IssueRow, IssuesData, ProjectRow } from '../../data/issues'
import type { ListGroup } from '../../data/issueView'
import { moveIssue, placeIssue } from './move'

vi.mock('../../ui/announce', () => ({ announce: vi.fn() }))

const issue = { id: 'i1', key: 'BLD-1', title: 'A', statusId: 's1', typeId: 't', priority: 'none', assigneeId: '', labelIds: ['bug', 'ui'] } as unknown as IssueRow
const project = { statuses: [] } as unknown as ProjectRow
const group = (value: string, name = value): ListGroup => ({ value, name, issues: [] })

describe('moving a card between columns', () => {
  const setup = () => ({ changeLabels: vi.fn(), setAssignee: vi.fn(), setPriority: vi.fn(), setType: vi.fn() }) as unknown as IssuesData & Record<string, ReturnType<typeof vi.fn>>
  it('replaces the source label with the target and keeps the others', () => {
    const d = setup()
    expect(moveIssue(d, 'o', issue, project, 'label', 'bug', group('docs'))).toBe(true)
    expect(d.changeLabels).toHaveBeenCalledWith('o', 'i1', ['docs'], ['bug'])
  })
  it('No label removes the source label; from No label adds the target', () => {
    const d = setup()
    moveIssue(d, 'o', issue, project, 'label', 'ui', group(''))
    expect(d.changeLabels).toHaveBeenCalledWith('o', 'i1', [], ['ui'])
    moveIssue(d, 'o', { ...issue, labelIds: [] }, project, 'label', '', group('docs'))
    expect(d.changeLabels).toHaveBeenLastCalledWith('o', 'i1', ['docs'], [])
  })
  it('writes the assignee (Unassigned is empty) and refuses a move to the same column', () => {
    const d = setup()
    moveIssue(d, 'o', { ...issue, assigneeId: 'ana' }, project, 'assignee', 'ana', group(''))
    expect(d.setAssignee).toHaveBeenCalledWith('o', 'i1', '')
    expect(moveIssue(d, 'o', issue, project, 'priority', 'none', group('none'))).toBe(false)
  })
})

describe('placing a card among the ones shown', () => {
  const shown = (id: string, more: Partial<IssueRow> = {}) => ({ id, key: id, ...more }) as unknown as IssueRow
  const saving = shown('new', { key: null, pending: true })
  it.each([
    ['between two', [shown('a'), shown('b'), shown('c')], 1, { after: 'a', before: 'b' }],
    ['first', [shown('a'), shown('b')], 0, { before: 'a' }],
    ['last', [shown('a'), shown('b')], 2, { after: 'b' }],
    ['past its own card', [shown('a'), shown('i1'), shown('b')], 2, { after: 'b' }],
    ['next to a card not saved yet', [saving, shown('a')], 1, { before: 'a' }],
  ])('%s', (_name, cards, index, place) => {
    const reorder = vi.fn()
    expect(placeIssue({ reorder } as unknown as IssuesData, 'o', issue, cards, index)).toBe(true)
    expect(reorder).toHaveBeenCalledWith('o', 'i1', place, false)
  })
  it('writes nothing without a card to go by', () => {
    const reorder = vi.fn()
    expect(placeIssue({ reorder } as unknown as IssuesData, 'o', issue, [saving], 1)).toBe(false)
    expect(reorder).not.toHaveBeenCalled()
  })
})
