// @vitest-environment jsdom
import { act, cleanup, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { PanelToggle } from './PanelToggle'
import { useSidePanel } from './useSidePanel'

const device = vi.hoisted(() => ({ phone: false, tablet: false }))
vi.mock('./useIsPhone', () => ({ useIsPhone: () => device.phone }))
vi.mock('./useIsTablet', () => ({ useIsTablet: () => device.tablet }))
vi.mock('./commands/registry', () => ({ useCommands: () => {} }))
vi.mock('../data/preferences', () => ({ useSingleKeysOn: () => true }))

function Screen() {
  const side = useSidePanel('an-item')
  return (
    <>
      <PanelToggle side="right" shown={side.shown} onToggle={side.toggle} />
      <div data-side-panel=""><button type="button">Inside</button></div>
      <button type="button" onClick={side.toggle}>Outside</button>
      <output>{side.shown ? 'shown' : 'hidden'}{side.over && ' over'}</output>
    </>
  )
}

beforeEach(() => {
  device.phone = false
  device.tablet = false
  localStorage.clear()
  render(<Screen />)
})
afterEach(cleanup)

const button = (name: string) => screen.getByRole('button', { name })
const toggle = () => screen.getByTestId('side-panel-toggle')

it('moves focus out of the panel it hides, to the toggle', () => {
  act(() => button('Inside').focus())
  act(() => button('Outside').click())
  expect(screen.getByRole('status').textContent).toBe('hidden')
  expect(document.activeElement).toBe(toggle())
})

it('leaves focus that is elsewhere alone, and focus in a panel it shows', () => {
  act(() => button('Outside').focus())
  act(() => button('Outside').click())
  expect(document.activeElement).toBe(button('Outside'))
  act(() => button('Inside').focus())
  act(() => button('Outside').click())
  expect(screen.getByRole('status').textContent).toBe('shown')
  expect(document.activeElement).toBe(button('Inside'))
})

it('always shows what the panel holds on a phone, and forgets nothing for the computer', () => {
  cleanup()
  localStorage.setItem('nucleus.panel.side', 'hidden')
  device.phone = true
  render(<Screen />)
  expect(screen.getByRole('status').textContent).toBe('shown')
  expect(localStorage.getItem('nucleus.panel.side')).toBe('hidden')
})

it('opens over the content on a tablet, hidden at first, and forgets nothing for the computer', () => {
  cleanup()
  device.tablet = true
  render(<Screen />)
  expect(screen.getByRole('status').textContent).toBe('hidden over')
  act(() => toggle().click())
  expect(screen.getByRole('status').textContent).toBe('shown over')
  expect(localStorage.getItem('nucleus.panel.side')).toBeNull()
})
