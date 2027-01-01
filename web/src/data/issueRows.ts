// The rows and keys of projects and issues in the query cache (AD-16): each
// row once (`project`, `issueRow`, `issueDetail`), and lists as ids only.

import type { Doc } from '../editor/schema/model'
import type { AttributeDefJSON, GroupCountJSON, IntoStatusJSON, IssueBriefJSON, IssueJSON, IssueOverviewJSON, IssueTypeJSON, LabelJSON, ProjectJSON, ProjectMemberJSON, StatusJSON } from './client'

/** The issue fields a field command changes. */
export type IssueField = 'status' | 'type' | 'priority' | 'title' | 'assignee' | 'labels' | 'dueDate' | 'parent' | 'custom' | 'rank'

type RowState = { pending?: boolean; failed?: string; commandId?: string }

/** Fields a row this tab created does not have until the server answers. */
type Unset = 'createdBy' | 'createdAt' | 'statusChangedAt' | 'doneAt' | 'assigneeId' | 'labelIds' | 'dueDate' | 'parentId' | 'claim' | 'custom' | 'rank'
/** An issue row. A create the server has not confirmed has no key yet (number 0). */
export type IssueRow = Omit<IssueJSON, Unset | 'key'> & Partial<Pick<IssueJSON, Unset>> & { key: string | null } & RowState

/** A project row; the number of issues done this week, statuses, types, labels, members and the custom attributes that apply arrive with the project's issue list and issue view. */
export type ProjectRow = ProjectJSON & { doneThisWeek?: number; statuses?: StatusJSON[]; types?: IssueTypeJSON[]; labels?: LabelJSON[]; members?: ProjectMemberJSON[]; deactivatedMembers?: ProjectMemberJSON[] | null; attributes?: AttributeDefJSON[] }

/** An issue's description as this tab has it, and the last content_revision acknowledged for it. */
export type IssueDetail = { description: Doc; contentRevision: number }

/**
 * A list holds ordered ids only (AD-16), with the server's counts per group of its whole filtered list (FR-47)
 * and when it counted them (IssueChanges.mark).
 */
export type IdList = { ids: string[]; loaded?: boolean; pagesLoaded?: number; nextCursor?: string; loadingMore?: boolean; loadError?: string; groups?: GroupCountJSON[]; countedAt?: number }

/** The server's counts of a view and one issue's place in it, and when it counted them (IssueChanges.mark). */
export type IssueOverview = IssueOverviewJSON & { countedAt: number }

/** List or board: the list puts sub-issues under their parent, so an issue's place differs. */
export type IssueLayout = 'list' | 'board'
/** The issue whose place in a view is asked for. */
export type IssuePlace = { issueId: string; layout: IssueLayout }

/** Whether the server has more of the list than was loaded. */
export const isIncomplete = (list: IdList | undefined) => !!list && (list.loaded === false || !!list.nextCursor)

/**
 * What the issue view read says about an issue: its ids, its parent and live sub-issues as the server knows them,
 * and who put it in the status it had then (`statusId`).
 */
export type IssueRef = { id: string; projectId: string; statusId?: string; intoStatus?: IntoStatusJSON; parent?: IssueBriefJSON | null; subIssues?: IssueBriefJSON[] }

export const issuesKeys = {
  all: (orgId: string) => ['issues', orgId] as const,
  projects: (orgId: string, wsId: string) => ['issues', orgId, 'projects', wsId] as const,
  project: (orgId: string, id: string) => ['issues', orgId, 'project', id] as const,
  issueRow: (orgId: string, id: string) => ['issues', orgId, 'issueRow', id] as const,
  catalog: (orgId: string, projectId: string) => ['issues', orgId, 'catalog', projectId] as const,
  issueDetail: (orgId: string, id: string) => ['issues', orgId, 'issueDetail', id] as const,
  issueList: (orgId: string, projectId: string, view = 'all') => ['issues', orgId, 'issueList', projectId, view] as const,
  issueOverview: (orgId: string, projectId: string, view: string, place?: IssuePlace) => ['issues', orgId, 'issueOverview', projectId, view, place?.issueId ?? '', place?.layout ?? ''] as const,
  issueKey: (orgId: string, key: string) => ['issues', orgId, 'issueKey', key.toUpperCase()] as const,
}

export const EMPTY_DOC: Doc = { schemaVersion: 1, content: [] }

/** What the screens announce about issues. */
export type IssuesEvent =
  | { kind: 'created'; orgId: string; id: string; key: string; title: string }
  | { kind: 'saved'; orgId: string; id: string; field: IssueField }
  | { kind: 'rejected'; orgId: string; id: string; title: string; message: string; create: boolean; field?: IssueField; attribute?: string }
