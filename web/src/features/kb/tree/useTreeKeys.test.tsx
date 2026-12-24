// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { updateTreeUi, useTreeUi } from '../treeUi'
import { testTree } from './testTree'
import { useRowFocus } from './useRowFocus'
import { useTreeKeys } from './useTreeKeys'
import { visibleRows } from './visibleRows'

const open = vi.fn()
const startRename = vi.fn()
const openMenu = vi.fn()
const model = testTree()

function Tree({ canEdit = true }: { canEdit?: boolean }) {
  const ui = useTreeUi('org')
  const rows = visibleRows(model, ui.expanded)
  const { tree, focusId, focusRow } = useRowFocus({ orgId: 'org', ui, rows })
  const onKeyDown = useTreeKeys({ orgId: 'org', homeId: 'home', rows, focusId, canEdit, focusRow, open: (r) => open(r.id), startRename, openMenu })
  return (
    <div ref={tree} data-testid="tree" onKeyDown={onKeyDown}>
      {rows.map((r) => <div key={r.id} data-tree-row data-id={r.id} tabIndex={r.id === focusId ? 0 : -1}>{r.name}</div>)}
    </div>
  )
}

/** Presses keys one by one; true when the last one was the tree's. */
const press = (...keys: string[]) => {
  let taken = false
  for (const key of keys) {
    taken = !fireEvent.keyDown(screen.getByTestId('tree'), { key })
    vi.advanceTimersByTime(20)
  }
  return taken
}
const here = () => document.activeElement?.textContent

beforeEach(() => {
  vi.useFakeTimers()
  vi.clearAllMocks()
  updateTreeUi('org', () => ({ expanded: new Set(), focus: null }))
})
afterEach(() => {
  cleanup()
  vi.useRealTimers()
})

it('walks the rows, and in and out of folders', () => {
  render(<Tree />)
  press('ArrowDown')
  expect(here()).toBe('Beta')
  press('End', 'ArrowDown')
  expect(here()).toBe('Bean')
  press('Home', 'ArrowUp', 'ArrowRight', 'ArrowRight')
  expect(here()).toBe('Inner')
  press('ArrowRight', 'ArrowRight')
  expect(here()).toBe('Leaf')
  press('ArrowLeft')
  expect(here()).toBe('Inner')
  press('ArrowLeft')
  expect(screen.queryByText('Leaf')).toBeNull()
  press('ArrowLeft')
  expect(here()).toBe('Alpha')
})

it('finds a row by its first letters, and takes letters that match nothing', () => {
  render(<Tree />)
  press('b')
  expect(here()).toBe('Beta')
  vi.advanceTimersByTime(800)
  press('b', 'e', 'a')
  expect(here()).toBe('Bean')
  expect(press('x')).toBe(true)
  expect(here()).toBe('Bean')
})

it('opens, renames and shows the menu of the row with focus', () => {
  const { rerender } = render(<Tree />)
  press('End', 'Enter', 'F2')
  expect(open).toHaveBeenCalledExactlyOnceWith('p2')
  expect(startRename).toHaveBeenCalledExactlyOnceWith('p2')
  fireEvent.keyDown(screen.getByTestId('tree'), { key: 'F10', shiftKey: true })
  expect(openMenu).toHaveBeenCalledExactlyOnceWith('p2')
  rerender(<Tree canEdit={false} />)
  fireEvent.keyDown(screen.getByTestId('tree'), { key: 'F10', shiftKey: true })
  expect(openMenu).toHaveBeenCalledOnce()
})
