import { QueryClient, QueryObserver } from '@tanstack/react-query'
import { afterEach, describe, expect, it, vi } from 'vitest'
import type { Doc } from '../editor/schema/model'
import { KbData, kbKeys, type PageContent } from './kb'
import { MemoryOutbox } from './outbox'

const org = 'organization'
const page = 'page'
const doc = (text: string): Doc => ({ schemaVersion: 1, content: [{ type: 'paragraph', attrs: { id: 'block' }, content: [{ type: 'text', text }] }] })
const tick = () => new Promise((r) => setTimeout(r, 0))
afterEach(() => vi.restoreAllMocks())

/** A tab whose sends never answer, so queued writes stay in the outbox. */
function tab(outbox: MemoryOutbox) {
  const transport = vi.fn(() => new Promise<never>(() => {}))
  return { kb: new KbData(new QueryClient(), { outbox, locks: null, transport }), transport }
}

describe('sign-out with storage that refuses to delete', () => {
  const failing = () => {
    const outbox = new MemoryOutbox()
    const real = outbox.clear.bind(outbox)
    const clear = vi.spyOn(outbox, 'clear').mockRejectedValue(new Error('quota'))
    return { outbox, repair: () => clear.mockImplementation(real) }
  }

  it('never replays the earlier session, and deletes its writes once storage works', async () => {
    const { outbox, repair } = failing()
    const first = tab(outbox)
    await first.kb.start('user')
    first.kb.updateContent(org, page, doc('old session'))
    await first.kb.queue.idle()
    expect(await first.kb.clear()).toBe(true)
    expect(outbox.rows.size).toBe(1)

    const next = tab(outbox)
    await next.kb.start('user')
    await tick()
    expect(next.transport).not.toHaveBeenCalled()
    expect(next.kb.queue.entries()).toEqual([])
    expect(next.kb.queue.storageFailed).toBe(false)

    repair()
    const later = tab(outbox)
    await later.kb.start('user')
    await later.kb.queue.idle()
    expect(outbox.rows.size).toBe(0)
  })

  it('keeps what the next session queued when it deletes the leftovers', async () => {
    const { outbox, repair } = failing()
    const first = tab(outbox)
    await first.kb.start('user')
    first.kb.updateContent(org, page, doc('old session'))
    await first.kb.queue.idle()
    await first.kb.clear()
    await new Promise((r) => setTimeout(r, 5))
    const next = tab(outbox)
    await next.kb.start('user')
    next.kb.updateContent(org, 'other', doc('new session'))
    await next.kb.queue.idle()
    repair()
    await tab(outbox).kb.start('user')
    await tick()
    expect([...outbox.rows.values()].map((e) => e.target)).toEqual(['other'])
  })

  it('drops what another tab still held in memory', async () => {
    const outbox = new MemoryOutbox()
    const other = tab(outbox)
    await other.kb.start('user')
    other.kb.queue.pause()
    other.kb.updateContent(org, page, doc('before sign-out'))
    const signing = tab(outbox)
    await signing.kb.start('user')
    await signing.kb.clear()
    await other.kb.start('user')
    expect(other.transport).not.toHaveBeenCalled()
    expect(other.kb.queue.entries()).toEqual([])
  })

  it('clears a user whose queue had not started yet', async () => {
    const outbox = new MemoryOutbox()
    const first = tab(outbox)
    await first.kb.start('user')
    first.kb.updateContent(org, page, doc('old session'))
    await first.kb.queue.idle()
    await tab(outbox).kb.clear('user')
    expect(outbox.rows.size).toBe(0)
    expect(outbox.signOutCutoff('user')).toBeGreaterThan(0)
  })

  it('still sends new edits after the clock is set back', async () => {
    const outbox = new MemoryOutbox()
    outbox.markSignedOut('user', (Date.now() + 600_000) * 1000)
    const next = tab(outbox)
    await next.kb.start('user')
    next.kb.updateContent(org, page, doc('new'))
    await next.kb.queue.idle()
    expect(next.transport).toHaveBeenCalledOnce()
    expect(await outbox.all()).toHaveLength(1)
  })

  it('does not merge a new edit into one from before a sign-out', async () => {
    const outbox = new MemoryOutbox()
    const other = tab(outbox)
    await other.kb.start('user')
    other.kb.queue.pause()
    other.kb.updateContent(org, page, doc('before sign-out'))
    const signing = tab(outbox)
    await signing.kb.start('user')
    await signing.kb.clear()
    other.kb.updateContent(org, page, doc('after'))
    await other.kb.queue.idle()
    expect((await outbox.all()).map((e) => e.payload.content)).toEqual([doc('after')])
  })

  it('says so when neither the marker nor the deletion can be stored', async () => {
    const { outbox } = failing()
    vi.spyOn(outbox, 'markSignedOut').mockImplementation(() => { throw new Error('denied') })
    const { kb } = tab(outbox)
    await kb.start('user')
    kb.updateContent(org, page, doc('old session'))
    expect(await kb.clear()).toBe(false)
  })
})

describe('a page reopened from cache', () => {
  async function reopened() {
    const qc = new QueryClient()
    const transport = vi.fn(() => new Promise<never>(() => {}))
    const kb = new KbData(qc, { outbox: new MemoryOutbox(), locks: null, transport })
    await kb.start('user')
    let revision = 1
    vi.spyOn(globalThis, 'fetch').mockImplementation(async () => Response.json({ id: page, contentRevision: revision, revision, content: doc(String(revision)) }))
    const observer = new QueryObserver(qc, kb.pageQuery(org, page))
    const stop = observer.subscribe(() => {})
    await observer.refetch()
    kb.registerEditorSnapshot(page, () => undefined)
    revision = 2
    await observer.refetch()
    const held = () => qc.getQueryData<PageContent>(kbKeys.pageContent(org, page))
    return { kb, held, stop }
  }

  it('holds the newer tree for the open editor, then takes it', async () => {
    const { kb, held, stop } = await reopened()
    expect(held()?.content).toEqual(doc('1'))
    expect(kb.incomingOf(page)?.contentRevision).toBe(2)
    expect(kb.adoptIncoming(org, page)).toBe(true)
    expect(held()).toEqual({ content: doc('2'), contentRevision: 2 })
    stop()
  })

  it('never goes back to a waiting tree after a restore', async () => {
    const { kb, held, stop } = await reopened()
    vi.spyOn(globalThis, 'fetch').mockResolvedValue(Response.json({ id: page, contentRevision: 3, revision: 3, content: doc('restored') }))
    await kb.reloadFromServer(org, page)
    expect(kb.adoptIncoming(org, page)).toBe(false)
    expect(held()?.content).toEqual(doc('restored'))
    stop()
  })

  it('keeps unsent edits, based on the old revision so the server refuses them', async () => {
    const { kb, held, stop } = await reopened()
    kb.updateContent(org, page, doc('mine'))
    expect(kb.adoptIncoming(org, page)).toBe(false)
    expect(held()?.content).not.toEqual(doc('2'))
    expect(kb.queue.entries()[0]).toMatchObject({ baseHint: 1 })
    stop()
  })
})
