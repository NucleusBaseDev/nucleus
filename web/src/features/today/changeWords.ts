import { actorName } from '../../data/activity'
import { entryWords, sentence } from '../../data/changeWords'
import type { TodayChange } from '../../data/today'

/** Where Today, whose only values are ticked criteria, says more than the other places: the command alone tells it. */
const MORE: Record<string, string> = {
  'kb.UpdatePageContent': 'changed the text',
  'kb.UpdatePageSection': 'changed a section',
  'kb.LinkPage': 'added a link',
  'issues.SetTitle': 'renamed it',
  'issues.UpdateDescriptionSection': 'changed a section',
  'issues.CheckCriteria': 'ticked a criterion',
  'issues.Reorder': 'moved it in the list',
  'links.LinkIssuePage': 'linked a page',
  'links.LinkIssues': 'linked an issue',
}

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
  const more = last.action !== 'create' && !last.changes?.length && MORE[last.command]
  return more || sentence(entryWords(last))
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
