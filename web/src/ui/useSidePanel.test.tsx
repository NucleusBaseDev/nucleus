// @vitest-environment jsdom
import { act, cleanup, render, screen } from '@testing-library/react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { PanelToggle } from './PanelToggle'
import { useSidePanel } from './useSidePanel'

vi.mock('./commands/registry', () => ({ useCommands: () => {} }))
vi.mock('../data/preferences', () => ({ useSingleKeysOn: () => true }))

function Screen() {
  const side = useSidePanel('.the-panel')
  return (
    <>
      <PanelToggle side="right" shown={side.shown} onToggle={side.toggle} />
      <div className="the-panel"><button type="button">Inside</button></div>
      <button type="button" onClick={side.toggle}>Outside</button>
      <output>{side.shown ? 'shown' : 'hidden'}</output>
    </>
  )
}

beforeEach(() => {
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
