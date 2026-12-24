import { expect, it } from 'vitest'
import type { OutboxEntry } from './outbox'
import { blocked, withDependents } from './queueEntries'

const entry = (target: string, more: Partial<OutboxEntry> = {}): OutboxEntry => ({
  commandId: `${target}-${more.state ?? 'queued'}`, seq: 1, userId: 'u', tabId: 't', orgId: 'o', name: 'n', target, deps: [], payload: {}, state: 'queued', ...more,
})

it.each<[string, OutboxEntry[], boolean]>([
  ['another item', [entry('a'), entry('b')], false],
  ['its own item', [entry('a'), entry('a')], true],
  ['its own item, even when that failed', [entry('a', { state: 'failed' }), entry('a')], true],
  ['an item it depends on', [entry('a', { create: true }), entry('b', { deps: ['a'] })], true],
  ['its lane', [entry('a', { lane: 'l' }), entry('b', { lane: 'l' })], true],
  ['another lane', [entry('a', { lane: 'k' }), entry('b', { lane: 'l' })], false],
  ['a failed one in its lane', [entry('a', { lane: 'l', state: 'failed' }), entry('b', { lane: 'l' })], false],
  ['a conflict in its lane', [entry('a', { lane: 'l', state: 'conflict' }), entry('b', { lane: 'l' })], false],
  ['one in its lane that waits on a failed one', [entry('p', { state: 'failed' }), entry('a', { lane: 'l', deps: ['p'] }), entry('b', { lane: 'l' })], false],
])('says whether a command waits for %s', (_, list, waits) => {
  expect(blocked(list, list.length - 1)).toBe(waits)
})

it('finds what depends on a create, through other creates, but not what is on its way', () => {
  const root = entry('folder', { create: true, state: 'failed' })
  const page = entry('page', { create: true, deps: ['folder'] })
  const text = entry('page', { commandId: 'text' })
  const link = entry('issue', { deps: ['page'] })
  const sent = entry('folder', { state: 'inflight' })
  const list = [entry('other'), root, page, sent, text, link, entry('issue', { commandId: 'unrelated' })]
  expect(withDependents(list, root)).toEqual([root, page, text, link])
})
