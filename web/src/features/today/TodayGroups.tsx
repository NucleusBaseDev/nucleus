import type { ReactNode } from 'react'
import type { QueueEntry } from '../../data/queue'
import type { TodayGroups as Groups, TodayIssue } from '../../data/todayGroups'
import type { PagedGroup } from '../../data/today'
import { DateText } from '../../ui/DateText'
import { KeepRowFocus } from '../issues'
import { ShowMore, TodayGroup } from './TodayGroup'
import { AtWorkRow, ChangedIssueRow, ChangedPageRow, DueRow, NeedsYouRow, UnsavedRow } from './TodayRow'

const noParent = () => undefined

/** The four groups of Today in their order. */
export function TodayGroups({ groups: { due, needsYou, agentsAtWork, changed }, unsaved, scope, today, overdue, showChanged, folded, onFold, errors, onChange, onOpened, onWorkspace }: {
  groups: Groups
  unsaved: QueueEntry[]
  /** The workspace, '' for all. */
  scope: string
  today: string
  overdue: number
  showChanged: boolean
  folded: string[]
  onFold: (folded: string[]) => void
  /** Why an issue's last change was refused, by its id. */
  errors: Record<string, string>
  onChange: (issueId: string) => void
  /** An item is about to open. */
  onOpened: (itemId: string) => void
  /** A row of this workspace has the focus. */
  onWorkspace: (workspaceId: string) => void
}) {
  const row = (item: TodayIssue) => ({
    item,
    error: errors[item.issue.id],
    onChange: () => onChange(item.issue.id),
    onFocus: () => onWorkspace(item.workspace.id),
  })
  const group = (id: string, name: string, count: string | number, rows: ReactNode[], note?: ReactNode, paged?: { group: PagedGroup; hasMore: boolean }) => (
    <TodayGroup
      id={id}
      name={name}
      count={count}
      note={note}
      rows={rows}
      open={!folded.includes(id)}
      onToggle={(open) => onFold(open ? folded.filter((f) => f !== id) : [...folded, id])}
      more={paged && <ShowMore {...paged} name={name} workspaceId={scope} shown={rows.length} />}
    />
  )
  const shown = [
    due.length + unsaved.length && 'due', needsYou.items.length && 'needsYou', agentsAtWork.items.length && 'agentsAtWork', showChanged && changed.items.length && 'changed',
  ].filter(Boolean).join()
  return (
    <div onClickCapture={(e) => {
      const item = (e.target as Element).closest('[data-issue-opener]')?.closest<HTMLElement>('[data-today-item]')
      if (item) onOpened(item.dataset.todayItem!)
    }}>
      <KeepRowFocus parentOf={noParent} groups={shown}>
        {group('due', 'Due', due.length + unsaved.length, [
          ...due.map((i) => <DueRow key={i.issue.id} {...row(i)} today={today} />),
          ...unsaved.map((entry) => <UnsavedRow key={entry.commandId} entry={entry} today={today} />),
        ], overdue > 0 && `${overdue} overdue`)}
        {group('needsYou', 'Needs you', needsYou.count, needsYou.items.map((i) => <NeedsYouRow key={i.issue.id} {...row(i)} />), undefined, { group: 'needsYou', hasMore: needsYou.more })}
        {group('agentsAtWork', 'Agents at work', agentsAtWork.count, agentsAtWork.items.map((i) => <AtWorkRow key={i.issue.id} {...row(i)} />), undefined, { group: 'agentsAtWork', hasMore: agentsAtWork.more })}
        {showChanged && group('changed', 'Changed since you last looked', changed.partial ? `${changed.count}+` : changed.count, changed.items.map(({ change, item }) =>
          item ? <ChangedIssueRow key={change.itemId} {...row(item)} change={change} /> : <ChangedPageRow key={change.itemId} change={change} />),
        changed.since && <DateText at={changed.since} />, { group: 'changed', hasMore: changed.more })}
      </KeepRowFocus>
    </div>
  )
}
