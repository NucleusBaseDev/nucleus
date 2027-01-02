import { cleanup, render } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { KeepPlace } from './KeepPlace'

// jsdom lays nothing out: each row is 40px high, in the order of the page.
const ROW = 40
let box: HTMLElement

const draw = (rows: string[]) => (
  <KeepPlace rows={rows.join()}>
    {rows.map((r) => <p key={r} tabIndex={-1} data-keeps-place="" id={r}>{r}</p>)}
  </KeepPlace>
)

function open(rows: string[], scrollTop: number) {
  box = document.createElement('div')
  box.id = 'content'
  document.body.append(box)
  vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
    const at = [...box.querySelectorAll('p')].indexOf(this as HTMLParagraphElement)
    return at < 0 ? new DOMRect(0, 0, 100, 200) : new DOMRect(0, at * ROW - box.scrollTop, 100, ROW)
  })
  const view = render(draw(rows), { container: box.appendChild(document.createElement('div')) })
  box.scrollTop = scrollTop
  return (next: string[]) => view.rerender(draw(next))
}

afterEach(() => {
  cleanup()
  box.remove()
  vi.restoreAllMocks()
})

const ROWS = ['a', 'b', 'c', 'd', 'e', 'f', 'g']

it('holds the first row in sight when others come above it', () => {
  const change = open(ROWS, 80)
  change(['x', 'y', ...ROWS])
  expect(box.scrollTop).toBe(160)
})

it('does not follow the first row in sight to the top', () => {
  const change = open(ROWS, 80)
  change(['c', 'a', 'b', 'd', 'e', 'f', 'g'])
  expect(box.scrollTop).toBe(80)
  change(['x', 'b', 'c', 'a', 'd', 'e', 'f', 'g'])
  expect(box.scrollTop).toBe(120)
})

it('follows the row with the focus', () => {
  const change = open(ROWS, 80)
  document.getElementById('d')!.focus()
  change(['d', 'a', 'b', 'c', 'e', 'f', 'g'])
  expect(box.scrollTop).toBe(-40)
})
