// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react'
import { DropdownMenu } from 'radix-ui'
import { afterEach, expect, it, vi } from 'vitest'
import { SteadyMenuContent } from './SteadyMenu'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

it('holds its button’s place while the menu is open, except across a window resize (FEN-198)', async () => {
  let top = 100
  vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(() => new DOMRect(0, top, 20, 20))
  render(
    <DropdownMenu.Root>
      <DropdownMenu.Trigger>More</DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <SteadyMenuContent>
          <DropdownMenu.Item>Rename</DropdownMenu.Item>
        </SteadyMenuContent>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>,
  )
  const button = screen.getByText('More')
  await act(async () => void fireEvent.keyDown(button, { key: 'Enter' }))
  top = 134 // a row was added above
  expect(button.getBoundingClientRect().top).toBe(100)
  await act(async () => void fireEvent(window, new Event('resize')))
  expect(button.getBoundingClientRect().top).toBe(134)
  top = 168
  expect(button.getBoundingClientRect().top).toBe(134)
  await act(async () => void fireEvent.keyDown(screen.getByRole('menu'), { key: 'Escape' }))
  expect(button.getBoundingClientRect().top).toBe(168)
})
