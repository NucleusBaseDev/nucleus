// @vitest-environment jsdom
import { act, renderHook } from '@testing-library/react'
import { beforeEach, expect, it, vi } from 'vitest'
import type { IssueRow, ProjectRow } from '../../../data/issues'
import { ApiError } from '../../../data/client'
import type { Offer } from '../../undo/useOfferUndo'
import { useSendBack } from './useSendBack'

const fixture = vi.hoisted(() => ({ calls: [] as string[], body: undefined as unknown, refuse: undefined as unknown, offer: undefined as unknown, qc: {}, message: '' }))
const { calls } = fixture

vi.mock('@tanstack/react-query', () => ({ useQueryClient: () => fixture.qc }))
vi.mock('../../../ui/showMessage', () => ({ showMessage: ({ text }: { text: string }) => { fixture.message = text } }))
vi.mock('../../../data/issuesHooks', () => ({ useIssues: () => ({ issue: () => undefined, setStatus: (_org: string, id: string, to: string) => calls.push(`${id} to ${to}`) }) }))
vi.mock('../../../data/queries', () => ({ useSession: () => ({ data: { user: { id: 'u', username: 'vipin' } } }) }))
vi.mock('../../../data/comments', async (original) => ({
  ...(await original<object>()),
  addComment: async (...args: unknown[]) => {
    if (fixture.refuse) throw fixture.refuse
    fixture.body = args[4]
    calls.push('comment')
    return { id: 'c1' }
  },
  trashComment: async (...args: unknown[]) => { calls.push(`trash ${String(args[4])}`) },
}))
vi.mock('../../undo', () => ({ useOfferUndo: () => (change: () => void, offer: unknown) => { change(); fixture.offer = offer } }))

const issue = { id: 'i1', key: 'FEN-1', title: 'Paint', statusId: 'check' } as IssueRow
const project = { id: 'p', statuses: [{ id: 'todo', name: 'Todo', category: 'unstarted' }, { id: 'check', name: 'To check', category: 'started', waitsForPerson: true }, { id: 'done', name: 'Done', category: 'done' }] } as ProjectRow

beforeEach(() => {
  calls.length = 0
  fixture.refuse = undefined
})

const open = () => renderHook(() => useSendBack('org', issue, project)).result

it('saves the comment first and then moves the issue; Undo takes the comment back too', async () => {
  const back = open()
  act(() => back.current.setText('It closes.\n\n  On my phone.  '))
  await act(async () => { expect(await back.current.send()).toBe(true) })
  expect(calls).toEqual(['comment', 'i1 to todo'])
  expect((fixture.body as { content: { content: { text: string }[] }[] }).content.map((p) => p.content[0].text)).toEqual(['It closes.', 'On my phone.'])
  expect(back.current.text).toBe('')
  const offer = fixture.offer as Offer
  expect(offer.text).toBe('FEN-1 sent back to Todo')
  offer.alsoUndo?.()
  expect(calls.at(-1)).toBe('trash c1')
})

it('keeps the text and leaves the issue alone when the comment is refused', async () => {
  const back = open()
  act(() => back.current.setText('It closes.'))
  fixture.refuse = new ApiError(413, 'too_large', 'too large')
  await act(async () => { expect(await back.current.send()).toBe(false) })
  expect(calls).toEqual([])
  expect(back.current).toMatchObject({ text: 'It closes.', busy: false, error: 'This comment is too long to post.' })
})

it('keeps the text for the next time, and says so, when it is refused after the issue was left', async () => {
  const { result, unmount } = renderHook(() => useSendBack('org', issue, project))
  act(() => result.current.setText('It closes.'))
  fixture.refuse = new ApiError(503, 'unavailable', 'down')
  const sent = result.current.send()
  unmount()
  expect(await sent).toBe(false)
  expect(fixture.message).toContain('FEN-1 couldn’t be sent back')
  const back = open()
  expect(back.current.text).toBe('It closes.')
  fixture.refuse = undefined
  await act(async () => { expect(await back.current.send()).toBe(true) })
  expect(open().current.text).toBe('')
})

it('sends nothing without words', async () => {
  const back = open()
  act(() => back.current.setText(' \n '))
  await act(async () => { expect(await back.current.send()).toBe(false) })
  expect(calls).toEqual([])
})
