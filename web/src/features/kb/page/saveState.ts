import type { KbData } from '../../../data/kb'

type SaveState = {
  state: 'paused' | 'error' | 'offline' | 'saving' | 'saved'
  text: string
  /** When the shown save was made, to write after the text; undefined when it needs no time. */
  savedAt?: number
}

/** The page's save status: its state, which styles it, and its words. `savedVersion` is said for a while after ⌘S. */
export function saveState({ kb, pageId, dirty, stale, updatedAt, savedVersion }: {
  kb: KbData
  pageId: string
  dirty: boolean
  stale: boolean
  updatedAt: string | undefined
  savedVersion: string | null
}): SaveState {
  const failed = kb.failedFor(pageId)
  const saving = dirty || (kb.savingOf(pageId) && !failed)
  const error = kb.saveErrorOf(pageId) ?? (failed ? 'Couldn’t save' : undefined)
  if (stale) return { state: 'paused', text: 'Not saved' }
  if (saving && kb.queue.storageFailed) return { state: 'error', text: 'Couldn’t save offline copy' }
  if (saving && kb.queue.offline) return { state: 'offline', text: 'Offline — will retry' }
  if (saving) return { state: 'saving', text: 'Saving…' }
  if (error) return { state: 'error', text: error }
  if (savedVersion) return { state: 'saved', text: savedVersion }
  const at = kb.savedAtOf(pageId) ?? (updatedAt ? Date.parse(updatedAt) : undefined)
  return { state: 'saved', text: at ? 'Saved' : 'Saved · just now', savedAt: at }
}
