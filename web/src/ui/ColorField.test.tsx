import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { useState } from 'react'
import { afterEach, expect, it, vi } from 'vitest'
import { ColorField, type ColorFieldProps } from './ColorField'

afterEach(() => {
  cleanup()
  changed.mockClear()
})

const changed = vi.fn()
function Form(props: Partial<ColorFieldProps>) {
  const [value, setValue] = useState('#0e9f8c')
  return <ColorField label="Accent" {...props} value={value} onChange={(v) => { changed(v); setValue(v) }} />
}
const hex = () => screen.getByRole<HTMLInputElement>('textbox', { name: 'Accent' })
const swatch = () => screen.getByLabelText<HTMLInputElement>('Accent: choose a color')
const type = (value: string) => fireEvent.change(hex(), { target: { value } })

it('takes a typed color once it is whole, and keeps what was typed', () => {
  render(<Form />)
  expect(hex().value).toBe('#0E9F8C')
  type('#12ab')
  expect(changed).not.toHaveBeenCalled()
  type('#12abef')
  expect(changed).toHaveBeenCalledExactlyOnceWith('#12abef')
  expect(hex().value).toBe('#12abef')
  expect(swatch().value).toBe('#12abef')
  fireEvent.blur(hex())
  expect(hex().value).toBe('#12ABEF')
  expect(changed).toHaveBeenCalledOnce()
})

it('takes three digits when the field is left or on Enter: they may be half of six', () => {
  render(<Form />)
  type('#0AF')
  expect(changed).not.toHaveBeenCalled()
  fireEvent.keyDown(hex(), { key: 'Enter' })
  expect(changed).toHaveBeenLastCalledWith('#00aaff')
  type('f00')
  fireEvent.blur(hex())
  expect(changed).toHaveBeenLastCalledWith('#ff0000')
  expect(hex().value).toBe('#FF0000')
})

it.each(['teal', '#12', '#12345g', ''])('says that %j is no color, and does not send it', (typed) => {
  render(<Form />)
  type(typed)
  expect(screen.queryByRole('alert')).toBeNull()
  fireEvent.blur(hex())
  expect(hex().getAttribute('aria-invalid')).toBe('true')
  expect(hex().getAttribute('aria-describedby')).toBe(screen.getByRole('alert').id)
  expect(changed).not.toHaveBeenCalled()
  type('#ffffff')
  expect(screen.queryByRole('alert')).toBeNull()
})

it('shows a color chosen in the swatch, and holds still while busy', () => {
  const { rerender } = render(<Form />)
  fireEvent.change(swatch(), { target: { value: '#aabbcc' } })
  expect(hex().value).toBe('#AABBCC')
  rerender(<Form busy />)
  expect(fireEvent.click(swatch())).toBe(false)
  expect(hex().readOnly).toBe(true)
  expect(hex().disabled).toBe(false)
})
