import { QueryClient } from '@tanstack/react-query'
import { afterEach, expect, it, vi } from 'vitest'

const open = vi.hoisted(() => vi.fn())
vi.mock('idb', () => ({ openDB: open }))

afterEach(() => {
  localStorage.clear()
  vi.unstubAllGlobals()
  vi.resetModules()
  open.mockReset()
})

function mockOutboxStores() {
  vi.stubGlobal('indexedDB', {})
  const stores: Record<string, unknown[]> = { outbox: [], conflicts: [] }
  open.mockResolvedValue({
    put: async (name: string, value: unknown) => stores[name].push(value),
    getAll: async (name: string) => stores[name],
    transaction: () => ({
      done: Promise.resolve(),
      objectStore: (name: string) => ({
        openCursor: async () => {
          let index = 0
          const next = (): unknown => index >= stores[name].length ? null : {
            value: stores[name][index],
            delete: async () => { stores[name].splice(index--, 1) },
            continue: async () => { index++; return next() },
          }
          return next()
        },
      }),
    }),
  })
  return stores
}

it('fences queued edits across a restore, including failed API responses and late close backups', async () => {
  const { onDataRestore, dataEpoch, epochHeader } = await import('./epoch')
  const { command, getSession } = await import('./client')
  const { KbData } = await import('./kb')
  const { idbOutbox } = await import('./outbox')
  const request = vi.fn()
    .mockResolvedValueOnce(Response.json({}, { headers: { [epochHeader]: 'old' } }))
    .mockResolvedValueOnce(Response.json({}, { headers: { [epochHeader]: 'old' } }))
    .mockResolvedValueOnce(Response.json({}, { status: 401, headers: { [epochHeader]: 'new' } }))
  vi.stubGlobal('fetch', request)
  await getSession()
  await command('org.SignIn', {})
  expect(request.mock.calls[1][1].headers[epochHeader]).toBe('old')
  const stores = mockOutboxStores()
  const box = idbOutbox()
  const qc = new QueryClient()
  qc.setQueryData(['page'], 'former data')
  const transport = vi.fn()
  const kb = new KbData(qc, { outbox: box, locks: null, transport })
  await kb.queue.start('u')
  kb.queue.pause()
  const edit = kb.queue.enqueue({ name: 'kb.UpdatePageContent', orgId: 'o', target: 'p', payload: { content: 'draft' }, keepalive: true })
  await kb.queue.idle()
  await box.putConflict({ orgId: 'o', pageId: 'p', userId: 'other', latest: null, local: 'old', latestRevision: 1 })
  box.markDeleted!({ commandId: 'del', userId: 'other', tabId: 'b' })
  expect(box.protected!()).toHaveLength(1)
  expect(stores.outbox).toHaveLength(1)
  const reload = vi.fn()
  const stop = onDataRestore((epoch) => { void kb.discardForRestore(epoch).then(reload) })
  await expect(getSession()).rejects.toMatchObject({ code: 'conflict' })
  await vi.waitFor(() => expect(reload).toHaveBeenCalledOnce())
  expect(qc.getQueryData(['page'])).toBeUndefined()
  expect(kb.queue.entries()).toEqual([])
  expect(dataEpoch()).toBe('old')
  await kb.queue.start('u')
  kb.queue.retryNow()
  box.protect!(edit)
  await box.put(edit)
  expect(stores).toEqual({ outbox: [], conflicts: [] })
  expect(box.protected!()).toEqual([])
  expect(box.deleted!()).toEqual([])
  expect(transport).not.toHaveBeenCalled()
  await expect(command('kb.UpdatePageContent', {})).rejects.toMatchObject({ code: 'conflict' })
  expect(request).toHaveBeenCalledTimes(3)
  stop()
})

it('stops a second tab before asynchronous storage notification arrives', async () => {
  const { observeEpoch, onDataRestore, canWrite } = await import('./epoch')
  const invalidate = vi.fn()
  const stop = onDataRestore(invalidate)
  expect(observeEpoch('old')).toBe(true)
  localStorage.setItem('nucleus:data-epoch', 'new')
  expect(canWrite()).toBe(false)
  window.dispatchEvent(new StorageEvent('storage', { key: 'nucleus:data-epoch', newValue: 'new' }))
  expect(invalidate).toHaveBeenCalledWith('old')
  expect(observeEpoch('old')).toBe(false)
  expect(localStorage.getItem('nucleus:data-epoch')).toBe('new')
  stop()
})

it.each([true, false])('adopts pre-upgrade backups only on a never-restored instance (%s)', async (neverRestored) => {
  const { observeEpoch } = await import('./epoch')
  const { idbOutbox } = await import('./outbox')
  const box = idbOutbox()
  box.protect!({ commandId: 'one', seq: 1, userId: 'u', tabId: 'a', orgId: 'o', name: 'kb.UpdatePageContent', target: 'p', deps: [], payload: {}, state: 'queued' })
  expect(observeEpoch('initial', neverRestored)).toBe(true)
  expect(box.protected!()).toHaveLength(neverRestored ? 1 : 0)
})

it('blocks startup replay when the saved epoch differs from the first session response', async () => {
  const { observeEpoch, onDataRestore } = await import('./epoch')
  localStorage.setItem('nucleus:data-epoch', 'old')
  const invalidate = vi.fn()
  const stop = onDataRestore(invalidate)
  expect(observeEpoch('new')).toBe(false)
  expect(invalidate).toHaveBeenCalledWith('old')
  expect(localStorage.getItem('nucleus:data-epoch')).toBe('new')
  stop()
})

it('waits for the first SSE epoch before retrying and closes a restored stream', async () => {
  const { createElement } = await import('react')
  const { renderHook } = await import('@testing-library/react/pure')
  const { QueryClient, QueryClientProvider } = await import('@tanstack/react-query')
  const { observeEpoch, onDataRestore } = await import('./epoch')
  const { useLiveUpdates } = await import('./live')
  const { KbData } = await import('./kb')
  const { MemoryOutbox } = await import('./outbox')
  const qc = new QueryClient()
  const kb = new KbData(qc, { outbox: new MemoryOutbox() })
  const retry = vi.spyOn(kb.queue, 'retryNow')
  const invalidate = vi.fn()
  const stop = onDataRestore(invalidate)
  expect(observeEpoch('old')).toBe(true)
  const streams: TestStream[] = []
  class TestStream {
    constructor() { streams.push(this) }
    onopen!: () => void
    onmessage!: (event: MessageEvent) => void
    close = vi.fn()
  }
  vi.stubGlobal('EventSource', TestStream)
  const { unmount } = renderHook(() => useLiveUpdates(kb, 'o'), {
    wrapper: ({ children }) => createElement(QueryClientProvider, { client: qc }, children),
  })
  const [stream] = streams
  stream.onopen()
  expect(retry).not.toHaveBeenCalled()
  stream.onmessage(new MessageEvent('message', { lastEventId: 'old.1.2', data: '[]' }))
  expect(retry).toHaveBeenCalledOnce()
  stream.onopen()
  stream.onmessage(new MessageEvent('message', { lastEventId: 'new.1.2', data: '[{"kind":"resync"}]' }))
  expect(retry).toHaveBeenCalledOnce()
  expect(invalidate).toHaveBeenCalledWith('old')
  expect(stream.close).toHaveBeenCalledOnce()
  unmount()
  stop()
})

it('ignores a delayed first response when another tab has already published a restore', async () => {
  const { onDataRestore, epochHeader } = await import('./epoch')
  const { getSession } = await import('./client')
  localStorage.setItem('nucleus:data-epoch', 'A')
  const invalidate = vi.fn()
  const stop = onDataRestore(invalidate)
  let answer!: (response: Response) => void
  vi.stubGlobal('fetch', () => new Promise<Response>((resolve) => { answer = resolve }))
  const pending = getSession()
  localStorage.setItem('nucleus:data-epoch', 'B')
  answer(Response.json({}, { headers: { [epochHeader]: 'A' } }))
  await expect(pending).rejects.toMatchObject({ code: 'conflict' })
  expect(localStorage.getItem('nucleus:data-epoch')).toBe('B')
  expect(invalidate).toHaveBeenCalledWith(undefined)
  stop()
})

it('limits delayed cleanup to the outgoing epoch across consecutive restores', async () => {
  const { idbOutbox } = await import('./outbox')
  const stores = mockOutboxStores()
  const box = idbOutbox()
  localStorage.setItem('nucleus:data-epoch', 'B')
  const pending = box.discardEpoch!('A')
  // While IndexedDB opens, another restore finishes and a tab saves new edits.
  localStorage.setItem('nucleus:data-epoch', 'C')
  const current = { dataEpoch: 'C' }
  for (const store of Object.values(stores)) store.push({ dataEpoch: 'A' }, { dataEpoch: 'B' }, current)
  const key = 'nucleus:close-backup:current'
  localStorage.setItem(key, JSON.stringify(current))
  await pending
  expect(stores.outbox).toEqual([{ dataEpoch: 'B' }, current])
  await box.discardEpoch!('B')
  expect(stores).toEqual({ outbox: [current], conflicts: [current] })
  expect(localStorage.getItem(key)).toBe(JSON.stringify(current))
})

it('schedules one build reload, including on failed reads, after the queue and durable deletes drain', async () => {
  const { ApiError, onBuildChange, getSession } = await import('./client')
  const { CommandQueue } = await import('./queue')
  const { MemoryOutbox } = await import('./outbox')
  const box = new MemoryOutbox()
  let deleted!: () => void
  const deletion = new Promise<void>((resolve) => { deleted = resolve })
  const deleting = vi.spyOn(box, 'delete').mockReturnValueOnce(deletion)
  const queue = new CommandQueue({ transport: vi.fn().mockRejectedValue(new ApiError(400, 'validation', 'failed')), tabId: 'tab', outbox: box })
  const reload = vi.fn()
  const changed = vi.fn(() => queue.whenDrained(reload))
  onBuildChange('one', changed)
  const fetch = vi.fn()
  vi.stubGlobal('fetch', fetch)
  for (const build of ['', 'one', 'two', 'three']) {
    fetch.mockResolvedValueOnce(Response.json({}, { status: 503, headers: { 'X-Nucleus-Build': build } }))
    await expect(getSession()).rejects.toMatchObject({ status: 503 })
    expect(changed).toHaveBeenCalledTimes(build === '' || build === 'one' ? 0 : 1)
  }
  expect(reload).not.toHaveBeenCalled()
  const edit = queue.enqueue({ name: 'edit', target: 'p', orgId: 'o', payload: {}, create: true })
  await queue.start('u')
  await vi.waitFor(() => expect(edit.state).toBe('failed'))
  await queue.idle()
  expect(reload).not.toHaveBeenCalled()
  queue.discard(edit.commandId)
  await vi.waitFor(() => expect(deleting).toHaveBeenCalled())
  expect(reload).not.toHaveBeenCalled()
  deleted()
  await vi.waitFor(() => expect(reload).toHaveBeenCalledOnce())
  queue.discardForRestore()
})

it('holds an upgrade on a storage error and lets restore invalidate the waiting tab', async () => {
  const { CommandQueue } = await import('./queue')
  const { MemoryOutbox } = await import('./outbox')
  const queue = new CommandQueue({ transport: vi.fn(), tabId: 'tab', outbox: new MemoryOutbox() })
  await queue.start('u')
  queue.setExternalStorageError('test', true)
  const reload = vi.fn()
  queue.whenDrained(reload)
  await queue.idle()
  expect(reload).not.toHaveBeenCalled()
  queue.setExternalStorageError('test', false)
  queue.discardForRestore()
  await queue.idle()
  expect(reload).not.toHaveBeenCalled()
})

it('invalidates a ready upgrade immediately when sign-out starts durable cleanup', async () => {
  const { CommandQueue } = await import('./queue')
  const { MemoryOutbox } = await import('./outbox')
  const box = new MemoryOutbox()
  let finish!: () => void
  const pending = new Promise<void>((resolve) => { finish = resolve })
  const clear = vi.spyOn(box, 'clear').mockReturnValueOnce(pending)
  const queue = new CommandQueue({ transport: vi.fn(), tabId: 'tab', outbox: box })
  await queue.start('u')
  const stillDrained = await new Promise<() => boolean>((resolve) => queue.whenDrained(resolve))
  expect(stillDrained()).toBe(true)
  const clearing = queue.clear()
  expect(stillDrained()).toBe(false)
  await vi.waitFor(() => expect(clear).toHaveBeenCalledOnce())
  expect(stillDrained()).toBe(false)
  finish()
  await clearing
  expect(stillDrained()).toBe(false)
})
