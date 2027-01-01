import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { useState } from 'react'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { Slider, type SliderProps } from './Slider'

beforeEach(() => void vi.stubGlobal('ResizeObserver', class { observe() {} unobserve() {} disconnect() {} }))
// jsdom has no pointer capture.
Element.prototype.setPointerCapture ??= () => {}
afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

function Form(props: Partial<SliderProps>) {
  const [value, setValue] = useState(10)
  return (
    <form data-testid="form">
      <Slider label="Radius" name="radius" max={32} valueText={`${value}px`} {...props} value={value} onChange={setValue} />
    </form>
  )
}
const thumb = () => screen.getByRole('slider', { name: 'Radius' })
const press = (key: string) => fireEvent.keyDown(thumb(), { key })
const at = () => thumb().getAttribute('aria-valuetext')

it('moves with the keys between its ends, and sends its value', () => {
  render(<Form />)
  press('ArrowRight')
  expect(at()).toBe('11px')
  press('PageUp')
  expect(at()).toBe('21px')
  press('End')
  press('ArrowRight')
  expect(at()).toBe('32px')
  expect(new FormData(screen.getByTestId<HTMLFormElement>('form')).get('radius')).toBe('32')
  press('Home')
  expect(at()).toBe('0px')
})

it('stays where it is while busy, and keeps its tab stop', () => {
  render(<Form busy />)
  press('End')
  expect(at()).toBe('10px')
  expect(thumb().tabIndex).toBe(0)
  expect(thumb().getAttribute('aria-disabled')).toBe('true')
})

it('goes back when the press turns out to scroll the page', () => {
  render(<Form />)
  fireEvent.pointerDown(thumb())
  press('End')
  expect(at()).toBe('32px')
  fireEvent.pointerCancel(thumb())
  expect(at()).toBe('10px')
})
