// @vitest-environment jsdom
import { afterEach, expect, it, vi } from 'vitest'
import { focusWhenShown } from './focusWhenShown'

afterEach(() => {
  // Ends a wait the test left open.
  document.dispatchEvent(new Event('pointerdown'))
  document.body.innerHTML = ''
})

const find = () => document.querySelector<HTMLElement>('#row')
const draw = (id = 'row') => {
  const el = document.createElement('button')
  el.id = id
  return document.body.appendChild(el)
}

it('focuses the row when it is drawn, and again when it is drawn somewhere else', async () => {
  focusWhenShown(find)
  const first = draw()
  await vi.waitFor(() => expect(document.activeElement).toBe(first))
  first.remove()
  const second = draw()
  await vi.waitFor(() => expect(document.activeElement).toBe(second))
})

it('gives up once the user does something or the focus goes elsewhere', async () => {
  focusWhenShown(find)
  document.dispatchEvent(new KeyboardEvent('keydown', { key: 'j' }))
  draw().remove()
  const other = draw('other')
  focusWhenShown(find)
  other.focus()
  draw()
  // The observer has run by the next task.
  await new Promise((r) => setTimeout(r, 0))
  expect(document.activeElement).toBe(other)
  find()!.remove()
  draw()
  await new Promise((r) => setTimeout(r, 0))
  expect(document.activeElement).toBe(other)
})
