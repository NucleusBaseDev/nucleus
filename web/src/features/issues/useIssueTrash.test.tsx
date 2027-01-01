import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { ApiError } from '../../data/client'
import type { IssueRow } from '../../data/issues'
import { useIssueTrash } from './useIssueTrash'

const issues = vi.hoisted(() => ({ trashIssue: vi.fn() }))
vi.mock('../../data/issuesHooks', () => ({ useIssues: () => issues }))
vi.mock('../../data/kbHooks', () => ({ useKb: () => ({ undo: { ofTrash: vi.fn() } }) }))
vi.mock('../undo', () => ({ useOfferUndo: () => vi.fn() }))

afterEach(() => {
  cleanup()
  vi.resetAllMocks()
})

function View({ admin = true, subIssues = 1 }: { admin?: boolean; subIssues?: number }) {
  const issue = { id: 'i', key: 'PRJ-1', title: 'Shed', createdBy: 'ana' } as unknown as IssueRow
  const { action, confirm } = useIssueTrash({ orgId: 'o', workspaceId: 'w', issue, subIssues, descendants: subIssues ? [{ ...issue, id: 'j' }] : [], admin, userId: 'bo', onTrashed: () => {} })
  return <><button type="button" onClick={() => void action.run()}>Trash</button>{confirm}</>
}
const open = () => fireEvent.click(screen.getByText('Trash'))
const radio = (name: string) => screen.getByRole<HTMLInputElement>('radio', { name })
const go = () => fireEvent.click(screen.getByTestId('issue-trash-confirm'))

it.each([['Move them to the trash too', 'trash'], ['Keep them as top-level issues', 'detach']])('sends the choice “%s”', async (name, sent) => {
  issues.trashIssue.mockResolvedValue({ items: [] })
  render(<View />)
  open()
  expect(screen.getByRole('radiogroup', { name: 'Sub-issues' })).toBeTruthy()
  expect(radio('Move them to the trash too').checked).toBe(true)
  fireEvent.click(radio(name))
  go()
  await waitFor(() => expect(issues.trashIssue).toHaveBeenCalledExactlyOnceWith('o', 'i', sent))
})

it('offers only to keep them when they are not yours, and says why', () => {
  render(<View admin={false} />)
  open()
  expect(screen.getAllByRole('radio')).toHaveLength(1)
  const described = screen.getByRole('radiogroup').getAttribute('aria-describedby')!
  expect(document.getElementById(described)?.textContent).toContain('only an admin')
})

it('asks when the server knows of sub-issues that the view does not, and ties the reason to the question', async () => {
  issues.trashIssue.mockRejectedValueOnce(new ApiError(400, 'validation', 'no', { reason: 'sub_issues' }))
  render(<View subIssues={0} />)
  open()
  expect(screen.queryByRole('radio')).toBeNull()
  go()
  expect((await screen.findByRole('radiogroup')).getAttribute('aria-describedby')).toBe(screen.getByRole('alert').id)
  expect(radio('Keep them as top-level issues').checked).toBe(true)
})
