import { expect, it } from 'vitest'
import type { OutboxEntry } from './outbox'
import { chooseCopy } from './queueAdoption'

const copy = (more: Partial<OutboxEntry> = {}): OutboxEntry => ({
  commandId: 'c', seq: 1, generation: 2, userId: 'me', tabId: 't', orgId: 'o', name: 'n', target: 'p', deps: [], payload: { text: 'one' }, state: 'queued', ...more,
})

it.each<[string, OutboxEntry, OutboxEntry | undefined, string]>([
  ['the only copy', copy(), undefined, 'backup'],
  ['a newer backup', copy({ generation: 3, payload: { text: 'two' } }), copy(), 'backup'],
  ['an older backup', copy({ generation: 1, payload: { text: 'two' } }), copy(), 'stored'],
  ['a backup from before copies were numbered', copy({ generation: undefined }), copy(), 'stored'],
  ['equal copies', copy(), copy(), 'backup'],
  ['copies that differ only in being sent', copy({ state: 'retrying' }), copy({ state: 'inflight' }), 'backup'],
  ['equally new copies with different text', copy({ payload: { text: 'two' } }), copy(), 'uncertain'],
  ['equally new copies of which one failed', copy({ state: 'failed' }), copy(), 'uncertain'],
  ['another person’s backup', copy({ userId: 'other' }), undefined, 'foreign'],
  ['another person’s two copies', copy({ userId: 'other' }), copy({ userId: 'other' }), 'foreign'],
  ['another person’s backup of my command', copy({ userId: 'other' }), copy(), 'uncertain'],
  ['my backup of another person’s command', copy(), copy({ userId: 'other' }), 'uncertain'],
])('chooses between %s', (_, backup, stored, choice) => {
  expect(chooseCopy(backup, stored, 'me')).toBe(choice)
})
