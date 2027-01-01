// @vitest-environment jsdom
import { act, cleanup, renderHook } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import type { IssueRow, ProjectRow } from '../../../data/issues'
import { useAttributeEdits } from './useAttributeEdits'

const fixture = vi.hoisted(() => {
  const listeners = new Set<(e: unknown) => void>()
  return {
    emit: (e: unknown) => listeners.forEach((l) => l(e)),
    announce: vi.fn(),
    offerUndo: vi.fn((change: () => void, _offer: { text: string }) => change()),
    issues: {
      onEvent: (l: (e: unknown) => void) => {
        listeners.add(l)
        return () => listeners.delete(l)
      },
      setPriority: vi.fn(), setAssignee: vi.fn(), changeLabels: vi.fn(), setParent: vi.fn(),
    },
  }
})
vi.mock('../../../data/issuesHooks', () => ({ useIssues: () => fixture.issues }))
vi.mock('../../../ui/announce', () => ({ announce: fixture.announce }))
vi.mock('../../undo', () => ({ useOfferUndo: () => fixture.offerUndo }))

afterEach(() => {
  cleanup()
  vi.clearAllMocks()
})

const issue = { id: 'i1', priority: 'high', assigneeId: 'ana', labelIds: ['l1'], parentId: 'i2' } as IssueRow
const project = { members: [{ userId: 'ana', username: 'ana' }], labels: [{ id: 'l1', name: 'Design' }, { id: 'l2', name: 'Release' }] } as unknown as ProjectRow
const edits = () => renderHook(() => useAttributeEdits('org', issue, project, [])).result

it('saves nothing when the current value is chosen again', () => {
  const { choose } = edits().current
  choose.priority('high')
  choose.assignee('ana')
  choose.parent('i2')
  expect(fixture.issues.setPriority).not.toHaveBeenCalled()
  expect(fixture.issues.setAssignee).not.toHaveBeenCalled()
  expect(fixture.issues.setParent).not.toHaveBeenCalled()
  expect(fixture.announce).not.toHaveBeenCalled()
})

it('offers Undo after another parent, or none', () => {
  const rows = [{ id: 'i3', key: 'PRJ-3' }] as IssueRow[]
  const { choose } = renderHook(() => useAttributeEdits('org', { ...issue, key: 'PRJ-1' }, project, rows)).result.current
  act(() => choose.parent('i3'))
  expect(fixture.issues.setParent).toHaveBeenLastCalledWith('org', 'i1', 'i3')
  expect(fixture.offerUndo.mock.lastCall?.[1].text).toBe('PRJ-1 moved under PRJ-3')
  act(() => choose.parent(''))
  expect(fixture.offerUndo.mock.lastCall?.[1].text).toBe('PRJ-1 moved to the top level')
})

it('adds a label, removes one the issue has, and says which', () => {
  const { choose } = edits().current
  act(() => choose.label('l2'))
  expect(fixture.issues.changeLabels).toHaveBeenLastCalledWith('org', 'i1', ['l2'], [])
  expect(fixture.announce).toHaveBeenLastCalledWith('Added Release')
  act(() => choose.label('l1'))
  expect(fixture.issues.changeLabels).toHaveBeenLastCalledWith('org', 'i1', [], ['l1'])
  expect(fixture.announce).toHaveBeenLastCalledWith('Removed Design')
})

it('shows the refusal of an attribute of this issue until the next choice', () => {
  const result = edits()
  const refused = { kind: 'rejected', create: false, id: 'i1', message: 'Try again.' }
  act(() => fixture.emit({ ...refused, id: 'i2', field: 'dueDate' }))
  // These show beside the title and under the custom attribute.
  act(() => fixture.emit({ ...refused, field: 'title' }))
  act(() => fixture.emit({ ...refused, field: 'custom' }))
  expect(result.current.error).toBeNull()
  act(() => fixture.emit({ ...refused, field: 'dueDate' }))
  expect(result.current.error).toEqual({ field: 'dueDate', message: 'Couldn’t change the due date. Try again.' })
  act(() => result.current.choose.priority('low'))
  expect(result.current.error).toBeNull()
})
