import { QueryClient } from '@tanstack/react-query'
import { describe, expect, it } from 'vitest'
import { ApiError } from './client'
import { HistoryData, relativeTime, skippedCopy, versionKindLabel } from './history'
import { MemoryOutbox } from './outbox'
import { CommandQueue, type Transport } from './queue'

type Call = { name: string; payload: Record<string, unknown>; resolve: (v: unknown) => void; reject: (e: unknown) => void }
const tick = () => new Promise((r) => setTimeout(r, 0))
const ORG = 'org'

function setup() {
  const calls: Call[] = []
  const transport: Transport = (name, payload) => new Promise((resolve, reject) => calls.push({ name, payload, resolve, reject }))
  const queue = new CommandQueue({ transport, outbox: new MemoryOutbox(), tabId: 't', retryDelays: [1], maxServerRetries: 1 })
  const events: string[] = []
  const h = new HistoryData(new QueryClient(), queue, {
    kept: (kind, _o, id, saved) => void events.push(`kept:${kind}:${id}:${saved?.version.number ?? 'refused'}`),
    restored: async (kind, _o, id) => void events.push(`restored:${kind}:${id}`),
  })
  return { calls, queue, h, events }
}

describe('history commands', () => {
  it('restore resolves after the owner reloaded the item', async () => {
    const s = setup()
    await s.queue.start('u')
    const done = s.h.restore(ORG, 'issue', 'i1', 'v1', 4)
    await tick()
    expect(s.calls[0]).toMatchObject({ name: 'history.RestoreVersion', payload: { orgId: ORG, itemKind: 'issue', itemId: 'i1', versionId: 'v1', baseRevision: 4 } })
    s.calls[0].resolve({ version: { number: 3 }, skipped: [{ field: 'statusId', code: 'validation' }] })
    await expect(done).resolves.toMatchObject({ skipped: [{ field: 'statusId' }] })
    expect(s.events).toEqual(['restored:issue:i1'])
  })

  it('a refused save rejects; KeepAsVersion reports both outcomes', async () => {
    const s = setup()
    await s.queue.start('u')
    const save = s.h.saveVersion(ORG, 'page', 'p1')
    s.h.keepAsVersion(ORG, 'page', 'p1', 2, { schemaVersion: 1, content: [] })
    await tick()
    // KeepAsVersion does not wait behind the page's other commands.
    expect(s.calls.map((c) => c.name)).toEqual(['history.SaveVersion', 'history.KeepAsVersion'])
    s.calls[0].reject(new ApiError(404, 'not_found', 'gone'))
    await expect(save).rejects.toMatchObject({ code: 'not_found' })
    s.calls[1].resolve({ version: { number: 4 } })
    await tick()
    s.h.keepAsVersion(ORG, 'page', 'p1', 2, { schemaVersion: 1, content: [] })
    await tick()
    s.calls[2].reject(new ApiError(422, 'validation', 'bad'))
    await tick()
    expect(s.events).toEqual(['kept:page:p1:4', 'kept:page:p1:refused'])
  })
})

describe('history failures', () => {
  it('a restore failing with 5xx settles its waiter and leaves the queue', async () => {
    const s = setup()
    await s.queue.start('u')
    const done = s.h.restore(ORG, 'page', 'p1', 'v1', 2)
    await tick()
    s.calls[0].reject(new ApiError(503, 'unavailable', 'down'))
    await expect(done).rejects.toMatchObject({ code: 'unavailable' })
    await tick()
    expect(s.queue.entries()).toHaveLength(0)
  })

  it('settled waits for the item’s queued commands', async () => {
    const s = setup()
    await s.queue.start('u')
    void s.h.saveVersion(ORG, 'page', 'p1')
    let done = false
    void s.h.settled('p1').then(() => (done = true))
    await tick()
    expect(done).toBe(false)
    s.calls[0].resolve({ version: { number: 1 } })
    await tick()
    expect(done).toBe(true)
  })
})

describe('history copy', () => {
  it('words skipped fields, kinds and times', () => {
    expect(skippedCopy('page', { field: 'name', code: 'conflict', reason: 'name_taken' })).toMatch(/name is now used/)
    expect(skippedCopy('issue', { field: 'statusId', code: 'validation' })).toMatch(/status no longer exists/)
    expect(versionKindLabel('kept_unsaved')).toBe('Kept unsaved edits')
    const now = Date.parse('2026-11-27T12:00:00Z')
    expect(relativeTime('2026-11-27T11:59:30Z', now)).toBe('now')
    expect(relativeTime('2026-11-27T11:55:00Z', now)).toBe('5 min ago')
    expect(relativeTime('2026-11-27T09:00:00Z', now)).toBe('3 h ago')
    expect(relativeTime('not a date', now)).toBe('')
    expect(versionKindLabel('future_kind')).toBe('future_kind')
  })
})
