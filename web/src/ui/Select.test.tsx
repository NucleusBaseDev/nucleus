import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { useState } from 'react'
import { afterEach, expect, it, vi } from 'vitest'
import { subscribeAnnouncer } from './announce'
import { Select, type SelectProps } from './Select'

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

const COLORS = [
  { value: 'amber', label: 'Amber' },
  { value: 'blue', label: 'Blue' },
  { value: 'black', label: 'Black', disabled: true },
  { value: 'brown', label: 'Brown' },
  { value: 'eclair', label: 'Éclair' },
]

const changed = vi.fn()
function Form(props: Partial<SelectProps>) {
  const [value, setValue] = useState(props.value ?? 'blue')
  return (
    <form data-testid="form">
      <label htmlFor="color">Color</label>
      <Select id="color" name="color" options={COLORS} {...props} value={value} onChange={(v) => { changed(v); setValue(v) }} />
    </form>
  )
}
const field = () => screen.getByRole('combobox', { name: 'Color', hidden: true })
const at = () => document.activeElement?.textContent
const key = (k: string) => fireEvent.keyDown(document.activeElement!, { key: k })
const sent = () => new FormData(screen.getByTestId<HTMLFormElement>('form')).get('color')

it('opens on the chosen option, moves with the keys past what is disabled, and chooses with Enter', () => {
  render(<Form />)
  act(() => field().focus())
  expect(field().textContent).toBe('Blue')
  key('ArrowDown')
  expect(screen.getByRole('listbox', { name: 'Color' })).toBeTruthy()
  expect(field().getAttribute('aria-expanded')).toBe('true')
  expect(field().getAttribute('aria-controls')).toBe(screen.getByRole('listbox').id)
  expect(at()).toBe('Blue')
  key('ArrowDown')
  expect(at()).toBe('Brown')
  key('End')
  key('ArrowDown')
  expect(at()).toBe('Éclair')
  key('Home')
  expect(at()).toBe('Amber')
  key('Enter')
  expect(screen.queryByRole('listbox')).toBeNull()
  expect(changed).toHaveBeenCalledExactlyOnceWith('amber')
  expect(sent()).toBe('amber')
})

it('goes to what is typed: a word, or the next one with the same letter', () => {
  vi.useFakeTimers()
  render(<Form value="amber" />)
  act(() => field().focus())
  // A letter opens it there.
  key('b')
  expect(at()).toBe('Blue')
  key('r')
  expect(at()).toBe('Brown')
  vi.advanceTimersByTime(1000)
  key('b')
  expect(at()).toBe('Blue')
  key('b')
  expect(at()).toBe('Brown')
  vi.advanceTimersByTime(1000)
  key('e')
  expect(at()).toBe('Éclair')
  key('Escape')
  expect(screen.queryByRole('listbox')).toBeNull()
  expect(field().textContent).toBe('Amber')
})

it('shows the placeholder and stops a form that needs a choice', () => {
  render(<Form value="" required placeholder="Pick a color" />)
  expect(field().textContent).toBe('Pick a color')
  expect(field().getAttribute('aria-required')).toBe('true')
  expect(screen.getByTestId<HTMLFormElement>('form').checkValidity()).toBe(false)
  fireEvent.click(field())
  fireEvent.click(screen.getByRole('option', { name: 'Brown' }))
  expect(screen.getByTestId<HTMLFormElement>('form').checkValidity()).toBe(true)
})

it('does not open while busy', () => {
  render(<Form busy />)
  act(() => field().focus())
  fireEvent.click(field())
  key('ArrowDown')
  expect(screen.queryByRole('listbox')).toBeNull()
  expect(document.activeElement).toBe(field())
})

it("is the phone's own select on the phone", () => {
  vi.stubGlobal('matchMedia', () => ({ matches: true, addEventListener: () => {}, removeEventListener: () => {} }))
  render(<Form />)
  const select = screen.getByLabelText<HTMLSelectElement>('Color')
  expect(select.tagName).toBe('SELECT')
  fireEvent.change(select, { target: { value: 'brown' } })
  expect(select.value).toBe('brown')
  expect(sent()).toBe('brown')
})

it('takes a value that no option has as no choice', () => {
  render(<Form value={'gone' as never} required />)
  expect(field().textContent).toBe('Choose one')
  expect(screen.getByTestId<HTMLFormElement>('form').checkValidity()).toBe(false)
})

it('keeps its place while the options change under an open list', () => {
  const list = (options: SelectProps['options']) => <Select aria-label="Color" value="" onChange={changed} options={options} />
  const { rerender } = render(list([]))
  fireEvent.click(field())
  rerender(list(COLORS))
  expect(at()).toBe('Amber')
  key('End')
  expect(at()).toBe('Éclair')
  rerender(list(COLORS.slice(0, 2)))
  expect(at()).toBe('Amber')
  changed.mockClear()
  key('Enter')
  expect(changed).toHaveBeenCalledExactlyOnceWith('amber')
})

const PEOPLE = ['Ana', 'Bo', 'Céline', 'Dev', 'Eva', 'Finn', 'Gus', 'Hana', 'Ivo', 'Élodie'].map((label) => ({ value: label.toLowerCase(), label, disabled: label === 'Dev' }))

it('searches a long list by typing, and says what it found', () => {
  const said = vi.fn()
  const stop = subscribeAnnouncer(said)
  render(<Form options={PEOPLE} value="bo" />)
  act(() => field().focus())
  expect(field().getAttribute('aria-haspopup')).toBe('dialog')
  // A letter opens it and is the start of the search.
  key('e')
  const search = document.activeElement as HTMLInputElement
  expect(search.getAttribute('role')).toBe('combobox')
  const found = () => screen.queryAllByRole('option').map((o) => o.textContent)
  const type = (value: string) => fireEvent.change(search, { target: { value } })
  expect(search.value).toBe('e')
  type('el')
  expect(found()).toEqual(['Céline', 'Élodie'])
  expect(said).toHaveBeenLastCalledWith('2 matches', 'polite')
  type('elx')
  expect(found()).toEqual([])
  expect(screen.getByText('Nothing matches.')).toBeTruthy()
  expect(said).toHaveBeenLastCalledWith('Nothing matches.', 'polite')
  key('Enter')
  expect(sent()).toBe('bo')
  type('el')
  key('ArrowDown')
  key('Enter')
  expect(screen.queryByRole('dialog')).toBeNull()
  expect(sent()).toBe('élodie')
  stop()
})

it('passes what is disabled in a long list, and keeps the value on Escape', () => {
  render(<Form options={PEOPLE} value="céline" />)
  fireEvent.click(field())
  const on = () => document.getElementById(document.activeElement!.getAttribute('aria-activedescendant')!)?.textContent
  expect(on()).toBe('Céline')
  fireEvent.click(screen.getByRole('option', { name: 'Dev' }))
  key('ArrowDown')
  expect(on()).toBe('Eva')
  key('PageDown')
  expect(on()).toBe('Élodie')
  key('Escape')
  expect(screen.queryByRole('dialog')).toBeNull()
  expect(sent()).toBe('céline')
  fireEvent.click(field())
  key('ArrowDown')
  key('Tab')
  expect(sent()).toBe('eva')
})

/** A window that can change between the phone's width and the computer's. */
function windowWidth() {
  const listeners = new Set<() => void>()
  const query = { matches: false, addEventListener: (_: string, l: () => void) => listeners.add(l), removeEventListener: (_: string, l: () => void) => listeners.delete(l) }
  vi.stubGlobal('matchMedia', () => query)
  return (phone: boolean) => act(() => {
    query.matches = phone
    listeners.forEach((l) => l())
  })
}

it('closes on Tab when nothing matches, and keeps the value', async () => {
  render(<Form options={Array.from({ length: 12 }, (_, i) => ({ value: `v${i}`, label: `Option ${i}` }))} value="v3" />)
  act(() => field().focus())
  key('ArrowDown')
  fireEvent.change(document.activeElement!, { target: { value: 'nothing like it' } })
  key('Tab')
  expect(screen.queryByRole('dialog')).toBeNull()
  expect(field().textContent).toBe('Option 3')
  await waitFor(() => expect(document.activeElement).toBe(field()))
})

it('stays closed when the window was a phone for a while', () => {
  const phone = windowWidth()
  render(<Form />)
  fireEvent.click(field())
  expect(screen.getByRole('listbox')).toBeTruthy()
  phone(true)
  expect(screen.getByLabelText('Color').tagName).toBe('SELECT')
  phone(false)
  expect(screen.queryByRole('listbox')).toBeNull()
})
