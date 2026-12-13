// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { TemplatePicker } from './TemplatePicker'

afterEach(cleanup)

const templates = [
  { id: 't1', name: 'Weekly', folderId: 'home', path: [] },
  { id: 't2', name: 'Spec', folderId: 'f', path: ['Specs', 'API'] },
]

it('offers a blank page first, then the templates with their folder, focused on Blank page', () => {
  const onPick = vi.fn()
  render(<TemplatePicker folder="Specs" templates={templates} onPick={onPick} onClose={() => {}} />)
  expect(screen.getByRole('dialog', { name: 'New page in Specs' })).toBeTruthy()
  const items = screen.getAllByRole('listitem').map((li) => li.textContent)
  expect(items).toEqual(['Blank page', 'WeeklyHome', 'SpecSpecs / API'])
  expect(document.activeElement?.textContent).toBe('Blank page')
  fireEvent.click(screen.getByRole('button', { name: /^Spec/ }))
  expect(onPick).toHaveBeenCalledWith(templates[1])
})

it('picks a blank page, and closes on Cancel without picking', () => {
  const onPick = vi.fn()
  const onClose = vi.fn()
  render(<TemplatePicker folder="Home" templates={templates} onPick={onPick} onClose={onClose} />)
  fireEvent.click(screen.getByRole('button', { name: 'Blank page' }))
  expect(onPick).toHaveBeenCalledWith(null)
  fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
  expect(onClose).toHaveBeenCalledOnce()
  expect(onPick).toHaveBeenCalledOnce()
})

it('says so when the workspace has no templates', () => {
  render(<TemplatePicker folder="Home" templates={[]} onPick={() => {}} onClose={() => {}} />)
  expect(screen.getByText('No templates in this workspace.')).toBeTruthy()
})
