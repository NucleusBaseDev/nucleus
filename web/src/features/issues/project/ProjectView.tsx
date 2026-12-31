import { useMemo, useRef, useState } from 'react'
import { useCan } from '../../../data/access'
import { isNotFound } from '../../../data/client'
import type { ProjectRow } from '../../../data/issues'
import { useIssueList, useIssues, useIssuesVersion } from '../../../data/issuesHooks'
import { clearFilters, hasFilters, viewFromSearch, type ListGroup, type ViewSearch } from '../../../data/issueView'
import { useKbContext } from '../../../data/kbContext'
import { BrandedLoader } from '../../../ui/BrandedLoader'
import { useHeadingFocus } from '../../../ui/focus'
import { NotFound } from '../../../ui/NotFound'
import { ProjectTile } from '../../../ui/ProjectTile'
import { useScreenTitle } from '../../../ui/screenTitle'
import { useIsPhone } from '../../../ui/useIsPhone'
import { BoardView } from '../board/BoardView'
import { FilterBar } from '../FilterBar'
import { IssueGroups } from '../list/IssueGroups'
import { useRowPicker } from '../list/useRowPicker'
import { listMode, rememberListMode, useGroupFolds, useQuickAddRequest, type ListMode } from '../route'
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
import displayTitle from '../../../ui/displayTitle.module.css'
import button from '../../../ui/button.module.css'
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
  const { query, model, project: row, view, counts } = useIssueList(orgId, project.id, asked)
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
  const heading = useRef<HTMLHeadingElement>(null)
  const quickAdd = useRef<HTMLInputElement>(null)
  const draft = useState('')
  useHeadingFocus(heading)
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
  const incomplete = !!query.data && (query.data.loaded === false || !!query.data.nextCursor)
  // A group's count: over the whole filtered list while pages are missing, else the rows shown.
  const countOf = (g: ListGroup) => (incomplete ? (counts?.has(g.value) ? String(counts.get(g.value)) : `${g.issues.length} loaded`) : String(g.issues.length))
  const empty = !!model && model.groups.every((g) => g.issues.length === 0) && hasFilters(view) && !incomplete
  const { folded, setFolded } = folds
  const allFolded = !!model?.groups.length && model.groups.every(folded)
  return (
    <section className={styles.project} data-testid="project" data-mode={mode} aria-labelledby="project-title">
      <header className={styles.projectHead}>
        <div className={styles.headingLabel}>
          <p className={styles.eyebrow} data-testid="project-eyebrow">
            <ProjectTile projectId={p.id} size={18} />
            <code>{p.keyPrefix}</code> · {issues.openCount(orgId, p.id)} {issues.listIncomplete(orgId, p.id) ? 'loaded open' : 'open'}
          </p>
          <h1 className={`${displayTitle.title} ${styles.title}`} id="project-title" ref={heading} tabIndex={-1}>
            {p.name}
          </h1>
        </div>
      </header>
      <FilterBar
        view={view}
        project={p}
        mode={mode}
        onView={setView}
        onMode={setMode}
        allFolded={allFolded}
        onToggleAll={model?.groups.length && !empty ? () => setFolded(model.groups, !allFolded) : undefined}
      />
      {canEdit && !phone && (
        <div className={styles.quickAdd}>
          <QuickAdd ref={quickAdd} project={p} draft={draft} />
        </div>
      )}
      {canEdit && phone && adding && <QuickAddSheet project={p} draft={draft} onClose={() => setAdding(false)} />}
      {empty && (
        <div className={styles.filteredEmpty} role="status" data-testid="filtered-empty">
          <p className={emptyState.emptyTitle}>No issues match these filters.</p>
          <button type="button" className={`${button.ghostButton} ${button.smallButton}`} onClick={() => setView(clearFilters(view))}>
            Clear filters
          </button>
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
