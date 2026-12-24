// Each field command of a folder or page: shown at once, put back when refused.
import { QueryClient } from '@tanstack/react-query'
import { expect, it, vi } from 'vitest'
import { ApiError } from './client'
import { KbData, kbKeys, type FolderRow, type PageMetaRow } from './kb'
import { MemoryOutbox } from './outbox'
import type { Transport } from './queue'

const ORG = 'org'
const at = '2026-11-27T10:00:00Z'
const folder: FolderRow = { id: 'f', workspaceId: 'ws', parentId: 'home', name: 'Folder', isHome: false, revision: 1, updatedAt: at, purpose: 'Notes', tag: '' }
const page: PageMetaRow = { id: 'p', workspaceId: 'ws', folderId: 'home', name: 'Page', revision: 1, contentRevision: 1, updatedAt: at, isTemplate: false, tag: 'ai' }

async function setup() {
  const qc = new QueryClient()
  const sent: { name: string; reject: (e: unknown) => void }[] = []
  const transport: Transport = (name) => new Promise((_, reject) => sent.push({ name, reject }))
  const kb = new KbData(qc, { transport, outbox: new MemoryOutbox(), tabId: 'tab', locks: null })
  await kb.start('u')
  qc.setQueryData(kbKeys.folder(ORG, 'f'), folder)
  qc.setQueryData(kbKeys.pageMeta(ORG, 'p'), page)
  const events: unknown[] = []
  kb.onEvent((e) => events.push(e))
  return { kb, sent, events }
}

it.each<[string, (kb: KbData) => void, object]>([
  ['kb.RenameFolder', (kb) => kb.renameFolder(ORG, 'f', ' New '), { name: 'New' }],
  ['kb.MoveFolder', (kb) => kb.moveFolder(ORG, 'f', 'other'), { parentId: 'other' }],
  ['kb.SetFolderPurpose', (kb) => kb.setFolderPurpose(ORG, 'f', ' For all '), { purpose: 'For all' }],
  ['kb.SetNonAITag', (kb) => kb.setTag(ORG, 'folder', 'f', 'non_ai'), { tag: 'non_ai' }],
  ['kb.RenamePage', (kb) => kb.renamePage(ORG, 'p', ' New '), { name: 'New' }],
  ['kb.MovePage', (kb) => kb.movePage(ORG, 'p', 'f'), { folderId: 'f' }],
  ['kb.SetPageTemplate', (kb) => kb.setPageTemplate(ORG, 'p', true), { isTemplate: true }],
  ['kb.RemoveTag', (kb) => kb.removeTag(ORG, 'page', 'p'), { tag: '' }],
])('%s shows at once and goes back when refused', async (name, change, shown) => {
  const { kb, sent, events } = await setup()
  const rows = () => [kb.folder(ORG, 'f'), kb.pageMeta(ORG, 'p')]
  change(kb)
  expect(rows()).toContainEqual(expect.objectContaining(shown))
  await vi.waitFor(() => expect(sent.map((c) => c.name)).toEqual([name]))
  sent[0].reject(new ApiError(403, 'forbidden', 'no'))
  await vi.waitFor(() => expect(events).toHaveLength(1))
  expect(rows()).toEqual([folder, page])
  expect(events[0]).toMatchObject({ kind: 'rejected', create: false, message: 'You don’t have access to change this.' })
})
