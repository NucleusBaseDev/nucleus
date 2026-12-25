// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { useRef } from 'react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { useCardDrag } from './useCardDrag'

const onDrop = vi.fn()
const onHold = vi.fn()

/** Two columns, with cards 40px high from the top of the page; Doing is folded. */
function Board() {
  const columns = useRef<HTMLDivElement>(null)
  const tabs = useRef<HTMLDivElement>(null)
  const { over, dragging, lifted, press, endsDrag } = useCardDrag({ enabled: true, columns, tabs, onDrop, onHold })
  return (
    <div ref={columns}>
      <section data-drop="todo" data-testid="todo">
        <ul data-cards="">
          {['a', 'b', 'c'].map((id) => (
            <li key={id} data-issue-id={id} data-testid={id} data-dragging={dragging === id ? '' : undefined} onPointerDown={(e) => press(e, id, 'todo')}>{id}</li>
          ))}
        </ul>
      </section>
      <section data-drop="doing" data-testid="doing" />
      <output>{JSON.stringify({ over, dragging, lifted })}</output>
      <button type="button" onClick={(e) => { e.currentTarget.value = String(endsDrag()) }}>click</button>
    </div>
  )
}

let under: Element | null = null
const state = () => JSON.parse(screen.getByRole('status').textContent) as unknown
const at = (y: number, pointerType = 'mouse') => ({ clientX: 100, clientY: y, pointerType, button: 0 })
const ghost = () => document.querySelector('[data-ghost]')

beforeEach(() => {
  vi.useFakeTimers()
  vi.clearAllMocks()
  under = null
  document.elementFromPoint = () => under
  vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
    const place = ['a', 'b', 'c'].indexOf(this.textContent ?? '')
    return new DOMRect(0, Math.max(0, place) * 40, 200, 40)
  })
  render(<Board />)
})
afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
  vi.useRealTimers()
})

it('drops a card at its place among the others, once it has moved far enough', () => {
  fireEvent.pointerDown(screen.getByTestId('a'), at(10))
  fireEvent.pointerMove(window, at(14))
  expect(ghost()).toBeNull()
  under = screen.getByTestId('c')
  fireEvent.pointerMove(window, at(90))
  expect(ghost()).not.toBeNull()
  fireEvent.pointerMove(window, at(91))
  // Above the middle of c: after b, the first of the other cards.
  expect(state()).toEqual({ over: { column: 'todo', index: 1 }, dragging: 'a', lifted: null })
  fireEvent.pointerUp(window, at(90))
  expect(onDrop).toHaveBeenCalledExactlyOnceWith('a', 'todo', 'todo', 1)
  expect(ghost()).toBeNull()
  expect(state()).toEqual({ over: null, dragging: null, lifted: null })
  // The click that ends the drag opens nothing; the next one does.
  const click = screen.getByRole<HTMLButtonElement>('button')
  fireEvent.click(click)
  expect(click.value).toBe('true')
  act(() => vi.runAllTimers())
  fireEvent.click(click)
  expect(click.value).toBe('false')
})

it('excludes the pressed card on the very first move before release', () => {
  under = screen.getByTestId('c')
  fireEvent.pointerDown(screen.getByTestId('a'), at(10))
  fireEvent.pointerMove(window, at(90))
  expect(state()).toMatchObject({ over: { column: 'todo', index: 1 } })
  fireEvent.pointerUp(window, at(90))
  expect(onDrop).toHaveBeenCalledExactlyOnceWith('a', 'todo', 'todo', 1)
})

it('has no place in a folded column', () => {
  fireEvent.pointerDown(screen.getByTestId('a'), at(10))
  under = screen.getByTestId('doing')
  fireEvent.pointerMove(window, at(90))
  fireEvent.pointerUp(window, at(90))
  expect(onDrop).toHaveBeenCalledExactlyOnceWith('a', 'todo', 'doing', -1)
})

it('drops nothing on Escape or outside the columns', () => {
  under = screen.getByTestId('c')
  fireEvent.pointerDown(screen.getByTestId('a'), at(10))
  fireEvent.pointerMove(window, at(90))
  fireEvent.keyDown(window, { key: 'Escape' })
  expect(ghost()).toBeNull()
  fireEvent.pointerDown(screen.getByTestId('a'), at(10))
  fireEvent.pointerMove(window, at(90))
  under = null
  fireEvent.pointerMove(window, at(95))
  fireEvent.pointerUp(window, at(95))
  expect(onDrop).not.toHaveBeenCalled()
})

it('lifts a card held by a finger: let go it opens the menu, moved it drags', () => {
  const card = screen.getByTestId('a')
  fireEvent.pointerDown(card, at(10, 'touch'))
  act(() => vi.advanceTimersByTime(300))
  expect(state()).toEqual({ over: null, dragging: null, lifted: 'a' })
  fireEvent.pointerUp(window, at(10, 'touch'))
  expect(onHold).toHaveBeenCalledExactlyOnceWith('a', 'todo')

  under = screen.getByTestId('c')
  fireEvent.pointerDown(card, at(10, 'touch'))
  act(() => vi.advanceTimersByTime(300))
  expect(fireEvent.touchMove(window)).toBe(false)
  fireEvent.pointerMove(window, at(90, 'touch'))
  fireEvent.pointerUp(window, at(90, 'touch'))
  expect(onDrop).toHaveBeenCalledOnce()
})

it('leaves a swipe that starts before the card lifts to the browser', () => {
  fireEvent.pointerDown(screen.getByTestId('a'), at(10, 'touch'))
  expect(fireEvent.touchMove(window)).toBe(true)
  fireEvent.pointerMove(window, at(60, 'touch'))
  act(() => vi.advanceTimersByTime(300))
  expect(state()).toEqual({ over: null, dragging: null, lifted: null })
  fireEvent.pointerUp(window, at(60, 'touch'))
  expect(onHold).not.toHaveBeenCalled()
  expect(onDrop).not.toHaveBeenCalled()
})
