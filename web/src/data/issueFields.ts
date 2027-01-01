// The commands that change one field of an issue: the row changes at once,
// and a refusal snaps back to what the change replaced. Each command says
// only which fields it reads and writes; the rest is the same for all.

import type { QueryClient } from '@tanstack/react-query'
import type { IssueReorderedJSON } from './api.gen'
import type { Priority } from './client'
import { categoryOf, type IssueCache } from './issueCache'
import { issuesErrorCopy } from './issueErrors'
import type { IssueField, IssueRow, IssuesEvent } from './issueRows'
import type { CommandHandler, CommandQueue } from './queue'
import { rankBetween } from './rank'
import type { Signals } from './signals'

/** Where an issue goes in the project's order by hand: below `after`, above `before`, or between the two (ids). */
export type Neighbours = { after?: string; before?: string }

type Target = { orgId: string; issueId: string }
export type SetStatusP = Target & { statusId: string }
export type SetTypeP = Target & { typeId: string }
export type SetPriorityP = Target & { priority: Priority }
export type SetTitleP = Target & { title: string }
export type SetAssigneeP = Target & { assigneeId: string }
export type ChangeLabelsP = Target & { add: string[]; remove: string[] }
export type SetDueDateP = Target & { dueDate: string }
export type SetParentP = Target & { parentId: string }
export type ReorderP = Target & Neighbours
export type SetAttributeP = Target & { attribute: string; value: string | number | null }

type Deps = { qc: QueryClient; queue: CommandQueue; cache: IssueCache; signals: Signals<IssuesEvent> }

/** What one command changes: `read` is what a refusal puts back, `write` the change. */
type Field<P> = { field: IssueField; read: (r: IssueRow) => Partial<IssueRow>; write: (p: P, r: IssueRow) => Partial<IssueRow> }

export function registerIssueFields(deps: Deps) {
  const { queue, cache } = deps
  const register = <P extends Target>(name: string, f: Field<P>) => queue.register(name, fieldHandler(deps, f))

  register<SetStatusP>('issues.SetStatus', {
    field: 'status',
    read: (r) => ({ statusId: r.statusId, doneAt: r.doneAt }),
    write: (p, r) => {
      const project = cache.project(p.orgId, r.projectId)
      const [from, to] = [categoryOf(project, r.statusId), categoryOf(project, p.statusId)]
      // As the server does: only a change of category moves the time it was done.
      return { statusId: p.statusId, ...(to && from !== to ? { doneAt: to === 'done' ? new Date().toISOString() : null } : {}) }
    },
  })
  register<SetTypeP>('issues.SetType', {
    field: 'type',
    read: (r) => ({ typeId: r.typeId }),
    write: (p) => ({ typeId: p.typeId }),
  })
  register<SetPriorityP>('issues.SetPriority', {
    field: 'priority',
    read: (r) => ({ priority: r.priority }),
    write: (p) => ({ priority: p.priority }),
  })
  register<SetAssigneeP>('issues.SetAssignee', {
    field: 'assignee',
    read: (r) => ({ assigneeId: r.assigneeId ?? '', assigneeName: r.assigneeName, assigneeDeactivated: r.assigneeDeactivated }),
    write: (p) => ({ assigneeId: p.assigneeId, assigneeName: undefined, assigneeDeactivated: undefined }),
  })
  register<ChangeLabelsP>('issues.ChangeLabels', {
    field: 'labels',
    read: (r) => ({ labelIds: r.labelIds ?? [] }),
    write: (p, r) => ({ labelIds: [...(r.labelIds ?? []).filter((id) => !p.remove.includes(id)), ...p.add.filter((id) => !(r.labelIds ?? []).includes(id))] }),
  })
  register<SetDueDateP>('issues.SetDueDate', {
    field: 'dueDate',
    read: (r) => ({ dueDate: r.dueDate ?? '' }),
    write: (p) => ({ dueDate: p.dueDate }),
  })
  register<SetParentP>('issues.SetParent', {
    field: 'parent',
    read: (r) => ({ parentId: r.parentId ?? '' }),
    write: (p) => ({ parentId: p.parentId }),
  })
  register<SetAttributeP>('issues.SetAttribute', {
    field: 'custom',
    read: (r) => ({ custom: r.custom ?? {} }),
    write: (p, r) => {
      const name = cache.project(p.orgId, r.projectId)?.attributes?.find((a) => a.id === p.attribute)?.name
      if (!name) return {}
      const custom = { ...(r.custom ?? {}) }
      if (p.value === null || p.value === '') delete custom[name]
      else custom[name] = p.value
      return { custom }
    },
  })
  register<ReorderP>('issues.Reorder', {
    field: 'rank',
    read: (r) => ({ rank: r.rank }),
    write: (p, r) => ({ rank: rankBetween(p.after && cache.issue(p.orgId, p.after)?.rank, p.before && cache.issue(p.orgId, p.before)?.rank) ?? r.rank }),
  })
  register<SetTitleP>('issues.SetTitle', {
    field: 'title',
    read: (r) => ({ title: r.title }),
    write: (p) => ({ title: p.title }),
  })
}

function fieldHandler<P extends Target>(deps: Deps, f: Field<P>): CommandHandler {
  const { qc, queue, cache, signals } = deps
  return {
    apply: (e) => {
      const p = e.payload as P
      const row = cache.issue(p.orgId, p.issueId)
      if (!row) return undefined
      cache.changes.open(p.issueId, row.projectId, row)
      const prev = f.read(row)
      cache.patchIssue(p.orgId, p.issueId, f.write(p, row))
      return prev
    },
    acked: (e, res) => {
      const { respread, ...i } = res as IssueReorderedJSON
      const cur = cache.issue(e.orgId, i.id)
      // Every rank of the project is new: this one compares with the others once the lists are read again.
      cache.setIssue(e.orgId, { ...cur, ...i, criteria: i.criteria, ...(respread && cur ? { rank: cur.rank } : {}), pending: false, failed: undefined })
      cache.settled(e.orgId, i.projectId, i.id)
      if (respread) void qc.invalidateQueries({ queryKey: ['issues', e.orgId, 'issueList', i.projectId] })
      cache.reapplyFor(i.id)
      signals.emit({ kind: 'saved', orgId: e.orgId, id: i.id, field: f.field })
      void qc.invalidateQueries({ queryKey: ['today', e.orgId] })
    },
    rejected: (e, err) => {
      const p = e.payload as P
      if (e.prev && typeof e.prev === 'object') {
        cache.patchIssue(p.orgId, p.issueId, e.prev as Partial<IssueRow>)
        // Later changes of the same field replaced this one's value: they now roll back to what it replaced.
        for (const x of queue.entries()) if (x.name === e.name && x.target === e.target) queue.update(x, { prev: e.prev })
      }
      queue.dropFollowing(e)
      // After the moves that followed it are gone: a change still waiting keeps this one open.
      takenBack(deps, p.orgId, p.issueId)
      // The rank put back may be older than the lists: someone may have moved issues since.
      if (f.field === 'rank') staleOrder(deps, p.orgId, p.issueId)
      cache.reapplyFor(p.issueId)
      const row = cache.issue(p.orgId, p.issueId)
      // A custom attribute's refusal names the attribute, so it shows under that field.
      const attribute = (p as { attribute?: unknown }).attribute
      // The Undo message says why an undo was refused (features/undo).
      if (e.meta?.undo) return
      signals.emit({
        kind: 'rejected', orgId: p.orgId, id: p.issueId, title: row?.title ?? '', message: issuesErrorCopy(err), create: false, field: f.field,
        ...(typeof attribute === 'string' ? { attribute } : {}),
      })
    },
    discarded: (e) => {
      const p = e.payload as P
      if (e.prev && typeof e.prev === 'object') cache.patchIssue(p.orgId, p.issueId, e.prev as Partial<IssueRow>)
      takenBack(deps, p.orgId, p.issueId)
      if (f.field === 'rank') staleOrder(deps, p.orgId, p.issueId)
      cache.reapplyFor(p.issueId)
    },
  }
}

function takenBack({ cache }: Deps, orgId: string, issueId: string) {
  const projectId = cache.issue(orgId, issueId)?.projectId
  if (projectId) cache.takenBack(orgId, projectId, issueId)
}

/** Has the lists of the issue's project read again. */
function staleOrder({ qc, cache }: Deps, orgId: string, issueId: string) {
  const projectId = cache.issue(orgId, issueId)?.projectId
  if (projectId) void qc.invalidateQueries({ queryKey: ['issues', orgId, 'issueList', projectId] })
}
