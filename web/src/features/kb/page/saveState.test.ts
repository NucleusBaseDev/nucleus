import { expect, it } from 'vitest'
import type { KbData } from '../../../data/kb'
import { saveState } from './saveState'

const NOW = Date.UTC(2026, 11, 24, 12)
type Is = { saving?: boolean; failed?: boolean; error?: string; offline?: boolean; storageFailed?: boolean; savedAt?: number; dirty?: boolean; stale?: boolean; updatedAt?: string; savedVersion?: string }
const at = (is: Is) => {
  const kb = {
    queue: { offline: !!is.offline, storageFailed: !!is.storageFailed },
    failedFor: () => (is.failed ? {} : undefined), savingOf: () => !!is.saving, saveErrorOf: () => is.error, savedAtOf: () => is.savedAt,
  } as unknown as KbData
  const { state, text, savedAt } = saveState({ kb, pageId: 'p1', dirty: !!is.dirty, stale: !!is.stale, updatedAt: is.updatedAt, savedVersion: is.savedVersion ?? null })
  return [state, text, savedAt]
}

it.each<[string, Is, string, string, number?]>([
  ['nothing known', {}, 'saved', 'Saved · just now'],
  ['saved a while ago', { updatedAt: new Date(NOW - 5 * 60_000).toISOString() }, 'saved', 'Saved', NOW - 5 * 60_000],
  ['saved here since', { updatedAt: new Date(NOW - 5 * 60_000).toISOString(), savedAt: NOW }, 'saved', 'Saved', NOW],
  ['a version just saved', { savedVersion: 'Version 3 saved' }, 'saved', 'Version 3 saved'],
  ['typing', { dirty: true, savedVersion: 'Version 3 saved' }, 'saving', 'Saving…'],
  ['offline', { saving: true, offline: true }, 'offline', 'Offline — will retry'],
  ['no browser storage', { saving: true, offline: true, storageFailed: true }, 'error', 'Couldn’t save offline copy'],
  ['a save that failed', { saving: true, failed: true }, 'error', 'Couldn’t save'],
  ['typing after a save that failed', { dirty: true, failed: true }, 'saving', 'Saving…'],
  ['a refusal', { failed: true, error: 'Too long' }, 'error', 'Too long'],
  ['edits a newer version overtook', { stale: true, dirty: true }, 'paused', 'Not saved'],
])('%s', (_, is, state, text, savedAt) => {
  expect(at(is)).toEqual([state, text, savedAt])
})
