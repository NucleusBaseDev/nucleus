import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { useState } from 'react'
import { afterEach, expect, it, vi } from 'vitest'
import * as announcer from './announce'
import { useCappedField } from './useCappedField'

afterEach(() => {
  cleanup()
  vi.restoreAllMocks()
})

function Field() {
  const [value, setValue] = useState('a'.repeat(49))
  const capped = useCappedField('title', value, setValue)
  return (
    <>
      <input aria-label="Title" {...capped.props} />
      {capped.problem && <p data-testid="problem">{capped.problem}</p>}
    </>
  )
}

const type = (field: HTMLInputElement, value: string) => fireEvent.change(field, { target: { value, selectionStart: value.length, selectionEnd: value.length } })

it('refuses the 51st character, says so, and clears the message when characters are removed', () => {
  const announce = vi.spyOn(announcer, 'announce')
  render(<Field />)
  const field = screen.getByRole('textbox') as HTMLInputElement
  type(field, 'a'.repeat(50))
  expect(screen.queryByTestId('problem')).toBeNull()
  type(field, 'a'.repeat(51))
  expect(field.value).toBe('a'.repeat(50))
  expect(screen.getByTestId('problem').textContent).toBe('Titles can be up to 50 characters.')
  expect(announce).toHaveBeenCalledWith('Titles can be up to 50 characters.', 'assertive')
  type(field, 'a'.repeat(49))
  expect(screen.queryByTestId('problem')).toBeNull()
})

it('leaves an input method’s composition alone and caps what it commits', () => {
  render(<Field />)
  const field = screen.getByRole('textbox') as HTMLInputElement
  fireEvent.compositionStart(field)
  // Composing past the cap: untouched until the composition ends.
  type(field, `${'a'.repeat(49)}にほん`)
  expect(field.value).toBe(`${'a'.repeat(49)}にほん`)
  expect(screen.queryByTestId('problem')).toBeNull()
  fireEvent.compositionEnd(field)
  expect(field.value).toBe(`${'a'.repeat(49)}に`)
  expect(screen.getByTestId('problem')).toBeTruthy()
  // The input event some browsers send after the composition changes nothing.
  type(field, field.value)
  expect(screen.getByTestId('problem')).toBeTruthy()
})
