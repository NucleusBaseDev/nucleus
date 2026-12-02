import { afterEach, expect, it, vi } from 'vitest'
import { idbOutbox, type OutboxEntry } from './outbox'

const mocked = vi.hoisted(() => ({ open: vi.fn() }))
vi.mock('idb', () => ({ openDB: mocked.open }))
const entry = (id: string): OutboxEntry => ({ commandId: id, seq: 1, userId: 'u', tabId: 'a', orgId: 'o', name: 'kb.UpdatePageContent', target: 'p', deps: [], payload: {}, state: 'queued' })

afterEach(() => {
  localStorage.clear()
  vi.unstubAllGlobals()
  vi.useRealTimers()
  mocked.open.mockReset()
})

it('reports a blocked database open and closes a late connection', async () => {
  vi.useFakeTimers()
  vi.stubGlobal('indexedDB', {})
  let finish!: (db: { close: () => void }) => void
  mocked.open.mockImplementationOnce(() => new Promise((resolve) => { finish = resolve }))
  const box = idbOutbox()
  const result = box.all()
  const rejected = expect(result).rejects.toThrow('IndexedDB open timed out')
  await vi.advanceTimersByTimeAsync(3000)
  await rejected
  const close = vi.fn()
  finish({ close })
  await Promise.resolve()
  expect(close).toHaveBeenCalledOnce()
})

it('stores and removes the synchronous close backup without opening IndexedDB', () => {
  vi.stubGlobal('indexedDB', {})
  const box = idbOutbox()
  const entry: OutboxEntry = {
    commandId: 'close-backup-test', seq: 1, userId: 'u', tabId: 'a', orgId: 'o', name: 'kb.UpdatePageContent',
    target: 'p', deps: [], payload: { text: 'x'.repeat(70_000) }, state: 'queued',
  }
  box.protect!(entry)
  expect(box.protected!()).toEqual([entry])
  box.unprotect!(entry.commandId)
  expect(box.protected!()).toEqual([])
})

it('backs up synchronously without IndexedDB while refusing uncertain replay', async () => {
  vi.stubGlobal('indexedDB', undefined)
  const box = idbOutbox()
  const pending = entry('pending')
  box.protect!(pending)
  expect(box.protected!()).toEqual([pending])
  await expect(box.all()).rejects.toThrow('IndexedDB unavailable')
})

it('reports an unreadable backup without deleting it', () => {
  vi.stubGlobal('indexedDB', {})
  localStorage.setItem('nucleus:close-backup:broken', '{')
  const box = idbOutbox()
  expect(() => box.protected!()).toThrow('close backup could not be read')
  const valid = entry('valid')
  box.protect!(valid)
  expect(box.accessibleProtected!()).toEqual([valid])
  expect(localStorage.getItem('nucleus:close-backup:broken')).toBe('{')
})

it('treats incomplete commands and malformed deletion markers as damaged', () => {
  vi.stubGlobal('indexedDB', {})
  localStorage.setItem('nucleus:close-backup:incomplete', JSON.stringify({ commandId: 'incomplete', userId: 'u' }))
  localStorage.setItem('nucleus:deleted-command:deleted', '{')
  const box = idbOutbox()
  expect(box.accessibleProtected!()).toEqual([])
  expect(box.damaged!()).toEqual([
    { commandId: 'incomplete', raw: '{"commandId":"incomplete","userId":"u"}', kind: 'backup' },
    { commandId: 'deleted', raw: '{', kind: 'deletion' },
  ])
  expect(() => box.deleted!()).toThrow()
})

it('clears only verified records for the signing-out user', async () => {
  vi.stubGlobal('indexedDB', {})
  const deleted: string[] = []
  const rows: Record<string, ({ userId: string; id: string } & Record<string, unknown>)[]> = {
    outbox: [{ ...entry('mine'), id: 'mine' }, { ...entry('foreign'), userId: 'other', id: 'foreign' }],
    conflicts: [{ userId: 'other', id: 'foreign-conflict', pageId: 'foreign-conflict', orgId: 'o', latestRevision: 1, latest: null, local: null }, { userId: 'u', id: 'mine-conflict', pageId: 'mine-conflict', orgId: 'o', latestRevision: 1, latest: null, local: null }],
  }
  mocked.open.mockResolvedValue({
    transaction: () => ({
      done: Promise.resolve(),
      objectStore: (name: string) => ({
        openCursor: async () => {
          let i = 0
          const cursor = (): unknown => i >= rows[name].length ? null : {
            value: rows[name][i],
            delete: async () => { deleted.push(rows[name][i].id) },
            continue: async () => { i++; return cursor() },
          }
          return cursor()
        },
      }),
    }),
  })
  const box = idbOutbox()
  box.protect!(entry('mine'))
  box.protect!({ ...entry('foreign'), userId: 'other' })
  localStorage.setItem('nucleus:close-backup:unknown', '{')
  await box.clear('u')
  expect(deleted).toEqual(['mine', 'mine-conflict'])
  expect(localStorage.getItem('nucleus:close-backup:mine')).toBeNull()
  expect(localStorage.getItem('nucleus:close-backup:foreign')).not.toBeNull()
  expect(localStorage.getItem('nucleus:close-backup:unknown')).toBe('{')
})
