// @vitest-environment jsdom
import { cleanup, renderHook } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import type { IssueRow, ProjectRow } from '../../../data/issues'
import type { ListGroup } from '../../../data/issueView'
import { useCardMoves } from './useCardMoves'

const fixture = vi.hoisted(() => ({
  offerUndo: vi.fn((change: () => void, _offer: { text: string }) => change()),
  rows: [] as unknown[],
  issues: { issue: (_org: string, id: string) => (fixture.rows as { id: string }[]).find((r) => r.id === id), reorder: vi.fn(), setPriority: vi.fn() },
}))
vi.mock('../../../data/issuesHooks', () => ({ useIssues: () => fixture.issues }))
vi.mock('../../../data/kbContext', async (original) => ({ ...(await original<object>()), useKbContext: () => ({ orgId: 'org' }) }))
vi.mock('../../undo', () => ({ useOfferUndo: () => fixture.offerUndo }))

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

const issue = (id: string, priority: string) => ({ id, key: `PRJ-${id}`, title: id, priority }) as IssueRow
const high: ListGroup = { value: 'high', name: 'High', issues: [issue('1', 'high'), issue('2', 'high'), issue('3', 'high')] }
const low: ListGroup = { value: 'low', name: 'Low', issues: [issue('4', 'low')] }
fixture.rows = [...high.issues, ...low.issues]
const onMoved = vi.fn()
const moves = (manual: boolean) =>
  renderHook(() => useCardMoves({ project: {} as ProjectRow, groups: [high, low], field: 'priority', manual, cardsOf: (g) => g.issues, onMoved })).result.current

it('moves a card up and down within its column, but not past the ends', () => {
  const { orderOf } = moves(true)
  expect(orderOf(high.issues[0], high, 0, 3).up).toBeUndefined()
  expect(orderOf(high.issues[2], high, 2, 3).down).toBeUndefined()
  orderOf(high.issues[1], high, 1, 3).up!()
  expect(fixture.issues.reorder).toHaveBeenLastCalledWith('org', '2', { before: '1' }, false)
  expect(fixture.offerUndo.mock.lastCall?.[1].text).toBe('PRJ-2 moved up in High, now position 1')
  expect(onMoved).toHaveBeenLastCalledWith('2')
  expect(moves(false).orderOf(high.issues[1], high, 1, 3)).toEqual({ manual: false, up: undefined, down: undefined })
})

it('writes the place in another column only when sorted by hand', () => {
  moves(false).move('4', 'low', 'high', 1)
  expect(fixture.issues.setPriority).toHaveBeenLastCalledWith('org', '4', 'high')
  expect(fixture.issues.reorder).not.toHaveBeenCalled()
  moves(true).move('4', 'low', 'high', 1)
  expect(fixture.issues.reorder).toHaveBeenLastCalledWith('org', '4', { after: '1', before: '2' }, true)
  // One message for the column and the place.
  expect(fixture.offerUndo.mock.lastCall?.[1].text).toBe('PRJ-4 moved to High')
  expect(onMoved).not.toHaveBeenCalled()
})

it('moves no card to someone who left, but still orders theirs', () => {
  const left: ListGroup = { value: 'dana', name: 'dana (deactivated)', left: true, issues: [issue('5', 'low'), issue('6', 'low')] }
  fixture.rows.push(...left.issues)
  const setAssignee = vi.fn()
  Object.assign(fixture.issues, { setAssignee })
  const { move } = renderHook(() => useCardMoves({ project: {} as ProjectRow, groups: [high, left], field: 'assignee', manual: true, cardsOf: (g) => g.issues, onMoved })).result.current
  move('1', 'high', 'dana', 0)
  expect(setAssignee).not.toHaveBeenCalled()
  expect(fixture.offerUndo).not.toHaveBeenCalled()
  move('6', 'dana', 'dana', 0)
  expect(fixture.issues.reorder).toHaveBeenLastCalledWith('org', '6', { before: '5' }, false)
})

it('does nothing when the card lands where it was', () => {
  const { move } = moves(true)
  move('2', 'high', 'high', 1)
  move('2', 'high', 'high')
  expect(fixture.issues.reorder).not.toHaveBeenCalled()
  expect(onMoved).not.toHaveBeenCalled()
})
