import { nestedUnder, nestRows, openRows, siblingPlaces } from '../../../data/issueNesting'
import type { IssueRow, ProjectRow } from '../../../data/issues'
import { useIssues } from '../../../data/issuesHooks'
import type { GroupField, ListGroup, ViewSearch } from '../../../data/issueView'
import { useKbContext } from '../../../data/kbContext'
import { ChevronRightIcon } from '../../../ui/icons'
import { GroupMark } from '../GroupMark'
import { KeepRowFocus } from '../KeepRowFocus'
import type { useGroupFolds } from '../route'
import type { useNestFolds } from '../useNestFolds'
import { IssueListRow } from './IssueListRow'
import { useRowMoves } from './useRowMoves'
import type { useRowPicker } from './useRowPicker'
import styles from './IssueGroups.module.css'

/**
 * The list: the issues' rows by group, each group under a head that folds it
 * (no head when nothing is grouped), and sub-issues nested under a parent in
 * the same group.
 */
export function IssueGroups({ project, groups, field, manual, canEdit, countOf, folds, nests, rowPicker, errors, onMoved, listView }: {
  project: ProjectRow
  groups: ListGroup[]
  field: GroupField
  /** Sorted by the order people give the issues by hand: a row's menu moves it. */
  manual: boolean
  canEdit: boolean
  countOf: (g: ListGroup) => string
  folds: ReturnType<typeof useGroupFolds>
  nests: ReturnType<typeof useNestFolds>
  rowPicker: ReturnType<typeof useRowPicker>
  errors: Record<string, string>
  onMoved: (issueId: string) => void
  listView: ViewSearch
}) {
  const { orgId } = useKbContext()
  const issues = useIssues()
  const { folded, setFolded } = folds
  const { closed, setClosed } = nests
  const { picker, closePicker } = rowPicker
  const orderOf = useRowMoves({ manual, onMoved })
  const nested = groups.map((g) => nestRows(g.issues))
  const nesting = nested.some((rows) => rows.some((r) => r.depth > 0))
  const stacked = nested.some((rows) => rows.some((r) => !!r.issue.parentId))
  /** Keeps a row that is about to change status, and its completion feedback, in sight. */
  const openGroupOf = (statusId: string, issue: IssueRow) => {
    const target = groups.find((group) => group.status?.id === statusId)
    if (target && folded(target)) setFolded([target], false)
    const over = target ? nestedUnder(target.issues, issue).filter(closed) : []
    if (over.length) setClosed(over, false)
  }
  return (
    <KeepRowFocus parentOf={(id) => issues.issue(orgId, id)?.parentId}>
      <div className={styles.groups} data-testid="issue-list" data-view-items>
        {groups.map((g, at) => {
          const id = `group-${g.value || 'none'}`
          const places = siblingPlaces(nested[at])
          const rows = (
            <ul className={styles.rows}>
              {openRows(nested[at], closed).map((r) => (
                <IssueListRow
                  key={r.issue.id}
                  row={r}
                  nesting={nesting}
                  stacked={stacked}
                  onToggle={() => setClosed([r.issue.id], !r.hidden)}
                  project={project}
                  canEdit={canEdit}
                  order={orderOf(r.issue, places.get(r.issue.id)!, g)}
                  error={errors[r.issue.id]}
                  onStatus={(statusId) => openGroupOf(statusId, r.issue)}
                  picker={picker}
                  closePicker={closePicker}
                  listView={listView}
                />
              ))}
            </ul>
          )
          if (field === 'none') return <section key="all" className={styles.group} data-issue-group="" aria-label="Issues">{g.issues.length > 0 && rows}</section>
          return (
            <section key={id} className={styles.group} data-issue-group="" data-empty={g.issues.length ? undefined : ''} aria-labelledby={id}>
              <h2 className={styles.groupHead} data-testid="group-head" id={id}>
                <button type="button" className={styles.groupToggle} aria-expanded={!folded(g)} onClick={() => setFolded([g], !folded(g))}>
                  <ChevronRightIcon size={14} />
                  <GroupMark group={g} field={field} />
                  <span data-testid="group-name">{g.name}</span>
                  <span className={styles.count}>{countOf(g)}</span>
                </button>
              </h2>
              {!folded(g) && g.issues.length > 0 && rows}
            </section>
          )
        })}
      </div>
    </KeepRowFocus>
  )
}
