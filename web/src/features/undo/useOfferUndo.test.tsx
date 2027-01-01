// @vitest-environment jsdom
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { ApiError } from '../../data/client'
import { issuesKeys, type IssueRow } from '../../data/issues'
import { kbFor } from '../../data/kb'
import { MemoryOutbox } from '../../data/outbox'
import { subscribeAnnouncer } from '../../ui/announce'
import { MessageHost } from '../../ui/MessageHost'
import { dismissMessage, showMessage } from '../../ui/showMessage'
import { useOfferUndo, useUndoRefusals } from './index'

const said = vi.fn()
let answers: { resolve: (v: unknown) => void; reject: (e: unknown) => void }[] = []
let quiet = () => {}
let qc: QueryClient

function Row() {
  const offer = useOfferUndo()
  useUndoRefusals('org')
  const { issues } = kbFor(qc)
  return (
    <>
      <button type="button" data-row="" onClick={() => offer(() => issues.setStatus('org', 'i', 'done'), { text: 'BLD-1 moved to Done', find: () => document.querySelector('[data-row]') })}>
        Done
      </button>
      <button type="button" onClick={() => offer(() => issues.setStatus('org', 'i', 'review'), { text: 'BLD-1 moved to Review', find: () => null })}>Review</button>
    </>
  )
}

const status = () => qc.getQueryData<IssueRow>(issuesKeys.issueRow('org', 'i'))!.statusId
const text = () => screen.queryByTestId('message')?.textContent
const undo = () => fireEvent.click(screen.getByRole('button', { name: 'Undo' }))

beforeEach(async () => {
  said.mockClear()
  answers = []
  quiet = subscribeAnnouncer(said)
  vi.stubGlobal('fetch', () => Promise.reject(new TypeError('offline')))
  qc = new QueryClient()
  const kb = kbFor(qc, { transport: () => new Promise((resolve, reject) => answers.push({ resolve, reject })), outbox: new MemoryOutbox(), retryDelays: [5], tabId: 'tab', locks: null })
  await kb.start('u')
  qc.setQueryData(issuesKeys.issueRow('org', 'i'), { id: 'i', key: 'BLD-1', projectId: 'p', statusId: 'todo', revision: 1 } as IssueRow)
  render(<QueryClientProvider client={qc}><Row /><input aria-label="Filter" /><MessageHost /></QueryClientProvider>)
})
afterEach(() => {
  act(dismissMessage)
  quiet()
  cleanup()
  vi.unstubAllGlobals()
})

const change = () => fireEvent.click(screen.getByRole('button', { name: 'Done' }))
const answer = (n: number, give: (a: (typeof answers)[number]) => void) => act(async () => {
  await vi.waitFor(() => expect(answers.length).toBeGreaterThan(n))
  give(answers[n])
})

it('says what happened, takes it back, says so, and gives the row the focus', async () => {
  change()
  expect(text()).toBe('BLD-1 moved to DoneUndo')
  expect(said).toHaveBeenLastCalledWith('BLD-1 moved to Done', 'polite')
  screen.getByRole('textbox', { name: 'Filter' }).focus()
  undo()
  await waitFor(() => expect(said).toHaveBeenLastCalledWith('Move undone', 'polite'))
  expect(text()).toBeUndefined()
  expect(status()).toBe('todo')
  expect(document.activeElement).toBe(screen.getByRole('button', { name: 'Done' }))
})

it('says why it took nothing back when the item changed', async () => {
  change()
  await answer(0, (a) => a.resolve({ id: 'i', key: 'BLD-1', projectId: 'p', statusId: 'done', revision: 2 }))
  act(() => void qc.setQueryData(issuesKeys.issueRow('org', 'i'), { ...qc.getQueryData<IssueRow>(issuesKeys.issueRow('org', 'i'))!, statusId: 'review', revision: 3 }))
  undo()
  await waitFor(() => expect(text()).toBe('BLD-1 was changed in the meantime. Nothing was undone.'))
  expect(screen.queryByRole('button', { name: 'Undo' })).toBeNull()
  expect(status()).toBe('review')
})

it.each([
  ['goes on typing', () => { screen.getByRole('textbox', { name: 'Filter' }).focus(); fireEvent.keyDown(screen.getByRole('textbox', { name: 'Filter' }), { key: 'a' }) }],
  ['changes the item again', () => fireEvent.click(screen.getByRole('button', { name: 'Review' }))],
])('leaves the focus and the newer message alone when the user %s while it waits', async (_, goOn) => {
  change()
  await answer(0, (a) => a.resolve({ id: 'i', key: 'BLD-1', projectId: 'p', statusId: 'done', revision: 2 }))
  let fail!: (e: unknown) => void
  vi.stubGlobal('fetch', () => new Promise((_resolve, reject) => { fail = reject }))
  undo()
  goOn()
  const [focus, shown] = [document.activeElement, text()]
  await act(async () => fail(new TypeError('offline')))
  await waitFor(() => expect(status()).toBe(shown ? 'review' : 'todo'))
  await act(async () => {})
  expect(document.activeElement).toBe(focus)
  expect(text()).toBe(shown)
})

it('goes when the server refuses the change, but leaves a newer message', async () => {
  change()
  await answer(0, (a) => a.reject(new ApiError(403, 'forbidden', 'no')))
  await waitFor(() => expect(text()).toBeUndefined())
  expect(status()).toBe('todo')
  change()
  act(() => void showMessage({ text: 'Copied for your agent' }))
  await answer(1, (a) => a.reject(new ApiError(403, 'forbidden', 'no')))
  expect(text()).toBe('Copied for your agent')
})

it('says at once when the server refuses the undo', async () => {
  change()
  await answer(0, (a) => a.resolve({ id: 'i', key: 'BLD-1', projectId: 'p', statusId: 'done', revision: 2 }))
  undo()
  await answer(1, (a) => a.reject(new ApiError(403, 'forbidden', 'no')))
  await waitFor(() => expect(text()).toBe('Couldn’t undo the change to BLD-1. You don’t have access to change this.'))
  expect(said).toHaveBeenLastCalledWith('Couldn’t undo the change to BLD-1. You don’t have access to change this.', 'assertive')
  expect(status()).toBe('done')
})

it('takes back what went with the change too, and tells who made it when the server refuses it', async () => {
  const [alsoUndo, onRefused] = [vi.fn(), vi.fn()]
  function SendBack() {
    const offer = useOfferUndo()
    return <button type="button" onClick={() => offer(() => kbFor(qc).issues.setStatus('org', 'i', 'review'), { text: 'BLD-1 sent back', find: () => null, alsoUndo, onRefused })}>Send back</button>
  }
  render(<QueryClientProvider client={qc}><SendBack /></QueryClientProvider>)
  const sendBack = () => fireEvent.click(screen.getByRole('button', { name: 'Send back' }))
  sendBack()
  expect(alsoUndo).not.toHaveBeenCalled()
  undo()
  // Whoever goes on meanwhile still gets all of it taken back.
  fireEvent.keyDown(document.body, { key: 'j' })
  await waitFor(() => expect(alsoUndo).toHaveBeenCalledTimes(1))
  await answer(0, (a) => a.resolve({ id: 'i', key: 'BLD-1', projectId: 'p', statusId: 'review', revision: 2 }))
  await answer(1, (a) => a.resolve({ id: 'i', key: 'BLD-1', projectId: 'p', statusId: 'todo', revision: 3 }))
  sendBack()
  await answer(2, (a) => a.reject(new ApiError(403, 'forbidden', 'no')))
  await waitFor(() => expect(onRefused).toHaveBeenCalledTimes(1))
  expect(text()).toBeUndefined()
  expect(alsoUndo).toHaveBeenCalledTimes(1)
})
