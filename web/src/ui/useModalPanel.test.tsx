import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { useRef, useState } from 'react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { useModalPanel } from './useModalPanel'

beforeEach(() => {
  // Nothing is laid out here; an element that is in the page counts as drawn.
  vi.spyOn(Element.prototype, 'getClientRects').mockReturnValue([{}] as unknown as DOMRectList)
})
afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

function Frame() {
  const [open, setOpen] = useState(false)
  const panel = useRef<HTMLDivElement>(null)
  const close = useModalPanel(panel, { open, onClose: () => setOpen(false), toggle: () => screen.getByText('Toggle') })
  return (
    <div data-app-frame="">
      <main id="content" tabIndex={-1}>
        <button type="button" onClick={() => setOpen(true)}>Toggle</button>
        <button type="button" onClick={() => setOpen(true)}>History</button>
        <p onClick={() => setOpen(true)}>Text</p>
      </main>
      <div ref={panel} inert={!open} data-testid="panel">
        {open && <button type="button" data-panel-close="" onClick={close}>Hide</button>}
        <button type="button">First</button>
        <input aria-label="Field" />
        <button type="button">Last</button>
      </div>
      <div data-message-place=""><button type="button">Undo</button></div>
      <button type="button" onClick={() => setOpen(false)}>Elsewhere</button>
    </div>
  )
}

const named = (name: string) => screen.getByText(name)
const inert = (el: Element | null) => el!.hasAttribute('inert')
const isOpen = () => !inert(screen.getByTestId('panel'))
function open(from = 'Toggle') {
  render(<Frame />)
  act(() => named(from).focus())
  fireEvent.click(named(from))
  expect(isOpen()).toBe(true)
}
const tap = (el: Element) => {
  fireEvent.pointerDown(el)
  // After the click that opened it.
  fireEvent(el, Object.defineProperty(new MouseEvent('click', { bubbles: true }), 'timeStamp', { value: performance.now() + 1 }))
}

it('goes to the first item and makes what is around it inert, but for the message', () => {
  open()
  expect(document.activeElement).toBe(named('First'))
  expect(inert(document.getElementById('content'))).toBe(true)
  expect(inert(named('Elsewhere'))).toBe(true)
  expect(named('Undo').closest('[inert]')).toBeNull()
  fireEvent.click(named('Hide'))
  expect(inert(document.getElementById('content'))).toBe(false)
  expect(inert(named('Elsewhere'))).toBe(false)
})

it.each(['Toggle', 'History'])('goes back to the button that opened it: %s', (from) => {
  open(from)
  fireEvent.keyDown(document.activeElement!, { key: 'Escape' })
  expect(isOpen()).toBe(false)
  expect(document.activeElement).toBe(named(from))
})

it('goes back to its toggle where no button opened it', () => {
  render(<Frame />)
  fireEvent.click(named('Text'))
  fireEvent.click(named('Hide'))
  expect(document.activeElement).toBe(named('Toggle'))
})

it('keeps Tab inside', () => {
  open()
  act(() => named('Last').focus())
  fireEvent.keyDown(named('Last'), { key: 'Tab' })
  expect(document.activeElement).toBe(named('Hide'))
  fireEvent.keyDown(named('Hide'), { key: 'Tab', shiftKey: true })
  expect(document.activeElement).toBe(named('Last'))
})

it('leaves Esc to what is open in it', () => {
  open()
  const menu = (e: KeyboardEvent) => e.preventDefault()
  document.addEventListener('keydown', menu, { capture: true, once: true })
  fireEvent.keyDown(named('First'), { key: 'Escape' })
  expect(isOpen()).toBe(true)
  fireEvent.keyDown(named('First'), { key: 'Escape' })
  expect(isOpen()).toBe(false)
})

it('leaves a field with Esc before it closes', () => {
  open()
  const field = screen.getByLabelText('Field')
  act(() => field.focus())
  fireEvent.keyDown(field, { key: 'Escape' })
  expect(document.activeElement).not.toBe(field)
  expect(isOpen()).toBe(true)
  fireEvent.keyDown(document.body, { key: 'Escape' })
  expect(isOpen()).toBe(false)
  expect(document.activeElement).toBe(named('Toggle'))
})

it('makes what comes around it while it is open inert, too', async () => {
  open()
  const late = document.createElement('div')
  const frame = screen.getByTestId('panel').parentElement!
  frame.append(late)
  await waitFor(() => expect(inert(late)).toBe(true))
  fireEvent.click(named('Hide'))
  expect(inert(late)).toBe(false)
  late.remove()
})

it('closes with a tap outside, not with one in it or on the message', () => {
  open()
  tap(named('First'))
  tap(named('Undo'))
  expect(isOpen()).toBe(true)
  // A press in it that ends outside selects text.
  fireEvent.pointerDown(named('First'))
  fireEvent.click(document.getElementById('content')!)
  expect(isOpen()).toBe(true)
  tap(document.getElementById('content')!)
  expect(isOpen()).toBe(false)
})

it('leaves the focus to what closed it otherwise, or gives it to the content', () => {
  open()
  fireEvent.click(named('Elsewhere'))
  expect(document.activeElement).toBe(document.getElementById('content'))
})
