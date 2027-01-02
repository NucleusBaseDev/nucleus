import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { Fragment } from 'react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import type { IssueRow, ProjectRow } from '../../data/issues'
import { customFields } from './issue/issueFields'

const issues = vi.hoisted(() => ({ setAttribute: vi.fn(), onEvent: vi.fn() }))
vi.mock('../../data/issuesHooks', () => ({ useIssues: () => issues }))

beforeEach(() => {
  issues.onEvent.mockReturnValue(() => {})
  vi.useFakeTimers({ now: new Date(2026, 11, 16, 12), toFake: ['Date'] })
})
afterEach(() => {
  cleanup()
  vi.resetAllMocks()
  vi.useRealTimers()
})

const attributes = [
  { id: 'a1', name: 'Team', type: 'select', options: ['Core', 'Web'] },
  { id: 'a2', name: 'Start', type: 'date', options: [] },
  { id: 'a3', name: 'Lead', type: 'user', options: [] },
]
const members = Array.from({ length: 12 }, (_, i) => ({ userId: `u${i}`, username: `person ${i}` }))
const project = { id: 'p', attributes, members } as unknown as ProjectRow
const view = (custom: object) => <>{customFields({ orgId: 'o', issue: { id: 'i', custom } as unknown as IssueRow, project, canEdit: true }).map((f) => <Fragment key={f.id}>{f.node}</Fragment>)}</>
const control = (name: string) => screen.getByRole('combobox', { name, hidden: true })
function pick(name: string, option: string) {
  fireEvent.click(control(name))
  fireEvent.click(screen.getByRole('option', { name: option }))
}

it('sends an option, a person and a date as before, and null for none', () => {
  render(view({ Team: 'Core', Start: '2026-12-31', Lead: 'u1' }))
  pick('Team', 'Web')
  expect(issues.setAttribute).toHaveBeenLastCalledWith('o', 'i', 'a1', 'Web')
  pick('Team', 'None')
  expect(issues.setAttribute).toHaveBeenLastCalledWith('o', 'i', 'a1', null)
  // Many people are searched.
  fireEvent.click(control('Lead'))
  fireEvent.change(document.activeElement!, { target: { value: '11' } })
  fireEvent.keyDown(document.activeElement!, { key: 'Enter' })
  expect(issues.setAttribute).toHaveBeenLastCalledWith('o', 'i', 'a3', 'u11')
  fireEvent.click(control('Start'))
  fireEvent.click(screen.getByRole('button', { name: 'Today' }))
  expect(issues.setAttribute).toHaveBeenLastCalledWith('o', 'i', 'a2', '2026-12-16')
  fireEvent.click(control('Start'))
  fireEvent.click(screen.getByRole('button', { name: 'Clear' }))
  expect(issues.setAttribute).toHaveBeenLastCalledWith('o', 'i', 'a2', null)
})

it('goes back to the old value when the server refuses one, and says why', () => {
  const { rerender } = render(view({ Team: 'Core' }))
  pick('Team', 'Web')
  rerender(view({ Team: 'Web' }))
  expect(control('Team').textContent).toBe('Web')
  act(() => issues.onEvent.mock.calls[0][0]({ kind: 'rejected', id: 'i', field: 'custom', attribute: 'a1', message: 'Choose one of its options.' }))
  rerender(view({ Team: 'Core' }))
  expect(control('Team').textContent).toBe('Core')
  expect(control('Team').getAttribute('aria-invalid')).toBe('true')
  expect(control('Team').getAttribute('aria-describedby')).toBe(screen.getByRole('alert').id)
  expect(control('Start').getAttribute('aria-invalid')).toBeNull()
})

it('saves what is typed in a field that goes away with its column, once', () => {
  const noted = { ...project, attributes: [{ id: 'a4', name: 'Place', type: 'text', options: [] }] } as unknown as ProjectRow
  const at = (custom: object) => <>{customFields({ orgId: 'o', issue: { id: 'i', custom } as unknown as IssueRow, project: noted, canEdit: true }).map((f) => <Fragment key={f.id}>{f.node}</Fragment>)}</>
  const { rerender, unmount } = render(at({ Place: 'Shed' }))
  const field = () => screen.getByRole('textbox', { name: 'Place' })
  fireEvent.change(field(), { target: { value: 'Gar' } })
  // Someone else changed it meanwhile: theirs shows, and what was typed over the old one isn't sent.
  rerender(at({ Place: 'Roof' }))
  expect((field() as HTMLInputElement).value).toBe('Roof')
  expect(issues.setAttribute).not.toHaveBeenCalled()
  fireEvent.change(field(), { target: { value: 'Garden' } })
  unmount()
  expect(issues.setAttribute.mock.calls).toEqual([['o', 'i', 'a4', 'Garden']])
})

it('leaves an unchanged field that goes away alone', () => {
  const noted = { ...project, attributes: [{ id: 'a4', name: 'Place', type: 'text', options: [] }] } as unknown as ProjectRow
  const { unmount } = render(<>{customFields({ orgId: 'o', issue: { id: 'i', custom: { Place: 'Shed' } } as unknown as IssueRow, project: noted, canEdit: true }).map((f) => <Fragment key={f.id}>{f.node}</Fragment>)}</>)
  unmount()
  expect(issues.setAttribute).not.toHaveBeenCalled()
})

it('still shows someone who left the project', () => {
  render(view({ Lead: 'gone' }))
  expect(control('Lead').textContent).toBe('Former member')
})
