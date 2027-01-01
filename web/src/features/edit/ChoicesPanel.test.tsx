import { QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { markedKey, type MarkedChoices } from '../../data/choiceMarks'
import type { ChoicesDoneJSON } from '../../data/client'
import { createQueryClient, sessionQuery } from '../../data/queries'
import { choicesHeldBy } from './choicesHeldBy'
import { ChoicesPanel } from './ChoicesPanel'

afterEach(cleanup)

const mark = (over: Partial<ChoicesDoneJSON> = {}): ChoicesDoneJSON => ({ by: 'ana', userId: 'me', user: 'ana', kind: 'user', client: '', agent: '', at: new Date().toISOString(), current: true, ...over })

function show(marked: MarkedChoices | undefined, over: Partial<Parameters<typeof ChoicesPanel>[0]> = {}) {
  const qc = createQueryClient()
  qc.setQueryData(sessionQuery.queryKey, { setupRequired: false, user: { id: 'me', username: 'ana', root: false, managesUsers: false, createsOrgs: false } })
  if (marked) qc.setQueryData(markedKey('page', 'org', 'p'), marked)
  const order: string[] = []
  const marks = { markDone: vi.fn(() => void order.push('mark')), waiting: vi.fn((): undefined => undefined) }
  render(
    <QueryClientProvider client={qc}>
      <ChoicesPanel orgId="org" kind="page" id="p" choices="now" marks={marks} canEdit flush={() => order.push('save')} {...over} />
    </QueryClientProvider>,
  )
  return { marks, order }
}
const panel = () => screen.queryByTestId('choices-panel')
const button = () => screen.queryByRole('button', { name: 'I’m done choosing' })

it('is there only for a choice list', () => {
  show({ mark: null, of: null }, { choices: null })
  expect(panel()).toBeNull()
})

it('saves, then marks the choices on the screen, and keeps the focus beside them', () => {
  const { marks, order } = show({ mark: null, of: 'now' })
  expect(panel()!.textContent).toContain('Tells your agent that your choices are final.')
  fireEvent.click(button()!)
  expect(order).toEqual(['save', 'mark'])
  expect(marks.markDone).toHaveBeenCalledWith('org', 'p', 'now', expect.objectContaining({ id: 'me' }))
  expect(document.activeElement).toBe(panel())
})

it('says who finished, and offers it again once a choice differs', () => {
  show({ mark: mark(), of: 'now' })
  expect(panel()!.textContent).toMatch(/^You finished choosing just now.*Your agent can see it\.$/)
  expect(button()).toBeNull()
  cleanup()
  for (const changed of [{ mark: mark(), of: 'before' }, { mark: mark({ current: false }), of: 'now' }]) {
    show(changed)
    expect(panel()!.textContent).toMatch(/You finished choosing just now.*, but a choice has changed since\.$/)
    expect(button()).not.toBeNull()
    cleanup()
  }
})

it('names an agent that marked them, also when it works for this user', () => {
  show({ mark: mark({ by: 'Claude Code', kind: 'agent' }), of: 'now' })
  expect(panel()!.textContent).toMatch(/^Claude Code finished choosing just now.*\.$/)
})

it('shows who may only read the mark without a button, and nothing while there is none', () => {
  show({ mark: mark({ by: 'bo', userId: 'u' }), of: 'before' }, { canEdit: false })
  expect(panel()!.textContent).toMatch(/^bo finished choosing/)
  expect(button()).toBeNull()
  cleanup()
  show({ mark: null, of: 'now' }, { canEdit: false })
  expect(panel()).toBeNull()
})

it('marks nothing while something keeps it, and says why', () => {
  const { marks } = show({ mark: null, of: 'now' }, { unavailable: choicesHeldBy({ stale: true, restoring: false, unsaved: false }) })
  fireEvent.click(button()!)
  expect(marks.markDone).not.toHaveBeenCalled()
  expect(screen.getByText('A newer version waits. Reload it first.')).toBeTruthy()
  expect(choicesHeldBy({ stale: false, restoring: false, unsaved: false })).toBeUndefined()
})
