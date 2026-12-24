import type { IssuesData } from '../../../data/issues'

/** The description's save status: its state, which styles it, and its words. `savedVersion` is said for a while after ⌘S. */
export function saveState(issues: IssuesData, issueId: string, dirty: boolean, savedVersion: string | null): { state: string; text: string } {
  const stale = issues.staleOf(issueId)
  const saving = dirty || issues.savingOf(issueId)
  const error = issues.saveErrorOf(issueId)
  if (stale && !stale.clean) return { state: 'paused', text: 'Not saved' }
  if (saving && issues.failedFor(issueId)) return { state: 'error', text: 'Couldn’t save' }
  if (saving && issues.offline) return { state: 'offline', text: 'Offline — will retry' }
  if (saving) return { state: 'saving', text: 'Saving…' }
  if (error) return { state: 'error', text: error }
  return { state: 'saved', text: savedVersion || 'Saved' }
}
