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
  renderHook(() => usePanelShortcut('l', toggle))
  press('l')
  press('L')
  expect(toggle).toHaveBeenCalledTimes(2)
  for (const modifier of ['shiftKey', 'altKey', 'ctrlKey', 'metaKey']) press('l', { [modifier]: true })
  const field = document.body.appendChild(document.createElement('input'))
  press('l', {}, field)
  expect(toggle).toHaveBeenCalledTimes(2)
})

it('rests while a menu is open', () => {
  const toggle = vi.fn()
  renderHook(() => usePanelShortcut('r', toggle))
  document.body.appendChild(document.createElement('div')).setAttribute('role', 'menu')
  press('r')
  expect(toggle).not.toHaveBeenCalled()
})

it('rests while held, until every hold is released', () => {
  const toggle = vi.fn()
  renderHook(() => usePanelShortcut('r', toggle))
  const [first, second] = [holdPanelShortcuts(), holdPanelShortcuts()]
  press('r')
  first()
  press('r')
  expect(toggle).not.toHaveBeenCalled()
  second()
  press('r')
  expect(toggle).toHaveBeenCalledTimes(1)
})
