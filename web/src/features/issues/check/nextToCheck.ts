import type { TodayIssue } from '../../../data/todayGroups'

/** The issue to open after this one is accepted: the one after it among those that wait for the user, else the first left. */
export function nextToCheck(items: TodayIssue[], issueId: string) {
  const at = items.findIndex((i) => i.issue.id === issueId)
  const ready = (i: TodayIssue) => i.issue.id !== issueId && !!i.issue.key && !i.issue.pending && !i.issue.failed
  return (items.slice(at + 1).find(ready) ?? items.find(ready))?.issue
}
