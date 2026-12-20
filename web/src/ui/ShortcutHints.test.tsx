import { cleanup, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { EditButton } from '../features/edit/EditButton'
import { useEditMode } from '../features/edit/useEditMode'
import { PanelToggle } from './PanelToggle'

const preference = vi.hoisted(() => ({ enabled: true }))
vi.mock('../data/preferences', () => ({ useSingleKeysOn: () => preference.enabled }))
vi.mock('./commands/registry', () => ({ useCommands: () => {} }))
afterEach(cleanup)

function Controls({ editing = false }: { editing?: boolean }) {
  const edit = useEditMode({ initial: editing, onLeave: () => {} })
  return <>
    <PanelToggle side="left" shown onToggle={() => {}} />
    <PanelToggle side="right" shown onToggle={() => {}} />
    <EditButton edit={edit} />
  </>
}

it('hides character-key hints and preserves the Escape hint', () => {
  preference.enabled = true
  const view = render(<Controls />)
  expect(screen.getByTestId('navigation-panel-toggle').getAttribute('aria-keyshortcuts')).toBe('[')
  expect(screen.getByTestId('side-panel-toggle').getAttribute('aria-keyshortcuts')).toBe(']')
  expect(screen.getByTestId('edit-toggle').getAttribute('aria-keyshortcuts')).toBe('E')
  expect(screen.getByTestId('edit-toggle').querySelector('kbd')?.textContent).toBe('E')
  preference.enabled = false
  view.rerender(<Controls />)
  for (const id of ['navigation-panel-toggle', 'side-panel-toggle', 'edit-toggle']) {
    expect(screen.getByTestId(id).hasAttribute('aria-keyshortcuts')).toBe(false)
  }
  expect(screen.getByTestId('edit-toggle').querySelector('kbd')).toBeNull()
  view.rerender(<Controls key="editing" editing />)
  expect(screen.getByTestId('edit-toggle').getAttribute('aria-keyshortcuts')).toBe('Escape')
  expect(screen.getByTestId('edit-toggle').querySelector('kbd')?.textContent).toBe('Esc')
})
