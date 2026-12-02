// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { StorageNotice } from './StorageNotice'

const fixture = vi.hoisted(() => ({ failed: true, retry: vi.fn(async () => {}), copies: vi.fn(async () => []), damaged: vi.fn(async () => []), remove: vi.fn(async (_copies: unknown[]) => {}), divergent: vi.fn(async () => []), discard: vi.fn(async (_copies: unknown[]) => {}) }))
vi.mock('../../data/kbHooks', () => ({
  useKb: () => ({ retryStorage: fixture.retry, queue: { storageFailed: fixture.failed, recoveryCopies: fixture.copies, damagedBackups: fixture.damaged, removeDownloadedDamaged: fixture.remove, divergentCopies: fixture.divergent, discardDownloadedDivergent: fixture.discard } }),
  useKbVersion: () => 0,
}))
afterEach(() => { cleanup(); fixture.failed = true; fixture.retry.mockClear(); fixture.copies.mockReset(); fixture.damaged.mockReset(); fixture.remove.mockClear(); fixture.divergent.mockReset(); fixture.discard.mockClear(); vi.restoreAllMocks(); vi.unstubAllGlobals() })

it('shows a storage warning and lets the user retry', async () => {
  render(<StorageNotice />)
  expect(screen.getByRole('alert').textContent).toContain('Keep this tab open')
  fireEvent.click(screen.getByRole('button', { name: 'Try again' }))
  await waitFor(() => expect(fixture.retry).toHaveBeenCalledOnce())
})

it('explains when no saved copies are accessible for download', async () => {
  fixture.copies.mockResolvedValueOnce([])
  render(<StorageNotice />)
  fireEvent.click(screen.getByRole('button', { name: 'Download accessible edits' }))
  await waitFor(() => expect(screen.getByRole('status').textContent).toContain('No saved copies'))
})

it('downloads accessible copies without deleting them', async () => {
  const copies = [{ source: 'backup', entry: { commandId: 'cmd', payload: { text: 'unsaved edit' } } }]
  fixture.copies.mockResolvedValueOnce(copies as never[])
  const create = vi.fn((_blob: Blob) => 'blob:recovery')
  const revoke = vi.fn()
  vi.stubGlobal('URL', { createObjectURL: create, revokeObjectURL: revoke })
  const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
  render(<StorageNotice />)
  fireEvent.click(screen.getByRole('button', { name: 'Download accessible edits' }))
  await waitFor(() => expect(screen.getByRole('status').textContent).toContain('originals remain'))
  expect(create).toHaveBeenCalledOnce()
  expect(click).toHaveBeenCalledOnce()
  const clicked = click.mock.contexts[0] as HTMLAnchorElement
  expect(clicked?.href).toBe('blob:recovery')
  expect(clicked?.download).toBe('nucleus-recovered-edits.json')
  const blob = create.mock.calls[0][0]
  const contents = await new Promise<string>((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(String(reader.result))
    reader.onerror = () => reject(reader.error)
    reader.readAsText(blob)
  })
  expect(JSON.parse(contents)).toEqual({ copies })
})

it('does not show a warning when storage is healthy', () => {
  fixture.failed = false
  render(<StorageNotice />)
  expect(screen.queryByRole('alert')).toBeNull()
})

it('requires downloading and explicit confirmation before removing damaged copies', async () => {
  const copies = [{ commandId: 'cmd', raw: '{partial' }]
  fixture.damaged.mockResolvedValueOnce(copies as never[])
  vi.stubGlobal('URL', { createObjectURL: vi.fn(() => 'blob:damaged'), revokeObjectURL: vi.fn() })
  vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
  const confirm = vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValueOnce(true)
  render(<StorageNotice />)
  expect(screen.queryByRole('button', { name: 'Remove downloaded damaged copies' })).toBeNull()
  fireEvent.click(screen.getByRole('button', { name: 'Download damaged copies' }))
  const remove = await screen.findByRole('button', { name: 'Remove downloaded damaged copies' })
  fireEvent.click(remove)
  expect(fixture.remove).not.toHaveBeenCalled()
  fireEvent.click(remove)
  await waitFor(() => expect(fixture.remove).toHaveBeenCalledExactlyOnceWith(copies))
  expect(confirm).toHaveBeenCalledTimes(2)
})

it('requires downloading both divergent copies and explicit confirmation before discarding', async () => {
  const pairs = [{ backup: { payload: 'backup' }, outbox: { payload: 'outbox' } }]
  fixture.divergent.mockResolvedValueOnce(pairs as never[])
  vi.stubGlobal('URL', { createObjectURL: vi.fn(() => 'blob:conflicting'), revokeObjectURL: vi.fn() })
  vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
  vi.spyOn(window, 'confirm').mockReturnValueOnce(false).mockReturnValueOnce(true)
  render(<StorageNotice />)
  fireEvent.click(screen.getByRole('button', { name: 'Download conflicting copies' }))
  const discard = await screen.findByRole('button', { name: 'Remove downloaded conflicting copies' })
  fireEvent.click(discard)
  expect(fixture.discard).not.toHaveBeenCalled()
  fireEvent.click(discard)
  await waitFor(() => expect(fixture.discard).toHaveBeenCalledExactlyOnceWith(pairs))
})
