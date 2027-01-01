import { useMemo, useRef, useState } from 'react'
import { useCan } from '../../../data/access'
import { isNotFound } from '../../../data/client'
import { isIncomplete, type ProjectRow } from '../../../data/issues'
import { useGroupCounts, useIssueList, useIssues, useIssuesVersion } from '../../../data/issuesHooks'
import { clearFilters, hasFilters, viewFromSearch, type ListGroup, type ViewSearch } from '../../../data/issueView'
import { useKbContext } from '../../../data/kbContext'
import { Button } from '../../../ui/Button'
import { BrandedLoader } from '../../../ui/BrandedLoader'
import { NotFound } from '../../../ui/NotFound'
import { ScreenHeader } from '../../../ui/ScreenHeader'
import { useScreenTitle } from '../../../ui/screenTitle'
import { useIsPhone } from '../../../ui/useIsPhone'
import { BoardView } from '../board/BoardView'
import { FilterBar } from '../FilterBar'
import { IssueGroups } from '../list/IssueGroups'
import { useRowPicker } from '../list/useRowPicker'
import { listMode, rememberListMode, useGroupFolds, useQuickAddRequest, type ListMode } from '../route'
import { TitleFilter } from '../TitleFilter'
import { useNestFolds } from '../useNestFolds'
import { LoadNotes } from './LoadNotes'
import { QuickAdd } from './QuickAdd'
import { QuickAddSheet } from './QuickAddSheet'
import { useLoadMore } from './useLoadMore'
import { useProjectCommands } from './useProjectCommands'
import { useRefusedChanges } from './useRefusedChanges'
import { useReturnToRow } from './useReturnToRow'
import { useRowSteps } from './useRowSteps'
import { useViewAddress } from './useViewAddress'
import emptyState from '../../../ui/emptyState.module.css'
import styles from './ProjectView.module.css'
import screenState from '../../../ui/screenState.module.css'

/** One project's issues: its head, the view's controls, quick-add, and the list or board. Mounted anew for each user and project. */
export function ProjectView({ userId, project, search }: { userId: string; project: ProjectRow; search: ViewSearch }) {
  const { orgId } = useKbContext()
  const issues = useIssues()
  useIssuesVersion()
  const searchKey = JSON.stringify(search)
  // eslint-disable-next-line react-hooks/exhaustive-deps
  const asked = useMemo(() => viewFromSearch(search), [searchKey])
  const { query, model, project: row, view } = useIssueList(orgId, project.id, asked)
  const counts = useGroupCounts(orgId, project.id, view, query.data)
  const [mode, setModeState] = useState<ListMode>(() => listMode(orgId, project.id))
  const folds = useGroupFolds(userId, project.id, mode, view.group)
  const nests = useNestFolds(userId, project.id)
  const setMode = (m: ListMode) => {
    setModeState(m)
    rememberListMode(orgId, project.id, m)
  }
  const { setView, listView } = useViewAddress({ orgId, project, search, asked, view })
  // Read-only: no quick add, no status menus, no drag (FR-10).
  const canEdit = useCan(orgId, { workspaceId: project.workspaceId, projectId: project.id })
  const quickAdd = useRef<HTMLInputElement>(null)
  const draft = useState('')
  // The phone has no field on the screen: New issue opens it in a sheet.
  const phone = useIsPhone()
  const [adding, setAdding] = useState(false)
  if (adding && !phone) setAdding(false)
  const addIssue = () => {
    if (phone) setAdding(true)
    else quickAdd.current?.focus()
    return phone || !!quickAdd.current
  }
  useQuickAddRequest(project.id, addIssue, canEdit)
  const loadMore = useLoadMore({ orgId, projectId: project.id, view, query })
  const move = useRowSteps({ model, hasMore: !!query.data?.nextCursor, loadMore })
  const rowPicker = useRowPicker(canEdit)
  useProjectCommands({ canEdit, addIssue, move, openPicker: rowPicker.openPicker })
  const { errors, clearError } = useRefusedChanges(orgId)
  useReturnToRow({ project, mode, model, data: query.data, loadMore, folds, nests })

  const p = row ?? project
  const refused = query.isError && !query.data
  useScreenTitle(refused ? undefined : p.name)
  if (refused) {
    if (isNotFound(query.error)) return <NotFound item="project" id={p.keyPrefix} error={query.error} />
    return (
      <div className={screenState.screenState} data-testid="route">
        This project could not be loaded.
      </div>
    )
  }
  const incomplete = isIncomplete(query.data)
  // A group's count: over the whole filtered list while pages are missing ("12+" until it is known), else the rows shown.
  const countOf = (g: ListGroup) => (incomplete ? String(counts?.get(g.value) ?? (counts ? 0 : `${g.issues.length}+`)) : String(g.issues.length))
  const empty = !!model && model.groups.every((g) => g.issues.length === 0) && hasFilters(view) && !incomplete
  const { folded, setFolded } = folds
  const allFolded = !!model?.groups.length && model.groups.every(folded)
  return (
    <section className={styles.project} data-testid="project" data-mode={mode} aria-labelledby="project-title">
      <ScreenHeader id="project-title" title={p.name} summary={`${issues.openCount(orgId, p.id)} open`} summaryTestId="project-open-count" cover>
        <FilterBar
          view={view}
          project={p}
          mode={mode}
          onView={setView}
          onMode={setMode}
          allFolded={allFolded}
          onToggleAll={model?.groups.length && !empty ? () => setFolded(model.groups, !allFolded) : undefined}
        />
      </ScreenHeader>
      {/* There before the list and the person's role are, so nothing below it moves. */}
      {!phone && (
        <div className={styles.fields} data-testid="project-fields">
          {canEdit && (
            <div className={styles.quickAdd}>
              <QuickAdd ref={quickAdd} project={p} draft={draft} />
            </div>
          )}
          <TitleFilter value={view.q} onChange={(q) => setView({ ...view, q })} className={styles.titleFilter} />
        </div>
      )}
      {canEdit && phone && adding && <QuickAddSheet project={p} draft={draft} onClose={() => setAdding(false)} />}
      {empty && (
        <div className={styles.filteredEmpty} role="status" data-testid="filtered-empty">
          <p className={emptyState.emptyTitle}>No issues match these filters.</p>
          <Button size="small" onClick={() => setView(clearFilters(view))}>
            Clear filters
          </Button>
        </div>
      )}
      {!model ? (
        <BrandedLoader />
      ) : mode === 'board' ? (
        <div data-view-items>
          <BoardView
            project={p}
            groups={model.groups}
            folded={folded}
            onToggle={(group) => setFolded([group], !folded(group))}
            field={view.group}
            manual={view.sort === 'manual'}
            canEdit={canEdit}
            countOf={countOf}
            errors={errors}
            onMoved={clearError}
            listView={listView}
          />
        </div>
      ) : empty ? null : (
        <IssueGroups
          project={p}
          groups={model.groups}
          field={view.group}
          manual={view.sort === 'manual'}
          canEdit={canEdit}
          countOf={countOf}
          folds={folds}
          nests={nests}
          rowPicker={rowPicker}
          errors={errors}
          onMoved={clearError}
          listView={listView}
        />
      )}
      <LoadNotes query={query} onLoadMore={() => void issues.loadMore(orgId, project.id, view)} />
    </section>
  )
}
