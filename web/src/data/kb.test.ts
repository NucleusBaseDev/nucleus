import { QueryClient, QueryObserver } from '@tanstack/react-query'
import { describe, expect, it, vi } from 'vitest'
import type { Doc } from '../editor/schema/model'
import { ApiError } from './client'
import { KbData, docText, kbErrorCopy, kbKeys, purposeProblem, type FolderRow, type PageContent, type PageMetaRow, type TreeIds } from './kb'
import { HTML_BLOCK_TOO_LARGE } from './issues'
import { buildTree } from './kbHooks'
import { MemoryOutbox } from './outbox'
import { boundedStorage, CommandQueue, type TabLocks, type Transport } from './queue'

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
  it('exports divergent same-user copies and tombstones them only after confirmation', async () => {
    const outbox = new MemoryOutbox()
    const row = { commandId: 'divergent', seq: 1, generation: 1, userId: 'u', tabId: 'closed', orgId: ORG, name: 'edit', target: 'item', deps: [], payload: { text: 'indexed copy' }, state: 'queued' as const }
    await outbox.put(row)
    outbox.protect({ ...row, payload: { text: 'backup copy' } })
    const foreign = { ...row, commandId: 'foreign', userId: 'other' }
    await outbox.put(foreign)
    outbox.protect({ ...foreign, payload: { text: 'private' } })
    const s = setup(outbox)
    await s.kb.start('u')
    expect(s.kb.queue.storageFailed).toBe(true)
    const pairs = await s.kb.queue.divergentCopies()
    expect(pairs).toHaveLength(1)
    expect(JSON.stringify(pairs)).toContain('backup copy')
    expect(JSON.stringify(pairs)).toContain('indexed copy')
    expect(JSON.stringify(pairs)).not.toContain('private')
    const changed = structuredClone(pairs)
    changed[0].backup.payload = { text: 'different after download' }
    await expect(s.kb.queue.discardDownloadedDivergent(changed)).rejects.toThrow('copies changed')
    expect(outbox.rows.has('divergent')).toBe(true)
    await s.kb.queue.discardDownloadedDivergent(pairs)
    await s.kb.queue.idle()
    expect(outbox.rows.has('divergent')).toBe(false)
    expect(outbox.protectedRows.has('divergent')).toBe(false)
    expect(outbox.rows.get('foreign')?.userId).toBe('other')
    expect(outbox.protectedRows.get('foreign')?.userId).toBe('other')
    expect(s.calls).toHaveLength(0)
  })

  it('does not reuse an earlier user’s pending adoption for a new session', async () => {
    const outbox = new MemoryOutbox()
    const all = outbox.all.bind(outbox)
    let release!: (rows: Awaited<ReturnType<typeof all>>) => void
    const pending = new Promise<Awaited<ReturnType<typeof all>>>((resolve) => { release = resolve })
    let reads = 0
    outbox.all = () => ++reads === 1 ? pending : all()
    await outbox.put({ commandId: 'next', seq: 1, userId: 'other', tabId: 'closed', orgId: ORG, name: 'edit', target: 'item', deps: [], payload: {}, state: 'queued' })
    const transport = vi.fn(async () => ({}))
    const queue = new CommandQueue({ outbox, transport, tabId: 'tab' })
    const first = queue.start('u')
    await Promise.resolve()
    await queue.switchSession()
    await queue.start('other')
    expect(reads).toBeGreaterThanOrEqual(2)
    expect(transport).toHaveBeenCalledOnce()
    release([])
    await first
    await queue.clear()
  })

  it('preserves another user’s commands and conflicts on sign-out', async () => {
    const outbox = new MemoryOutbox()
    const foreign = { commandId: 'foreign', seq: 1, userId: 'other', tabId: 'closed', orgId: ORG, name: 'edit', target: 'item', deps: [], payload: {}, state: 'queued' as const }
    await outbox.put(foreign)
    outbox.protect(foreign)
    await outbox.putConflict({ pageId: 'foreign-page', orgId: ORG, userId: 'other', latest: null, latestRevision: 1, local: 'private' })
    const s = setup(outbox)
    await s.kb.start('u')
    await s.kb.clear()
    expect(outbox.rows.has('foreign')).toBe(true)
    expect(outbox.protectedRows.has('foreign')).toBe(true)
    expect(outbox.conflictRows.has('foreign-page')).toBe(true)
  })

  it('serializes late conflict writes behind session changes', async () => {
    vi.useFakeTimers()
    try {
      const outbox = new MemoryOutbox()
      const queue = new CommandQueue({ outbox, transport: vi.fn(async () => ({})), tabId: 'tab' })
      await queue.start('u')
      let release!: () => void
      const gate = new Promise<void>((resolve) => { release = resolve })
      const old = queue.trackConflictWrite(async () => { await gate; await outbox.putConflict({ pageId: 'item', orgId: ORG, userId: 'u', latest: null, latestRevision: 1, local: 'old' }) }).catch(() => undefined)
      await Promise.resolve()
      const switching = queue.switchSession()
      await vi.advanceTimersByTimeAsync(3000)
      await switching
      await queue.start('other')
      const next = queue.trackConflictWrite(() => outbox.putConflict({ pageId: 'item', orgId: ORG, userId: 'other', latest: null, latestRevision: 2, local: 'new' }))
      release()
      await Promise.all([old, next])
      expect(outbox.conflictRows.get('item')).toMatchObject({ userId: 'other', local: 'new' })
      await queue.clear()
    } finally { vi.useRealTimers() }
  })

  it('bounds sign-out while a conflict write stalls, and finishes clearing before the next session loads', async () => {
    vi.useFakeTimers()
    try {
      const s = setup()
      await s.kb.start('u')
      let release!: () => void
      const gate = new Promise<void>((resolve) => { release = resolve })
      const write = s.kb.queue.trackConflictWrite(async () => {
        await gate
        await s.outbox.putConflict({ pageId: 'item', orgId: ORG, userId: 'u', latest: null, latestRevision: 1, local: 'old' })
      }).catch(() => undefined)
      await Promise.resolve()
      const clearing = s.kb.clear()
      const restarting = s.kb.start('u')
      await vi.advanceTimersByTimeAsync(3000)
      await Promise.all([clearing, restarting, write])
      expect(s.kb.queue.storageFailed).toBe(true)
      release()
      await vi.advanceTimersByTimeAsync(0)
      await vi.advanceTimersByTimeAsync(0)
      expect(s.outbox.conflictRows.size).toBe(0)
      expect(s.kb.staleOf('item')).toBeUndefined()
    } finally { vi.useRealTimers() }
  })

  it('bounds a stalled storage operation', async () => {
    vi.useFakeTimers()
    try {
      const result = boundedStorage(new Promise<never>(() => {}))
      const failure = expect(result).rejects.toThrow('storage read timed out')
      await vi.advanceTimersByTimeAsync(3000)
      await failure
    } finally { vi.useRealTimers() }
  })

  it.each(['page', 'issue'] as const)('protects later edits to a legacy %s conflict without replaying them', async (kind) => {
    const outbox = new MemoryOutbox()
    await outbox.putConflict({ pageId: kind === 'page' ? 'item' : 'issue:item', orgId: ORG, userId: 'u', latest: doc('theirs'), latestRevision: 3, local: doc('older') })
    const held = new Set<string>()
    const a = setup(outbox, { locks: fakeLocks(held), tabId: 'editing-legacy' })
    await a.kb.start('u')
    if (kind === 'page') a.kb.updateStaleContent(ORG, 'item', doc('later'))
    else a.kb.issues.updateStaleDescription(ORG, 'item', doc('later'))
    expect([...outbox.protectedRows.values()][0]).toMatchObject({ state: 'conflict', payload: { content: doc('later') } })
    await a.kb.queue.idle()
    held.delete('nucleus-tab:editing-legacy')
    const b = setup(outbox, { locks: fakeLocks(held), tabId: 'reopen-legacy' })
    await b.kb.start('u')
    expect((kind === 'page' ? b.kb : b.kb.issues).staleOf('item')?.local).toEqual(doc('later'))
    expect(b.calls).toHaveLength(0)
  })

  it.each(['page', 'issue'] as const)('preserves buffered and later %s edits through conflict persistence and reopening', async (kind) => {
    const outbox = new MemoryOutbox()
    const held = new Set<string>()
    const a = setup(outbox, { locks: fakeLocks(held), tabId: 'editing' })
    await a.kb.start('u')
    if (kind === 'page') seedPage(a, 'item', 'P', 2)
    const data = kind === 'page' ? a.kb : a.kb.issues
    let buffered: Doc | undefined = doc('buffered before stale')
    data.registerEditorSnapshot('item', () => buffered)
    if (kind === 'page') a.kb.updateContent(ORG, 'item', doc('sent'))
    else a.kb.issues.updateDescription(ORG, 'item', doc('sent'))
    if (kind === 'page') a.kb.updateContent(ORG, 'item', doc('older queued edit'))
    else a.kb.issues.updateDescription(ORG, 'item', doc('older queued edit'))
    const put = outbox.putConflict.bind(outbox)
    let release!: () => void
    const gate = new Promise<void>((resolve) => { release = resolve })
    outbox.putConflict = async (conflict) => { await gate; await put(conflict) }
    a.calls[0].reject(new ApiError(409, 'stale_revision', 'stale', { contentRevision: 3, content: doc('theirs') }))
    await tick()
    expect(data.staleOf('item')?.local).toEqual(doc('buffered before stale'))
    buffered = undefined
    if (kind === 'page') a.kb.updateStaleContent(ORG, 'item', doc('typed while storing'))
    else a.kb.issues.updateStaleDescription(ORG, 'item', doc('typed while storing'))
    release()
    await tick()
    expect(data.staleOf('item')?.local).toEqual(doc('typed while storing'))
    const keep = a.calls.find((call) => call.name === 'history.KeepAsVersion')!
    expect(keep.payload.content).toEqual(doc('typed while storing'))
    if (kind === 'page') a.kb.updateStaleContent(ORG, 'item', doc('typed after storing'))
    else a.kb.issues.updateStaleDescription(ORG, 'item', doc('typed after storing'))
    keep.resolve({ version: { id: 'v', number: 7, kind: 'kept_unsaved' } })
    await tick()
    expect(data.staleOf('item')?.local).toEqual(doc('typed after storing'))
    expect(data.staleOf('item')?.kept).toBeUndefined()
    expect(data.keepStale(ORG, 'item')).toBe(true)
    const latestKeep = a.calls.filter((call) => call.name === 'history.KeepAsVersion').at(-1)!
    expect(latestKeep.payload.content).toEqual(doc('typed after storing'))
    expect(latestKeep.payload.baseContentRevision).toBe(kind === 'page' ? 2 : 0)
    latestKeep.resolve({ version: { id: 'v2', number: 8, kind: 'kept_unsaved' } })
    await tick()
    expect([...outbox.protectedRows.values()].some((e) => e.state === 'conflict' && (e.payload as { content?: Doc }).content?.content[0]?.content?.[0]?.text === 'typed after storing')).toBe(true)
    await a.kb.queue.idle()
    held.delete('nucleus-tab:editing')
    const b = setup(outbox, { locks: fakeLocks(held), tabId: 'reopened' })
    await b.kb.start('u')
    expect((kind === 'page' ? b.kb : b.kb.issues).staleOf('item')?.local).toEqual(doc('typed after storing'))
    expect(b.calls).toHaveLength(0)
  })

  it.each(['page', 'issue'] as const)('keeps later %s edits when conflict storage fails', async (kind) => {
    const s = setup()
    await s.kb.start('u')
    if (kind === 'page') seedPage(s, 'item', 'P', 2)
    const data = kind === 'page' ? s.kb : s.kb.issues
    let buffered: Doc | undefined = doc('buffered')
    data.registerEditorSnapshot('item', () => buffered)
    if (kind === 'page') s.kb.updateContent(ORG, 'item', doc('sent'))
    else s.kb.issues.updateDescription(ORG, 'item', doc('sent'))
    const put = s.outbox.putConflict.bind(s.outbox)
    s.outbox.putConflict = async () => { throw new Error('storage full') }
    s.calls[0].reject(new ApiError(409, 'stale_revision', 'stale', { contentRevision: 3, content: doc('theirs') }))
    await tick()
    buffered = undefined
    if (kind === 'page') s.kb.updateStaleContent(ORG, 'item', doc('later'))
    else s.kb.issues.updateStaleDescription(ORG, 'item', doc('later'))
    expect(data.staleOf('item')?.local).toEqual(doc('later'))
    expect([...s.outbox.protectedRows.values()][0].payload.content).toEqual(doc('later'))
    data.reloadStale(ORG, 'item')
    expect(data.staleOf('item')?.local).toEqual(doc('later'))
    s.outbox.putConflict = put
    await s.kb.retryStorage()
    expect(s.calls).toHaveLength(2)
    if (kind === 'page') s.kb.updateStaleContent(ORG, 'item', doc('during retry'))
    else s.kb.issues.updateStaleDescription(ORG, 'item', doc('during retry'))
    s.calls[1].reject(new ApiError(409, 'stale_revision', 'stale', { contentRevision: 3, content: doc('theirs') }))
    await tick()
    expect(data.staleOf('item')?.local).toEqual(doc('during retry'))
    expect([...s.outbox.protectedRows.values()][0].payload.content).toEqual(doc('during retry'))
  })

  it.each(['page', 'issue'] as const)('isolates a pending %s conflict when the user changes', async (kind) => {
    const s = setup()
    await s.kb.start('u')
    if (kind === 'page') seedPage(s, 'item', 'P', 2)
    if (kind === 'page') s.kb.updateContent(ORG, 'item', doc('mine'))
    else s.kb.issues.updateDescription(ORG, 'item', doc('mine'))
    const put = s.outbox.putConflict.bind(s.outbox)
    let release!: () => void
    const gate = new Promise<void>((resolve) => { release = resolve })
    s.outbox.putConflict = async (conflict) => { await gate; await put(conflict) }
    s.calls[0].reject(new ApiError(409, 'stale_revision', 'stale', { contentRevision: 3, content: doc('theirs') }))
    await tick()
    const switching = s.kb.start('other')
    release()
    await switching
    await tick()
    expect((kind === 'page' ? s.kb : s.kb.issues).staleOf('item')).toBeUndefined()
    expect(s.calls.map((call) => call.name)).toEqual([kind === 'page' ? 'kb.UpdatePageContent' : 'issues.UpdateDescription'])
    expect(s.kb.queue.entries()).toHaveLength(0)
  })

  it.each(['page', 'issue'] as const)('finishes clearing an old %s conflict before signing in again', async (kind) => {
    const s = setup()
    await s.kb.start('u')
    if (kind === 'page') seedPage(s, 'item', 'P', 2)
    if (kind === 'page') s.kb.updateContent(ORG, 'item', doc('mine'))
    else s.kb.issues.updateDescription(ORG, 'item', doc('mine'))
    const put = s.outbox.putConflict.bind(s.outbox)
    let release!: () => void
    const gate = new Promise<void>((resolve) => { release = resolve })
    s.outbox.putConflict = async (conflict) => { await gate; await put(conflict) }
    s.calls[0].reject(new ApiError(409, 'stale_revision', 'stale', { contentRevision: 3, content: doc('theirs') }))
    await tick()
    const clearing = s.kb.clear()
    const restarting = s.kb.start('u')
    release()
    await Promise.all([clearing, restarting])
    expect((kind === 'page' ? s.kb : s.kb.issues).staleOf('item')).toBeUndefined()
    expect(s.kb.queue.entries()).toHaveLength(0)
    expect(s.outbox.conflictRows.size).toBe(0)
    expect(s.calls).toHaveLength(1)
  })

  it.each(['page', 'issue'] as const)('waits for a %s kept-version record before clearing a session', async (kind) => {
    const s = setup()
    await s.kb.start('u')
    if (kind === 'page') seedPage(s, 'item', 'P', 2)
    if (kind === 'page') s.kb.updateContent(ORG, 'item', doc('mine'))
    else s.kb.issues.updateDescription(ORG, 'item', doc('mine'))
    s.calls[0].reject(new ApiError(409, 'stale_revision', 'stale', { contentRevision: 3, content: doc('theirs') }))
    await tick()
    const put = s.outbox.putConflict.bind(s.outbox)
    let release!: () => void
    const gate = new Promise<void>((resolve) => { release = resolve })
    s.outbox.putConflict = async (conflict) => { await gate; await put(conflict) }
    s.calls[1].resolve({ version: { id: 'v', number: 7, kind: 'kept_unsaved' } })
    await tick()
    const clearing = s.kb.clear()
    const restarting = s.kb.start('u')
    release()
    await Promise.all([clearing, restarting])
    expect(s.outbox.conflictRows.size).toBe(0)
    expect((kind === 'page' ? s.kb : s.kb.issues).staleOf('item')).toBeUndefined()
  })
  it('times out stalled adoption and retries without replaying an uncertain copy', async () => {
    vi.useFakeTimers()
    try {
      const outbox = new MemoryOutbox()
      const all = outbox.all.bind(outbox)
      outbox.all = () => new Promise(() => {})
      const transport = vi.fn(async () => ({}))
      const queue = new CommandQueue({ outbox, transport, tabId: 'new' })
      const start = queue.start('u')
      await vi.advanceTimersByTimeAsync(3000)
      await start
      expect(queue.storageFailed).toBe(true)
      expect(transport).not.toHaveBeenCalled()
      outbox.all = all
      await queue.retryStorage()
      expect(queue.storageFailed).toBe(false)
      await queue.clear()
    } finally { vi.useRealTimers() }
  })

  it('exports only the signed-in user’s readable conflict records', async () => {
    const s = setup()
    await s.kb.start('u')
    await s.outbox.putConflict({ pageId: 'mine', orgId: ORG, userId: 'u', latest: doc('remote'), latestRevision: 2, local: doc('unsaved') })
    await s.outbox.putConflict({ pageId: 'theirs', orgId: ORG, userId: 'other', latest: doc('remote'), latestRevision: 2, local: doc('secret') })
    const copies = await s.kb.queue.recoveryCopies()
    expect(copies).toEqual([{ source: 'conflict', entry: expect.objectContaining({ pageId: 'mine', local: doc('unsaved') }) }])
  })

  it('does not schedule conflict work after sign-out during persistence', async () => {
    const s = setup()
    await s.kb.start('u')
    seedPage(s, 'p1', 'P', 2)
    s.kb.updateContent(ORG, 'p1', doc('mine'))
    const put = s.outbox.putConflict.bind(s.outbox)
    let release!: () => void
    const gate = new Promise<void>((resolve) => { release = resolve })
    s.outbox.putConflict = async (c) => { await gate; await put(c) }
    s.calls[0].reject(new ApiError(409, 'stale_revision', 'stale', { contentRevision: 3, content: doc('theirs') }))
    await tick()
    const clearing = s.kb.clear()
    release()
    await clearing
    await tick()
    expect(s.kb.staleOf('p1')).toBeUndefined()
    expect(s.outbox.conflictRows.size).toBe(0)
    expect(s.calls.map((c) => c.name)).toEqual(['kb.UpdatePageContent'])
  })
  it('keeps a deletion marker through a delayed delete so a reopened tab cannot replay a dropped command', async () => {
    const outbox = new MemoryOutbox()
    const held = new Set<string>()
    const a = setup(outbox, { locks: fakeLocks(held), tabId: 'closing' })
    await a.kb.start('u')
    a.kb.queue.pause()
    const entry = a.kb.queue.enqueue({ orgId: ORG, name: 'edit', target: 'p', payload: { text: 'discarded' } })
    a.kb.queue.protectTarget('p')
    await a.kb.queue.idle()
    const remove = outbox.delete.bind(outbox)
    let release!: () => void
    const delayed = new Promise<void>((resolve) => { release = resolve })
    outbox.delete = async (id) => { await delayed; await remove(id) }
    a.kb.queue.drop((e) => e.commandId === entry.commandId)
    expect(outbox.deletionRows.has(entry.commandId)).toBe(true)
    held.delete('nucleus-tab:closing')
    const b = setup(outbox, { locks: fakeLocks(held), tabId: 'reopened' })
    await b.kb.start('u')
    expect(b.calls).toHaveLength(0)
    expect(b.kb.queue.entries()).toHaveLength(0)
    release()
    await Promise.all([a.kb.queue.idle(), b.kb.queue.idle()])
    expect(outbox.rows.has(entry.commandId)).toBe(false)
    expect(outbox.protectedRows.has(entry.commandId)).toBe(false)
  })

  it('retries a failed acknowledged deletion without rewriting the command', async () => {
    const s = setup()
    await s.kb.start('u')
    const remove = s.outbox.delete.bind(s.outbox)
    let fail = true
    s.outbox.delete = async (id) => { if (fail) throw new Error('blocked'); await remove(id) }
    const entry = s.kb.queue.enqueue({ orgId: ORG, name: 'edit', target: 'p', payload: {} })
    s.kb.queue.protectTarget('p')
    ack(s.calls[0], {})
    await tick()
    await s.kb.queue.idle()
    expect(s.kb.queue.storageFailed).toBe(true)
    expect(s.outbox.deletionRows.has(entry.commandId)).toBe(true)
    fail = false
    await s.kb.queue.retryStorage()
    expect(s.kb.queue.storageFailed).toBe(false)
    expect(s.outbox.rows.has(entry.commandId)).toBe(false)
    expect(s.outbox.protectedRows.has(entry.commandId)).toBe(false)
    expect(s.outbox.deletionRows.has(entry.commandId)).toBe(false)
  })

  it('only exposes damaged copies with same-user durable ownership and refuses changed copies', async () => {
    const outbox = new MemoryOutbox() as MemoryOutbox & { damaged: () => { commandId: string; raw: string }[]; removeDamaged: (b: { commandId: string; raw: string }) => void }
    const damaged = [{ commandId: 'own', raw: '{mine' }, { commandId: 'foreign', raw: '{theirs' }, { commandId: 'unknown', raw: '{?' }]
    outbox.damaged = () => damaged.map((b) => ({ ...b }))
    outbox.removeDamaged = (b) => { damaged.splice(damaged.findIndex((d) => d.commandId === b.commandId), 1) }
    const s = setup(outbox)
    await s.kb.start('u')
    const own = s.kb.queue.enqueue({ orgId: ORG, name: 'edit', target: 'p', payload: {} })
    await s.kb.queue.idle()
    const row = outbox.rows.get(own.commandId)!
    outbox.rows.set('own', { ...row, commandId: 'own' })
    outbox.rows.set('foreign', { ...row, commandId: 'foreign', userId: 'other' })
    const copies = await s.kb.queue.damagedBackups()
    expect(copies).toEqual([{ commandId: 'own', raw: '{mine', entry: expect.objectContaining({ commandId: 'own', userId: 'u' }) }])
    damaged[0].raw = '{changed'
    await expect(s.kb.queue.removeDownloadedDamaged(copies)).rejects.toThrow('changed')
    expect(damaged).toHaveLength(3)
  })

  it.each(['missing', 'stale'] as const)('recovers a close-time backup when the IndexedDB copy is %s', async (copy) => {
    const outbox = new MemoryOutbox()
    const held = new Set<string>()
    const a = setup(outbox, { locks: fakeLocks(held), tabId: 'closing' })
    await a.kb.start('u')
    seedPage(a, 'p1', 'P', 4)
    a.kb.updateContent(ORG, 'p1', doc('large pending edit'), { keepalive: true })
    const first = a.calls[0]
    expect(first.payload).toMatchObject({ baseContentRevision: 4, content: doc('large pending edit') })
    expect(outbox.protectedRows.get(first.commandId)?.sent).toEqual(first.payload)

    await a.kb.queue.idle()
    if (copy === 'missing') outbox.rows.clear()
    else outbox.rows.set(first.commandId, { ...outbox.rows.get(first.commandId)!, generation: 1, payload: { content: doc('old') } })
    held.delete('nucleus-tab:closing')
    const b = setup(outbox, { locks: fakeLocks(held), tabId: 'reopened' })
    await b.kb.start('u')
    expect(b.calls).toHaveLength(1)
    expect(b.calls[0]).toMatchObject({ commandId: first.commandId, payload: first.payload })
    ack(b.calls[0], meta('p1', 5, 5))
    await tick()
    expect(outbox.protectedRows.size).toBe(0)
  })

  it('exports live edits and protects commands from previously visited items', async () => {
    const s = setup()
    await s.kb.start('u')
    s.kb.queue.pause()
    s.outbox.put = async () => { throw new Error('storage full') }
    s.outbox.protect = () => { throw new Error('storage full') }
    s.kb.queue.enqueue({ orgId: ORG, name: 'edit', target: 'old-page', payload: { text: 'unsaved' } })
    await s.kb.queue.idle()
    expect((await s.kb.queue.recoveryCopies()).some((c) => c.source === 'memory' && c.entry.target === 'old-page')).toBe(true)
    expect(s.kb.queue.protectTarget('current-page')).toBe(false)
  })

  it('keeps a failed write warning when another command is stored', async () => {
    const s = setup()
    await s.kb.start('u')
    s.kb.queue.pause()
    const put = s.outbox.put.bind(s.outbox)
    s.outbox.put = async (e) => { if (e.target === 'bad') throw new Error('quota'); await put(e) }
    s.kb.queue.enqueue({ orgId: ORG, name: 'edit', target: 'bad', payload: {} })
    s.kb.queue.enqueue({ orgId: ORG, name: 'edit', target: 'good', payload: {} })
    await s.kb.queue.idle()
    expect(s.kb.queue.storageFailed).toBe(true)
    s.outbox.put = put
    await s.kb.queue.retryStorage()
    expect(s.kb.queue.storageFailed).toBe(false)
  })

  it('reloads unreadable page and issue conflicts on storage retry', async () => {
    const s = setup()
    await s.outbox.putConflict({ pageId: 'p1', orgId: ORG, userId: 'u', latest: doc('theirs'), latestRevision: 2, local: doc('mine') })
    await s.outbox.putConflict({ pageId: 'issue:i1', orgId: ORG, userId: 'u', latest: doc('theirs'), latestRevision: 2, local: doc('mine') })
    const conflicts = s.outbox.conflicts.bind(s.outbox)
    s.outbox.conflicts = async () => { throw new Error('unavailable') }
    await s.kb.start('u')
    expect(s.kb.queue.storageFailed).toBe(true)
    s.outbox.conflicts = conflicts
    await s.kb.retryStorage()
    expect(s.kb.staleOf('p1')?.local).toEqual(doc('mine'))
    expect(s.kb.issues.staleOf('i1')?.local).toEqual(doc('mine'))
    expect(s.kb.queue.storageFailed).toBe(false)
  })

  it('retains both copies and pauses recovery when an IndexedDB read fails', async () => {
    const outbox = new MemoryOutbox()
    const held = new Set<string>()
    const a = setup(outbox, { locks: fakeLocks(held), tabId: 'closing' })
    await a.kb.start('u')
    seedPage(a, 'p1', 'P', 4)
    a.kb.updateContent(ORG, 'p1', doc('edit'), { keepalive: true })
    await a.kb.queue.idle()
    held.delete('nucleus-tab:closing')
    const all = outbox.all.bind(outbox)
    outbox.all = async () => { throw new Error('IDB blocked') }
    const b = setup(outbox, { locks: fakeLocks(held), tabId: 'reopened' })
    await b.kb.start('u')
    expect(b.calls).toHaveLength(0)
    expect(b.kb.queue.storageFailed).toBe(true)
    expect(outbox.protectedRows.size).toBe(1)
    expect(outbox.rows.size).toBe(1)
    const copies = await b.kb.queue.recoveryCopies()
    expect(copies).toHaveLength(1)
    expect(copies[0]).toMatchObject({ source: 'backup', entry: { commandId: a.calls[0].commandId } })
    b.kb.queue.enqueue({ orgId: ORG, name: 'other', target: 'other', payload: {} })
    expect(b.calls).toHaveLength(0)
    outbox.all = all
    await b.kb.queue.retryStorage()
    expect(b.calls.some((c) => c.commandId === a.calls[0].commandId)).toBe(true)
    expect(b.kb.queue.storageFailed).toBe(false)
  })

  it('does not choose between divergent copies with the same generation', async () => {
    const outbox = new MemoryOutbox()
    const held = new Set<string>()
    const a = setup(outbox, { locks: fakeLocks(held), tabId: 'closing' })
    await a.kb.start('u')
    seedPage(a, 'p1', 'P', 4)
    a.kb.updateContent(ORG, 'p1', doc('edit'), { keepalive: true })
    await a.kb.queue.idle()
    const id = a.calls[0].commandId
    const stored = outbox.rows.get(id)!
    outbox.protectedRows.set(id, { ...stored, payload: { content: doc('different') } })
    held.delete('nucleus-tab:closing')
    const b = setup(outbox, { locks: fakeLocks(held), tabId: 'reopened' })
    let notifiedOfAmbiguity = false
    b.kb.queue.subscribe(() => { if (b.kb.queue.storageFailed) notifiedOfAmbiguity = true })
    await b.kb.start('u')
    expect(b.calls).toHaveLength(0)
    expect(b.kb.queue.storageFailed).toBe(true)
    expect(notifiedOfAmbiguity).toBe(true)
    expect(outbox.rows.has(id) && outbox.protectedRows.has(id)).toBe(true)
    const copies = await b.kb.queue.recoveryCopies()
    expect(copies.map((c) => c.source)).toEqual(['backup', 'outbox'])
    expect(copies[0].source === 'backup' && copies[1].source === 'outbox' && copies[0].entry.payload !== copies[1].entry.payload).toBe(true)
    outbox.protectedRows.set('other', { ...stored, commandId: 'other', userId: 'another-user' })
    expect((await b.kb.queue.recoveryCopies()).every((c) => c.entry.userId === 'u')).toBe(true)
  })

  it('recovers equal-generation copies that differ only in transient retry state', async () => {
    const outbox = new MemoryOutbox()
    const held = new Set<string>()
    const a = setup(outbox, { locks: fakeLocks(held), tabId: 'closing' })
    await a.kb.start('u')
    seedPage(a, 'p1', 'P', 4)
    a.kb.updateContent(ORG, 'p1', doc('offline edit'))
    a.calls[0].reject(new Error('offline'))
    await Promise.resolve()
    await a.kb.queue.idle()
    const id = a.calls[0].commandId
    expect(outbox.rows.get(id)?.state).toBe('inflight')
    expect(a.kb.queue.entries()[0].state).toBe('retrying')
    a.kb.queue.protectTarget('p1')
    expect(outbox.protectedRows.get(id)?.state).toBe('retrying')
    a.kb.queue.pause()
    held.delete('nucleus-tab:closing')
    const b = setup(outbox, { locks: fakeLocks(held), tabId: 'reopened' })
    await b.kb.start('u')
    expect(b.kb.queue.storageFailed).toBe(false)
    expect(b.calls).toHaveLength(1)
    expect(b.calls[0]).toMatchObject({ commandId: id, payload: a.calls[0].payload })
  })

  it('chooses a newer IndexedDB command over an older close backup', async () => {
    const outbox = new MemoryOutbox()
    const held = new Set<string>()
    const a = setup(outbox, { locks: fakeLocks(held), tabId: 'closing' })
    await a.kb.start('u')
    seedPage(a, 'p1', 'P', 4)
    a.kb.updateContent(ORG, 'p1', doc('edit'), { keepalive: true })
    await a.kb.queue.idle()
    const id = a.calls[0].commandId
    const stored = outbox.rows.get(id)!
    outbox.protectedRows.set(id, { ...stored, generation: (stored.generation ?? 0) - 1, sent: { ...stored.sent, content: doc('old') } })
    held.delete('nucleus-tab:closing')
    const b = setup(outbox, { locks: fakeLocks(held), tabId: 'reopened' })
    await b.kb.start('u')
    expect(b.calls[0].payload.content).toEqual(doc('edit'))
  })

  it('backs up an already in-flight edit when the tab is hidden', async () => {
    const s = setup()
    await s.kb.start('u')
    seedPage(s, 'p1', 'P', 4)
    s.kb.updateContent(ORG, 'p1', doc('in flight'))
    expect(s.outbox.protectedRows.size).toBe(0)
    s.kb.queue.protectTarget('p1')
    expect(s.outbox.protectedRows.get(s.calls[0].commandId)?.sent).toEqual(s.calls[0].payload)
  })

  it('backs up the full chain of queued create dependencies', async () => {
    const s = setup()
    const q = s.kb.queue
    q.enqueue({ orgId: ORG, name: 'parent', target: 'parent', create: true, payload: {} })
    q.enqueue({ orgId: ORG, name: 'folder', target: 'folder', deps: ['parent'], create: true, payload: {} })
    q.enqueue({ orgId: ORG, name: 'page', target: 'page', deps: ['folder'], create: true, payload: {} })
    q.enqueue({ orgId: ORG, name: 'edit', target: 'page', deps: ['page'], payload: {} })
    expect(q.protectTarget('page')).toBe(true)
    expect([...s.outbox.protectedRows.values()].map((e) => e.target)).toEqual(['parent', 'folder', 'page', 'page'])
  })

  it('retains rejected edits if conflict persistence fails', async () => {
    const s = setup()
    await s.kb.start('u')
    seedPage(s, 'p1', 'P', 2)
    s.kb.updateContent(ORG, 'p1', doc('mine'), { keepalive: true })
    const putConflict = s.outbox.putConflict.bind(s.outbox)
    s.outbox.putConflict = async () => { throw new Error('quota') }
    s.calls[0].reject(new ApiError(409, 'stale_revision', 'stale', { contentRevision: 3, content: doc('theirs') }))
    await tick()
    expect(s.kb.queue.storageFailed).toBe(true)
    expect(s.outbox.protectedRows.has(s.calls[0].commandId)).toBe(true)
    expect(s.kb.queue.entries().some((e) => e.commandId === s.calls[0].commandId)).toBe(true)
    expect(s.kb.staleOf('p1')?.persisting).toBe(true)
    s.kb.reloadStale(ORG, 'p1')
    expect(s.kb.staleOf('p1')).toBeDefined()
    s.outbox.putConflict = putConflict
    await s.kb.queue.retryStorage()
    expect(s.calls).toHaveLength(2)
    s.calls[1].reject(new ApiError(409, 'stale_revision', 'stale', { contentRevision: 3, content: doc('theirs') }))
    await tick()
    expect(s.outbox.conflictRows.get('p1')?.local).toEqual(doc('mine'))
    expect(s.kb.staleOf('p1')?.persisting).toBeUndefined()
  })

  it('keeps warning when another concurrent conflict is persisted', async () => {
    const s = setup()
    await s.kb.start('u')
    seedPage(s, 'p1', 'P', 2)
    seedPage(s, 'p2', 'P2', 2)
    s.kb.updateContent(ORG, 'p1', doc('one'))
    s.kb.updateContent(ORG, 'p2', doc('two'))
    const put = s.outbox.putConflict.bind(s.outbox)
    s.outbox.putConflict = async (c) => { if (c.pageId === 'p1') throw new Error('quota'); await put(c) }
    s.calls[0].reject(new ApiError(409, 'stale_revision', 'stale', { contentRevision: 3, content: doc('theirs') }))
    await tick()
    s.calls[1].reject(new ApiError(409, 'stale_revision', 'stale', { contentRevision: 3, content: doc('theirs') }))
    await tick()
    expect(s.outbox.conflictRows.has('p2')).toBe(true)
    expect(s.kb.queue.storageFailed).toBe(true)
    expect(s.kb.queue.entries().some((e) => e.target === 'p1')).toBe(true)
  })

  it('reports an unsuccessful close backup even if IndexedDB succeeds', async () => {
    const s = setup()
    await s.kb.start('u')
    seedPage(s, 'p1', 'P', 4)
    s.kb.updateContent(ORG, 'p1', doc('in flight'))
    s.outbox.protect = () => { throw new Error('quota exceeded') }
    expect(s.kb.queue.protectTarget('p1')).toBe(false)
    await s.kb.queue.idle()
    expect(s.kb.queue.protectTarget('p1')).toBe(false)
  })

  it('does not adopt a close backup while its original tab is still alive', async () => {
    const outbox = new MemoryOutbox()
    const held = new Set<string>()
    const a = setup(outbox, { locks: fakeLocks(held), tabId: 'A' })
    await a.kb.start('u')
    seedPage(a, 'p1', 'P', 4)
    a.kb.updateContent(ORG, 'p1', doc('unsent'), { keepalive: true })
    await a.kb.queue.idle()
    const b = setup(outbox, { locks: fakeLocks(held), tabId: 'B' })
    await b.kb.start('u')
    expect(b.calls).toHaveLength(0)
    expect(outbox.protectedRows.get(a.calls[0].commandId)?.tabId).toBe('A')
  })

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

    // Another user's commands never replay or disappear from storage.
    const c = setup(outbox)
    await c.kb.start('someone-else')
    await tick()
    expect(c.calls).toHaveLength(0)
    await c.kb.queue.idle()
    expect(outbox.rows.size).toBe(1)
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
    expect(s.kb.staleOf('p1')).toEqual({ latest: doc('theirs'), latestRevision: 3, local: doc('mine more'), baseRevision: 2 })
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

  // A read of the tree or a list re-ran the conflicted write, which
  // rebuilt its stale notice and lost the failed or finished keep-as-version,
  // so Retry stuck on a disabled "Saving…".
  it.each(['page', 'issue'] as const)('keeps the failed keep-as-version of a %s when a tree or list read replays the queue', async (kind) => {
    const s = setup()
    await s.kb.start('u')
    if (kind === 'page') seedPage(s, 'item', 'P', 2)
    if (kind === 'page') s.kb.updateContent(ORG, 'item', doc('mine'))
    else s.kb.issues.updateDescription(ORG, 'item', doc('mine'))
    await tick()
    s.calls[0].reject(new ApiError(409, 'stale_revision', 'stale', { contentRevision: 3, content: doc('theirs') }))
    await tick()
    expect(s.calls[1].name).toBe('history.KeepAsVersion')
    s.calls[1].reject(new ApiError(404, 'not_found', 'gone'))
    await tick()
    const data = kind === 'page' ? s.kb : s.kb.issues
    expect(data.staleOf('item')).toMatchObject({ keepFailed: true, local: doc('mine') })

    if (kind === 'page') {
      vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify({ workspaceId: WS, homeFolderId: HOME, folders: [home], pages: [] }), { status: 200 })))
      try {
        await s.qc.fetchQuery({ ...s.kb.treeQuery(ORG, WS), staleTime: 0 })
      } finally {
        vi.unstubAllGlobals()
      }
    } else {
      s.kb.issues.applyToday(ORG, [])
    }
    await tick()
    expect(data.staleOf('item')).toMatchObject({ keepFailed: true, local: doc('mine') })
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
    expect(b.kb.staleOf('p1')).toEqual({ latest: doc('theirs'), latestRevision: 3, local: doc('mine'), baseRevision: 2 })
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

  it('marks a page as a template at once, and puts a refused change back', async () => {
    const s = setup()
    await s.kb.start('u')
    seedPage(s, 'p1', 'Weekly')
    s.kb.setPageTemplate(ORG, 'p1', true)
    await tick()
    expect(s.calls[0]).toMatchObject({ name: 'kb.SetPageTemplate', payload: { orgId: ORG, pageId: 'p1', isTemplate: true } })
    expect(s.kb.pageMeta(ORG, 'p1')?.isTemplate).toBe(true)
    ack(s.calls[0], { ...meta('p1', 2, 1, 'Weekly'), isTemplate: true })
    await tick()
    expect(s.kb.pageMeta(ORG, 'p1')?.isTemplate).toBe(true)

    s.kb.setPageTemplate(ORG, 'p1', false)
    await tick()
    expect(s.kb.pageMeta(ORG, 'p1')?.isTemplate).toBe(false)
    s.calls[1].reject(new ApiError(403, 'forbidden', 'no'))
    await tick()
    expect(s.kb.pageMeta(ORG, 'p1')?.isTemplate).toBe(true)
  })

  it('keeps what the page read says about its AI tag, and reads it again after this tab’s own tag changes', async () => {
    const s = setup()
    await s.kb.start('u')
    seedPage(s, 'p1', 'Notes')
    const answers: unknown[] = [undefined, { taggedBy: 'vera' }, undefined]
    const fetch = vi.fn(async () => new Response(JSON.stringify({ ...meta('p1', 2, 1, 'Notes'), content: doc('start'), ai: answers.shift() }), { status: 200 }))
    vi.stubGlobal('fetch', fetch)
    const note = () => s.qc.getQueryData(kbKeys.pageAi(ORG, 'p1'))
    const observer = new QueryObserver(s.qc, { ...s.kb.pageQuery(ORG, 'p1'), refetchOnMount: 'always' })
    const stop = observer.subscribe(() => {})
    try {
      await vi.waitFor(() => expect(note()).toBeNull())
      expect(s.kb.pageMeta(ORG, 'p1')).not.toHaveProperty('ai')
      s.kb.setTag(ORG, 'page', 'p1', 'ai')
      await tick()
      ack(s.calls[0], { ...meta('p1', 2, 1, 'Notes'), tag: 'ai' })
      await vi.waitFor(() => expect(note()).toEqual({ taggedBy: 'vera' }))
      s.kb.removeTag(ORG, 'page', 'p1')
      await tick()
      ack(s.calls[1], { ...meta('p1', 3, 1, 'Notes'), tag: '' })
      await vi.waitFor(() => expect(note()).toBeNull())
      // A name has nothing to do with it.
      s.kb.renamePage(ORG, 'p1', 'Renamed')
      await tick()
      ack(s.calls[2], meta('p1', 4, 1, 'Renamed'))
      await tick()
      expect(fetch).toHaveBeenCalledTimes(3)
    } finally {
      stop()
      vi.unstubAllGlobals()
    }
  })

  it('reads a page made in an AI folder once the server has it, for who tagged the folder', async () => {
    const s = setup()
    await s.kb.start('u')
    const fetch = vi.fn(async (url: string) => new Response(JSON.stringify({ ...meta(url.split('/').pop()!, 1, 1, 'New'), content: doc('start'), ai: { taggedBy: 'vera' } }), { status: 200 }))
    vi.stubGlobal('fetch', fetch)
    const stops: (() => void)[] = []
    try {
      const make = async (effectiveTag: string) => {
        const id = s.kb.createPage(ORG, HOME, 'New')
        stops.push(new QueryObserver(s.qc, s.kb.pageQuery(ORG, id)).subscribe(() => {}))
        await tick()
        ack(s.calls.at(-1)!, { ...meta(id, 1, 1, 'New'), effectiveTag })
        await tick()
        await tick()
        return s.qc.getQueryData(kbKeys.pageAi(ORG, id))
      }
      expect(await make('')).toBeFalsy()
      expect(fetch).not.toHaveBeenCalled()
      expect(await make('ai')).toEqual({ taggedBy: 'vera' })
      expect(fetch).toHaveBeenCalledOnce()
    } finally {
      stops.forEach((stop) => stop())
      vi.unstubAllGlobals()
    }
  })

  it('creates a page from a template with no content of its own, and reads the server’s copy', async () => {
    const s = setup()
    await s.kb.start('u')
    seedPage(s, 'tpl', 'Retro')
    const copy = doc('copied')
    const fetch = vi.fn(async () => new Response(JSON.stringify({ ...meta('new', 1, 1, 'Retro'), isTemplate: false, content: copy }), { status: 200 }))
    vi.stubGlobal('fetch', fetch)
    try {
      const id = s.kb.createPage(ORG, HOME, 'Retro', { templateId: 'tpl', autoName: true })
      await tick()
      expect(s.calls[0]).toMatchObject({ name: 'kb.CreatePage', payload: { orgId: ORG, pageId: id, folderId: HOME, name: 'Retro', templateId: 'tpl' } })
      expect(s.calls[0].payload).not.toHaveProperty('content')
      expect(s.kb.pageMeta(ORG, id)).toMatchObject({ name: 'Retro', pending: true })
      // No optimistic content: the page waits for the server's copy.
      expect(s.qc.getQueryData(kbKeys.pageContent(ORG, id))).toBeUndefined()
      let read: PageContent | undefined
      const reading = s.qc.fetchQuery(s.kb.pageQuery(ORG, id)).then((r) => (read = r))
      await tick()
      await tick()
      expect(read).toBeUndefined()
      expect(fetch).not.toHaveBeenCalled()
      ack(s.calls[0], meta(id, 1, 1, 'Retro'))
      await reading
      expect(fetch).toHaveBeenCalledOnce()
      expect(read).toEqual({ content: copy, contentRevision: 1 })
    } finally {
      vi.unstubAllGlobals()
    }
  })

  it('does not hold a copy behind a failed command on its template', async () => {
    const s = setup(undefined, { maxServerRetries: 0 })
    await s.kb.start('u')
    seedPage(s, 'tpl', 'Retro')
    s.kb.renamePage(ORG, 'tpl', 'Retro 2')
    await tick()
    s.calls[0].reject(new ApiError(500, 'unavailable', 'boom'))
    await tick()
    expect(s.kb.failedFor('tpl')).toBeTruthy()
    const id = s.kb.createPage(ORG, HOME, 'Retro', { templateId: 'tpl' })
    await tick()
    expect(s.calls.at(-1)).toMatchObject({ name: 'kb.CreatePage', payload: { pageId: id, templateId: 'tpl' } })
    s.kb.discard(s.kb.failedFor('tpl')!.commandId)
    await tick()
    expect(s.kb.pageMeta(ORG, id)).toBeTruthy()

    // A template still being created: the copy waits for it.
    const tpl = s.kb.createPage(ORG, HOME, 'New template')
    const copy = s.kb.createPage(ORG, HOME, 'Copy', { templateId: tpl })
    await tick()
    expect(s.calls.some((c) => c.payload.pageId === copy)).toBe(false)
  })

  it('fails the page read when a create from a template is refused', async () => {
    const s = setup()
    await s.kb.start('u')
    const fetch = vi.fn()
    vi.stubGlobal('fetch', fetch)
    try {
      const events: string[] = []
      s.kb.onEvent((e) => e.kind === 'rejected' && events.push(e.message))
      const id = s.kb.createPage(ORG, HOME, 'Retro', { templateId: 'tpl' })
      await tick()
      const reading = s.qc.fetchQuery({ ...s.kb.pageQuery(ORG, id), retry: false })
      s.calls[0].reject(new ApiError(400, 'validation', 'no', { reason: 'not_template' }))
      await expect(reading).rejects.toMatchObject({ code: 'validation' })
      expect(fetch).not.toHaveBeenCalled()
      expect(events).toEqual(['That page is no longer a template.'])
    } finally {
      vi.unstubAllGlobals()
    }
  })

  it('lists confirmed templates by folder path, then name', () => {
    const f = (id: string, name: string, parentId: string): FolderRow => ({ ...home, id, name, parentId, isHome: false })
    const folders = new Map([home, f('a', 'Specs', HOME), f('b', 'inner', 'a')].map((r) => [r.id, r]))
    const pages = new Map(
      [
        { ...pageRow('p1', 'Zed', 'b'), isTemplate: true },
        { ...pageRow('p2', 'weekly'), isTemplate: true },
        { ...pageRow('p3', 'Alpha', 'a'), isTemplate: true },
        { ...pageRow('p4', 'Pending'), isTemplate: true, pending: true },
        pageRow('p5', 'Plain'),
      ].map((r) => [r.id, r]),
    )
    const t = buildTree(
      { workspaceId: WS, homeFolderId: HOME, folderIds: [...folders.keys()], pageIds: [...pages.keys()] },
      (id) => folders.get(id),
      (id) => pages.get(id),
    )
    expect(t.templates().map((x) => [x.name, x.path.join('/')])).toEqual([
      ['weekly', ''],
      ['Alpha', 'Specs'],
      ['Zed', 'Specs/inner'],
    ])
  })

  it('lists numbers in names by value: children and templates', () => {
    const f = (id: string, name: string, parentId: string): FolderRow => ({ ...home, id, name, parentId, isHome: false })
    const folders = new Map([home, f('a', '10 Release', HOME), f('b', '2 Plan', HOME)].map((r) => [r.id, r]))
    const pages = new Map(
      [
        { ...pageRow('p1', 'Step 10', 'a'), isTemplate: true },
        { ...pageRow('p2', 'Step 10', 'b'), isTemplate: true },
        { ...pageRow('p3', 'Step 9', 'b'), isTemplate: true },
        pageRow('p4', '01 Notes'),
        pageRow('p5', '1 Notes'),
      ].map((r) => [r.id, r]),
    )
    const t = buildTree(
      { workspaceId: WS, homeFolderId: HOME, folderIds: [...folders.keys()], pageIds: [...pages.keys()] },
      (id) => folders.get(id),
      (id) => pages.get(id),
    )
    expect(t.children(HOME).map((n) => n.name)).toEqual(['2 Plan', '10 Release', '1 Notes', '01 Notes'])
    expect(t.templates().map((x) => `${x.path.join('/')}/${x.name}`)).toEqual(['2 Plan/Step 9', '2 Plan/Step 10', '10 Release/Step 10'])
  })

  it('says when a page or one of its HTML blocks is too large', () => {
    expect(kbErrorCopy({ code: 'too_large' })).toBe('This page is too large to save.')
    expect(kbErrorCopy({ code: 'too_large', details: { reason: 'html_block' } })).toBe(HTML_BLOCK_TOO_LARGE)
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

  // Nothing observes most rows, so the default garbage collection
  // dropped them five minutes after the tree read while the tree's ids
  // stayed; the next render (opening a project) built an empty Home.
  it('keeps the rows a tree read seeds past the cache garbage collection', async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] })
    const qc = new QueryClient()
    const kb = new KbData(qc, { transport: fake().transport, outbox: new MemoryOutbox(), tabId: `tab-${++tabs}`, locks: null })
    const docs: FolderRow = { id: 'docs', workspaceId: WS, parentId: HOME, name: 'Docs', isHome: false, revision: 1, updatedAt: now }
    vi.stubGlobal('fetch', vi.fn(async () => new Response(JSON.stringify({ workspaceId: WS, homeFolderId: HOME, folders: [home, docs], pages: [pageRow('p1', 'Intro')] }), { status: 200 })))
    try {
      const ids = await qc.fetchQuery(kb.treeQuery(ORG, WS))
      await vi.advanceTimersByTimeAsync(6 * 60_000)
      const t = buildTree(ids, (id) => qc.getQueryData<FolderRow>(kbKeys.folder(ORG, id)), (id) => qc.getQueryData<PageMetaRow>(kbKeys.pageMeta(ORG, id)))
      expect(t.children(HOME).map((n) => n.name)).toEqual(['Docs', 'Intro'])
    } finally {
      vi.unstubAllGlobals()
      vi.useRealTimers()
    }
  })

  // A tree read answered before the create was committed, but received
  // after its acknowledgement, dropped the new row, and its rename field with it.
  it('keeps a folder and a page created while a tree read was under way', async () => {
    const s = setup()
    await s.kb.start('u')
    let answer!: (r: Response) => void
    vi.stubGlobal('fetch', vi.fn(() => new Promise<Response>((r) => { answer = r })))
    try {
      const folder = s.kb.createFolder(ORG, HOME, 'New folder', { autoName: true })
      const page = s.kb.createPage(ORG, HOME, 'Untitled', { autoName: true })
      const read = s.qc.fetchQuery({ ...s.kb.treeQuery(ORG, WS), staleTime: 0 })
      while (s.kb.queue.entries().length) {
        await tick()
        const c = s.calls.shift()
        if (c?.name === 'kb.CreateFolder') ack(c, { id: folder, workspaceId: WS, parentId: HOME, name: 'New folder', isHome: false, revision: 1, updatedAt: now })
        else if (c) ack(c, meta(page, 1, 1, 'Untitled'))
      }
      answer(new Response(JSON.stringify({ workspaceId: WS, homeFolderId: HOME, folders: [home], pages: [] }), { status: 200 }))
      await read
      expect(s.qc.getQueryData<TreeIds>(kbKeys.tree(ORG, WS))).toMatchObject({ folderIds: [HOME, folder], pageIds: [page] })

      // A read that starts later is the server's word: what it lacks is gone.
      const later = s.qc.fetchQuery({ ...s.kb.treeQuery(ORG, WS), staleTime: 0 })
      answer(new Response(JSON.stringify({ workspaceId: WS, homeFolderId: HOME, folders: [home], pages: [] }), { status: 200 }))
      await later
      expect(s.qc.getQueryData<TreeIds>(kbKeys.tree(ORG, WS))).toMatchObject({ folderIds: [HOME], pageIds: [] })
    } finally {
      vi.unstubAllGlobals()
    }
  })

  it('keeps a confirmed rename and move over an earlier tree response, then takes the next read', async () => {
    const s = setup()
    await s.kb.start('u')
    const folder = { ...home, id: 'f', parentId: HOME, name: 'Before', isHome: false }
    s.qc.setQueryData(kbKeys.folder(ORG, 'f'), folder)
    seedPage(s, 'p', 'Page')
    let answer!: (r: Response) => void
    vi.stubGlobal('fetch', vi.fn(() => new Promise<Response>((resolve) => { answer = resolve })))
    const read = () => s.qc.fetchQuery({ ...s.kb.treeQuery(ORG, WS), staleTime: 0 })
    const respond = (revision: number, name: string) => answer(Response.json({
      workspaceId: WS, homeFolderId: HOME, folders: [home, { ...folder, revision, name }], pages: [meta('p', revision, 1)],
    }))
    try {
      const earlier = read()
      s.kb.renameFolder(ORG, 'f', 'After')
      s.kb.movePage(ORG, 'p', 'f')
      await tick()
      ack(s.calls[0], { ...folder, revision: 2, name: 'After' })
      await tick()
      ack(s.calls[1], { ...meta('p', 2, 1, 'Page'), folderId: 'f' })
      await tick()
      expect(s.kb.queue.entries()).toHaveLength(0)
      respond(1, 'Before')
      await earlier
      expect(s.kb.folder(ORG, 'f')).toMatchObject({ name: 'After', revision: 2 })
      expect(s.kb.pageMeta(ORG, 'p')).toMatchObject({ folderId: 'f', revision: 2 })

      const later = read()
      respond(3, 'Newest')
      await later
      expect(s.kb.folder(ORG, 'f')).toMatchObject({ name: 'Newest', revision: 3 })
      expect(s.kb.pageMeta(ORG, 'p')).toMatchObject({ folderId: HOME, revision: 3 })
    } finally {
      vi.unstubAllGlobals()
    }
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

  it('copies reference labels and image alt text', () => {
    const d: Doc = { schemaVersion: 1, content: [
      { type: 'paragraph', attrs: { id: 'p' }, content: [
        { type: 'text', text: 'See ' },
        { type: 'pageLink', attrs: { text: 'Page' } },
        { type: 'sectionLink', attrs: { text: 'Section' } },
        { type: 'issueRef', attrs: { text: 'ISS-1' } },
      ] },
      { type: 'image', attrs: { id: 'i', alt: 'Architecture diagram' } },
    ] }
    expect(docText(d)).toBe('See PageSectionISS-1\nArchitecture diagram')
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
