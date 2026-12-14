import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it } from 'vitest'
import { ContextLogo } from './ContextLogo'

afterEach(cleanup)

it('names the context through absent images, failed loads and navigation', () => {
  const view = render(<ContextLogo name="Engineering" />)
  expect(screen.getByRole('img', { name: 'Engineering' }).textContent).toBe('E')
  view.rerender(<ContextLogo name="Atlas" logo="one" />)
  const logo = screen.getByRole('img', { name: 'Atlas' })
  expect(logo.querySelector('img')?.getAttribute('src')).toBe('/api/v1/theme-assets/one')
  fireEvent.error(logo.querySelector('img')!)
  expect(logo.textContent).toBe('A')
  view.rerender(<ContextLogo name="North" logo="two" />)
  expect(screen.getByRole('img', { name: 'North' }).querySelector('img')?.getAttribute('src')).toBe('/api/v1/theme-assets/two')
})
