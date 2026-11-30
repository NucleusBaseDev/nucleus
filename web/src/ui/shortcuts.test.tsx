import { cleanup, fireEvent, renderHook } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { holdPanelShortcuts, usePanelShortcut } from './shortcuts'

afterEach(() => {
  cleanup()
  document.body.innerHTML = ''
})

const press = (key: string, init: KeyboardEventInit = {}, target: Element = document.body) => fireEvent.keyDown(target, { key, ...init })

it('toggles on its single key, never with a modifier or while typing', () => {
  const toggle = vi.fn()
  renderHook(() => usePanelShortcut('[', toggle))
  press('[')
  press('[')
  expect(toggle).toHaveBeenCalledTimes(2)
  // Each press counts once; the former letters do nothing.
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
  renderHook(() => usePanelShortcut(']', toggle))
  document.body.appendChild(document.createElement('div')).setAttribute('role', 'menu')
  press(']')
  expect(toggle).not.toHaveBeenCalled()
})

it('rests while held, until every hold is released', () => {
  const toggle = vi.fn()
  renderHook(() => usePanelShortcut(']', toggle))
  const [first, second] = [holdPanelShortcuts(), holdPanelShortcuts()]
  press(']')
  first()
  press(']')
  expect(toggle).not.toHaveBeenCalled()
  second()
  press(']')
  expect(toggle).toHaveBeenCalledTimes(1)
})
