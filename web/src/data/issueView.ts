// A project's issue list as the person views it (FR-40, FR-46, FR-47): the
// filters, sort and grouping kept in the project route's search params, and
// the same filter and sort rules the server applies, run on cached rows so
// creates and changes made here land in the right place at once.

import { PRIORITY_NAME, type IssueListParams, type IssueTypeJSON, type LabelJSON, type Priority, type ProjectMemberJSON, type StatusCategory, type StatusJSON } from './client'
import { assigneeDeactivated, assigneeName } from './issuePeople'
import type { IssueRow, ProjectRow } from './issueRows'

/** The status categories in display order. */
export const CATEGORY_ORDER: StatusCategory[] = ['backlog', 'unstarted', 'started', 'done']

/** Statuses in list order: category order, then rank. */
export function orderStatuses(statuses: StatusJSON[]): StatusJSON[] {
  return [...statuses].sort(
    (a, b) => CATEGORY_ORDER.indexOf(a.category) - CATEGORY_ORDER.indexOf(b.category) || a.rank.localeCompare(b.rank) || a.id.localeCompare(b.id),
  )
}

/** Issue types in list order: rank. */
export function orderTypes(types: IssueTypeJSON[]): IssueTypeJSON[] {
  return [...types].sort((a, b) => a.rank.localeCompare(b.rank) || a.id.localeCompare(b.id))
}

// ---- the view -----------------------------------------------------------------

export const SORT_FIELDS = ['number', 'title', 'status', 'type', 'priority', 'assignee', 'due', 'created', 'updated', 'manual'] as const
export type SortField = (typeof SORT_FIELDS)[number]
export const SORT_NAME: Record<SortField, string> = {
  number: 'Number', title: 'Title', status: 'Status', type: 'Type', priority: 'Priority', assignee: 'Assignee', due: 'Due date', created: 'Created', updated: 'Updated', manual: 'Manual',
}

export const GROUP_FIELDS = ['status', 'type', 'assignee', 'priority', 'label', 'none'] as const
export type GroupField = (typeof GROUP_FIELDS)[number]
export const GROUP_NAME: Record<GroupField, string> = { status: 'Status', type: 'Type', assignee: 'Assignee', priority: 'Priority', label: 'Label', none: 'No grouping' }

export const DUE_FILTERS = ['overdue', 'today', 'week', 'none', 'any'] as const
export type DueFilter = (typeof DUE_FILTERS)[number]
export const DUE_NAME: Record<DueFilter, string> = { overdue: 'Overdue', today: 'Due today', week: 'Due in the next 7 days', none: 'No due date', any: 'Has a due date' }

/** The filters, by search param. Values: ids (status, type, label), user ids (assignee), priorities, due filters; `none` for no assignee or no label. */
export const FILTER_KEYS = ['status', 'type', 'assignee', 'priority', 'label', 'due'] as const
export type FilterKey = (typeof FILTER_KEYS)[number]
export const FILTER_NAME: Record<FilterKey, string> = { status: 'Status', type: 'Type', assignee: 'Assignee', priority: 'Priority', label: 'Label', due: 'Due date' }

/** No assignee, or no label, in a filter. */
export const NONE = 'none'

export type ListView = Record<FilterKey, string[]> & { q: string; sort: SortField; dir: 'asc' | 'desc'; group: GroupField }

/** The view as the project route's search params: only what differs from the default. */
export type ViewSearch = Partial<Record<FilterKey, string[]>> & { q?: string; sort?: SortField; dir?: 'asc' | 'desc'; group?: GroupField }

/** A sort field's own direction: newest first for number, created and updated, urgent first for priority, else ascending (as the server). */
export const defaultDir = (sort: SortField): 'asc' | 'desc' => (sort === 'number' || sort === 'created' || sort === 'updated' || sort === 'priority' ? 'desc' : 'asc')

export const DEFAULT_VIEW: ListView = { status: [], type: [], assignee: [], priority: [], label: [], due: [], q: '', sort: 'number', dir: 'desc', group: 'status' }

const strings = (v: unknown): string[] => {
  const list = Array.isArray(v) ? v : typeof v === 'string' && v ? [v] : []
  return [...new Set(list.filter((x): x is string => typeof x === 'string' && x !== ''))]
}

/** Reads a view from search params, ignoring what is not one. */
export function viewFromSearch(s: Record<string, unknown> | undefined): ListView {
  const v: ListView = { ...DEFAULT_VIEW }
  if (!s) return v
  for (const k of FILTER_KEYS) v[k] = strings(s[k])
  v.due = v.due.filter((d) => (DUE_FILTERS as readonly string[]).includes(d))
  if (typeof s.q === 'string') v.q = s.q.slice(0, 200)
  if (typeof s.sort === 'string' && (SORT_FIELDS as readonly string[]).includes(s.sort)) v.sort = s.sort as SortField
  // The order by hand has one direction: reversed, a place in it would read the wrong way round.
  v.dir = v.sort !== 'manual' && (s.dir === 'asc' || s.dir === 'desc') ? s.dir : defaultDir(v.sort)
  if (typeof s.group === 'string' && (GROUP_FIELDS as readonly string[]).includes(s.group)) v.group = s.group as GroupField
  return v
}

/** The view as search params: what differs from the default only. */
export function searchOfView(v: ListView): ViewSearch {
  const s: ViewSearch = {}
  for (const k of FILTER_KEYS) if (v[k].length) s[k] = [...v[k]]
  if (v.q) s.q = v.q
  if (v.sort !== 'number') s.sort = v.sort
  if (v.dir !== defaultDir(v.sort)) s.dir = v.dir
  if (v.group !== 'status') s.group = v.group
  return s
}

/** The project route's validateSearch. */
export const validateViewSearch = (s: Record<string, unknown>): ViewSearch => searchOfView(viewFromSearch(s))

/** How many filter values are on (the Filter button's count pill); the title text counts as one. */
export const filterCount = (v: ListView) => FILTER_KEYS.reduce((n, k) => n + v[k].length, 0) + (v.q.trim() ? 1 : 0)

export const hasFilters = (v: ListView) => filterCount(v) > 0

/** The view with every filter off; sort and grouping stay. */
export const clearFilters = (v: ListView): ListView => ({ ...v, status: [], type: [], assignee: [], priority: [], label: [], due: [], q: '' })

/** The view with filter values the project no longer has (a deleted label, a member who left) left out. */
export function sanitizeView(v: ListView, p: ProjectRow): ListView {
  const keep = (k: FilterKey, ids: string[] | undefined, none = false) => {
    if (!ids) return v[k]
    return v[k].filter((x) => ids.includes(x) || (none && x === NONE))
  }
  const next = {
    ...v,
    status: keep('status', p.statuses?.map((s) => s.id)),
    type: keep('type', p.types?.map((t) => t.id)),
    assignee: keep('assignee', p.members && [...p.members, ...(p.deactivatedMembers ?? [])].map((m) => m.userId), true),
    priority: v.priority.filter((x) => x in PRIORITY_NAME),
    label: keep('label', p.labels?.map((l) => l.id), true),
  }
  return FILTER_KEYS.every((k) => next[k].length === v[k].length) ? v : next
}

/**
 * The cache key of the view's server list: 'all' for the project's plain list
 * (no filters, newest first, by status), which every create and count uses.
 */
export function viewKey(v: ListView): string {
  const s = searchOfView({ ...v, q: v.q.trim() })
  return Object.keys(s).length ? JSON.stringify(s, Object.keys(s).sort()) : 'all'
}

/** The server list's query params; today is the viewer's local date (the due filters). */
export function viewParams(v: ListView, today: string): IssueListParams {
  return {
    status: v.status, type: v.type, assignee: v.assignee, priority: v.priority, label: v.label, due: v.due,
    q: v.q.trim() || undefined,
    sort: v.sort === 'number' ? undefined : v.sort,
    dir: v.dir === defaultDir(v.sort) ? undefined : v.dir,
    group: v.group === 'none' ? undefined : v.group,
    today: v.due.length ? today : undefined,
  }
}

// ---- the server's rules, on cached rows -----------------------------------------

/** The viewer's local date, YYYY-MM-DD: "today" of the due filters. */
export function localDate(now: Date = new Date()): string {
  const p = (n: number) => String(n).padStart(2, '0')
  return `${now.getFullYear()}-${p(now.getMonth() + 1)}-${p(now.getDate())}`
}

/** The local date days after date (YYYY-MM-DD). */
function plusDays(date: string, days: number): string {
  const [y, m, d] = date.split('-').map(Number)
  return new Date(Date.UTC(y, m - 1, d + days)).toISOString().slice(0, 10)
}

/** Whether the row passes the view's filters (values in one filter: any; filters: all), as the server decides. */
export function matchesView(r: IssueRow, v: ListView, p: ProjectRow, today: string): boolean {
  if (v.status.length && !v.status.includes(r.statusId)) return false
  if (v.type.length && !v.type.includes(r.typeId)) return false
  if (v.priority.length && !v.priority.includes(r.priority)) return false
  const who = r.assigneeId ?? ''
  if (v.assignee.length && !(who ? v.assignee.includes(who) : v.assignee.includes(NONE))) return false
  const labels = r.labelIds ?? []
  if (v.label.length && !(labels.length ? labels.some((l) => v.label.includes(l)) : v.label.includes(NONE))) return false
  if (v.due.length) {
    const due = r.dueDate ?? ''
    const done = p.statuses?.find((s) => s.id === r.statusId)?.category === 'done'
    const week = plusDays(today, 6)
    const ok = v.due.some((d) =>
      d === 'overdue' ? !!due && due < today && !done
        : d === 'today' ? due === today
          : d === 'week' ? !!due && due >= today && due <= week
            : d === 'none' ? !due
              : !!due)
    if (!ok) return false
  }
  const q = v.q.trim()
  if (q && !asciiFold(r.title).includes(asciiFold(q))) return false
  return true
}

/** ASCII letters folded, as SQLite's LIKE and NOCASE compare. */
const asciiFold = (s: string) => s.replace(/[A-Z]/g, (c) => c.toLowerCase())

const PRIORITY_RANK: Record<Priority, number> = { none: 0, low: 1, medium: 2, high: 3, urgent: 4 }

/** The comparator of the view's sort; ties newest first, unconfirmed creates (number 0) newest of all. Empty values sort last. */
export function compareIssues(v: ListView, p: ProjectRow): (a: IssueRow, b: IssueRow) => number {
  const desc = v.dir === 'desc'
  const number = (r: IssueRow) => (r.number === 0 ? Number.MAX_SAFE_INTEGER : r.number)
  const statuses = orderStatuses(p.statuses ?? []).map((s) => s.id)
  const types = orderTypes(p.types ?? []).map((t) => t.id)
  const members = (p.members ?? []).map((m) => m.userId)
  const key = (r: IssueRow): number | string => {
    switch (v.sort) {
      case 'title': return asciiFold(r.title)
      case 'status': return statuses.indexOf(r.statusId)
      case 'type': return types.indexOf(r.typeId)
      case 'priority': return r.priority === 'none' ? (desc ? 0 : 5) : PRIORITY_RANK[r.priority]
      case 'assignee': {
        const at = members.indexOf(r.assigneeId ?? '')
        if (at >= 0) return at
        if (!r.assigneeId) return desc ? -2 : 1_000_001
        return desc ? -1 : 1_000_000
      }
      case 'due': return r.dueDate || (desc ? '' : '9999-99-99')
      case 'created': return r.createdAt ?? ''
      case 'updated': return r.updatedAt ?? ''
      case 'manual': return r.rank ?? ''
      default: return number(r)
    }
  }
  return (a, b) => {
    const ka = key(a)
    const kb = key(b)
    const c = ka < kb ? -1 : ka > kb ? 1 : 0
    return (desc ? -c : c) || number(b) - number(a)
  }
}

/** One group of the list or one board column: the value of the grouped field ('' for no assignee or no label) and its issues in view order. */
export type ListGroup = {
  value: string
  name: string
  issues: IssueRow[]
  status?: StatusJSON
  /** All of the project's statuses, in order, beside `status`: the icon of one depends on the others. */
  statuses?: StatusJSON[]
  label?: LabelJSON
  priority?: Priority
  member?: ProjectMemberJSON
  /** Of an assignee who can't be assigned any more: they left the project, or their account is deactivated. */
  left?: boolean
  /** Of an assignee who left, because their account is deactivated. */
  deactivated?: boolean
}

/** Priorities as groups take them: urgent first, no priority last. */
export const PRIORITY_GROUPS: Priority[] = ['urgent', 'high', 'medium', 'low', 'none']

/**
 * The rows (already in view order) in the groups of the field, every group of
 * the project shown even when empty: statuses and types in list order,
 * members by name then people who left then Unassigned, priorities urgent
 * first, labels by name then No label. A row with several labels is in each
 * of its label groups.
 */
/** The values of the grouped field an issue is counted under, as the server counts them ('' is no assignee or no label). */
export function groupValues(r: IssueRow, group: GroupField): string[] {
  switch (group) {
    case 'status':
      return [r.statusId]
    case 'type':
      return [r.typeId]
    case 'assignee':
      return [r.assigneeId ?? '']
    case 'priority':
      return [r.priority]
    case 'label':
      return r.labelIds?.length ? r.labelIds : ['']
  }
  return []
}

export function groupRows(p: ProjectRow, rows: IssueRow[], group: GroupField): ListGroup[] {
  let groups: ListGroup[]
  const place = (find: (r: IssueRow) => ListGroup[]) => {
    for (const r of rows) for (const g of find(r)) g.issues.push(r)
    return groups
  }
  switch (group) {
    case 'status': {
      const statuses = orderStatuses(p.statuses ?? [])
      groups = statuses.map((s) => ({ value: s.id, name: s.name, status: s, statuses, issues: [] }))
      const by = new Map(groups.map((g) => [g.value, g]))
      return place((r) => [by.get(r.statusId) ?? groups[0]].filter(Boolean))
    }
    case 'type': {
      groups = orderTypes(p.types ?? []).map((t) => ({ value: t.id, name: t.name, issues: [] }))
      const by = new Map(groups.map((g) => [g.value, g]))
      return place((r) => [by.get(r.typeId) ?? groups[0]].filter(Boolean))
    }
    case 'priority': {
      groups = PRIORITY_GROUPS.map((v) => ({ value: v, name: PRIORITY_NAME[v], priority: v, issues: [] }))
      const by = new Map(groups.map((g) => [g.value, g]))
      return place((r) => [by.get(r.priority) ?? groups[groups.length - 1]])
    }
    case 'assignee': {
      groups = (p.members ?? []).map((m) => ({ value: m.userId, name: m.username, member: m, issues: [] }))
      const by = new Map(groups.map((g) => [g.value, g]))
      const left: ListGroup[] = []
      const none: ListGroup = { value: '', name: 'Unassigned', issues: [] }
      for (const r of rows) {
        const id = r.assigneeId ?? ''
        if (id && !by.has(id)) {
          const g: ListGroup = { value: id, name: assigneeName(r, p), left: true, deactivated: assigneeDeactivated(r, p), issues: [] }
          by.set(id, g)
          left.push(g)
        }
      }
      // As the server orders them (Reader.shownGroups), in every browser language.
      left.sort((a, b) => (asciiFold(a.name) < asciiFold(b.name) ? -1 : asciiFold(a.name) > asciiFold(b.name) ? 1 : 0))
      groups = [...groups, ...left, none]
      return place((r) => [r.assigneeId ? by.get(r.assigneeId)! : none])
    }
    case 'label': {
      groups = (p.labels ?? []).map((l) => ({ value: l.id, name: l.name, label: l, issues: [] }))
      const by = new Map(groups.map((g) => [g.value, g]))
      const none: ListGroup = { value: '', name: 'No label', issues: [] }
      groups.push(none)
      return place((r) => {
        const on = (r.labelIds ?? []).map((id) => by.get(id)).filter((g): g is ListGroup => !!g)
        return on.length ? on : [none]
      })
    }
    default:
      return [{ value: '', name: 'All issues', issues: [...rows] }]
  }
}

/** The view's rows: filtered, sorted and grouped. */
export function arrange(p: ProjectRow, rows: IssueRow[], v: ListView, today: string): ListGroup[] {
  const shown = rows.filter((r) => matchesView(r, v, p, today)).sort(compareIssues(v, p))
  return groupRows(p, shown, v.group)
}

/** The board's order of the groups' issues, each issue once (J/K); the list's is nestedOrder. */
export function viewOrder(groups: ListGroup[]): string[] {
  return [...new Set(groups.flatMap((g) => g.issues.map((i) => i.id)))]
}
