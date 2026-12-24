// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { useRef } from 'react'
import { afterEach, expect, it } from 'vitest'
import { useColumnTabs } from './useColumnTabs'

const NAMES = ['Todo', 'Doing', 'Done']

function Board() {
  const columns = useRef<HTMLDivElement>(null)
  const { active, onScroll, onTabKey } = useColumnTabs({ columns, count: NAMES.length, phone: true })
  return (
    <>
      <div role="tablist">
        {NAMES.map((n, i) => <button key={n} type="button" role="tab" aria-selected={i === active} onKeyDown={(e) => onTabKey(e, i)}>{n}</button>)}
      </div>
      <div ref={columns} data-testid="columns" onScroll={onScroll}>
        {NAMES.map((n) => <section key={n} />)}
      </div>
    </>
  )
}

afterEach(cleanup)

const shown = () => screen.getByRole('tab', { selected: true }).textContent

it('moves between the tabs with the arrows, Home and End, around the ends', () => {
  render(<Board />)
  screen.getByTestId('columns').scrollTo = () => {}
  screen.getByRole('tab', { name: 'Todo' }).focus()
  for (const [key, name] of [['ArrowLeft', 'Done'], ['ArrowRight', 'Todo'], ['End', 'Done'], ['Home', 'Todo'], ['ArrowRight', 'Doing']]) {
    expect(fireEvent.keyDown(document.activeElement!, { key })).toBe(false)
    expect(shown()).toBe(name)
    expect(document.activeElement?.textContent).toBe(name)
  }
  expect(fireEvent.keyDown(document.activeElement!, { key: 'a' })).toBe(true)
})

it('follows a swipe to the nearest column, folded ones included', () => {
  render(<Board />)
  const box = screen.getByTestId('columns')
  // Todo is folded: its strip is narrower than the others.
  for (const [i, left] of [16, 70, 370].entries()) Object.defineProperty(box.children[i], 'offsetLeft', { value: left })
  box.scrollLeft = 50
  fireEvent.scroll(box)
  expect(shown()).toBe('Doing')
  box.scrollLeft = 300
  fireEvent.scroll(box)
  expect(shown()).toBe('Done')
})
