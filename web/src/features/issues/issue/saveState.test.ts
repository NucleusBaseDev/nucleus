import { expect, it } from 'vitest'
import type { IssuesData } from '../../../data/issues'
import { saveState } from './saveState'

type Is = { stale?: { clean?: boolean }; saving?: boolean; failed?: boolean; offline?: boolean; error?: string }
const at = (is: Is, dirty = false, saved: string | null = null) =>
  saveState({ staleOf: () => is.stale, savingOf: () => !!is.saving, saveErrorOf: () => is.error, failedFor: () => is.failed, offline: !!is.offline } as unknown as IssuesData, 'i1', dirty, saved)

it.each<[string, ReturnType<typeof at>, string, string]>([
  ['nothing to save', at({}), 'saved', 'Saved'],
  ['a version just saved', at({}, false, 'Version 3 saved'), 'saved', 'Version 3 saved'],
  ['typing', at({}, true, 'Version 3 saved'), 'saving', 'Saving…'],
  ['offline', at({ saving: true, offline: true }), 'offline', 'Offline — will retry'],
  ['a save that failed', at({ saving: true, failed: true, offline: true }), 'error', 'Couldn’t save'],
  ['a refusal', at({ error: 'Too long' }), 'error', 'Too long'],
  ['edits a newer version overtook', at({ stale: {}, saving: true }), 'paused', 'Not saved'],
  ['a newer version and no edits', at({ stale: { clean: true } }), 'saved', 'Saved'],
])('%s', (_, got, state, text) => {
  expect(got).toEqual({ state, text })
})
