import { QueryClientProvider } from '@tanstack/react-query'
import { cleanup, fireEvent, render, screen } from '@testing-library/react'
import { afterEach, expect, it, vi } from 'vitest'
import { createQueryClient } from '../../data/queries'
import { WorkspaceTrashScreen } from './WorkspaceTrashScreen'

vi.mock('@tanstack/react-router', () => ({ useParams: () => ({ wsId: 'w' }) }))
vi.mock('../../data/kbContext', () => ({ useKbContext: () => ({ orgId: 'o', ws: { id: 'w', name: 'Design' } }) }))

afterEach(() => {
  cleanup()
  vi.unstubAllGlobals()
})

const item = {
  itemId: 'page', itemKind: 'page', trashUnitId: 'unit', name: 'Brief', location: 'Notes',
  actorLabel: 'Editor', trashedAt: '2026-12-12T13:00:00Z', canPurge: false, parentTrashed: false,
}

function setup(fetcher: (path: string, init: RequestInit) => Promise<Response>) {
  vi.stubGlobal('fetch', fetcher)
  render(<QueryClientProvider client={createQueryClient()}><WorkspaceTrashScreen /></QueryClientProvider>)
}

it('shows editors their restore action and announces the actual destination after a refetch', async () => {
  let restored = false
  setup(async (path, init) => {
    if (path === '/api/v1/o/o/w/w/trash') return Response.json({ items: restored ? [] : [item] })
    expect(path).toBe('/api/v1/cmd/history.RestoreWorkspaceItem')
    expect(JSON.parse(String(init.body)).payload).toEqual({
      orgId: 'o', workspaceId: 'w', itemKind: 'page', itemId: 'page', trashUnitId: 'unit',
    })
    restored = true
    return Response.json({ result: { location: 'Home' } })
  })
  expect((await screen.findByRole('listitem')).textContent).toContain('Notes · deleted by Editor')
  expect(screen.queryByRole('button', { name: /Delete/ })).toBeNull()
  fireEvent.click(screen.getByRole('button', { name: 'Restore Brief' }))
  expect(await screen.findByText('Restored Brief to Home.')).toBeTruthy()
  expect(screen.getByText('No deleted items to show.')).toBeTruthy()
})

it('reports refused writes and blocked restores without removing the item', async () => {
  setup(async (path) => path.includes('/cmd/')
    ? Response.json({ code: 'forbidden' }, { status: 403 })
    : Response.json({ items: [item, { ...item, trashUnitId: 'other', name: 'Nested', parentTrashed: true }] }))
  fireEvent.click(await screen.findByRole('button', { name: 'Restore Brief' }))
  expect((await screen.findByRole('alert')).textContent).toContain('permission')
  expect(screen.getByRole('button', { name: 'Restore Nested' }).hasAttribute('disabled')).toBe(true)
  expect(screen.getByText('Restore the parent first.')).toBeTruthy()
})
