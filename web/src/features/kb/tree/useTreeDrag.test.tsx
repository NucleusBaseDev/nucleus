// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { useMemo, useRef } from 'react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import type { useKbActions } from '../actions'
import { testTree } from './testTree'
import { useIgnoredClicks } from './useIgnoredClicks'
import { useTreeDrag } from './useTreeDrag'
import { visibleRows } from './visibleRows'

const move = vi.fn()
const onOpen = vi.fn()
const actions = { move } as unknown as ReturnType<typeof useKbActions>
const model = testTree()

/** The whole tree open, its rows 26px high from 100px down the page. */
function Tree({ enabled = true }: { enabled?: boolean }) {
  const tree = useRef<HTMLDivElement>(null)
  const rows = useMemo(() => visibleRows(model, new Set(['f1', 'f2'])), [])
  const { ignoreClicks, clicksIgnored } = useIgnoredClicks()
  const { dragging, drop, press } = useTreeDrag({ enabled, tree, rows, model, actions, ignoreClicks })
  return (
    <div ref={tree} data-testid="tree">
      {rows.map((r) => (
        <div key={r.id} data-tree-row data-id={r.id} data-testid={r.id} onPointerDown={(e) => press(e, r)} onClick={() => clicksIgnored() || onOpen(r.id)}>
          <button type="button">{r.name}</button>
        </div>
      ))}
      <output>{JSON.stringify({ dragging, into: drop?.folderId, top: drop?.top, left: drop?.left })}</output>
    </div>
  )
}

let under: Element | null = null
const row = (id: string) => screen.getByTestId(id)
const state = () => JSON.parse(screen.getByRole('status').textContent) as unknown
const at = (y: number, x = 50) => ({ clientX: x, clientY: y, pointerType: 'mouse', button: 0 })
/** Presses a row and drags it over another, or over nothing. */
const drag = (id: string, over: string | null) => {
  fireEvent.pointerDown(row(id), at(110))
  under = over ? row(over) : null
  fireEvent.pointerMove(window, at(140))
}

beforeEach(() => {
  vi.useFakeTimers()
  vi.clearAllMocks()
  document.elementFromPoint = () => under
  vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
    const i = ['f1', 'f2', 'p1', 'f3', 'p2'].indexOf((this as HTMLElement).dataset.id ?? '')
    return i < 0 ? new DOMRect(0, 100, 240, 200) : new DOMRect(0, 100 + i * 26, 240, 26)
  })
})
afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  vi.useRealTimers()
})

it.each(['Escape', 'pointercancel'])('clears the drop line and prevents a move on %s', (reason) => {
  render(<Tree />)
  drag('p2', 'f2')
  expect(state()).toMatchObject({ dragging: 'p2', into: 'f2' })
  if (reason === 'Escape') expect(fireEvent.keyDown(row('p2'), { key: 'Escape' })).toBe(false)
  else fireEvent.pointerCancel(window, at(140))
  expect(state()).toEqual({ dragging: null })
  fireEvent.pointerMove(window, at(140))
  fireEvent.pointerUp(window, at(140))
  expect(move).not.toHaveBeenCalled()
  expect(state()).toEqual({ dragging: null })
  if (reason === 'Escape') {
    fireEvent.click(row('p2'))
    expect(onOpen).not.toHaveBeenCalled()
  }
  expect(fireEvent.keyDown(row('p2'), { key: 'Escape' })).toBe(true)
})

it('moves a row into the folder it is dropped on, and opens nothing', () => {
  render(<Tree />)
  drag('p2', 'f2')
  // The line is under Inner, one step further in than it.
  expect(state()).toEqual({ dragging: 'p2', into: 'f2', top: 52, left: 46 })
  fireEvent.pointerUp(window, at(140))
  fireEvent.click(row('p2'))
  expect(move).toHaveBeenCalledExactlyOnceWith('page', 'p2', 'Bean', 'f2')
  expect(onOpen).not.toHaveBeenCalled()
  expect(state()).toEqual({ dragging: null })
  act(() => vi.runAllTimers())
  fireEvent.click(row('p2'))
  expect(onOpen).toHaveBeenCalledOnce()
})

it.each<[string, string, string | null, string]>([
  ['next to a page: into its folder', 'p2', 'p1', 'f2'],
  ['below the last row: into Home', 'p1', null, 'home'],
])('drops %s', (_, id, over, into) => {
  render(<Tree />)
  drag(id, over)
  fireEvent.pointerUp(window, at(140))
  expect(move.mock.calls.map((c) => c[3])).toEqual([into])
})

it.each<[string, string, string | null]>([
  ['a folder on itself', 'f1', 'f1'],
  ['a folder inside itself', 'f1', 'p1'],
  ['a row in the folder it is in', 'p1', 'f2'],
])('moves nothing for %s', (_, id, over) => {
  render(<Tree />)
  drag(id, over)
  fireEvent.pointerUp(window, at(140))
  expect(move).not.toHaveBeenCalled()
})

it('is no drag before the pointer has moved, from a button, outside the tree or when off', () => {
  const { unmount } = render(<Tree />)
  under = row('f2')
  fireEvent.pointerDown(row('p2'), at(110))
  fireEvent.pointerMove(window, at(113))
  expect(state()).toEqual({ dragging: null })
  fireEvent.pointerUp(window, at(113))
  fireEvent.pointerDown(screen.getByRole('button', { name: 'Bean' }), at(110))
  fireEvent.pointerMove(window, at(140))
  expect(state()).toEqual({ dragging: null })
  fireEvent.pointerDown(row('p2'), at(110))
  fireEvent.pointerMove(window, at(140, 400))
  expect(state()).toEqual({ dragging: 'p2' })
  fireEvent.pointerUp(window, at(140, 400))
  unmount()
  render(<Tree enabled={false} />)
  drag('p2', 'f2')
  fireEvent.pointerUp(window, at(140))
  expect(move).not.toHaveBeenCalled()
})
