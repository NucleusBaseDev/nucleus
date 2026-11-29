import { QueryClient } from '@tanstack/react-query'
import { describe, expect, it } from 'vitest'
import type { Doc } from '../editor/schema/model'
import { ApiError } from './client'
import { KbData, docText, kbKeys, purposeProblem, type FolderRow, type PageContent, type PageMetaRow, type TreeIds } from './kb'
import { buildTree } from './kbHooks'
import { MemoryOutbox } from './outbox'
import type { TabLocks, Transport } from './queue'

const ORG = '0198c9a0-0000-7000-8000-0000000000aa'
const WS = 'ws'
const HOME = 'home'

type Call = { name: string; payload: Record<string, unknown>; commandId: string; resolve: (v: unknown) => void; reject: (e: unknown) => void }

function fake() {
  const calls: Call[] = []
  const transport: Transport = (name, payload, commandId) =>
    new Promise((resolve, reject) => calls.push({ name, payload, commandId, resolve, reject }))
  return { calls, transport }
}

const tick = () => new Promise((r) => setTimeout(r, 0))

const doc = (text: string): Doc => ({
  schemaVersion: 1,
  content: [{ type: 'paragraph', attrs: { id: '0198c9a0-0000-7000-8000-00000000000' + (text.length % 10) }, content: [{ type: 'text', text }] }],
})

const now = '2026-11-27T10:00:00.000000000Z'
const home: FolderRow = { id: HOME, workspaceId: WS, parentId: null, name: 'Home', isHome: true, revision: 1, updatedAt: now }
const pageRow = (id: string, name: string, folderId = HOME, contentRevision = 1): PageMetaRow => ({
  id,
  workspaceId: WS,
  folderId,
  name,
  revision: contentRevision,
  contentRevision,
  updatedAt: now,
})

let tabs = 0

/** Web Locks for tests: a tab is alive while its name is in `held`. */
function fakeLocks(held: Set<string>): TabLocks {
  return {
    hold: (name) => void held.add(name),
    held: async () => [...held],
    exclusive: (_name, fn) => fn(),
  }
}

function setup(outbox = new MemoryOutbox(), opts: { locks?: TabLocks; tabId?: string; maxServerRetries?: number } = {}) {
  const qc = new QueryClient()
  const f = fake()
  const tabId = opts.tabId ?? `tab-${++tabs}`
  const kb = new KbData(qc, { transport: f.transport, outbox, retryDelays: [5], tabId, locks: opts.locks ?? null, maxServerRetries: opts.maxServerRetries })
  qc.setQueryData(kbKeys.folder(ORG, HOME), home)
  qc.setQueryData<TreeIds>(kbKeys.tree(ORG, WS), { workspaceId: WS, homeFolderId: HOME, folderIds: [HOME], pageIds: [] })
  return { qc, kb, outbox, tabId, ...f }
}

function seedPage(s: ReturnType<typeof setup>, id: string, name: string, rev = 1) {
  s.qc.setQueryData(kbKeys.pageMeta(ORG, id), pageRow(id, name, HOME, rev))
  s.qc.setQueryData<TreeIds>(kbKeys.tree(ORG, WS), (t) => ({ ...t!, pageIds: [...t!.pageIds, id] }))
  s.qc.setQueryData<PageContent>(kbKeys.pageContent(ORG, id), { content: doc('start'), contentRevision: rev })
  // As if the page had been read: its acknowledged content_revision.
  ;(s.kb as unknown as { acked: Map<string, number> }).acked.set(id, rev)
}

const ack = (c: Call, result: unknown) => c.resolve(result)
const meta = (id: string, rev: number, contentRevision: number, name = 'P') => ({ ...pageRow(id, name, HOME, contentRevision), revision: rev, createdBy: 'u', createdAt: now })

describe('command queue', () => {
  it('coalesces content writes into the newest tree, with the base taken at send time', async () => {
    const s = setup()
    await s.kb.start('u')
    seedPage(s, 'p1', 'P', 4)
    s.kb.updateContent(ORG, 'p1', doc('a'))
    await tick()
    expect(s.calls).toHaveLength(1)
    expect(s.calls[0].payload).toMatchObject({ pageId: 'p1', baseContentRevision: 4, content: doc('a') })

    // Many edits while the first save is in flight: one follow-up, newest tree.
    s.kb.updateContent(ORG, 'p1', doc('ab'))
    s.kb.updateContent(ORG, 'p1', doc('abc'))
    s.kb.updateContent(ORG, 'p1', doc('abcd'))
    await tick()
    expect(s.calls).toHaveLength(1)
    expect(s.kb.queue.entries()).toHaveLength(2)

    ack(s.calls[0], meta('p1', 5, 5))
    await tick()
    expect(s.calls).toHaveLength(2)
    expect(s.calls[1].payload).toMatchObject({ baseContentRevision: 5, content: doc('abcd') })
    ack(s.calls[1], meta('p1', 6, 6))
    await tick()
    expect(s.calls).toHaveLength(2)
    expect(s.qc.getQueryData<PageContent>(kbKeys.pageContent(ORG, 'p1'))).toEqual({ content: doc('abcd'), contentRevision: 6 })
    expect(s.kb.savingOf('p1')).toBe(false)
    expect(s.kb.savedAtOf('p1')).toBeTypeOf('number')
  })

  it('keeps one command in flight per target and runs other targets alongside', async () => {
    const s = setup()
    await s.kb.start('u')
    seedPage(s, 'p1', 'One')
    seedPage(s, 'p2', 'Two')
    s.kb.renamePage(ORG, 'p1', 'One b')
    s.kb.renamePage(ORG, 'p1', 'One c')
    s.kb.renamePage(ORG, 'p2', 'Two b')
    await tick()
    expect(s.calls.map((c) => c.payload.name)).toEqual(['One b', 'Two b'])
    // The latest optimistic name shows at once.
    expect(s.kb.pageMeta(ORG, 'p1')?.name).toBe('One c')
    ack(s.calls[0], { ...meta('p1', 2, 1), name: 'One b' })
    await tick()
    expect(s.calls.map((c) => c.payload.name)).toEqual(['One b', 'Two b', 'One c'])
    // The server's row does not undo the still-queued rename.
    expect(s.kb.pageMeta(ORG, 'p1')?.name).toBe('One c')
  })

  it('makes a command wait for the unacknowledged create it depends on', async () => {
    const s = setup()
    await s.kb.start('u')
    const folder = s.kb.createFolder(ORG, HOME, 'Specs')
    const page = s.kb.createPage(ORG, folder, 'Spec')
    await tick()
    expect(s.calls.map((c) => c.name)).toEqual(['kb.CreateFolder'])
    expect(s.kb.folder(ORG, folder)).toMatchObject({ name: 'Specs', pending: true, parentId: HOME })
    expect(s.qc.getQueryData<TreeIds>(kbKeys.tree(ORG, WS))?.pageIds).toContain(page)

    ack(s.calls[0], { id: folder, workspaceId: WS, parentId: HOME, name: 'Specs', isHome: false, revision: 1, createdBy: 'u', createdAt: now, updatedAt: now })
    await tick()
    expect(s.calls.map((c) => c.name)).toEqual(['kb.CreateFolder', 'kb.CreatePage'])
    expect(s.kb.folder(ORG, folder)?.pending).toBeFalsy()

    // Content typed into the new page before its create is acknowledged builds on the created revision.
    s.kb.updateContent(ORG, page, doc('x'))
    await tick()
    expect(s.calls).toHaveLength(2)
    ack(s.calls[1], { ...meta(page, 1, 1, 'Spec'), folderId: folder })
    await tick()
    expect(s.calls[2].payload).toMatchObject({ pageId: page, baseContentRevision: 1 })
  })

  it('retries network failures and 5xx with the same commandId', async () => {
    const s = setup()
    await s.kb.start('u')
    seedPage(s, 'p1', 'P')
    s.kb.updateContent(ORG, 'p1', doc('a'))
    await tick()
    s.calls[0].reject(new ApiError(0, 'unavailable', 'network error'))
    await tick()
    expect(s.kb.queue.offline).toBe(true)
    expect(s.kb.savingOf('p1')).toBe(true)
    await new Promise((r) => setTimeout(r, 20))
    expect(s.calls).toHaveLength(2)
    expect(s.calls[1].commandId).toBe(s.calls[0].commandId)
    expect(s.calls[1].payload).toEqual(s.calls[0].payload)
    s.calls[1].reject(new ApiError(503, 'unavailable', 'upgrading'))
    await new Promise((r) => setTimeout(r, 20))
    expect(s.calls[2].commandId).toBe(s.calls[0].commandId)
    ack(s.calls[2], meta('p1', 2, 2))
    await tick()
    expect(s.kb.queue.offline).toBe(false)
    expect(s.kb.queue.entries()).toHaveLength(0)
    await s.kb.queue.idle()
    expect(s.outbox.rows.size).toBe(0)
  })

  it('rolls back a refused field change', async () => {
    const s = setup()
    await s.kb.start('u')
    seedPage(s, 'p1', 'Alpha')
    const events: string[] = []
    s.kb.onEvent((e) => e.kind === 'rejected' && events.push(e.message))
    s.kb.renamePage(ORG, 'p1', 'Beta')
    expect(s.kb.pageMeta(ORG, 'p1')?.name).toBe('Beta')
    await tick()
    s.calls[0].reject(new ApiError(409, 'conflict', 'taken', { reason: 'name_taken' }))
    await tick()
    expect(s.kb.pageMeta(ORG, 'p1')?.name).toBe('Alpha')
    expect(events).toEqual(['That name is already used here.'])
    expect(s.kb.queue.entries()).toHaveLength(0)
  })

  it('does not show a folder moving into itself, and keeps it in place when refused', async () => {
    const s = setup()
    await s.kb.start('u')
    const a: FolderRow = { id: 'a', workspaceId: WS, parentId: HOME, name: 'A', isHome: false, revision: 1, updatedAt: now }
    const child: FolderRow = { ...a, id: 'c', parentId: 'a', name: 'C' }
    s.qc.setQueryData(kbKeys.folder(ORG, 'a'), a)
    s.qc.setQueryData(kbKeys.folder(ORG, 'c'), child)
    s.kb.moveFolder(ORG, 'a', 'c')
    expect(s.kb.folder(ORG, 'a')?.parentId).toBe(HOME)
    await tick()
    s.calls[0].reject(new ApiError(409, 'conflict', 'cycle', { reason: 'cycle' }))
    await tick()
    expect(s.kb.folder(ORG, 'a')?.parentId).toBe(HOME)
  })

  it('keeps a refused create as a failed row offering Retry or Discard', async () => {
    const s = setup()
    await s.kb.start('u')
    const folder = s.kb.createFolder(ORG, HOME, 'Docs')
    const page = s.kb.createPage(ORG, folder, 'Inside')
    await tick()
    s.calls[0].reject(new ApiError(409, 'conflict', 'taken', { reason: 'name_taken' }))
    await tick()
    const row = s.kb.folder(ORG, folder)
    expect(row).toMatchObject({ pending: false, failed: 'That name is already used here.' })
    // The page inside waits for its folder.
    expect(s.calls).toHaveLength(1)

    // Retry: the same commandId again.
    s.kb.retry(row!.commandId!)
    await tick()
    expect(s.calls).toHaveLength(2)
    expect(s.calls[1].commandId).toBe(s.calls[0].commandId)
    s.calls[1].reject(new ApiError(409, 'conflict', 'taken', { reason: 'name_taken' }))
    await tick()

    // Discard: the folder and the page waiting on it go.
    s.kb.discard(row!.commandId!)
    await tick()
    expect(s.kb.folder(ORG, folder)).toBeUndefined()
    expect(s.kb.pageMeta(ORG, page)).toBeUndefined()
    const t = s.qc.getQueryData<TreeIds>(kbKeys.tree(ORG, WS))!
    expect(t.folderIds).not.toContain(folder)
    expect(t.pageIds).not.toContain(page)
    expect(s.kb.queue.entries()).toHaveLength(0)
    await s.kb.queue.idle()
    expect(s.outbox.rows.size).toBe(0)
  })

  it('retries a default-named create with the next free name', async () => {
    const s = setup()
    await s.kb.start('u')
    const id = s.kb.createFolder(ORG, HOME, 'New folder', { autoName: true })
    await tick()
    s.calls[0].reject(new ApiError(409, 'conflict', 'taken', { reason: 'name_taken' }))
    await tick()
    expect(s.calls[1]).toMatchObject({ commandId: s.calls[0].commandId, payload: { name: 'New folder 2' } })
    expect(s.kb.folder(ORG, id)).toMatchObject({ name: 'New folder 2', pending: true })
    s.calls[1].reject(new ApiError(409, 'conflict', 'taken', { reason: 'name_taken' }))
    await tick()
    expect(s.calls[2].payload.name).toBe('New folder 3')
  })

  it('replays the outbox after a restart, with the commandId and payload first sent', async () => {
    const outbox = new MemoryOutbox()
    const a = setup(outbox)
    await a.kb.start('u')
    seedPage(a, 'p1', 'P', 3)
    a.kb.updateContent(ORG, 'p1', doc('unsaved'))
    a.kb.renamePage(ORG, 'p1', 'Renamed')
    await tick()
    await a.kb.queue.idle()
    expect(outbox.rows.size).toBe(2)
    const first = a.calls[0]

    // The tab closes before any answer. A new tab replays both.
    const b = setup(outbox)
    b.qc.setQueryData(kbKeys.pageMeta(ORG, 'p1'), pageRow('p1', 'P', HOME, 3))
    await b.kb.start('u')
    await tick()
    // Same target: the content write first, the rename after it.
    expect(b.calls.map((c) => c.name)).toEqual(['kb.UpdatePageContent'])
    expect(b.calls[0].commandId).toBe(first.commandId)
    expect(b.calls[0].payload).toEqual(first.payload)
    // Optimistic changes are back on the fresh cache.
    expect(b.kb.pageMeta(ORG, 'p1')?.name).toBe('Renamed')
    ack(b.calls[0], meta('p1', 4, 4))
    await tick()
    expect(b.calls.map((c) => c.name)).toEqual(['kb.UpdatePageContent', 'kb.RenamePage'])
    expect(b.calls[1].commandId).toBe(a.kb.queue.entries().find((e) => e.name === 'kb.RenamePage')?.commandId)

    // Another user's commands never replay; they are deleted.
    const c = setup(outbox)
    await c.kb.start('someone-else')
    await tick()
    expect(c.calls).toHaveLength(0)
    await c.kb.queue.idle()
    expect(outbox.rows.size).toBe(0)
  })

  it('pauses autosave on a stale write, keeps the edits as a version, and reports it after Reload', async () => {
    const s = setup()
    await s.kb.start('u')
    seedPage(s, 'p1', 'P', 2)
    s.kb.updateContent(ORG, 'p1', doc('mine'))
    await tick()
    s.kb.updateContent(ORG, 'p1', doc('mine more'))
    s.calls[0].reject(new ApiError(409, 'stale_revision', 'stale', { contentRevision: 3, content: doc('theirs') }))
    await tick()
    expect(s.kb.staleOf('p1')).toEqual({ latest: doc('theirs'), latestRevision: 3, local: doc('mine more') })
    // The local tree goes out as KeepAsVersion at this tab's base.
    expect(s.calls[1].name).toBe('history.KeepAsVersion')
    expect(s.calls[1].payload).toEqual({ orgId: ORG, itemKind: 'page', itemId: 'p1', baseContentRevision: 2, content: doc('mine more') })
    await s.kb.queue.idle()
    expect((await s.outbox.conflicts()).map((c) => c.pageId)).toEqual(['p1'])
    // Paused: nothing is written over the newer content.
    s.kb.updateContent(ORG, 'p1', doc('still typing'))
    await tick()
    expect(s.calls).toHaveLength(2)

    s.calls[1].resolve({ version: { id: 'v', number: 7, kind: 'kept_unsaved' }, latestBy: 'Vipin (Claude Code)' })
    await tick()
    expect(s.kb.staleOf('p1')).toMatchObject({ kept: 7, latestBy: 'Vipin (Claude Code)' })
    // The kept version was acknowledged: the stored conflict keeps only its number, until dismissed.
    await tick()
    expect(await s.outbox.conflicts()).toMatchObject([{ pageId: 'p1', kept: 7, latest: null, local: null }])

    s.kb.reloadStale(ORG, 'p1')
    expect(s.kb.staleOf('p1')).toBeUndefined()
    expect(s.kb.keptNoticeOf('p1')).toBe(7)
    expect(s.qc.getQueryData<PageContent>(kbKeys.pageContent(ORG, 'p1'))).toEqual({ content: doc('theirs'), contentRevision: 3 })
    s.kb.updateContent(ORG, 'p1', doc('after reload'))
    await tick()
    expect(s.calls[2].payload).toMatchObject({ baseContentRevision: 3 })
    // A browser reload before dismissing still shows the kept version, not the stale notice.
    await s.kb.queue.idle()
    const again = setup(s.outbox)
    await again.kb.start('u')
    expect(again.kb.keptNoticeOf('p1')).toBe(7)
    expect(again.kb.staleOf('p1')).toBeUndefined()
    s.kb.dismissKept('p1')
    expect(s.kb.keptNoticeOf('p1')).toBeUndefined()
    await tick()
    expect(await s.outbox.conflicts()).toEqual([])
  })

  it('still offers the notice when KeepAsVersion is refused', async () => {
    const s = setup()
    await s.kb.start('u')
    seedPage(s, 'p1', 'P', 2)
    s.kb.updateContent(ORG, 'p1', doc('mine'))
    await tick()
    s.calls[0].reject(new ApiError(409, 'stale_revision', 'stale', { contentRevision: 3, content: doc('theirs') }))
    await tick()
    s.calls[1].reject(new ApiError(404, 'not_found', 'gone'))
    await tick()
    expect(s.kb.staleOf('p1')).toMatchObject({ keepFailed: true, local: doc('mine') })
    expect((await s.outbox.conflicts()).map((c) => c.pageId)).toEqual(['p1'])
  })

  it('turns a replayed content write found stale at startup into KeepAsVersion', async () => {
    const outbox = new MemoryOutbox()
    const a = setup(outbox)
    await a.kb.start('u')
    seedPage(a, 'p1', 'P', 2)
    a.kb.updateContent(ORG, 'p1', doc('offline edit'))
    await tick()
    await a.kb.queue.idle()
    // The tab closes before the answer; a new tab replays the stored write.
    const b = setup(outbox)
    seedPage(b, 'p1', 'P', 2)
    await b.kb.start('u')
    await tick()
    const replay = b.calls.find((c) => c.name === 'kb.UpdatePageContent')!
    replay.reject(new ApiError(409, 'stale_revision', 'stale', { contentRevision: 5, content: doc('newer') }))
    await tick()
    const keep = b.calls.find((c) => c.name === 'history.KeepAsVersion')
    expect(keep?.payload).toMatchObject({ itemKind: 'page', itemId: 'p1', baseContentRevision: 2, content: doc('offline edit') })
  })

  it('saves and restores versions through the queue, behind pending writes', async () => {
    const s = setup()
    await s.kb.start('u')
    seedPage(s, 'p1', 'P', 2)
    s.kb.updateContent(ORG, 'p1', doc('typed'))
    const saved = s.kb.history.saveVersion(ORG, 'page', 'p1')
    await tick()
    // One command in flight per item: ⌘S waits for the autosave.
    expect(s.calls.map((c) => c.name)).toEqual(['kb.UpdatePageContent'])
    ack(s.calls[0], meta('p1', 3, 3))
    await tick()
    expect(s.calls[1]).toMatchObject({ name: 'history.SaveVersion', payload: { orgId: ORG, itemKind: 'page', itemId: 'p1' } })
    s.calls[1].resolve({ version: { id: 'v1', number: 1, kind: 'save' } })
    await expect(saved).resolves.toMatchObject({ version: { number: 1 } })
  })
  it('keeps commands through a lost session and clears them on sign-out', async () => {
    const s = setup()
    await s.kb.start('u')
    seedPage(s, 'p1', 'P')
    s.kb.renamePage(ORG, 'p1', 'Q')
    await tick()
    s.calls[0].reject(new ApiError(401, 'unauthenticated', 'gone'))
    await tick()
    expect(s.kb.queue.entries()).toHaveLength(1)
    // Signed in again as the same user: the command goes out again.
    await s.kb.start('u')
    await tick()
    expect(s.calls).toHaveLength(2)
    expect(s.calls[1].commandId).toBe(s.calls[0].commandId)

    await s.kb.clear()
    expect(s.kb.queue.entries()).toHaveLength(0)
    expect(s.outbox.rows.size).toBe(0)
  })
})

describe('tabs, storage and failures', () => {
  it('sends only its own tab’s commands and adopts those of a closed tab', async () => {
    const outbox = new MemoryOutbox()
    const held = new Set<string>()
    const a = setup(outbox, { locks: fakeLocks(held), tabId: 'A' })
    await a.kb.start('u')
    seedPage(a, 'p1', 'P')
    a.kb.renamePage(ORG, 'p1', 'From A')
    await tick()
    await a.kb.queue.idle()
    expect(a.calls).toHaveLength(1)

    // Tab B opens while A is alive: A's command is not B's to send or delete.
    const b = setup(outbox, { locks: fakeLocks(held), tabId: 'B' })
    await b.kb.start('u')
    await tick()
    expect(b.calls).toHaveLength(0)
    expect(b.kb.queue.entries()).toHaveLength(0)
    expect(outbox.rows.size).toBe(1)

    // A closes: its lock is gone, and B adopts the command (same id, same payload).
    held.delete('nucleus-tab:A')
    const c = setup(outbox, { locks: fakeLocks(held), tabId: 'C' })
    await c.kb.start('u')
    await tick()
    expect(c.calls).toHaveLength(1)
    expect(c.calls[0].commandId).toBe(a.calls[0].commandId)
    expect([...outbox.rows.values()][0].tabId).toBe('C')
  })

  it('stores commands queued before start with the user', async () => {
    const s = setup()
    seedPage(s, 'p1', 'P')
    s.kb.renamePage(ORG, 'p1', 'Early')
    await s.kb.start('u')
    await s.kb.queue.idle()
    expect([...s.outbox.rows.values()][0].userId).toBe('u')
  })

  it('surfaces outbox write failures', async () => {
    const outbox = new MemoryOutbox()
    outbox.put = async () => {
      throw new Error('quota')
    }
    const s = setup(outbox)
    await s.kb.start('u')
    seedPage(s, 'p1', 'P')
    s.kb.updateContent(ORG, 'p1', doc('x'))
    await s.kb.queue.idle()
    expect(s.kb.queue.storageFailed).toBe(true)
  })

  it('stops retrying a persistent 5xx, offers Retry or Discard, and keeps other targets moving', async () => {
    const s = setup(undefined, { maxServerRetries: 2 })
    await s.kb.start('u')
    seedPage(s, 'p1', 'One')
    seedPage(s, 'p2', 'Two')
    s.kb.renamePage(ORG, 'p1', 'One b')
    await tick()
    s.calls[0].reject(new ApiError(500, 'unavailable', 'boom'))
    await new Promise((r) => setTimeout(r, 20))
    s.calls[1].reject(new ApiError(500, 'unavailable', 'boom'))
    await tick()
    expect(s.kb.failedFor('p1')?.state).toBe('failed')
    expect(s.kb.pageMeta(ORG, 'p1')?.name).toBe('One b')
    s.kb.renamePage(ORG, 'p2', 'Two b')
    await tick()
    expect(s.calls.at(-1)?.payload.name).toBe('Two b')
    // Discard puts the name back.
    s.kb.discard(s.kb.failedFor('p1')!.commandId)
    expect(s.kb.pageMeta(ORG, 'p1')?.name).toBe('One')
  })

  it('keeps later rollback values when a refused change had none, and stores rewritten ones', async () => {
    const s = setup()
    await s.kb.start('u')
    seedPage(s, 'p1', 'A')
    s.kb.renamePage(ORG, 'p1', 'B')
    s.kb.renamePage(ORG, 'p1', 'C')
    await tick()
    s.calls[0].reject(new ApiError(409, 'conflict', 'taken', { reason: 'name_taken' }))
    await tick()
    await s.kb.queue.idle()
    // C now rolls back to A (what B replaced), in memory and in the outbox.
    expect([...s.outbox.rows.values()][0].prev).toEqual({ name: 'A' })
    s.calls[1].reject(new ApiError(409, 'conflict', 'taken', { reason: 'name_taken' }))
    await tick()
    expect(s.kb.pageMeta(ORG, 'p1')?.name).toBe('A')
  })

  it('keeps a stale page’s local tree until resolved, across a restart', async () => {
    const outbox = new MemoryOutbox()
    const a = setup(outbox)
    await a.kb.start('u')
    seedPage(a, 'p1', 'P', 2)
    a.kb.updateContent(ORG, 'p1', doc('mine'))
    await tick()
    a.calls[0].reject(new ApiError(409, 'stale_revision', 'stale', { contentRevision: 3, content: doc('theirs') }))
    await tick()
    await a.kb.queue.idle()
    expect(outbox.conflictRows.get('p1')?.local).toEqual(doc('mine'))

    const b = setup(outbox)
    await b.kb.start('u')
    expect(b.kb.staleOf('p1')).toEqual({ latest: doc('theirs'), latestRevision: 3, local: doc('mine') })
    b.kb.reloadStale(ORG, 'p1')
    await tick()
    expect(outbox.conflictRows.size).toBe(0)
  })
})

describe('tags and purpose', () => {
  const folderRow = (id: string, name: string, parentId = HOME, extra: Partial<FolderRow> = {}): FolderRow => ({ ...home, id, name, parentId, isHome: false, ...extra })

  it('tags with the user commands at once, and puts a refused change back', async () => {
    const s = setup()
    await s.kb.start('u')
    seedPage(s, 'p1', 'P')
    s.qc.setQueryData(kbKeys.folder(ORG, 'f'), folderRow('f', 'F'))

    s.kb.setTag(ORG, 'page', 'p1', 'ai')
    s.kb.setTag(ORG, 'folder', 'f', 'non_ai')
    await tick()
    expect(s.calls.map((c) => [c.name, c.payload])).toEqual([
      ['kb.SetUserAITag', { orgId: ORG, itemKind: 'page', itemId: 'p1' }],
      ['kb.SetNonAITag', { orgId: ORG, itemKind: 'folder', itemId: 'f' }],
    ])
    expect(s.kb.pageMeta(ORG, 'p1')?.tag).toBe('ai')
    expect(s.kb.folder(ORG, 'f')?.tag).toBe('non_ai')
    ack(s.calls[0], { ...meta('p1', 2, 1), tag: 'ai' })
    expect(s.qc.getQueryState(kbKeys.tree(ORG, WS))?.isInvalidated).toBe(false)
    s.calls[1].reject(new ApiError(409, 'conflict', 'tagged', { reason: 'tagged' }))
    await tick()
    expect(s.kb.pageMeta(ORG, 'p1')?.tag).toBe('ai')
    expect(s.kb.folder(ORG, 'f')?.tag).toBe('')
    // The tag this tab did not know of is fetched with the tree.
    expect(s.qc.getQueryState(kbKeys.tree(ORG, WS))?.isInvalidated).toBe(true)

    s.kb.removeTag(ORG, 'page', 'p1')
    await tick()
    expect(s.calls[2]).toMatchObject({ name: 'kb.RemoveTag', payload: { itemKind: 'page', itemId: 'p1' } })
    expect(s.kb.pageMeta(ORG, 'p1')?.tag).toBe('')
    s.calls[2].reject(new ApiError(403, 'forbidden', 'no'))
    await tick()
    expect(s.kb.pageMeta(ORG, 'p1')?.tag).toBe('ai')
  })

  it('sets a folder purpose, trimmed, and rolls a refused one back', async () => {
    const s = setup()
    await s.kb.start('u')
    s.qc.setQueryData(kbKeys.folder(ORG, 'f'), folderRow('f', 'F', HOME, { purpose: 'Old' }))
    const events: string[] = []
    s.kb.onEvent((e) => e.kind === 'rejected' && events.push(e.message))
    s.kb.setFolderPurpose(ORG, 'f', '  ADRs ')
    await tick()
    expect(s.calls[0]).toMatchObject({ name: 'kb.SetFolderPurpose', payload: { folderId: 'f', purpose: 'ADRs' } })
    expect(s.kb.folder(ORG, 'f')?.purpose).toBe('ADRs')
    s.calls[0].reject(new ApiError(400, 'validation', 'long', { reason: 'purpose_long' }))
    await tick()
    expect(s.kb.folder(ORG, 'f')?.purpose).toBe('Old')
    expect(events).toEqual(['Purpose can be up to 500 characters.'])
  })

  it('checks a purpose as the server does', () => {
    expect(purposeProblem('')).toBeNull()
    expect(purposeProblem(`  ${'é'.repeat(500)}  `)).toBeNull()
    expect(purposeProblem('é'.repeat(501))).toMatch(/500/)
    // Counted as stored (NFC): 500 letters typed as letter plus accent.
    expect(purposeProblem('e\u0301'.repeat(500))).toBeNull()
    expect(purposeProblem('e\u0301'.repeat(501))).toMatch(/500/)
    expect(purposeProblem('a\nb')).toMatch(/one line/)
  })

  it('gives every item the nearest tag up its folders', () => {
    const folders = new Map<string, FolderRow>([
      [HOME, home],
      ['a', folderRow('a', 'A', HOME, { tag: 'non_ai' })],
      ['b', folderRow('b', 'B', 'a', { tag: 'ai' })],
      ['c', folderRow('c', 'C', 'b')],
      ['d', folderRow('d', 'D')],
    ])
    const pages = new Map<string, PageMetaRow>([
      ['p1', pageRow('p1', 'in A', 'a')],
      ['p2', pageRow('p2', 'in C', 'c')],
      ['p3', { ...pageRow('p3', 'own', 'c'), tag: 'non_ai' }],
      ['p4', pageRow('p4', 'in D', 'd')],
    ])
    const t = buildTree(
      { workspaceId: WS, homeFolderId: HOME, folderIds: [...folders.keys()], pageIds: [...pages.keys()] },
      (id) => folders.get(id),
      (id) => pages.get(id),
    )
    const tags = (id: string) => t.children(id).map((n) => [n.name, n.tag])
    expect(tags(HOME)).toEqual([
      ['A', 'non_ai'],
      ['D', ''],
    ])
    expect(tags('a')).toEqual([
      ['B', 'ai'],
      ['in A', 'non_ai'],
    ])
    expect(tags('c')).toEqual([
      ['in C', 'ai'],
      ['own', 'non_ai'],
    ])
    expect(tags('d')).toEqual([['in D', '']])
  })
})

describe('tree model', () => {
  it('lists folders first, then pages, alphabetically ignoring case', () => {
    const f = (id: string, name: string, parentId = HOME): FolderRow => ({ id, workspaceId: WS, parentId, name, isHome: false, revision: 1, updatedAt: now })
    const rows = new Map<string, FolderRow>([
      [HOME, home],
      ['b', f('b', 'beta')],
      ['a', f('a', 'Alpha')],
      ['n', f('n', 'Nested', 'a')],
    ])
    const pages = new Map<string, PageMetaRow>([
      ['p1', pageRow('p1', 'zeta')],
      ['p2', pageRow('p2', 'Apple')],
      ['p3', pageRow('p3', 'inner', 'n')],
    ])
    const t = buildTree(
      { workspaceId: WS, homeFolderId: HOME, folderIds: [...rows.keys()], pageIds: [...pages.keys()] },
      (id) => rows.get(id),
      (id) => pages.get(id),
    )
    expect(t.children(HOME).map((n) => n.name)).toEqual(['Alpha', 'beta', 'Apple', 'zeta'])
    expect(t.children('n').map((n) => [n.name, n.depth])).toEqual([['inner', 2]])
    expect(t.path('n')).toEqual(['Alpha', 'Nested'])
    expect(t.path(HOME)).toEqual([])
  })

  it('copies the text of a tree without Markdown', () => {
    const d: Doc = {
      schemaVersion: 1,
      content: [
        { type: 'heading', attrs: { id: 'h', level: 1 }, content: [{ type: 'text', text: 'Title', marks: [{ type: 'bold' }] }] },
        {
          type: 'bulletList',
          attrs: { id: 'l' },
          content: [{ type: 'listItem', attrs: { id: 'i' }, content: [{ type: 'paragraph', attrs: { id: 'p' }, content: [{ type: 'text', text: 'one' }] }] }],
        },
      ],
    }
    expect(docText(d)).toBe('Title\none')
  })
})

describe('the tag a folder passes on', () => {
  it('is its own, else the nearest one above it', () => {
    const f = (id: string, parentId: string | null, tag?: 'ai' | 'non_ai'): FolderRow => ({ id, workspaceId: WS, parentId, name: id, isHome: !parentId, tag, revision: 1, updatedAt: now })
    const folders = new Map<string, FolderRow>([
      [HOME, f(HOME, null)],
      ['a', f('a', HOME, 'ai')],
      ['b', f('b', 'a')],
      ['c', f('c', HOME)],
    ])
    const t = buildTree({ workspaceId: WS, homeFolderId: HOME, folderIds: [...folders.keys()], pageIds: [] }, (id) => folders.get(id), () => undefined)
    expect([t.tagOf('b'), t.tagOf('a'), t.tagOf('c'), t.tagOf(HOME)]).toEqual(['ai', 'ai', '', ''])
  })
})
