import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { MoveIssues } from './MoveIssues'

afterEach(cleanup)

const targets = [{ value: 't', label: 'Todo' }, { value: 'd', label: 'Done' }]
const text = (issues: number, trashed: number) => {
  render(<MoveIssues noun="status" name="Review" issues={issues} trashed={trashed} targets={targets} onMove={async () => null} onClose={() => {}} returnFocus={() => {}} />)
  const words = screen.getByRole('dialog').textContent
  cleanup()
  return words
}

it('says how many issues are in the way, and how many are in the trash', () => {
  expect(text(1, 0)).toContain('1 issue uses this status.')
  expect(text(1, 1)).toContain('1 issue uses this status, and it is in the trash.')
  expect(text(12, 2)).toContain('12 issues use this status, 2 of them in the trash.')
  expect(text(2, 2)).toContain('2 issues use this status, all of them in the trash.')
})

it('moves them only once a place is chosen, and stays open with the reason when refused', async () => {
  const onMove = vi.fn<(to: string) => Promise<string | null>>().mockResolvedValueOnce('You’re offline.').mockResolvedValueOnce(null)
  const onClose = vi.fn()
  render(<MoveIssues noun="status" name="Review" issues={3} trashed={0} targets={targets} onMove={onMove} onClose={onClose} returnFocus={() => {}} />)
  const go = screen.getByRole('button', { name: 'Move and remove' })
  fireEvent.click(go)
  expect(onMove).not.toHaveBeenCalled()
  fireEvent.click(screen.getByRole('combobox', { name: 'Move them to' }))
  fireEvent.click(screen.getByRole('option', { name: 'Done' }))
  fireEvent.click(go)
  expect((await screen.findByTestId('move-issues-error')).textContent).toBe('You’re offline.')
  expect(onClose).not.toHaveBeenCalled()
  fireEvent.click(go)
  await waitFor(() => expect(onClose).toHaveBeenCalled())
  expect(onMove).toHaveBeenLastCalledWith('d')
})
