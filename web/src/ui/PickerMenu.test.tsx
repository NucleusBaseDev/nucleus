// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import type { StatusJSON } from '../data/client'
import { PickerMenu } from './PickerMenu'
import { StatusMenu } from './StatusMenu'

afterEach(cleanup)

const names = ['Todo', 'Phase 2', 'Phase 3', 'Review', 'Done', 'Six', 'Seven', 'Eight', 'Nine', 'Ten']
const statuses = names.map((name, i): StatusJSON => ({ id: name, projectId: 'p', name, category: 'started', rank: `a${i}`, waitsForPerson: false }))

function openMenu() {
  const [onChoose, onOpenChange] = [vi.fn(), vi.fn()]
  render(<StatusMenu statuses={statuses} current="Todo" onChoose={onChoose} open onOpenChange={onOpenChange} triggerProps={{}}>Status</StatusMenu>)
  return { onChoose, onOpenChange, press: (key: string, more: object = {}) => fireEvent.keyDown(document.activeElement!.closest('[role="menu"]') ?? screen.getByRole('menu'), { key, ...more }) }
}

it('the first nine statuses show their number, except the current one', () => {
  openMenu()
  const keys = screen.getAllByRole('menuitemradio').map((item) => item.getAttribute('aria-keyshortcuts'))
  expect(keys).toEqual([null, '2', '3', '4', '5', '6', '7', '8', '9', null])
  // The cap is not part of the name.
  expect(screen.getByRole('menuitemradio', { name: 'Review' }).textContent).toBe('Review4')
})

it('a number chooses its status and closes the menu', () => {
  const { onChoose, onOpenChange, press } = openMenu()
  press('4')
  expect(onChoose).toHaveBeenCalledExactlyOnceWith(statuses[3])
  expect(onOpenChange).toHaveBeenCalledWith(false)
})

it('the current one’s number changes nothing, nor does one that is held, has a modifier or names nothing', () => {
  const { onChoose, press } = openMenu()
  press('4', { metaKey: true })
  press('4', { ctrlKey: true })
  press('4', { repeat: true })
  press('0')
  cleanup()
  const again = openMenu()
  again.press('1')
  expect(onChoose).not.toHaveBeenCalled()
  expect(again.onChoose).not.toHaveBeenCalled()
})

it('a number in a name that is being typed finds the name', async () => {
  const { onChoose, press } = openMenu()
  for (const key of 'phase 3') press(key)
  await vi.waitFor(() => expect(document.activeElement).toBe(screen.getByRole('menuitemradio', { name: 'Phase 3' })))
  expect(onChoose).not.toHaveBeenCalled()
})

it('a number after letters that no name goes on with chooses its status', () => {
  const { onChoose, press } = openMenu()
  press('r')
  press('5')
  expect(onChoose).toHaveBeenCalledExactlyOnceWith(statuses[4])
})

it('other pickers have no numbers', () => {
  const onChoose = vi.fn()
  render(<PickerMenu label="Type" testId="type-menu" options={[{ value: 'a', name: 'Task' }, { value: 'b', name: 'Bug' }]} current="a" onChoose={onChoose} open triggerProps={{}}>Type</PickerMenu>)
  fireEvent.keyDown(screen.getByRole('menu'), { key: '2' })
  expect(onChoose).not.toHaveBeenCalled()
  expect(screen.getByRole('menuitemradio', { name: 'Bug' }).textContent).toBe('Bug')
})
