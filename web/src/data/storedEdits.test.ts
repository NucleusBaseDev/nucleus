import { QueryClient } from '@tanstack/react-query'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { observeEpoch } from './epoch'
import { KbData } from './kb'
import { idbOutbox, type OutboxEntry } from './outbox'
import type { TabLocks } from './queue'

// Edits that a browser stored before an update must still load after it. The
// records below are literal copies of what the app writes today, one of each
// kind. When this test fails, don't change the records: the people whose
// browsers hold them would lose unsaved work.

const stores = vi.hoisted(() => new Map<string, Map<string, unknown>>())
const opened = vi.hoisted(() => vi.fn())
vi.mock('idb', () => ({
  openDB: async (name: string, version: number, { upgrade }: { upgrade: (db: unknown, from: number) => void }) => {
    opened(name, version)
    const keys: Record<string, string> = {}
    upgrade({ createObjectStore: (store: string, o: { keyPath: string }) => { keys[store] = o.keyPath } }, 0)
    const rows = (store: string) => stores.get(store)!
    const cursor = (store: string, ids: string[]): unknown => ids.length
      ? { value: rows(store).get(ids[0]), delete: async () => void rows(store).delete(ids[0]), continue: async () => cursor(store, ids.slice(1)) }
      : null
    return {
      getAll: async (store: string) => [...rows(store).values()].map((v) => structuredClone(v)),
      put: async (store: string, v: Record<string, string>) => void rows(store).set(v[keys[store]], structuredClone(v)),
      delete: async (store: string, id: string) => void rows(store).delete(id),
      transaction: () => ({ done: Promise.resolve(), objectStore: (store: string) => ({ openCursor: async () => cursor(store, [...rows(store).keys()]) }) }),
    }
  },
}))

const doc = (text: string) => ({ schemaVersion: 1, content: [{ type: 'paragraph', attrs: { id: 'b1' }, content: [{ type: 'text', text }] }] })
const edit = (page: string, text: string) => ({ orgId: 'org', pageId: page, content: doc(text) })
const closed = { userId: 'ana', tabId: 'closed-tab', orgId: 'org', deps: [], dataEpoch: 'epoch-1' }
const refused = { code: 'stale_revision' as const, message: 'page content is at revision 2, not 1', details: { content: doc('someone else'), contentRevision: 2 } }

const OUTBOX: (OutboxEntry & { dataEpoch?: string })[] = [
  // On its way when the browser closed: sent again exactly as it was, under the same id.
  { ...closed, commandId: 'c01', seq: 1798132211635000, name: 'kb.UpdatePageContent', target: 'p-sent', coalesce: 'content:p-sent', payload: edit('p-sent', 'typed offline'), baseHint: 1, state: 'inflight', generation: 2, sent: { ...edit('p-sent', 'typed offline'), baseContentRevision: 1 } },
  // Typed after it, never sent.
  { ...closed, commandId: 'c02', seq: 1798132211635001, name: 'kb.UpdatePageContent', target: 'p-sent', coalesce: 'content:p-sent', payload: edit('p-sent', 'typed later'), baseHint: 1, state: 'queued', generation: 1 },
  { ...closed, commandId: 'c03', seq: 1798132211635002, name: 'issues.UpdateDescription', target: 'i-waiting', coalesce: 'description:i-waiting', payload: { orgId: 'org', issueId: 'i-waiting', content: doc('description') }, baseHint: 4, state: 'retrying', generation: 3, sent: { orgId: 'org', issueId: 'i-waiting', content: doc('description'), baseContentRevision: 4 } },
  // A create the server refused, which waits for Retry or Discard.
  { ...closed, commandId: 'c04', seq: 1798132211635003, name: 'issues.CreateIssue', target: 'i-refused', deps: ['project'], lane: 'create-issue:project', payload: { orgId: 'org', issueId: 'i-refused', projectId: 'project', title: 'Refused' }, create: true, state: 'failed', generation: 3, sent: { orgId: 'org', issueId: 'i-refused', projectId: 'project', title: 'Refused' }, error: { code: 'validation', message: 'Refused' } },
  { ...closed, commandId: 'c05', seq: 1798132211635004, name: 'issues.CreateIssue', target: 'i-new', deps: ['project'], lane: 'create-issue:project', payload: { orgId: 'org', issueId: 'i-new', projectId: 'project', title: 'New' }, create: true, meta: { autoName: true, renames: 1 }, state: 'queued', generation: 1 },
  // A draft refused because the page changed, shown with the stale notice.
  { ...closed, commandId: 'c06', seq: 1798132211635005, name: 'kb.UpdatePageContent', target: 'p-stale', coalesce: 'content:p-stale', payload: edit('p-stale', 'my draft'), baseHint: 1, state: 'conflict', generation: 3, sent: { ...edit('p-stale', 'my draft'), baseContentRevision: 1 }, error: refused },
  // Its tab closed before IndexedDB had the last words: the backup below is newer.
  { ...closed, commandId: 'c07', seq: 1798132211635006, name: 'kb.UpdatePageContent', target: 'p-backup', coalesce: 'content:p-backup', payload: edit('p-backup', 'older'), baseHint: 1, state: 'queued', generation: 1 },
  // Before commands had a generation, a lane or a data epoch.
  { commandId: 'c08', seq: 1798132211635007, userId: 'ana', tabId: 'closed-tab', orgId: 'org', name: 'kb.RenamePage', target: 'p-old', deps: [], payload: { orgId: 'org', pageId: 'p-old', name: 'Renamed' }, prev: { name: 'Before' }, state: 'queued' },
  // Not this tab's to send: acknowledged, another person's, an open tab's, from before a restore.
  { ...closed, commandId: 'c09', seq: 1798132211635008, name: 'kb.RenamePage', target: 'p-done', payload: { orgId: 'org', pageId: 'p-done', name: 'Done' }, state: 'inflight', generation: 2 },
  { ...closed, commandId: 'c10', seq: 1798132211635009, userId: 'ben', name: 'kb.RenamePage', target: 'p-ben', payload: { orgId: 'org', pageId: 'p-ben', name: 'Ben’s' }, state: 'queued', generation: 1 },
  { ...closed, commandId: 'c11', seq: 1798132211635010, tabId: 'open-tab', name: 'kb.RenamePage', target: 'p-open', payload: { orgId: 'org', pageId: 'p-open', name: 'Open' }, state: 'queued', generation: 1 },
  { ...closed, commandId: 'c12', seq: 1798132211635011, dataEpoch: 'epoch-0', name: 'kb.RenamePage', target: 'p-restored', payload: { orgId: 'org', pageId: 'p-restored', name: 'Restored' }, state: 'queued', generation: 1 },
  // Queued before ana's last sign-out.
  { ...closed, commandId: 'c13', seq: 1798132200000000, name: 'kb.RenamePage', target: 'p-signed-out', payload: { orgId: 'org', pageId: 'p-signed-out', name: 'Signed out' }, state: 'queued', generation: 1 },
]
const CONFLICTS = [
  { pageId: 'p-stale', orgId: 'org', userId: 'ana', latest: doc('someone else'), latestRevision: 2, baseRevision: 1, local: doc('my draft'), savedAt: 1798132211635005, dataEpoch: 'epoch-1' },
  { pageId: 'issue:i-stale', orgId: 'org', userId: 'ana', latest: doc('theirs'), latestRevision: 3, baseRevision: 2, local: doc('mine'), savedAt: 1798132211635006, dataEpoch: 'epoch-1' },
  { pageId: 'p-kept', orgId: 'org', userId: 'ana', latest: null, latestRevision: 0, local: null, kept: 7, savedAt: 1798132211635007, dataEpoch: 'epoch-1' },
]
const LOCAL = {
  'nucleus:close-backup:c07': JSON.stringify({ ...OUTBOX[6], payload: edit('p-backup', 'older, and the last words'), generation: 2 }),
  'nucleus:deleted-command:c09': JSON.stringify({ commandId: 'c09', userId: 'ana', tabId: 'closed-tab', dataEpoch: 'epoch-1' }),
  'nucleus:signed-out:ana': '1798132200000999',
}

beforeEach(() => {
  vi.stubGlobal('indexedDB', {})
  stores.clear()
  stores.set('outbox', new Map(OUTBOX.map((e) => [e.commandId, e])))
  stores.set('conflicts', new Map(CONFLICTS.map((c) => [c.pageId, c])))
  for (const [k, v] of Object.entries(LOCAL)) localStorage.setItem(k, v)
  // An instance that was never restored: records without an epoch count too.
  observeEpoch('epoch-1', true)
})
afterEach(() => {
  localStorage.clear()
  vi.unstubAllGlobals()
})

function open() {
  const sent: { name: string; payload: Record<string, unknown>; id: string; ack: () => void }[] = []
  const lockNames = new Set<string>()
  const locks: TabLocks = {
    hold: (name) => void lockNames.add(name),
    held: async () => ['nucleus-tab:open-tab'],
    exclusive: (name, fn) => {
      lockNames.add(name)
      return fn()
    },
  }
  const kb = new KbData(new QueryClient(), {
    outbox: idbOutbox(), tabId: 'new-tab', locks,
    transport: (name, payload, id) => new Promise((resolve) => sent.push({ name, payload, id, ack: () => resolve({}) })),
  })
  return { kb, sent, lockNames }
}

it('loads every kind of stored edit, and sends or offers it as before', async () => {
  const { kb, sent, lockNames } = open()
  await kb.start('ana')
  // An older open tab uses the same names, so only one of the two takes an edit over.
  expect([...lockNames].sort()).toEqual(['nucleus-outbox-adopt', 'nucleus-tab:new-tab'])
  expect(opened).toHaveBeenCalledWith('nucleus', 2)
  expect(kb.queue.storageFailed).toBe(false)
  expect(kb.queue.entries().map((e) => [e.commandId, e.state])).toEqual([
    ['c01', 'inflight'], ['c02', 'queued'], ['c03', 'inflight'], ['c04', 'failed'], ['c05', 'inflight'], ['c06', 'conflict'], ['c07', 'inflight'], ['c08', 'inflight'],
  ])
  // The same id and, where it had been sent, the same payload.
  expect(sent.map((c) => c.id)).toEqual(['c01', 'c03', 'c05', 'c07', 'c08'])
  expect(sent[0].payload).toEqual(OUTBOX[0].sent)
  expect(sent[1].payload).toEqual(OUTBOX[2].sent)
  expect(sent[2].payload).toEqual(OUTBOX[4].payload)
  expect(sent[3].payload).toMatchObject(edit('p-backup', 'older, and the last words'))
  expect(sent[4].payload).toEqual({ orgId: 'org', pageId: 'p-old', name: 'Renamed' })

  // The drafts that wait for the person.
  expect(kb.staleOf('p-stale')).toMatchObject({ latestRevision: 2, baseRevision: 1, local: doc('my draft') })
  expect(kb.issues.staleOf('i-stale')).toMatchObject({ latestRevision: 3, baseRevision: 2, local: doc('mine') })
  expect(kb.keptNoticeOf('p-kept')).toBe(7)
  expect(kb.failedFor('i-refused')?.error?.message).toBe('Refused')
  kb.queue.retry('c04')
  expect(sent.at(-1)).toMatchObject({ id: 'c04', payload: OUTBOX[3].sent })

  // What is not this tab's stays, except what was acknowledged or signed out.
  await kb.queue.idle()
  const left = stores.get('outbox')!
  for (const id of ['c10', 'c11', 'c12']) expect(left.get(id)).toEqual(OUTBOX.find((e) => e.commandId === id))
  expect(left.has('c09')).toBe(false)
  expect(left.has('c13')).toBe(false)
  expect(localStorage.getItem('nucleus:deleted-command:c09')).toBeNull()

  sent.find((c) => c.id === 'c07')!.ack()
  await vi.waitFor(() => expect(localStorage.getItem('nucleus:close-backup:c07')).toBeNull())
  expect(left.has('c07')).toBe(false)
  kb.queue.discardForRestore()
})

it('stores a new edit in the shape an older open tab reads', async () => {
  stores.get('outbox')!.clear()
  localStorage.removeItem('nucleus:close-backup:c07')
  const { kb } = open()
  await kb.start('ana')
  kb.queue.enqueue({ orgId: 'org', name: 'kb.UpdatePageContent', target: 'p1', coalesce: 'content:p1', payload: edit('p1', 'new'), baseHint: 5, keepalive: true })
  await kb.queue.idle()
  const [stored] = [...stores.get('outbox')!.values()] as OutboxEntry[]
  const { commandId, seq, ...rest } = JSON.parse(JSON.stringify(stored)) as OutboxEntry
  expect(seq).toBeGreaterThan(1e15)
  expect(rest).toEqual({
    userId: 'ana', tabId: 'new-tab', orgId: 'org', deps: [], dataEpoch: 'epoch-1',
    name: 'kb.UpdatePageContent', target: 'p1', coalesce: 'content:p1',
    payload: edit('p1', 'new'), sent: { ...edit('p1', 'new'), baseContentRevision: 5 },
    baseHint: 5, state: 'inflight', generation: 2,
  })
  expect(JSON.parse(localStorage.getItem(`nucleus:close-backup:${commandId}`)!)).toEqual({ commandId, seq, ...rest })
  kb.queue.discardForRestore()
})
