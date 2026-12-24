import { useQuery } from '@tanstack/react-query'
import { useNavigate, useRouterState } from '@tanstack/react-router'
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode, type RefObject } from 'react'
import { createPortal } from 'react-dom'
import { useCan, useCanDecided } from '../../data/access'
import { ApiError, PRIORITIES, PRIORITY_NAME, type Priority, type StatusJSON } from '../../data/client'
import { orderTypes, type IssueField, type IssueRef, type IssueRow, type ProjectRow } from '../../data/issues'
import { docText } from '../../data/kb'
import { viewFromSearch } from '../../data/issueView'
import { useIssueDetail, useIssueList, useIssueRow, useIssues, useIssuesVersion, useProjectRow } from '../../data/issuesHooks'
import { markdownToDoc } from '../../data/paste'
import { useSingleKeysOn } from '../../data/preferences'
import { useSession } from '../../data/queries'
import { NucleusEditor } from '../../editor/Editor'
import type { Doc } from '../../editor/schema/model'
import { announce } from '../../ui/announce'
import { BrandedLoader } from '../../ui/BrandedLoader'
import { formatDate } from '../../ui/dates'
import { ChevronDownIcon } from '../../ui/icons'
import { PriorityIcon } from '../../ui/PriorityIcon'
import { PanelToggle } from '../../ui/PanelToggle'
import { useCommands } from '../../ui/commands/registry'
import { StatusIcon } from '../../ui/StatusIcon'
import { useIsPhone } from '../../ui/useIsPhone'
import { useTopBar } from '../../ui/topBar'
import { usePanelShown } from '../../ui/usePanelShown'
import { RestoreNote } from '../../ui/RestoreNote'
import { AUTOSAVE_MS, useSaveOnLeave } from '../../ui/useSaveOnLeave'
import { EditButton, ItemTitle, useEditMode, type EditMode } from '../edit'
import { HistoryPanel, inSidePanel, useOpenVersion, useSafeReload, useVersioning, VersionControls, VersionPreview, type Versioning } from '../history'
import { useKbContext } from '../../data/kbContext'
import { useEditorFilesFor } from '../files'
import { LinkedPages, useEditorLinksFor } from '../links'
import { ItemMeta } from '../meta'
import { ProjectTile } from './ProjectTile'
import { listMode, rememberedView, setReturnFocus } from './route'
import { changeStatus, useCelebrating } from './status'
import { DuePicker } from './DuePicker'
import { FilterPicker } from './FilterPicker'
import { assigneeName, assigneeOptions, issueLabels, labelOptions, overdue } from './attributes'
import { Avatar, DueText, LabelChip } from './IssueAtoms'
import { descendantIds, mergeSubIssues, parentChoices } from './hierarchy'
import { IssueLinks } from './IssueLinks'
import { IssueTrash } from './IssueTrash'
import { PickerMenu } from '../../ui/PickerMenu'
import { StatusMenu } from './StatusMenu'
import { SubIssues } from './SubIssues'
import { CustomAttributes } from './CustomAttributes'
import { Timeline } from './Timeline'
import './issues.css'

export function IssueNavigationStatus({ initialError, initialLoaded, incomplete, loadError, retryInitial, retryMore }: {
  initialError: boolean; initialLoaded?: boolean; incomplete: boolean; loadError: boolean; retryInitial: () => void; retryMore: () => void
}) {
  if (initialError && !initialLoaded) return <span role="alert">Issue navigation could not be loaded. <button type="button" className="tree-note-btn" onClick={retryInitial}>Retry loading issue navigation</button></span>
  if (!incomplete) return null
  return <span role="status">{loadError ? <button type="button" className="tree-note-btn" onClick={retryMore}>Retry loading issue navigation</button> : 'Loading issue navigation…'}</span>
}

/**
 * The full-screen issue view (EXPERIENCE Issue view; `mockups/key-issue.html`):
 * a top bar with Back (`Esc`) and the position in the list with J/K, the
 * main column (key line, title, meta, description in the editor with
 * autosave; ⌘S saves a version), and the attribute sidebar (phone: a row of
 * chips), or the History panel when open. Title and description open
 * read-only; the Edit button or `E` edits them.
 */
export function IssueScreen({ issueKey, version }: { issueKey: string; version?: string }) {
  const { orgId } = useKbContext()
  const issues = useIssues()
  // Keep the shortcut feedback while the destination issue loads.
  const [flash, setFlash] = useState<1 | -1>()
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)
  useEffect(() => () => clearTimeout(timer.current), [])
  const flashArrow = (direction: 1 | -1) => {
    clearTimeout(timer.current)
    setFlash(direction)
    timer.current = setTimeout(() => setFlash(undefined), 300)
  }
  const ref = useQuery(issues.issueByKeyQuery(orgId, issueKey))
  const row = useIssueRow(orgId, ref.data?.id)
  const project = useProjectRow(orgId, ref.data?.projectId)
  const detail = useIssueDetail(orgId, ref.data?.id)
  // The key is known but the description is not cached (evicted): read it again.
  const refetch = ref.refetch
  const missing = !!ref.data && !detail && !ref.isFetching
  useEffect(() => {
    if (missing) void refetch()
  }, [missing, refetch])
  if (ref.isPending) return <BrandedLoader />
  if (ref.isError || !row || !project) {
    const gone = ref.isError && ref.error instanceof ApiError && ref.error.code === 'not_found'
    return (
      <div className="kb-state" data-testid="route">
        {gone || !ref.isError ? 'Not found or no access.' : 'This issue could not be loaded.'}
      </div>
    )
  }
  return <IssueView key={issueKey.toUpperCase()} flash={flash} flashArrow={flashArrow} issue={row} project={project} version={version} server={ref.data} />
}

function IssueView({ issue, project, version, server, flash, flashArrow }: { flash?: 1 | -1; flashArrow: (direction: 1 | -1) => void; issue: IssueRow; project: ProjectRow; version?: string; server?: IssueRef }) {
  const singleKeys = useSingleKeysOn()
  const { orgId } = useKbContext()
  const issues = useIssues()
  const navigate = useNavigate()
  const phone = useIsPhone()
  const { model, query: issueList } = useIssueList(orgId, project.id)
  // The view the issue was opened from (route state), else the project's remembered one: Back returns to it and J/K follow its order (FEN-68).
  const fromView = useRouterState({ select: (s) => s.location.state.listView })
  const backSearch = useMemo(() => fromView ?? rememberedView(orgId, project.id), [fromView, orgId, project.id])
  const viewKeyOf = JSON.stringify(backSearch)
  // eslint-disable-next-line react-hooks/exhaustive-deps
  const stepView = useMemo(() => viewFromSearch(backSearch), [viewKeyOf])
  const { model: viewModel, query: viewList } = useIssueList(orgId, project.id, stepView)
  const heading = useRef<HTMLHeadingElement>(null)
  const [sideVisible, setSideVisible] = usePanelShown('side')
  const toggleSide = () => {
    if (sideVisible && document.activeElement?.closest('.issue-side-wrap, .issue-phone-side')) {
      document.querySelector<HTMLButtonElement>('[data-testid="side-panel-toggle"]')?.focus()
    }
    setSideVisible(!sideVisible)
  }
  useCommands({ 'side.toggle': toggleSide })
  const topBar = useTopBar()
  // Read-only: no Edit, title, status, ticking, Save version or Restore (FR-10).
  const canEditDecided = useCanDecided(orgId, { workspaceId: project.workspaceId, projectId: project.id })
  const canEdit = canEditDecided ?? false
  // The open attribute picker, opened by click or its key (S, T, P).
  const [picker, setPicker] = useState<Picker | null>(null)
  const [fieldError, setFieldError] = useState<FieldError | null>(null)
  const detail = useIssueDetail(orgId, issue.id)
  const status = project.statuses?.find((s) => s.id === issue.statusId)
  // The description's autosave flush, registered by IssueDescription: ⌘S and Restore run it first.
  const flushRef = useRef<() => void>(() => {})
  const titleCommit = useRef<() => void>(() => {})
  const [descKey, setDescKey] = useState(0)
  // Versions exist only for issues the server confirmed.
  const confirmed = !!issue.key && !issue.pending && !issue.failed
  const v = useVersioning({
    orgId,
    kind: 'issue',
    itemId: issue.id,
    flush: () => {
      titleCommit.current()
      flushRef.current()
    },
    revision: () => issues.issue(orgId, issue.id)?.revision,
    isPaused: () => !confirmed || !!issues.staleOf(issue.id),
    readOnly: !canEdit,
    onRestored: () => setDescKey((k) => k + 1),
  })

  // Opening (and J/K): the view starts at the top with focus on the title.
  useLayoutEffect(() => {
    const box = document.getElementById('content')
    if (box) box.scrollTop = 0
    heading.current?.focus({ preventScroll: true })
  }, [issue.id])

  useEffect(
    () =>
      issues.onEvent((e) => {
        // A custom attribute shows its refusal under its own field (CustomAttributes).
        if (e.kind === 'rejected' && !e.create && e.id === issue.id && e.field && e.field !== 'title' && e.field !== 'custom') setFieldError({ field: e.field, message: `Couldn’t change the ${FIELD_WORD[e.field]}. ${e.message}` })
      }),
    [issues, issue.id],
  )

  // A deep link may point past the first page. Load the remaining pages before
  // offering grouped next/previous navigation, whose order needs every row.
  useEffect(() => {
    if (issueList.data?.nextCursor && !issueList.isFetching && !issueList.data.loadingMore && !issueList.data.loadError) void issues.loadMore(orgId, project.id)
  }, [issueList.data, issueList.isFetching, issues, orgId, project.id])
  useEffect(() => {
    if (viewList.data?.nextCursor && !viewList.isFetching && !viewList.data.loadingMore && !viewList.data.loadError) void issues.loadMore(orgId, project.id, stepView)
  }, [viewList.data, viewList.isFetching, issues, orgId, project.id, stepView])

  // Only confirmed issues (with a key) are stepped through and counted, in the view's order: as the list or the board shows them.
  const shownOrder = listMode(orgId, project.id) === 'board' ? viewModel?.boardOrder : viewModel?.order
  const order = (shownOrder ?? []).filter((id) => {
    const r = issues.issue(orgId, id)
    return !!r?.key && !r.pending && !r.failed
  })
  const at = viewList.data && viewList.data.loaded !== false && !viewList.data.nextCursor ? order.indexOf(issue.id) : -1
  // The project's rows: sub-issues, the parent picker and the trash question read them (FR-42).
  const rows = (model?.order ?? []).map((id) => issues.issue(orgId, id)).filter((r): r is IssueRow => !!r)
  // Sub-issues and the parent come from the issue's own read (complete in any
  // project), with this tab's creates and moves on top.
  const subs = mergeSubIssues(server?.subIssues ?? [], rows, issue.id, (id) => issues.issue(orgId, id))
  const listComplete = !!issueList.data && issueList.data.loaded !== false && !issueList.data.nextCursor
  const below = descendantIds(rows, issue.id)
  // Every descendant is known only once the whole project list is loaded.
  const descendants = listComplete ? rows.filter((r) => below.has(r.id) && !r.failed) : null
  const parentRow = issue.parentId ? issues.issue(orgId, issue.parentId) : undefined
  const serverParent = server?.parent && server.parent.id === issue.parentId ? server.parent : undefined
  // The issues opened on the way here from their Sub-issues: Back returns one level per press.
  const trail = useRouterState({ select: (s) => s.location.state.issueTrail }) ?? []
  const session = useSession()
  const canAdmin = useCan(orgId, { workspaceId: project.workspaceId, projectId: project.id }, 'admin')
  // An Editor trashes the issues they created, an Admin any (AD-4).
  const canTrash = canAdmin || (canEdit && !!issue.createdBy && issue.createdBy === session.data?.user?.id)
  const go = (delta: 1 | -1, key?: KeyboardEvent) => {
    if (key) flashArrow(delta)
    const id = order[at + delta]
    if (at < 0 || !id) return
    const next = issues.issue(orgId, id)
    if (next?.key) void navigate({ to: '/o/$orgId/issue/$issueKey', params: { orgId, issueKey: next.key }, ...(fromView ? { state: { listView: fromView } } : {}) })
  }
  const back = () => {
    const up = trail[trail.length - 1]
    if (up) {
      void navigate({ to: '/o/$orgId/issue/$issueKey', params: { orgId, issueKey: up }, state: { issueTrail: trail.slice(0, -1), listView: fromView } })
      return
    }
    setReturnFocus(issue.id)
    void navigate({ to: '/o/$orgId/p/$projectKey', params: { orgId, projectKey: project.keyPrefix }, search: backSearch })
  }
  const toList = () => {
    void navigate({ to: '/o/$orgId/p/$projectKey', params: { orgId, projectKey: project.keyPrefix }, search: backSearch })
  }
  useCommands({
    'issue.next': (event) => go(1, event),
    'issue.prev': (event) => go(-1, event),
    'issue.status': canEdit && (() => openPicker('status')),
    'issue.type': canEdit && (() => openPicker('type')),
    'issue.priority': canEdit && (() => openPicker('priority')),
    'issue.assignee': canEdit && (() => openPicker('assignee')),
    'issue.labels': canEdit && (() => openPicker('labels')),
    'issue.due': canEdit && (() => openPicker('due')),
  })
  const edit = useEditMode({
    canEnter: () => canEdit && !!detail,
    allowed: canEditDecided !== false,
    onEnter: () => v.preview(null),
    onLeave: () => flushRef.current(),
    onBack: back,
  })
  const controls = inSidePanel(v, sideVisible, () => setSideVisible(true))
  useOpenVersion(v, version, confirmed, useCallback(() => setSideVisible(true), [setSideVisible]))
  // Where the description puts its save state and actions: the top row (phone: the item bar).
  const [actions, setActions] = useState<HTMLDivElement | null>(null)
  // A refused title shows under it; the title has already reverted.
  const onRefused = useCallback(
    (show: (message: string) => void) =>
      issues.onEvent((e) => {
        if (e.kind === 'rejected' && !e.create && e.id === issue.id && e.field === 'title') show(e.message)
      }),
    [issues, issue.id],
  )

  function openPicker(which: Picker) {
    if (!canEdit || (which === 'status' && !status) || (which === 'type' && !project.types?.length)) return
    // The attribute controls live in the side panel, which may be remembered as hidden.
    setSideVisible(true)
    setPicker(which)
  }
  const choose: Choose = {
    status: (s) => {
      setFieldError(null)
      changeStatus(issues, orgId, issue, project, s)
    },
    type: (typeId) => {
      setFieldError(null)
      issues.setType(orgId, issue.id, typeId)
      announce(project.types?.find((t) => t.id === typeId)?.name ?? '')
    },
    priority: (priority) => {
      if (priority === issue.priority) return
      setFieldError(null)
      issues.setPriority(orgId, issue.id, priority)
      announce(PRIORITY_NAME[priority])
    },
    assignee: (userId) => {
      if (userId === (issue.assigneeId ?? '')) return
      setFieldError(null)
      issues.setAssignee(orgId, issue.id, userId)
      announce(userId ? `Assigned to ${project.members?.find((m) => m.userId === userId)?.username ?? ''}` : 'Unassigned')
    },
    label: (labelId) => {
      setFieldError(null)
      const on = (issue.labelIds ?? []).includes(labelId)
      issues.changeLabels(orgId, issue.id, on ? [] : [labelId], on ? [labelId] : [])
      const name = project.labels?.find((l) => l.id === labelId)?.name ?? ''
      announce(on ? `Removed ${name}` : `Added ${name}`)
    },
    due: (date) => {
      setFieldError(null)
      issues.setDueDate(orgId, issue.id, date)
      announce(date ? `Due ${formatDate(date)}` : 'No due date')
    },
    parent: (parentId) => {
      if (parentId === (issue.parentId ?? '')) return
      setFieldError(null)
      issues.setParent(orgId, issue.id, parentId)
      const p = rows.find((r) => r.id === parentId)
      announce(p ? `Parent ${p.key}` : 'No parent')
    },
  }
  const parentOptions = [
    { value: '', name: 'No parent' },
    ...parentChoices(rows, issue.id).map((r) => ({ value: r.id, name: `${r.key} ${r.title}` })),
  ]
  const parent = parentRow?.key ? { key: parentRow.key, title: parentRow.title } : serverParent ? { key: serverParent.key, title: serverParent.title } : undefined

  const sideToggle = <PanelToggle side="right" shown={sideVisible} onToggle={toggleSide} />
  const steps = (
    <>
      <button type="button" className="version-btn issue-back" onClick={back} aria-keyshortcuts="Escape" data-testid="issue-back">
        <kbd aria-hidden="true">Esc</kbd> Back
      </button>
      <span className="issue-jk">
        <button type="button" className="version-btn issue-step" aria-label="Previous issue" aria-keyshortcuts={singleKeys ? 'K' : undefined} data-flash={flash === -1 || undefined} aria-disabled={at <= 0 || undefined} onClick={() => go(-1)}>
          {singleKeys && <kbd aria-hidden="true">K</kbd>}
          <span className="flip">
            <ChevronDownIcon size={15} />
          </span>
        </button>
        <button
          type="button"
          className="version-btn issue-step"
          aria-label="Next issue"
          aria-keyshortcuts={singleKeys ? 'J' : undefined}
          data-flash={flash === 1 || undefined}
          aria-disabled={at < 0 || at >= order.length - 1 || undefined}
          onClick={() => go(1)}
        >
          {singleKeys && <kbd aria-hidden="true">J</kbd>}
          <ChevronDownIcon size={15} />
        </button>
      </span>
      <IssueNavigationStatus initialError={issueList.isError} initialLoaded={issueList.data?.loaded} incomplete={issueList.data?.loaded === false || !!issueList.data?.nextCursor} loadError={!!issueList.data?.loadError} retryInitial={() => void issueList.refetch()} retryMore={() => void issues.loadMore(orgId, project.id)} />
      {at >= 0 && (
        <span className="issue-pos" data-testid="issue-position">
          {at + 1} / {order.length}
          <span className="issue-pos-in"> in {project.name}</span>
        </span>
      )}
    </>
  )
  const keyline = (
    <p className="issue-keyline">
      <ProjectTile projectId={project.id} size={16} />
      <span data-testid="issue-key">{issue.key}</span>
    </p>
  )
  const actionSlot = <div className="item-actions" ref={setActions} />
  const more = confirmed && canTrash && actions && createPortal(
    <IssueTrash orgId={orgId} issue={issue} subIssues={subs.length} descendants={descendants} admin={canAdmin} userId={session.data?.user?.id} onTrashed={toList} />,
    actions,
  )

  return (
    <article className="issue-view" data-testid="issue-view" aria-labelledby="issue-title">
      {topBar?.start && createPortal(keyline, topBar.start)}
      {topBar?.end &&
        createPortal(
          <>
            <div className="issue-nav">{steps}</div>
            {actionSlot}
          </>,
          topBar.end,
        )}
      {topBar?.side && createPortal(sideToggle, topBar.side)}
      {more}
      {!topBar && (
        <div className="issue-top">
          {steps}
          {sideToggle}
        </div>
      )}

      <div className="issue-layout" data-side-hidden={!sideVisible || undefined}>
        <div className="issue-main">
          {!topBar && (
            <div className="item-bar">
              {keyline}
              {actionSlot}
            </div>
          )}
          <div className="issue-head">
            <ItemTitle
              kind="issue"
              value={issue.title}
              editing={edit.editing}
              onSave={(title, opts) => issues.setTitle(orgId, issue.id, title, opts)}
              onRefused={onRefused}
              commitRef={titleCommit}
              headingRef={heading}
              onEnter={(field) => field.blur()}
            />
            <ItemMeta row={issue} testId="issue-meta" />
          </div>
          {phone && sideVisible && (
            <div className="issue-phone-side"><Attributes
              issue={issue}
              project={project}
              status={status}
              chips
              picker={picker}
              setPicker={setPicker}
              choose={choose}
              error={fieldError}
              canEdit={canEdit}
              parent={parent}
              parentOptions={parentOptions}
            /></div>
          )}
          {v.note && <RestoreNote note={v.note} onDismiss={v.dismissNote} />}
          <IssueDescription key={descKey} issueId={issue.id} v={controls} flushRef={flushRef} confirmed={confirmed} edit={edit} actions={actions} canEdit={canEdit}>
            {v.previewId && detail && (
              <VersionPreview
                orgId={orgId}
                kind="issue"
                itemId={issue.id}
                v={v}
                current={{
                  name: issue.title,
                  tree: detail.description,
                  attributes: {
                    title: issue.title, statusId: issue.statusId, typeId: issue.typeId, priority: issue.priority,
                    assigneeId: issue.assigneeId ?? '', labelIds: issue.labelIds ?? [], dueDate: issue.dueDate ?? '', parentId: issue.parentId ?? '',
                    // Custom values by attribute id, as versions keep them.
                    custom: Object.fromEntries((project.attributes ?? []).filter((d) => issue.custom?.[d.name] !== undefined).map((d) => [d.id, issue.custom?.[d.name]])),
                  },
                }}
                names={{
                  status: (id) => project.statuses?.find((s) => s.id === id),
                  type: (id) => project.types?.find((t) => t.id === id)?.name,
                  assignee: (id) => project.members?.find((m) => m.userId === id)?.username ?? (id === issue.assigneeId ? issue.assigneeName : undefined),
                  label: (id) => project.labels?.find((l) => l.id === id)?.name,
                  attribute: (id) => project.attributes?.find((d) => d.id === id)?.name,
                  attributeValue: (id, value) => {
                    const d = project.attributes?.find((x) => x.id === id)
                    if (d?.type === 'user') return project.members?.find((m) => m.userId === value)?.username ?? 'Former member'
                    if (d?.type === 'date' && typeof value === 'string') return formatDate(value)
                    return String(value)
                  },
                  parent: (id) => {
                    const r = issues.issue(orgId, id)
                    if (r?.key) return `${r.key} ${r.title}`
                    return server?.parent?.id === id ? `${server.parent.key} ${server.parent.title}` : undefined
                  },
                }}
              />
            )}
          </IssueDescription>
          {confirmed && <SubIssues orgId={orgId} issue={issue} project={project} subs={subs} trail={trail} canEdit={canEdit} />}
          {confirmed && issue.key && (
            <IssueLinks
              orgId={orgId}
              issue={{ id: issue.id, key: issue.key, title: issue.title, projectId: project.id, projectName: project.name, status: { id: status?.id ?? '', name: status?.name ?? '', category: status?.category ?? 'unstarted' } }}
              canEdit={canEdit}
            />
          )}
          {confirmed && <LinkedPages orgId={orgId} issueId={issue.id} canEdit={canEdit} />}
          {confirmed && <Timeline orgId={orgId} issueId={issue.id} revision={issue.revision} canEdit={canEdit} />}
          {phone && sideVisible && v.open && confirmed && <div className="issue-phone-side"><HistoryPanel orgId={orgId} kind="issue" itemId={issue.id} v={v} /></div>}
        </div>
        {!phone && (
          <div className="issue-side-wrap" inert={!sideVisible}>
        {v.open && confirmed && (
          <div className="issue-side">
            <HistoryPanel orgId={orgId} kind="issue" itemId={issue.id} v={v} />
          </div>
        )}
        {!(v.open && confirmed) && (
          <aside className="issue-side" aria-label="Attributes">
            <Attributes
              issue={issue}
              project={project}
              status={status}
              picker={picker}
              setPicker={setPicker}
              choose={choose}
              error={fieldError}
              canEdit={canEdit}
              parent={parent}
              parentOptions={parentOptions}
            />
          </aside>
        )}
          </div>
        )}
      </div>
    </article>
  )
}

type Picker = 'status' | 'type' | 'priority' | 'assignee' | 'labels' | 'due' | 'parent'
type FieldError = { field: IssueField; message: string }
type Choose = {
  status: (s: StatusJSON) => void
  type: (typeId: string) => void
  priority: (p: Priority) => void
  assignee: (userId: string) => void
  label: (labelId: string) => void
  due: (date: string) => void
  parent: (parentId: string) => void
}

/** A field as a refusal names it. */
const FIELD_WORD: Record<IssueField, string> = {
  status: 'status', type: 'type', priority: 'priority', title: 'title', assignee: 'assignee', labels: 'labels', dueDate: 'due date', parent: 'parent',
  custom: 'attribute', rank: 'place',
}

/** Priorities as the picker lists them: none first, then highest to lowest. */
const PRIORITY_MENU: Priority[] = ['none', ...PRIORITIES.slice(1).reverse()]

const capital = (s: string) => s[0].toUpperCase() + s.slice(1)

/**
 * The attribute sidebar (phone: a row of chips), in the order Assignee,
 * Status, Type, Priority, Labels, Due date (EXPERIENCE Attribute sidebar).
 * Each opens a picker by click or its key (A, S, T, P, L, D) for editors;
 * read-only roles see the values only.
 */
function Attributes({
  issue,
  project,
  status,
  chips = false,
  picker,
  setPicker,
  choose,
  error,
  canEdit,
  parent,
  parentOptions,
}: {
  issue: IssueRow
  project: ProjectRow
  status: StatusJSON | undefined
  chips?: boolean
  picker: Picker | null
  setPicker: (p: Picker | null) => void
  choose: Choose
  error: FieldError | null
  canEdit: boolean
  /** The parent's key and title, when the issue has one (FR-42). */
  parent?: { key: string; title: string }
  parentOptions: { value: string; name: string }[]
}) {
  const { orgId } = useKbContext()
  const singleKeys = useSingleKeysOn()
  const celebrate = useCelebrating(issue.id)
  const type = project.types?.find((t) => t.id === issue.typeId)
  const priority = issue.priority
  const open = (which: Picker) => ({ open: picker === which, onOpenChange: (o: boolean) => setPicker(o ? which : null), align: chips ? ('start' as const) : ('end' as const) })
  const trigger = (which: Picker, key: string, name: string, extra: Record<string, string | undefined> = {}) => ({
    className: chips ? `attr-chip attr-${which}` : `attr attr-button attr-${which}`,
    'aria-keyshortcuts': singleKeys && key ? key : undefined,
    'aria-label': `${capital(PICKER_WORD[which])}: ${name}, change ${PICKER_WORD[which]}`,
    'data-testid': `issue-${which}`,
    ...extra,
  })
  // An attribute's label (sidebar only) and value.
  const body = (label: string, value: ReactNode, faint = false) => (
    <>
      {!chips && <span className="attr-label">{label}</span>}
      <span className={faint ? 'attr-value attr-faint' : 'attr-value'}>{value}</span>
    </>
  )
  const view = (which: Picker, content: ReactNode, extra: Record<string, string | undefined> = {}) => (
    <span className={chips ? `attr-chip attr-${which}` : `attr attr-${which}`} data-testid={`issue-${which}-readonly`} {...extra}>
      {content}
    </span>
  )

  const assignee = assigneeName(issue, project)
  const assigneeBody = body(
    'Assignee',
    <>
      <Avatar name={assignee} userId={issue.assigneeId ?? ''} />
      {assignee || 'Unassigned'}
    </>,
    !assignee,
  )
  const assigneeControl = !canEdit ? (
    view('assignee', assigneeBody)
  ) : (
    <FilterPicker
      label="Assignee"
      testId="assignee-picker"
      placeholder="Filter people"
      empty="No one matches."
      options={assigneeOptions(project)}
      selected={[issue.assigneeId ?? '']}
      onChoose={choose.assignee}
      {...open('assignee')}
    >
      <button type="button" {...trigger('assignee', 'A', assignee || 'Unassigned')}>
        {assigneeBody}
      </button>
    </FilterPicker>
  )

  const statusBody =
    status &&
    body(
      'Status',
      <>
        <span className="status-glyph">
          <StatusIcon category={status.category} label={null} />
        </span>
        {status.name}
      </>,
    )
  const statusControl = !status ? null : !canEdit || !project.statuses ? (
    view('status', statusBody, { 'data-category': status.category })
  ) : (
    <StatusMenu
      statuses={project.statuses}
      current={issue.statusId}
      onChoose={choose.status}
      {...open('status')}
      triggerProps={trigger('status', 'S', status.name, { 'data-category': status.category, 'data-celebrate': celebrate ? '' : undefined })}
    >
      {statusBody}
    </StatusMenu>
  )

  const typeName = type?.name ?? (chips ? 'No type' : '—')
  const typeBody = body('Type', typeName)
  const typeControl =
    !canEdit || !project.types?.length ? (
      view('type', typeBody)
    ) : (
      <PickerMenu
        label="Type"
        testId="type-menu"
        options={orderTypes(project.types).map((t) => ({ value: t.id, name: t.name }))}
        current={issue.typeId}
        onChoose={choose.type}
        {...open('type')}
        triggerProps={trigger('type', 'T', typeName)}
      >
        {typeBody}
      </PickerMenu>
    )

  const none = priority === 'none'
  const priorityBody = body(
    'Priority',
    <>
      <PriorityIcon priority={priority} label={null} />
      {none ? (chips ? 'Priority: None' : 'None') : PRIORITY_NAME[priority]}
    </>,
    none,
  )
  const priorityControl = !canEdit ? (
    view('priority', priorityBody)
  ) : (
    <PickerMenu
      label="Priority"
      testId="priority-menu"
      options={PRIORITY_MENU.map((p) => ({ value: p, name: PRIORITY_NAME[p], icon: <PriorityIcon priority={p} label={null} /> }))}
      current={priority}
      onChoose={(p) => choose.priority(p as Priority)}
      {...open('priority')}
      triggerProps={trigger('priority', 'P', none ? 'None' : PRIORITY_NAME[priority])}
    >
      {priorityBody}
    </PickerMenu>
  )

  const labels = issueLabels(issue, project)
  const labelsBody = body(
    'Labels',
    labels.length ? <span className="label-chips">{labels.map((l) => <LabelChip key={l.id} label={l} />)}</span> : chips ? 'No labels' : 'None',
    !labels.length,
  )
  const labelsName = labels.length ? labels.map((l) => l.name).join(', ') : 'None'
  const labelsControl = !canEdit ? (
    view('labels', labelsBody)
  ) : (
    <FilterPicker
      label="Labels"
      testId="labels-picker"
      placeholder="Filter labels"
      empty={project.labels?.length ? 'No labels match.' : 'This project has no labels yet.'}
      options={labelOptions(project)}
      selected={labels.map((l) => l.id)}
      multiple
      onChoose={choose.label}
      {...open('labels')}
    >
      <button type="button" {...trigger('labels', 'L', labelsName)}>
        {labelsBody}
      </button>
    </FilterPicker>
  )

  const due = issue.dueDate ?? ''
  const late = overdue(issue, project)
  const dueBody = body('Due date', due ? <DueText date={due} late={late} /> : chips ? 'No due date' : 'None', !due)
  const dueName = due ? `${formatDate(due)}${late ? ', overdue' : ''}` : 'None'
  const dueControl = !canEdit ? (
    view('due', dueBody, { 'data-overdue': late ? '' : undefined })
  ) : (
    <DuePicker value={due} onChoose={choose.due} {...open('due')}>
      <button type="button" {...trigger('due', 'D', dueName, { 'data-overdue': late ? '' : undefined })}>
        {dueBody}
      </button>
    </DuePicker>
  )

  const parentName = parent ? `${parent.key} ${parent.title}` : 'None'
  const parentBody = body(
    'Parent',
    parent ? (
      <>
        <span className="attr-parent-key">{parent.key}</span> <span className="attr-parent-title">{parent.title}</span>
      </>
    ) : chips ? 'No parent' : 'None',
    !parent,
  )
  const parentControl = !canEdit ? (
    view('parent', parentBody)
  ) : (
    <FilterPicker
      label="Parent"
      testId="parent-picker"
      placeholder="Key or title"
      empty="No issues match."
      options={parentOptions}
      selected={[issue.parentId ?? '']}
      onChoose={choose.parent}
      {...open('parent')}
    >
      <button type="button" {...trigger('parent', '', parentName)}>
        {parentBody}
      </button>
    </FilterPicker>
  )

  const errorNote = error && (
    <p className="row-note row-error" data-testid={`${error.field}-error`}>
      {error.message}
    </p>
  )
  if (chips) {
    return (
      <>
        <AttributeChips>
          {assigneeControl}
          {statusControl}
          {typeControl}
          {priorityControl}
          {labelsControl}
          {dueControl}
          {parentControl}
        </AttributeChips>
        <CustomAttributes orgId={orgId} issue={issue} project={project} canEdit={canEdit} />
        {errorNote}
      </>
    )
  }
  return (
    <div className="attrs">
      {assigneeControl}
      {statusControl}
      {typeControl}
      {priorityControl}
      {labelsControl}
      {dueControl}
      {parentControl}
      <CustomAttributes orgId={orgId} issue={issue} project={project} canEdit={canEdit} />
      {canEdit && singleKeys && (
        <p className="attr-hint" aria-hidden="true">
          <span>Click or press</span> <kbd>A</kbd> <kbd>S</kbd> <kbd>T</kbd> <kbd>P</kbd> <kbd>L</kbd> <kbd>D</kbd> <span>to change</span>
        </p>
      )}
      {errorNote}
    </div>
  )
}

/** A picker's attribute in words. */
const PICKER_WORD: Record<Picker, string> = { status: 'status', type: 'type', priority: 'priority', assignee: 'assignee', labels: 'labels', due: 'due date', parent: 'parent' }

/** Show a persistent cue only while the row actually overflows, including on
 * systems where overlay scrollbars disappear when idle. */
function AttributeChips({ children }: { children: ReactNode }) {
  const row = useRef<HTMLDivElement>(null)
  const [edges, setEdges] = useState({ overflow: false, left: false, right: false })
  useLayoutEffect(() => {
    const el = row.current!
    const measure = () => {
      const overflow = el.scrollWidth > el.clientWidth
      const next = { overflow, left: el.scrollLeft > 0.5, right: el.scrollWidth - el.clientWidth - el.scrollLeft > 0.5 }
      setEdges((old) => old.overflow === next.overflow && old.left === next.left && old.right === next.right ? old : next)
    }
    measure()
    const observer = new ResizeObserver(measure)
    observer.observe(el)
    for (const child of el.children) observer.observe(child)
    el.addEventListener('scroll', measure, { passive: true })
    return () => { observer.disconnect(); el.removeEventListener('scroll', measure) }
  }, [children])
  const overflow = edges.overflow
  return (
    <div className="attr-chips-wrap">
      <div ref={row} className="attr-chips" role="group" aria-label={overflow ? 'Attributes, scroll horizontally for more' : 'Attributes'} tabIndex={overflow ? 0 : undefined}>
        {children}
      </div>
      <p className="attr-scroll-cue" aria-hidden="true" data-visible={overflow || undefined}>
        {edges.left ? '← ' : ''}Scroll for more{edges.right ? ' →' : ''}
      </p>
    </div>
  )
}

/**
 * The description in the story 4 editor, autosaved with the page rules (stale
 * notice, Reload). Its save state, the Edit button and the version controls go
 * into the item bar (`actions`). A version preview (`children`) takes the
 * editor's place.
 */
function IssueDescription({
  issueId,
  v,
  flushRef,
  confirmed,
  edit,
  actions,
  canEdit,
  children,
}: {
  canEdit: boolean
  issueId: string
  v: Versioning
  flushRef: RefObject<() => void>
  confirmed: boolean
  edit: EditMode
  actions: HTMLElement | null
  children: ReactNode
}) {
  const { orgId } = useKbContext()
  const issues = useIssues()
  const links = useEditorLinksFor(orgId)
  const files = useEditorFilesFor(orgId, { kind: 'issue', id: issueId })
  useIssuesVersion()
  const detail = useIssueDetail(orgId, issueId)
  const [editorKey, setEditorKey] = useState(0)
  const [dirty, setDirty] = useState(false)
  const pending = useRef<(() => Doc) | null>(null)
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)
  const stale = issues.staleOf(issueId)
  useEffect(() => issues.registerEditorSnapshot(issueId, () => pending.current?.()), [issues, issueId])

  const flush = useCallback(
    (keepalive = false) => {
      clearTimeout(timer.current)
      const read = pending.current
      pending.current = null
      setDirty(false)
      if (read) {
        if (issues.staleOf(issueId)) issues.updateStaleDescription(orgId, issueId, read())
        else issues.updateDescription(orgId, issueId, read(), { keepalive })
      }
      if (keepalive) return issues.protectPending(issueId)
      return true
    },
    [issues, orgId, issueId],
  )
  useEffect(() => {
    flushRef.current = () => flush()
  }, [flush, flushRef])
  // Changed elsewhere since the held copy: shown at once in read mode (edit mode
  // waits, as a rebuild would drop the caret). Edits of this tab's own meet the
  // changed-item notice when they save.
  const incoming = issues.incomingOf(issueId)
  useEffect(() => {
    if (incoming && !edit.editing && !pending.current && issues.adoptIncoming(orgId, issueId)) setEditorKey((k) => k + 1)
  }, [incoming, edit.editing, issues, orgId, issueId])
  const kept = issues.keptNoticeOf(issueId)
  useEffect(() => {
    if (kept) announce(`Your edits were kept as version ${kept}.`)
  }, [kept])
  useSaveOnLeave(flush)

  const reload = useSafeReload(stale, issues.storageFailed, () => issues.keepStale(orgId, issueId), () => {
    clearTimeout(timer.current)
    pending.current = null
    setDirty(false)
    issues.reloadStale(orgId, issueId)
    setEditorKey((k) => k + 1)
  })

  if (!detail) return <BrandedLoader />

  const onChange = (read: () => Doc) => {
    if (issues.staleOf(issueId)) {
      pending.current = null
      clearTimeout(timer.current)
      issues.updateStaleDescription(orgId, issueId, read())
      return
    }
    pending.current = read
    setDirty(true)
    clearTimeout(timer.current)
    timer.current = setTimeout(() => flush(), AUTOSAVE_MS)
  }


  const saving = dirty || issues.savingOf(issueId)
  const error = issues.saveErrorOf(issueId)
  let state = 'saved'
  let text = 'Saved'
  if (stale && !stale.clean) [state, text] = ['paused', 'Not saved']
  else if (saving && issues.failedFor(issueId)) [state, text] = ['error', 'Couldn’t save']
  else if (saving && issues.offline) [state, text] = ['offline', 'Offline — will retry']
  else if (saving) [state, text] = ['saving', 'Saving…']
  else if (error) [state, text] = ['error', error]
  else if (v.saved) text = v.saved

  return (
    <section className="issue-description" aria-label="Description">
      {stale && (
        <div className="notice issue-notice" role="status" data-testid="stale-notice">
          <span>
            This issue changed. {stale.latestBy ?? 'Someone'} saved a newer version.
            {stale.persisting && ' Your edits are waiting for browser storage; try again above before reloading.'}
            {stale.keepFailed && ' Your edits could not be kept as a version. Your draft is still here.'}
          </span>
          <span className="notice-actions">
            <button type="button" className="btn-small-primary" onClick={reload.request} disabled={reload.waiting || stale.persisting || issues.storageFailed}>
              {reload.waiting ? 'Saving…' : stale.keepFailed ? 'Retry' : 'Reload'}
            </button>
            <button type="button" className="btn-ghost btn-small" onClick={() => {
              void navigator.clipboard.writeText(docText(stale.local)).then(() => announce('Copied your text')).catch(() => announce('Couldn’t copy. Select the text and copy it instead.', 'assertive'))
            }}>Copy my text</button>
            <button type="button" className="btn-ghost btn-small" disabled={stale.clean || reload.waiting || stale.persisting || issues.storageFailed} onClick={() => {
              flush()
              if (!issues.keepStale(orgId, issueId)) announce('The original revision is unavailable. Copy your text to preserve it.', 'assertive')
            }}>Keep latest edits as a version</button>
          </span>
        </div>
      )}
      {!stale && kept && (
        <div className="notice issue-notice" role="status" data-testid="kept-notice">
          <span>Your edits were kept as version {kept}.</span>
          <span className="notice-actions">
            <button type="button" className="btn-ghost btn-small" onClick={() => v.setOpen(true)}>
              Open history
            </button>
            <button type="button" className="btn-ghost btn-small" onClick={() => issues.dismissKept(issueId)}>
              Dismiss
            </button>
          </span>
        </div>
      )}
      {actions &&
        createPortal(
          <>
            <p className="save-status" data-state={state} data-testid="save-status">
              <i aria-hidden="true" />
              {text}
            </p>
            {canEdit && <EditButton edit={edit} />}
            {confirmed && <VersionControls v={v} disabled={!!stale} />}
          </>,
          actions,
        )}
      {children}
      <div className="issue-editor" hidden={!!v.previewId}>
        <NucleusEditor
          key={`${issueId}:${editorKey}`}
          initial={detail.description}
          onChange={onChange}
          label="Issue description"
          links={links}
          files={files}
          pasteMarkdown={markdownToDoc}
          live
          allowHTMLPreview={!v.previewId}
          readOnly={!edit.editing || v.restoring}
          tickable={canEdit && !stale && !v.restoring}
          focusRequest={edit.focusRequest}
          onExit={edit.leave}
        />
      </div>
    </section>
  )
}
