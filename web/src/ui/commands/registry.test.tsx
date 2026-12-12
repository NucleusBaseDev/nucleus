import { act, cleanup, fireEvent, renderHook } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { holdPanelShortcuts } from '../shortcuts'
import { boundCommands, setSingleKeyShortcuts, useBoundCommands, useCommands, useDynamicCommands } from './registry'

afterEach(() => {
  setSingleKeyShortcuts(true)
  cleanup()
  document.body.innerHTML = ''
})

const press = (key: string, init: KeyboardEventInit = {}, target: Element = document.body) => fireEvent.keyDown(target, { key, ...init })

it('toggles on its single key, never with a modifier or while typing', () => {
  const toggle = vi.fn()
  renderHook(() => useCommands({ 'nav.toggle': toggle }))
  press('[')
  press('[')
  expect(toggle).toHaveBeenCalledTimes(2)
  // Each press counts once; other letters do nothing.
  press('l')
  press('r')
  for (const modifier of ['shiftKey', 'altKey', 'ctrlKey', 'metaKey']) press('[', { [modifier]: true })
  press('[', { repeat: true })
  const field = document.body.appendChild(document.createElement('input'))
  press('[', {}, field)
  expect(toggle).toHaveBeenCalledTimes(2)
})

it('rests while a menu is open', () => {
  const toggle = vi.fn()
  renderHook(() => useCommands({ 'side.toggle': toggle }))
  document.body.appendChild(document.createElement('div')).setAttribute('role', 'menu')
  press(']')
  expect(toggle).not.toHaveBeenCalled()
})

it('rests the panel keys while held, until every hold is released', () => {
  const toggle = vi.fn()
  const letter = vi.fn()
  renderHook(() => useCommands({ 'side.toggle': toggle, 'edit.enter': letter }))
  const [first, second] = [holdPanelShortcuts(), holdPanelShortcuts()]
  press(']')
  first()
  press(']')
  expect(toggle).not.toHaveBeenCalled()
  // Other single keys still work in edit mode.
  press('e')
  expect(letter).toHaveBeenCalledTimes(1)
  second()
  press(']')
  expect(toggle).toHaveBeenCalledTimes(1)
})

it('matches letters case-insensitively, and a handler answering false leaves the key to the page', () => {
  const add = vi.fn(() => false)
  renderHook(() => useCommands({ 'list.add': add }))
  const e = new KeyboardEvent('keydown', { key: 'C', bubbles: true, cancelable: true })
  document.body.dispatchEvent(e)
  expect(add).toHaveBeenCalledTimes(1)
  expect(e.defaultPrevented).toBe(false)
})

it('gives a shared key to the newest binding, then to the older one when that one passes', () => {
  const older = vi.fn()
  const newer = vi.fn(() => false)
  renderHook(() => useCommands({ 'issue.priority': older }))
  renderHook(() => useCommands({ 'list.priority': newer }))
  press('p')
  expect(newer).toHaveBeenCalledTimes(1)
  expect(older).toHaveBeenCalledTimes(1)
})

it('lists bound commands while mounted, uses the latest handler, and skips unbound ones', () => {
  const first = vi.fn()
  const second = vi.fn()
  const { rerender, unmount } = renderHook(({ fn, can }: { fn: () => void; can: boolean }) => useCommands({ 'edit.enter': fn, 'page.new': can && fn }), {
    initialProps: { fn: first, can: false },
  })
  expect(boundCommands().map((c) => c.id)).toEqual(['edit.enter'])
  rerender({ fn: second, can: true })
  expect(boundCommands().map((c) => c.id).sort()).toEqual(['edit.enter', 'page.new'])
  boundCommands()
    .find((c) => c.id === 'edit.enter')!
    .run()
  expect(first).not.toHaveBeenCalled()
  expect(second).toHaveBeenCalledTimes(1)
  unmount()
  expect(boundCommands()).toEqual([])
})

it('adds run-time commands and re-reads them when their titles change', () => {
  const go = vi.fn()
  const seen = renderHook(() => useBoundCommands())
  const { rerender } = renderHook(({ name }: { name: string }) => useDynamicCommands([{ id: 'ws:1', title: `Switch to ${name}`, group: 'Navigation', run: go }]), {
    initialProps: { name: 'Docs' },
  })
  expect(seen.result.current.map((c) => c.title)).toEqual(['Switch to Docs'])
  act(() => rerender({ name: 'Design' }))
  expect(seen.result.current.map((c) => c.title)).toEqual(['Switch to Design'])
  seen.result.current[0].run()
  expect(go).toHaveBeenCalledTimes(1)
})

it('opens the shortcut list with ?, typed with Shift, but not while typing', () => {
  const show = vi.fn()
  renderHook(() => useCommands({ 'shortcuts.show': show }))
  press('?', { shiftKey: true })
  expect(show).toHaveBeenCalledTimes(1)
  const field = document.body.appendChild(document.createElement('textarea'))
  press('?', { shiftKey: true }, field)
  expect(show).toHaveBeenCalledTimes(1)
})

it('turns character keys off with the switch, keeping arrows and the palette', () => {
  const next = vi.fn()
  const show = vi.fn()
  const nav = vi.fn()
  renderHook(() => useCommands({ 'list.next': next, 'shortcuts.show': show, 'nav.toggle': nav }))
  setSingleKeyShortcuts(false)
  const j = new KeyboardEvent('keydown', { key: 'j', bubbles: true, cancelable: true })
  document.body.dispatchEvent(j)
  press('?', { shiftKey: true })
  press('[')
  expect(next).not.toHaveBeenCalled()
  expect(show).not.toHaveBeenCalled()
  expect(nav).not.toHaveBeenCalled()
  expect(j.defaultPrevented).toBe(false)
  // Arrows are not character keys; the palette still runs every command.
  press('ArrowDown')
  expect(next).toHaveBeenCalledTimes(1)
  boundCommands()
    .find((c) => c.id === 'nav.toggle')!
    .run()
  expect(nav).toHaveBeenCalledTimes(1)
  setSingleKeyShortcuts(true)
  press('j')
  expect(next).toHaveBeenCalledTimes(2)
})
