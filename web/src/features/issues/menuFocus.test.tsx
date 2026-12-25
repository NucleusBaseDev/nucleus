// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { useState } from 'react'
import { afterEach, expect, it } from 'vitest'
import type { ProjectRow } from '../../data/issues'
import { DEFAULT_VIEW, type ListGroup } from '../../data/issueView'
import { CardMenu } from './CardMenu'
import { FilterBar } from './FilterBar'

// Radix returns focus a moment after a menu has closed. These menus must not
// take it back from a menu opened in that moment, which would close (FEN-224).

afterEach(cleanup)

const column: ListGroup = { value: 'todo', name: 'Todo', issues: [] }
const project = { id: 'p', keyPrefix: 'BRD', statuses: [], types: [], labels: [], members: [] } as unknown as ProjectRow
/** Past the timer that returns focus: timers of the same length run in order. */
const settle = () => act(() => new Promise((done) => setTimeout(done, 0)))
/** Synchronous, so no timer runs between one press and the next. */
const press = (el: Element, key: string) => act(() => void fireEvent.keyDown(el, { key }))

function Card() {
  const [open, setOpen] = useState(false)
  return (
    <div data-issue-id="i1">
      <a href="#card" className="board-card-main" onKeyDown={(e) => e.key === 'F10' && setOpen(true)}>Cedar</a>
      <CardMenu issueId="i1" issueKey="BRD-1" column={column} groups={[column]} field="status" order={{ manual: true }} open={open} onOpen={setOpen} onMove={() => {}} />
    </div>
  )
}

const cardLink = () => screen.getByText('Cedar')
const openCardMenu = () => {
  act(() => cardLink().focus())
  press(cardLink(), 'F10')
}

it('returns focus to the card when its menu closes', async () => {
  render(<Card />)
  openCardMenu()
  press(screen.getByTestId('card-menu'), 'Escape')
  await settle()
  expect(document.activeElement).toBe(cardLink())
})

it('keeps a card menu open that is opened again right after it closed', async () => {
  render(<Card />)
  openCardMenu()
  press(screen.getByTestId('card-menu'), 'Escape')
  expect(screen.queryByTestId('card-menu')).toBeNull()
  openCardMenu()
  await settle()
  expect(screen.queryByTestId('card-menu')).not.toBeNull()
})

it('keeps a card menu open that is opened right after the sort menu closed', async () => {
  render(
    <>
      <FilterBar view={DEFAULT_VIEW} project={project} mode="board" allFolded={false} onView={() => {}} onMode={() => {}} />
      <Card />
    </>,
  )
  press(screen.getByTestId('sort-button'), 'Enter')
  press(screen.getByTestId('sort-menu'), 'Escape')
  expect(screen.queryByTestId('sort-menu')).toBeNull()
  openCardMenu()
  await settle()
  expect(screen.queryByTestId('card-menu')).not.toBeNull()
})

it('returns focus to the card when the sort menu and then its own menu just closed', async () => {
  render(
    <>
      <FilterBar view={DEFAULT_VIEW} project={project} mode="board" allFolded={false} onView={() => {}} onMode={() => {}} />
      <Card />
    </>,
  )
  press(screen.getByTestId('sort-button'), 'Enter')
  press(screen.getByTestId('sort-menu'), 'Escape')
  openCardMenu()
  press(screen.getByTestId('card-menu'), 'Escape')
  await settle()
  expect(document.activeElement).toBe(cardLink())
})

it('returns focus to the filter button when its menu closes from a submenu', async () => {
  render(<FilterBar view={DEFAULT_VIEW} project={project} mode="board" allFolded={false} onView={() => {}} onMode={() => {}} />)
  press(screen.getByTestId('filter-button'), 'Enter')
  const item = screen.getByRole('menuitem', { name: /Priority/ })
  act(() => item.focus())
  press(item, 'ArrowRight')
  await settle()
  const submenu = screen.getByTestId('filter-priority-menu')
  expect(submenu.contains(document.activeElement)).toBe(true)
  press(submenu, 'Escape')
  await settle()
  expect(screen.queryByTestId('filter-menu')).toBeNull()
  expect(document.activeElement).toBe(screen.getByTestId('filter-button'))
})

it('returns focus to the sort button when its menu closes', async () => {
  render(<FilterBar view={DEFAULT_VIEW} project={project} mode="board" allFolded={false} onView={() => {}} onMode={() => {}} />)
  press(screen.getByTestId('sort-button'), 'Enter')
  press(screen.getByTestId('sort-menu'), 'Escape')
  await settle()
  expect(document.activeElement).toBe(screen.getByTestId('sort-button'))
})
