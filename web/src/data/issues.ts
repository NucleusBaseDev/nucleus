// Projects and issues in the AD-16 data layer: rows cached once each, lists
// as ids only, and every write through the one command queue.
//
// IssuesData is what the screens use: one object per query client, with the
// session and the plain actions. Each topic has a module of its own:
//  - issueRows (types and query keys), issueCache (changing cached rows and lists);
//  - issueLists (reading lists and their pages), issueRead (reading one issue);
//  - issueCreates (creating projects and issues), issueFields (field changes
//    and their undo), issueDrafts (descriptions: autosave, stale and kept copies);
//  - issueInput (checks before sending), issueErrors (words for a refusal).

import type { QueryClient } from '@tanstack/react-query'
import type { Doc } from '../editor/schema/model'
import type { ItemTrashed } from './api.gen'
import { ChoiceMarks } from './choiceMarks'
import { command, getIssueByKey, newId, type IssueChoicesJSON, type Priority, type SavedJSON } from './client'
import type { HistoryData } from './history'
import { IssueCache } from './issueCache'
import { IssueCreates, type NewIssueFields } from './issueCreates'
import { IssueDrafts } from './issueDrafts'
import { issuesErrorCopy } from './issueErrors'
import {
  registerIssueFields,
  type ChangeLabelsP,
  type Neighbours,
  type ReorderP,
  type SetAssigneeP,
  type SetAttributeP,
  type SetDueDateP,
  type SetParentP,
  type SetPriorityP,
  type SetStatusP,
  type SetTitleP,
  type SetTypeP,
} from './issueFields'
import { IssueLists } from './issueLists'
import { IssueRead } from './issueRead'
import { placeAt, registerIssueRestore } from './issueRestore'
import { issuesKeys, type IssuePlace, type IssueRow, type IssuesEvent, type ProjectRow } from './issueRows'
import type { ListView } from './issueView'
import type { Outbox } from './outbox'
import type { CommandQueue } from './queue'
import { Signals } from './signals'
import type { TodayItem } from './today'

export { HTML_BLOCK_TOO_LARGE, issuesErrorCopy } from './issueErrors'
export { prefixProblem, suggestPrefix, titleProblem } from './issueInput'
export { EMPTY_DOC, isIncomplete, issuesKeys, type IdList, type IssueDetail, type IssueField, type IssueLayout, type IssueOverview, type IssuePlace, type IssueRef, type IssueRow, type IssuesEvent, type ProjectRow } from './issueRows'
export { orderStatuses, orderTypes } from './issueView'

export class IssuesData {
  private readonly qc: QueryClient
  private readonly queue: CommandQueue
  private readonly signals = new Signals<IssuesEvent>()
  private readonly cache: IssueCache
  private readonly lists: IssueLists
  private readonly read: IssueRead
  private readonly drafts: IssueDrafts
  private readonly creates: IssueCreates
  /** Marking the choices in a description as done. */
  readonly choices: ChoiceMarks<IssueChoicesJSON>
  private userId: string | undefined
  private session = 0

  constructor(qc: QueryClient, queue: CommandQueue, outbox: Outbox, history?: HistoryData) {
    const { signals } = this
    const cache = new IssueCache(qc, queue, signals)
    const acked = new Map<string, number>()
    const choices = new ChoiceMarks<IssueChoicesJSON>('issue', {
      qc, queue, acked,
      read: async (orgId, id) => {
        const key = cache.issue(orgId, id)?.key
        if (!key) return undefined
        const { issue } = await getIssueByKey(orgId, key)
        return { mark: issue.choicesDone, content: issue.description as Doc }
      },
      keepRow: (orgId, answer) => {
        const { choicesDone: _, ...row } = answer
        cache.setIssue(orgId, { ...cache.issue(orgId, row.id), ...row, pending: false, failed: undefined })
        cache.stalePlaces(orgId, row.projectId)
        cache.reapplyFor(row.id)
      },
      errorCopy: issuesErrorCopy,
    })
    const drafts = new IssueDrafts({ qc, queue, outbox, cache, signals, history, acked, choices })
    this.qc = qc
    this.queue = queue
    this.cache = cache
    this.drafts = drafts
    this.choices = choices
    this.lists = new IssueLists(qc, queue, cache, signals)
    this.read = new IssueRead({ qc, queue, cache, drafts, choices })
    this.creates = new IssueCreates({ qc, queue, cache, drafts, signals })
    this.creates.register()
    registerIssueFields({ qc, queue, cache, signals })
    registerIssueRestore({ qc, queue, cache })
    drafts.register()
    choices.register()
  }

  /** The revisions this tab's descriptions build on; tests set one in place of a read. */
  protected get acked() {
    return this.drafts.acked
  }

  // ---- subscriptions ----------------------------------------------------------

  subscribe(fn: () => void) {
    return this.signals.subscribe(fn)
  }
  snapshot() {
    return this.signals.snapshot()
  }
  onEvent(fn: (e: IssuesEvent) => void) {
    return this.signals.onEvent(fn)
  }

  // ---- lifecycle --------------------------------------------------------------

  /** Brings back the user's unresolved stale descriptions. */
  load(userId: string): Promise<void> {
    if (this.userId !== userId) this.session++
    this.userId = userId
    const session = this.session
    return this.drafts.load(userId, () => this.session === session && this.userId === userId)
  }

  /** Sign-out: every local issues state goes (the queue and outbox are cleared by the caller). */
  clear() {
    this.userId = undefined
    this.session++
    this.cache.clear()
    this.drafts.clear()
    this.creates.clear()
    this.signals.notify()
  }

  /** Protect pending writes if the editor's tab is closing. */
  protectPending(issueId: string): boolean {
    return this.queue.protectTarget(issueId)
  }

  // ---- cached rows ------------------------------------------------------------

  issue(orgId: string, id: string) {
    return this.cache.issue(orgId, id)
  }
  /** The key of an issue's parent, cached as a row or only named by a list; undefined when there is none, or none is known. */
  parentKey(orgId: string, issue: IssueRow) {
    return this.cache.parentKey(orgId, issue)
  }
  project(orgId: string, id: string) {
    return this.cache.project(orgId, id)
  }
  /**
   * Open issues of a project (not in a done-category status): the server's
   * count, moved at once by what this tab creates, changes and trashes.
   */
  openCount(orgId: string, projectId: string) {
    return this.cache.openCount(orgId, projectId)
  }
  /** The project's issues done in the last 7 days, counted in the same way. */
  doneThisWeek(orgId: string, projectId: string) {
    return this.cache.doneThisWeek(orgId, projectId)
  }
  /** This tab's changes that a count read at `mark` may not include. */
  changesSince(projectId: string, mark: number) {
    return this.cache.changes.since(projectId, mark)
  }
  /** Now, for a read to remember: changesSince says what this tab changed later. */
  markChanges() {
    return this.cache.changes.mark()
  }
  /** The ids of a project's issue list, newest first. */
  listIds(orgId: string, projectId: string) {
    return this.cache.listIds(orgId, projectId)
  }
  /** A project's catalog changed (statuses, types, labels): the command's result replaces the cached row. */
  applyProject(orgId: string, row: ProjectRow) {
    this.cache.setProject(orgId, row, this.cache.changes.mark())
    this.cache.stalePlaces(orgId, row.id)
    // What waits for a person may have changed with its statuses. Live updates leave out this tab's own changes.
    void this.qc.invalidateQueries({ queryKey: ['today', orgId] })
  }
  /** Seed the shared rows from Today, then restore pending local changes. */
  applyToday(orgId: string, items: TodayItem[]) {
    for (const { project, statuses, issue } of items) {
      this.cache.setProject(orgId, { ...project, statuses })
      this.cache.setIssue(orgId, issue)
    }
    this.cache.reapplyOrg(orgId)
  }
  /** A comment moved the issue's revision on (it is not a field change: nothing else of the row changed). */
  noteRevision(orgId: string, issueId: string, revision: number) {
    const row = this.issue(orgId, issueId)
    if (!row || revision <= row.revision) return
    this.cache.patchIssue(orgId, issueId, { revision })
    this.cache.stalePlaces(orgId, row.projectId)
  }

  // ---- queries ----------------------------------------------------------------

  /** A project's statuses, types, labels and members, without its list. */
  catalogQuery(orgId: string, projectId: string) {
    return this.lists.catalogQuery(orgId, projectId)
  }
  /** projects(workspace): every page of the workspace's projects, as ids. */
  projectsQuery(orgId: string, wsId: string) {
    return this.lists.projectsQuery(orgId, wsId)
  }
  /**
   * The first issue page is available without waiting for the remaining pages.
   * The project's plain list ('all': no filters, newest first) holds every
   * create and drives the counts; another view's list is the server's
   * filtered and sorted pages (FR-47), shown merged with this tab's rows.
   */
  issueListQuery(orgId: string, projectId: string, view?: ListView) {
    return this.lists.issueListQuery(orgId, projectId, view)
  }
  /** The server's counts of a view and, with `place`, where one issue stands in it. */
  overviewQuery(orgId: string, projectId: string, view: ListView, place?: IssuePlace) {
    return this.lists.overviewQuery(orgId, projectId, view, place)
  }
  /** Load the view's next page without discarding rows or optimistic changes on failure. */
  loadMore(orgId: string, projectId: string, view?: ListView): Promise<void> {
    return this.lists.loadMore(orgId, projectId, view)
  }
  /** One issue by key, with its description (seeds issueRow, issueDetail and the project). */
  issueByKeyQuery(orgId: string, key: string) {
    return this.read.query(orgId, key)
  }
  /** Reads the issue again from the server (after a restore): description, counters, title and status. */
  reloadFromServer(orgId: string, issueId: string): Promise<void> {
    return this.read.reload(orgId, issueId)
  }

  /** Reads the issue's fields again, without touching an open description. */
  refreshRow(orgId: string, issueId: string, key: string) {
    return this.read.refreshRow(orgId, issueId, key)
  }
  /** The issues directly above and below `rank` in the project's order by hand, as far as this tab knows them. */
  placeAt(orgId: string, issue: IssueRow, rank: string) {
    return placeAt(this.qc, orgId, issue, rank)
  }

  // ---- the description --------------------------------------------------------

  /** Autosave of a description: one write per issue in the queue at a time, merged into the newest tree. */
  updateDescription(orgId: string, issueId: string, content: Doc, opts: { keepalive?: boolean } = {}) {
    this.drafts.update(orgId, issueId, content, opts)
  }
  registerEditorSnapshot(issueId: string, read: () => Doc | undefined) {
    return this.drafts.registerEditorSnapshot(issueId, read)
  }
  /** Keep a live read from replacing a tree that is already open. */
  markLiveRead(id: string) {
    this.drafts.markLiveRead(id)
  }
  /** A newer description than the one held, waiting to be taken. */
  incomingOf(issueId: string) {
    return this.drafts.incomingOf(issueId)
  }
  /**
   * Takes the newer description: the caller rebuilds its editor from it. Not
   * while this tab has writes of its own waiting: those meet the stale notice.
   */
  adoptIncoming(orgId: string, issueId: string) {
    return this.drafts.adoptIncoming(orgId, issueId)
  }
  saveErrorOf(issueId: string) {
    return this.drafts.saveErrorOf(issueId)
  }
  savedAtOf(issueId: string) {
    return this.drafts.savedAtOf(issueId)
  }
  savingOf(issueId: string) {
    return this.drafts.savingOf(issueId)
  }
  staleOf(issueId: string) {
    return this.drafts.staleOf(issueId)
  }
  updateStaleDescription(orgId: string, issueId: string, content: Doc) {
    this.drafts.updateStale(orgId, issueId, content)
  }
  keepStale(orgId: string, issueId: string) {
    return this.drafts.keepStale(orgId, issueId)
  }
  /** Reload after a stale write: the latest tree replaces this tab's, and autosave resumes. */
  reloadStale(orgId: string, issueId: string) {
    this.drafts.reloadStale(orgId, issueId)
  }
  /** KeepAsVersion answered for a stale description. */
  keptAs(orgId: string, issueId: string, saved: SavedJSON | undefined, keptContent: Doc) {
    this.drafts.keptAs(this.userId ?? '', orgId, issueId, saved, keptContent)
  }
  keptNoticeOf(issueId: string) {
    return this.drafts.keptNoticeOf(issueId)
  }
  dismissKept(issueId: string) {
    this.drafts.dismissKept(issueId)
  }

  // ---- the queue --------------------------------------------------------------

  get storageFailed() {
    return this.queue.storageFailed
  }
  /** True while any command waits on a network or 5xx retry. */
  get offline() {
    return this.queue.offline
  }
  /** A failed command still waiting on target (Retry or Discard), if any. */
  failedFor(target: string) {
    return this.queue.find((e) => e.target === target && e.state === 'failed')
  }
  /** Sends waiting commands now (Try again while offline). */
  retryNow() {
    this.queue.retryNow()
  }
  retry(commandId: string) {
    this.queue.retry(commandId)
  }
  discard(commandId: string) {
    this.queue.discard(commandId)
  }

  // ---- creates ----------------------------------------------------------------

  /**
   * issues.CreateProject through the queue. Resolves with the project once
   * the server confirms; a refusal (prefix_taken, invalid input) rejects and
   * leaves nothing behind.
   */
  createProject(orgId: string, workspaceId: string, name: string, keyPrefix: string, projectId: string = newId()) {
    return this.creates.createProject(orgId, workspaceId, name, keyPrefix, projectId)
  }
  /** Whether the create of projectId is still with the queue, and whether it waits on a network retry. */
  projectCreate(projectId: string) {
    return this.creates.projectCreate(projectId)
  }
  /** The dialog that waited for projectId is gone: a late answer no longer reaches it. */
  forgetProjectCreate(projectId: string) {
    this.creates.forgetProjectCreate(projectId)
  }
  /** Quick-add: the issue shows at once with a pending key; returns its id. With parentId, a sub-issue of that issue. `fields` replace the project's defaults. */
  createIssue(orgId: string, projectId: string, title: string, parentId?: string, todayDate?: string, todayWorkspaceId?: string, fields?: NewIssueFields) {
    return this.creates.createIssue(orgId, projectId, title, parentId, todayDate, todayWorkspaceId, fields)
  }
  /** Today creates remain recoverable even if their project list cannot load. */
  pendingToday(orgId: string) {
    return this.creates.pendingToday(orgId, this.userId)
  }

  // ---- field changes ----------------------------------------------------------

  setTitle(orgId: string, issueId: string, title: string, opts: { keepalive?: boolean } = {}) {
    this.queue.enqueue({ orgId, name: 'issues.SetTitle', target: issueId, payload: { orgId, issueId, title: title.trim() } satisfies SetTitleP, keepalive: opts.keepalive })
  }

  setStatus(orgId: string, issueId: string, statusId: string) {
    this.queue.enqueue({ orgId, name: 'issues.SetStatus', target: issueId, payload: { orgId, issueId, statusId } satisfies SetStatusP })
  }

  setType(orgId: string, issueId: string, typeId: string) {
    this.queue.enqueue({ orgId, name: 'issues.SetType', target: issueId, payload: { orgId, issueId, typeId } satisfies SetTypeP })
  }

  setPriority(orgId: string, issueId: string, priority: Priority) {
    this.queue.enqueue({ orgId, name: 'issues.SetPriority', target: issueId, payload: { orgId, issueId, priority } satisfies SetPriorityP })
  }

  /** Assigns the issue to a project member ('' unassigns). */
  setAssignee(orgId: string, issueId: string, assigneeId: string) {
    this.queue.enqueue({ orgId, name: 'issues.SetAssignee', target: issueId, payload: { orgId, issueId, assigneeId } satisfies SetAssigneeP })
  }

  /** Adds and removes labels (by id) in one write. */
  changeLabels(orgId: string, issueId: string, add: string[], remove: string[]) {
    if (!add.length && !remove.length) return
    this.queue.enqueue({ orgId, name: 'issues.ChangeLabels', target: issueId, payload: { orgId, issueId, add, remove } satisfies ChangeLabelsP })
  }

  /** Sets the due date, YYYY-MM-DD ('' clears it). */
  setDueDate(orgId: string, issueId: string, dueDate: string) {
    this.queue.enqueue({ orgId, name: 'issues.SetDueDate', target: issueId, payload: { orgId, issueId, dueDate } satisfies SetDueDateP })
  }

  /** Makes the issue a sub-issue of parentId ('' makes it top-level again). */
  setParent(orgId: string, issueId: string, parentId: string) {
    this.queue.enqueue({ orgId, name: 'issues.SetParent', target: issueId, payload: { orgId, issueId, parentId } satisfies SetParentP })
  }

  /** Sets a custom attribute's value (by attribute id); null or '' clears it. */
  setAttribute(orgId: string, issueId: string, attribute: string, value: string | number | null) {
    this.queue.enqueue({ orgId, name: 'issues.SetAttribute', target: issueId, payload: { orgId, issueId, attribute, value } satisfies SetAttributeP })
  }

  /**
   * Moves the issue within its project's order by hand (AD-12), next to issues the server knows. The
   * server picks the place from its own order, so a project's moves go one at a time, as they were made.
   * With `afterLast`, a refusal of the issue's last queued change drops this move too.
   */
  reorder(orgId: string, issueId: string, place: Neighbours, afterLast = false) {
    const follows = afterLast ? this.queue.entries().findLast((e) => e.target === issueId)?.commandId : undefined
    this.queue.enqueue({
      orgId,
      name: 'issues.Reorder',
      target: issueId,
      lane: `reorder:${this.issue(orgId, issueId)?.projectId ?? ''}`,
      payload: { orgId, issueId, ...place } satisfies ReorderP,
      ...(follows ? { meta: { follows } } : {}),
    })
  }

  // ---- the trash --------------------------------------------------------------

  /**
   * history.TrashItem on an issue (AD-28): with sub-issues, `subIssues`
   * says whether they go too or stay without a parent. Not queued: the
   * answer (or refusal) is shown in place. The rows leave the list at once.
   */
  async trashIssue(orgId: string, issueId: string, subIssues?: 'trash' | 'detach'): Promise<ItemTrashed> {
    const projectId = this.issue(orgId, issueId)?.projectId
    const res = await command<ItemTrashed>('history.TrashItem', { orgId, itemKind: 'issue', itemId: issueId, ...(subIssues ? { subIssues } : {}) })
    const gone = new Set(res.result.items.map((i) => i.id))
    for (const id of gone) {
      const row = this.issue(orgId, id)
      if (row) this.cache.changes.open(id, row.projectId, row)
      if (row || projectId) this.cache.settled(orgId, row?.projectId ?? projectId!, id, true)
    }
    for (const d of res.result.detached ?? []) this.cache.patchIssue(orgId, d.id, { parentId: '' })
    if (projectId) this.cache.patchList(orgId, projectId, (ids) => ids.filter((id) => !gone.has(id)))
    for (const id of gone) {
      const key = this.issue(orgId, id)?.key
      if (key) this.qc.removeQueries({ queryKey: issuesKeys.issueKey(orgId, key), exact: true })
    }
    void this.qc.invalidateQueries({ queryKey: ['links', orgId] })
    // The event of this tab's own change is skipped, and a read of Today still has it.
    void this.qc.invalidateQueries({ queryKey: ['today', orgId] })
    this.signals.notify()
    return res.result
  }
}
