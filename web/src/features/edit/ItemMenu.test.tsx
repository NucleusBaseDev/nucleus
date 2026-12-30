// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeAll, expect, it, vi } from 'vitest'
import type { Versioning } from '../history'
import { ItemMenu } from './ItemMenu'
import { ItemSaveStatus } from './ItemSaveStatus'
import type { EditMode } from './useEditMode'

const fixture = vi.hoisted(() => ({ announce: vi.fn(), phone: true }))
vi.mock('../../ui/announce', () => ({ announce: fixture.announce }))
vi.mock('../../ui/useIsPhone', () => ({ useIsPhone: () => fixture.phone }))

beforeAll(() => {
  Element.prototype.scrollIntoView = vi.fn()
})
afterEach(() => {
  cleanup()
  vi.clearAllMocks()
  fixture.phone = true
})

/** The controls as a person with this access has them. */
function show({ canEdit = true, editing = false, paused = false }: { canEdit?: boolean; editing?: boolean; paused?: boolean } = {}) {
  const edit = { editing, enter: vi.fn(), leave: vi.fn(), focusRequest: 0, button: { current: null } } satisfies EditMode
  const v = { open: false, readOnly: !canEdit, save: vi.fn(), toggle: vi.fn() } as unknown as Versioning
  const trash = vi.fn()
  render(<ItemMenu edit={edit} canEdit={canEdit} v={v} paused={paused} more={canEdit ? [{ label: 'Move to trash…', run: trash, testId: 'trash' }] : []} />)
  return { edit, v, trash }
}
const openMenu = () => act(() => void fireEvent.keyDown(screen.getByRole('button', { name: 'More actions' }), { key: 'Enter' }))
const entries = () => [...document.querySelectorAll('[role^="menuitem"]')].map((el) => el.textContent)
const choose = (name: string) => act(() => void fireEvent.click(screen.getByText(name)))

it('has Edit, Save version, History and the item’s own actions, and runs the chosen one from its button', async () => {
  const { edit, v, trash } = show()
  openMenu()
  expect(entries()).toEqual(['Edit', 'Save version', 'History', 'Move to trash…'])
  choose('Edit')
  await waitFor(() => expect(edit.enter).toHaveBeenCalledOnce())
  expect(document.activeElement).toBe(screen.getByRole('button', { name: 'More actions' }))
  for (const [name, run] of [['Save version', v.save], ['History', v.toggle], ['Move to trash…', trash]] as const) {
    openMenu()
    choose(name)
    await waitFor(() => expect(run).toHaveBeenCalledOnce())
  }
})

it('offers only History to someone who may not edit', () => {
  show({ canEdit: false })
  openMenu()
  expect(entries()).toEqual(['History'])
})

it('keeps Done in reach while editing, and saves no version while a newer one waits', () => {
  const { edit, v } = show({ editing: true, paused: true })
  fireEvent.click(screen.getByRole('button', { name: 'Done' }))
  expect(edit.leave).toHaveBeenCalledOnce()
  openMenu()
  expect(entries()).not.toContain('Edit')
  expect(screen.getByText('Save version').getAttribute('aria-disabled')).toBe('true')
  choose('Save version')
  expect(v.save).not.toHaveBeenCalled()
})

it('announces trouble with saving on the phone, where routine saves are only a dot', () => {
  const view = render(<ItemSaveStatus state="saving" text="Saving…" />)
  view.rerender(<ItemSaveStatus state="saved" text="Saved" />)
  expect(screen.getByTestId('save-status').textContent).toBe('Saved')
  expect(fixture.announce).not.toHaveBeenCalled()
  view.rerender(<ItemSaveStatus state="offline" text="Offline — will retry" />)
  expect(fixture.announce).toHaveBeenCalledExactlyOnceWith('Offline — will retry')
})
