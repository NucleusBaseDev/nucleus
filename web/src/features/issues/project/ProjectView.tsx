import { useLayoutEffect, useMemo, useRef, useState } from 'react'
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
import { useFieldStays } from '../../../ui/useFieldStays'
import { useIsPhone } from '../../../ui/useIsPhone'
import { BoardView } from '../board/BoardView'
import { FilterBar } from '../FilterBar'
import { ActiveFilters } from '../PhoneFilters'
import { IssueGroups } from '../list/IssueGroups'
import { useRowPicker } from '../list/useRowPicker'
import type { NewIssuePlace } from '../newIssuePlace'
import { listMode, rememberListMode, useGroupFolds, useQuickAddRequest, type ListMode } from '../route'
import { TitleFilter } from '../TitleFilter'
import { useNestFolds } from '../useNestFolds'
import { LoadNotes } from './LoadNotes'
import { NoIssues } from './NoIssues'
import { QuickAdd } from './QuickAdd'
import { QuickAddSheet } from './QuickAddSheet'
import { useAddedInView } from './useAddedInView'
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
  const { query, model: read, project: row, view } = useIssueList(orgId, project.id, asked)
  // Rows this tab made before the list was read: which groups have issues isn't known yet.
  const model = query.data?.loaded === false && query.isFetching ? undefined : read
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
  const hasField = useFieldStays(phone, !!draft[0].trim())
  const [adding, setAdding] = useState(false)
  // What the sheet held is in the field of a wider screen, and so is the focus.
  const fromSheet = useRef(false)
  if (adding && !phone) setAdding(false)
  useLayoutEffect(() => {
    if (fromSheet.current && !phone) quickAdd.current?.focus()
    fromSheet.current = adding
  }, [adding, phone])
  // A board column's + was pressed: what is typed next goes in that column.
  const [chosen, setPlace] = useState<NewIssuePlace>()
  const place = chosen?.field === view.group ? chosen : undefined
  const addIssue = (to?: NewIssuePlace) => {
    setPlace(to)
    if (!hasField) setAdding(true)
    else quickAdd.current?.focus()
    return !hasField || !!quickAdd.current
  }
  const onAdded = useAddedInView({ model, place })
  const filterButton = useRef<HTMLButtonElement>(null)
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
  const done = issues.doneThisWeek(orgId, p.id)
  const incomplete = isIncomplete(query.data)
  // A group's count: over the whole filtered list while pages are missing ("12+" until it is known), else the rows shown.
  const countOf = (g: ListGroup) => (incomplete ? String(counts?.get(g.value) ?? (counts ? 0 : `${g.issues.length}+`)) : String(g.issues.length))
  /** While pages are missing, only the count says so, and not before it is known. */
  const isEmpty = (g: ListGroup) => !g.issues.length && (!incomplete || (!!counts && !counts.get(g.value)))
  const empty = !!model && model.groups.every(isEmpty)
  const filtered = hasFilters(view)
  const { folded, setFolded } = folds
  const shownGroups = model?.groups.filter((g) => !isEmpty(g)) ?? []
  const allFolded = shownGroups.length > 0 && shownGroups.every(folded)
  return (
    <section className={styles.project} data-testid="project" data-mode={mode} aria-labelledby="project-title">
      <ScreenHeader id="project-title" title={p.name} summary={`${issues.openCount(orgId, p.id)} open${done ? `, ${done} done this week` : ''}`} summaryTestId="project-open-count" cover>
        <FilterBar
          view={view}
          project={p}
          mode={mode}
          onView={setView}
          onMode={setMode}
          allFolded={allFolded}
          onToggleAll={model?.groups.length && !empty ? () => setFolded(model.groups, !allFolded) : undefined}
          filterButton={filterButton}
        />
      </ScreenHeader>
      {phone && <ActiveFilters view={view} project={p} onView={setView} button={filterButton} />}
      {/* There before the list and the person's role are, so nothing below it moves. */}
      {hasField && (
        <div className={styles.fields} data-testid="project-fields">
          {canEdit && (
            <div className={styles.quickAdd}>
              <QuickAdd ref={quickAdd} project={p} draft={draft} place={place} onAdded={onAdded} onLeave={() => setPlace(undefined)} />
            </div>
          )}
          {!phone && <TitleFilter value={view.q} onChange={(q) => setView({ ...view, q })} className={styles.titleFilter} />}
        </div>
      )}
      {canEdit && phone && adding && <QuickAddSheet project={p} draft={draft} place={place} onAdded={onAdded} onClose={() => setAdding(false)} />}
      {empty && !filtered && <NoIssues canEdit={canEdit} phone={phone} />}
      {empty && filtered && (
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
            isEmpty={isEmpty}
            counted={!incomplete || !!counts}
            onAdd={addIssue}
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
          isEmpty={isEmpty}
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
