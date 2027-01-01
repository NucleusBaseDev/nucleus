import { actorName } from '../../data/activity'
import type { TodayChange } from '../../data/today'

/** What each command did, as a sentence after who did it. */
const DID: Record<string, string> = {
  'history.RestoreVersion': 'restored a version',
  'history.RestoreItem': 'restored it from the trash',
  'history.RestoreWorkspaceItem': 'restored it from the trash',
  'kb.MovePage': 'moved it',
  'kb.RenamePage': 'renamed it',
  'kb.UpdatePageContent': 'changed the text',
  'kb.UpdatePageSection': 'changed a section',
  'kb.LinkPage': 'added a link',
  'issues.SetStatus': 'changed the status',
  'issues.SetTitle': 'renamed it',
  'issues.UpdateDescription': 'changed the description',
  'issues.UpdateDescriptionSection': 'changed a section',
  'issues.CheckCriteria': 'ticked a criterion',
  'issues.AddComment': 'commented',
  'issues.TrashComment': 'trashed a comment',
  'issues.RestoreComment': 'restored a comment',
  'issues.ClaimIssue': 'claimed it',
  'issues.ReleaseIssue': 'released it',
  'issues.Reorder': 'moved it in the list',
  'links.LinkIssuePage': 'linked a page',
  'links.UnlinkIssuePage': 'removed a link',
  'links.LinkIssues': 'linked an issue',
  'links.UnlinkIssues': 'removed a link',
}

const FIELDS: Record<string, string> = { dueDate: 'due date', choicesDone: 'choices', custom: 'attributes', template: 'template setting' }

/** How much later than its last change an issue may be stamped and still have been left by it. */
const SAME_MS = 1000

/** The status the last change left the issue in, where the read can tell: nothing changed the issue since. */
function statusAfter({ issue, last }: TodayChange): string | undefined {
  if (!issue || last.command !== 'issues.SetStatus') return undefined
  if (Date.parse(issue.issue.updatedAt) - Date.parse(last.at) > SAME_MS) return undefined
  return issue.statuses.find((s) => s.id === issue.issue.statusId)?.name
}

function did(change: TodayChange): string {
  const { last } = change
  const status = statusAfter(change)
  if (status) return `moved it to ${status}`
  if (last.action === 'create') return 'created it'
  if (DID[last.command]) return DID[last.command]
  // A custom attribute is named as written: "custom:Team" is "Team".
  const fields = last.changedFields.map((f) => (f.startsWith('custom:') ? f.slice(7) : (FIELDS[f] ?? f)))
  return fields.length ? `changed the ${fields.join(' and ')}` : 'changed it'
}

/**
 * What happened to an item since the user last looked: "Claude Code moved it to
 * Review". Of several changes only the last is known, and others may have made
 * the rest: "6 changes, last: Claude Code moved it to Done".
 */
export function changeWords(change: TodayChange): string {
  const { last, changes } = change
  const who = (last.actorKind === 'agent' && last.client) || actorName(last)
  const words = `${who} ${did(change)}`
  return changes > 1 ? `${changes} changes, last: ${words}` : words
}
