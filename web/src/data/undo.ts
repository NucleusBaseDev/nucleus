// Taking back the last status change, move or trash. An undo is ordinary
// commands through the queue: the history shows them as a change of their
// own, and offline they wait behind what they take back. Before it writes
// anything it compares each item with what the change left there, and leaves
// one that someone else changed alone.

import type { QueryClient } from '@tanstack/react-query'
import type { ItemTrashed } from './api.gen'
import { ApiError } from './client'
import { issuesErrorCopy } from './issueErrors'
import type { RestoreP } from './issueRestore'
import type { IssueRow } from './issueRows'
import type { IssuesData } from './issues'
import { kbErrorCopy } from './kbErrors'
import { kbKeys, type TreeIds } from './kbRows'
import type { KbTree } from './kbTree'
import type { CommandQueue, EnqueueInput, QueueEntry } from './queue'

/** How long an undo waits for a fresh read of the items before it goes by what this tab knows. */
const FRESH_MS = 2000

type Row = Record<string, unknown>
type Kind = 'issue' | 'folder' | 'page'

/** One command to take back. */
type Part = {
  /** The command itself; undefined when it did not go through the queue. */
  commandId?: string
  /** The value of a row that this part changed, comparable with `left`. */
  read: (row: Row) => unknown
  /** What the change left. */
  left: unknown
  back: EnqueueInput
}

/** One item to put back, with every part of it or not at all. */
type Item = {
  kind: Kind
  orgId: string
  id: string
  /** Its key, or its name. */
  label: string
  key?: string | null
  workspaceId?: string
  parts: Part[]
  /** Items that only go back once this one has. */
  then: Item[]
}

/** What to take back: made by UndoLog, for its run(). */
export type Undo = {
  items: Item[]
  running?: boolean
  /** Called when the server refused all of it: there is nothing to take back. */
  onRefused?: () => void
}

/**
 * What an undo did: the items it put back, and those it left alone because they were changed since.
 * `newer`: another change was made while it ran, which may be what changed them.
 */
export type UndoResult = { undone: string[]; changed: string[]; newer: boolean }

/** An undo the server refused. `changed`: because the item was restored or deleted meanwhile. */
export type UndoRefused = { orgId: string; label: string; message: string; changed: boolean }

/** The commands that set one field: the field of the row, which is the payload's too. */
const FIELD: Record<string, { kind: Kind; field: string } | undefined> = {
  'issues.SetStatus': { kind: 'issue', field: 'statusId' },
  'issues.SetType': { kind: 'issue', field: 'typeId' },
  'issues.SetPriority': { kind: 'issue', field: 'priority' },
  'issues.SetAssignee': { kind: 'issue', field: 'assigneeId' },
  'issues.SetParent': { kind: 'issue', field: 'parentId' },
  'kb.MoveFolder': { kind: 'folder', field: 'parentId' },
  'kb.MovePage': { kind: 'page', field: 'folderId' },
}

type Deps = { qc: QueryClient; queue: CommandQueue; issues: IssuesData; tree: KbTree }

export class UndoLog {
  private readonly deps: Deps
  /** The latest undo, and earlier ones still running. */
  private tracked: Undo[] = []
  private readonly listeners = new Set<(e: UndoRefused) => void>()

  constructor(deps: Deps) {
    this.deps = deps
    deps.queue.onAcked((e, result) => this.acked(e, result))
    deps.queue.onRefused((e, err) => this.refused(e, err))
  }

  /** Sign-out. */
  clear() {
    this.tracked = []
  }

  onRefused(fn: (e: UndoRefused) => void) {
    this.listeners.add(fn)
    return () => {
      this.listeners.delete(fn)
    }
  }

  /** Makes the change and returns its undo, or null when it changed nothing that can be taken back. */
  record(change: () => void): Undo | null {
    const { queue } = this.deps
    const before = new Set(queue.entries())
    change()
    const items = new Map<string, Item>()
    for (const e of queue.entries()) {
      if (before.has(e)) continue
      const part = this.partOf(e)
      if (!part) continue
      const item = items.get(e.target) ?? this.itemOf(FIELD[e.name]?.kind ?? 'issue', e.orgId, e.target)
      item.parts.push(part)
      items.set(e.target, item)
    }
    return items.size ? this.track([...items.values()]) : null
  }

  /** The undo of a trash the server confirmed: the issue, the sub-issues that went with it, and the ones it let go. */
  ofTrash(orgId: string, issue: IssueRow, workspaceId: string, { trashUnitId, items, detached }: ItemTrashed): Undo {
    const back: EnqueueInput = {
      orgId,
      name: 'history.RestoreWorkspaceItem',
      target: issue.id,
      payload: { orgId, workspaceId, itemKind: 'issue', itemId: issue.id, trashUnitId } satisfies RestoreP,
      meta: { restores: { projectId: issue.projectId, ids: items.map((i) => i.id) } },
    }
    const root = this.itemOf('issue', orgId, issue.id)
    // The server alone knows whether this deletion still stands: it refuses one that doesn't.
    root.parts.push({ read: () => undefined, left: undefined, back })
    root.then = (detached ?? []).map(({ id }) => {
      const sub = this.itemOf('issue', orgId, id)
      sub.parts.push({
        read: (r) => r.parentId ?? '',
        left: '',
        back: { orgId, name: 'issues.SetParent', target: id, deps: [issue.id], payload: { orgId, issueId: id, parentId: issue.id } },
      })
      return sub
    })
    return this.track([root])
  }

  /** Takes it back, except for items that someone changed since. */
  async run(undo: Undo): Promise<UndoResult> {
    undo.running = true
    try {
      const all = undo.items.flatMap((i) => [i, ...i.then])
      const gone = new Set<Item>()
      await Promise.all(all.map(async (i) => { if (!(await this.refresh(i))) gone.add(i) }))
      const out: UndoResult = { undone: [], changed: [], newer: this.tracked.at(-1) !== undo }
      const put = (item: Item, after?: string) => {
        if (!item.parts.length) return
        if (gone.has(item) || !item.parts.every((p) => this.asLeft(item, p))) {
          out.changed.push(item.label)
          return
        }
        const parts = this.withoutFailed(item.parts)
        // Refused, the change takes its undo with it; the parts of one undo go together, too. Only the first
        // part counts: when it is done and a later one is refused, there is still something to take back.
        let follows = after ?? (parts[0] && this.waiting(parts[0]) ? parts[0].commandId : undefined)
        for (const { back } of parts) {
          follows = this.deps.queue.enqueue({ ...back, meta: { ...back.meta, undo: true, ...(follows ? { follows } : {}) } }).commandId
        }
        out.undone.push(item.label)
        for (const sub of item.then) put(sub, follows)
      }
      for (const item of undo.items) put(item)
      return out
    } finally {
      undo.running = false
    }
  }

  // ---- what to take back ------------------------------------------------------

  private track(items: Item[]): Undo {
    const undo: Undo = { items }
    this.tracked = [...this.tracked.filter((u) => u.running), undo]
    return undo
  }

  private itemOf(kind: Kind, orgId: string, id: string): Item {
    const row = this.row(kind, orgId, id)
    const key = kind === 'issue' ? (row?.key as string | null) : undefined
    return { kind, orgId, id, key, label: key ?? String(row?.title ?? row?.name ?? ''), workspaceId: row?.workspaceId as string | undefined, parts: [], then: [] }
  }

  private row(kind: Kind, orgId: string, id: string): Row | undefined {
    const { issues, tree } = this.deps
    return kind === 'issue' ? issues.issue(orgId, id) : kind === 'folder' ? tree.folder(orgId, id) : tree.pageMeta(orgId, id)
  }

  /** How to take back a queued command; undefined when it changed nothing, or is not one of the moves. */
  private partOf(e: QueueEntry): Part | undefined {
    const prev = e.prev as Row | undefined
    if (!prev) return undefined
    const base = { orgId: e.orgId, name: e.name, target: e.target }
    const row = this.row(FIELD[e.name]?.kind ?? 'issue', e.orgId, e.target)
    if (!row) return undefined
    const part = (read: Part['read'], back: Partial<EnqueueInput> & Pick<EnqueueInput, 'payload'>): Part =>
      ({ commandId: e.commandId, read, left: read(row), back: { ...base, ...back } })

    const single = FIELD[e.name]
    if (single) {
      const { kind, field } = single
      const was = prev[field]
      if (was === row[field] || typeof was !== 'string') return undefined
      return part((r) => r[field] ?? '', { payload: { ...e.payload, [field]: was }, ...(kind === 'issue' ? {} : { deps: [was] }) })
    }
    if (e.name === 'issues.ChangeLabels') {
      const { add, remove } = e.payload as { add: string[]; remove: string[] }
      // Only the labels it moved between count: others may come and go.
      const moved = [...add, ...remove]
      return part((r) => moved.filter((id) => (r.labelIds as string[] | undefined)?.includes(id)).join(), { payload: { ...e.payload, add: remove, remove: add } })
    }
    if (e.name === 'issues.Reorder') {
      const place = typeof prev.rank === 'string' ? this.deps.issues.placeAt(e.orgId, row as unknown as IssueRow, prev.rank) : undefined
      return place && part((r) => r.rank, { lane: e.lane, payload: { orgId: e.orgId, issueId: e.target, ...place } })
    }
    return undefined
  }

  /** Gives up the parts that the server kept failing on, which takes them back. Returns the others. */
  private withoutFailed(parts: Part[]): Part[] {
    const { queue } = this.deps
    const waited = parts.filter((p) => this.waiting(p))
    for (const p of waited) queue.giveUp(p.commandId!)
    return parts.filter((p) => !waited.includes(p) || this.waiting(p))
  }

  // ---- what happened since ----------------------------------------------------

  /** Whether the part's own command still waits for the server: nobody's change can have replaced it. */
  private waiting(p: Part) {
    return !!p.commandId && !!this.deps.queue.find((e) => e.commandId === p.commandId)
  }

  private asLeft(item: Item, p: Part) {
    if (this.waiting(p)) return true
    const row = this.row(item.kind, item.orgId, item.id)
    // A row this tab let go of, and couldn't read again, tells nothing.
    return !row || p.read(row) === p.left
  }

  /** Reads the item again, if the server can be reached. False when it is gone. */
  private async refresh(item: Item): Promise<boolean> {
    const { queue, issues, qc, tree } = this.deps
    const trashed = item.parts.some((p) => p.back.name === 'history.RestoreWorkspaceItem')
    if (trashed || !item.parts.length || item.parts.some((p) => this.waiting(p))) return true
    const inTree = () => {
      const ids = qc.getQueryData<TreeIds>(kbKeys.tree(item.orgId, item.workspaceId ?? ''))
      return !ids || ids[item.kind === 'folder' ? 'folderIds' : 'pageIds'].includes(item.id)
    }
    if (queue.offline || (typeof navigator !== 'undefined' && navigator.onLine === false)) return item.kind === 'issue' || inTree()
    let timer: ReturnType<typeof setTimeout> | undefined
    const late = new Promise<void>((resolve) => { timer = setTimeout(resolve, FRESH_MS) })
    try {
      if (item.kind !== 'issue') {
        if (item.workspaceId) await Promise.race([qc.fetchQuery({ ...tree.query(item.orgId, item.workspaceId), staleTime: 0, retry: false }), late])
      } else if (item.key) await Promise.race([issues.refreshRow(item.orgId, item.id, item.key), late])
    } catch (err) {
      if (err instanceof ApiError && (err.code === 'trashed' || err.code === 'not_found')) return false
    } finally {
      clearTimeout(timer)
    }
    return item.kind === 'issue' || inTree()
  }

  // ---- the server's answers ---------------------------------------------------

  private acked(e: QueueEntry, result: unknown) {
    for (const part of this.tracked.flatMap((u) => u.items).flatMap((i) => i.parts)) {
      // The server picks the exact place of a move, so its answer is what the change left.
      if (part.commandId === e.commandId) part.left = part.read(result as Row)
    }
  }

  private refused(e: QueueEntry, err: ApiError) {
    if (e.meta?.undo) {
      const restore = e.name === 'history.RestoreWorkspaceItem'
      const kb = e.name.startsWith('kb.')
      const row = this.row(FIELD[e.name]?.kind ?? 'issue', e.orgId, e.target)
      const label = String(row?.key ?? row?.title ?? row?.name ?? '')
      const message = (kb ? kbErrorCopy : issuesErrorCopy)(err)
      for (const l of this.listeners) l({ orgId: e.orgId, label, message, changed: restore && err.code === 'not_found' })
      return
    }
    for (const undo of this.tracked) {
      const item = undo.items.find((i) => i.parts.some((p) => p.commandId === e.commandId))
      if (!item) continue
      // The place in another column only made sense with the change of column.
      const at = item.parts.findIndex((p) => p.commandId === e.commandId)
      item.parts = at === 0 ? [] : item.parts.filter((_, i) => i !== at)
      if (undo.items.every((i) => !i.parts.length)) undo.onRefused?.()
    }
  }
}
