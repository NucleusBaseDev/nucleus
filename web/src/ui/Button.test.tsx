import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { DropdownMenu } from 'radix-ui'
import { afterEach, expect, it, vi } from 'vitest'
import { Button, IconButton } from './Button'

afterEach(cleanup)

const send = vi.fn((e: { preventDefault: () => void }) => e.preventDefault())
afterEach(() => send.mockClear())

it('does nothing while busy, and keeps the focus', () => {
  const press = vi.fn()
  const form = (busy: boolean) => (
    <form onSubmit={send}>
      <Button type="submit" busy={busy} busyLabel="Saving…" onClick={press}>Save</Button>
    </form>
  )
  const { rerender } = render(form(false))
  screen.getByRole('button', { name: 'Save' }).focus()
  rerender(form(true))
  const button = screen.getByRole('button', { name: 'Saving…' })
  expect(document.activeElement).toBe(button)
  expect(button.getAttribute('aria-busy')).toBe('true')
  fireEvent.click(button)
  expect(press).not.toHaveBeenCalled()
  expect(send).not.toHaveBeenCalled()
  rerender(form(false))
  fireEvent.click(screen.getByRole('button', { name: 'Save' }))
  expect(press).toHaveBeenCalledOnce()
  expect(send).toHaveBeenCalledOnce()
})

it('says why it cannot be used, and only then', () => {
  const press = vi.fn()
  const { rerender } = render(<Button unavailable="Choose a project first." onClick={press}>Add</Button>)
  const button = screen.getByRole('button', { name: 'Add' })
  const reason = document.getElementById(button.getAttribute('aria-describedby') ?? '')
  expect(reason?.textContent).toBe('Choose a project first.')
  expect(button.getAttribute('aria-disabled')).toBe('true')
  fireEvent.click(button)
  expect(press).not.toHaveBeenCalled()
  rerender(<Button onClick={press}>Add</Button>)
  expect(button.hasAttribute('aria-describedby')).toBe(false)
  fireEvent.click(button)
  expect(press).toHaveBeenCalledOnce()
})

it('keeps a description of its own beside the reason', () => {
  render(<><p id="help">Help.</p><Button aria-describedby="help" unavailable="Not yet.">Add</Button><IconButton aria-label="Up" unavailable="First here." /></>)
  const described = (name: string) => screen.getByRole('button', { name }).getAttribute('aria-describedby')!.split(' ').map((id) => document.getElementById(id)?.textContent)
  expect(described('Add')).toEqual(['Help.', 'Not yet.'])
  expect(described('Up')).toEqual(['First here.'])
})

it('opens no menu while it is busy or unavailable', () => {
  const menu = (more: object) => (
    <DropdownMenu.Root>
      <DropdownMenu.Trigger asChild><Button {...more}>Sort</Button></DropdownMenu.Trigger>
      <DropdownMenu.Content><DropdownMenu.Item>Title</DropdownMenu.Item></DropdownMenu.Content>
    </DropdownMenu.Root>
  )
  const open = () => {
    const button = screen.getByRole('button', { name: 'Sort' })
    fireEvent.pointerDown(button, { button: 0, ctrlKey: false })
    fireEvent.keyDown(button, { key: 'ArrowDown' })
    fireEvent.keyDown(button, { key: 'Enter' })
  }
  const { rerender } = render(menu({ busy: true }))
  open()
  expect(screen.queryByRole('menu')).toBeNull()
  rerender(menu({ unavailable: 'Nothing to sort.' }))
  open()
  expect(screen.queryByRole('menu')).toBeNull()
  rerender(menu({}))
  fireEvent.keyDown(screen.getByRole('button', { name: 'Sort' }), { key: 'ArrowDown' })
  expect(screen.getByRole('menu')).toBeTruthy()
})

it('sends a form only when it is told to', () => {
  render(
    <form onSubmit={send}>
      <Button>Cancel</Button>
      <IconButton aria-label="Close" />
    </form>,
  )
  for (const button of screen.getAllByRole('button')) fireEvent.click(button)
  expect(send).not.toHaveBeenCalled()
})
