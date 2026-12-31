// Issue comments, the issue timeline and custom attributes (FR-48, FR-49)
// in the AD-16 data layer. The timeline is read newest first in
// pages (the view opens at the end and loads older entries on request) and
// shown oldest first. A posted comment is appended at once and replaced by
// the server's entry; a refused one is taken out again. Attribute
// definitions refetch every issue read of the organization, since each
// carries the attributes that apply.

import { infiniteQueryOptions, useInfiniteQuery, useQuery, type InfiniteData, type QueryClient } from '@tanstack/react-query'
import type { Doc } from '../editor/schema/model'
import {
  command,
  getAttributes,
  getTimeline,
  newId,
  type AttributeDefJSON,
  type AttributeType,
  type CommentAddedJSON,
  type CommentTrashedJSON,
  type TimelineEntryJSON,
  type TimelineJSON,
} from './client'
import { issuesKeys, type IssuesData } from './issues'

export const commentsKeys = {
  timeline: (orgId: string, issueId: string) => ['timeline', orgId, issueId] as const,
  attributes: (orgId: string, workspaceId?: string) => ['attributes', orgId, workspaceId ?? ''] as const,
}

/** A timeline entry as this tab shows it: a comment may still be on its way. */
export type TimelineEntry = TimelineEntryJSON & { pending?: boolean; trashed?: boolean }

type Pages = InfiniteData<TimelineJSON & { entries: TimelineEntry[] }, string | undefined>

export function timelineQuery(orgId: string, issueId: string) {
  return infiniteQueryOptions({
    queryKey: commentsKeys.timeline(orgId, issueId),
    queryFn: ({ pageParam, signal }) => getTimeline(orgId, issueId, pageParam, signal),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (last) => last.nextCursor,
    staleTime: 15_000,
  })
}

/** The issue's timeline, oldest first, with whether older entries remain. */
export function useTimeline(orgId: string, issueId: string, enabled = true) {
  const q = useInfiniteQuery({ ...timelineQuery(orgId, issueId), enabled })
  const entries: TimelineEntry[] = (q.data?.pages ?? []).flatMap((p) => p.entries).slice().reverse()
  return { query: q, entries, hasOlder: !!q.hasNextPage, loadOlder: () => void q.fetchNextPage() }
}

/** UI copy for a refused comment command. */
export function commentErrorCopy(err: { code: string; details?: Record<string, unknown> }): string {
  switch (err.code) {
    case 'too_large':
      return 'This comment is too long to post.'
    case 'validation':
      return err.details?.reason === 'comment' ? 'Write something first.' : 'This comment has content that can’t be posted.'
    case 'forbidden':
      return err.details?.reason === 'comment_author' ? 'Only its author or an admin can trash this comment.' : 'You don’t have access to comment here.'
    case 'not_found':
      return 'This comment or issue isn’t there any more.'
    default:
      return 'Couldn’t post. Try again.'
  }
}

/** Whether a comment tree has any text or block worth posting. */
export function emptyComment(d: Doc): boolean {
  const has = (n: unknown): boolean => {
    if (!n || typeof n !== 'object') return false
    const node = n as { type?: string; text?: string; content?: unknown[] }
    if (node.type === 'text') return !!node.text?.trim()
    if (node.type && node.type !== 'paragraph' && node.type !== 'heading') return true
    return (node.content ?? []).some(has)
  }
  return !(d.content ?? []).some(has)
}

/**
 * issues.AddComment: the comment shows at the end of the timeline at once;
 * the server's entry replaces it. Rejects (and takes it out) when refused.
 */
export async function addComment(qc: QueryClient, issues: IssuesData, orgId: string, issueId: string, body: Doc, author: { id: string; name: string }) {
  const commentId = newId()
  const key = commentsKeys.timeline(orgId, issueId)
  const local: TimelineEntry = {
    kind: 'comment', id: commentId, at: new Date().toISOString(), actorId: author.id, actorLabel: author.name, actorKind: 'user',
    body, canTrash: true, pending: true,
  }
  await qc.cancelQueries({ queryKey: key })
  const patch = (fn: (entries: TimelineEntry[]) => TimelineEntry[]) =>
    qc.setQueryData<Pages>(key, (d) => (d ? { ...d, pages: d.pages.map((p, i) => (i === 0 ? { ...p, entries: fn(p.entries) } : p)) } : d))
  if (qc.getQueryData<Pages>(key)) patch((e) => [local, ...e])
  else qc.setQueryData<Pages>(key, { pages: [{ issueId, entries: [local] }], pageParams: [undefined] })
  try {
    const res = await command<CommentAddedJSON>('issues.AddComment', { orgId, issueId, commentId, content: body })
    const { issueRevision, ...entry } = res.result
    patch((e) => e.map((x) => (x.id === commentId ? entry : x)))
    noteOwn(issues, orgId, issueId, issueRevision)
    return entry
  } catch (err) {
    patch((e) => e.filter((x) => x.id !== commentId))
    throw err
  }
}

/**
 * issues.TrashComment: once the server agrees, the comment's place shows
 * "moved to the trash" with Undo until the timeline is next read.
 */
export async function trashComment(qc: QueryClient, issues: IssuesData, orgId: string, issueId: string, commentId: string) {
  const res = await command<CommentTrashedJSON>('issues.TrashComment', { orgId, issueId, commentId })
  patchEntry(qc, orgId, issueId, commentId, (x) => ({ ...x, trashed: true }))
  noteOwn(issues, orgId, issueId, res.result.issueRevision)
}

/** issues.RestoreComment (Undo): the comment comes back in its place. */
export async function restoreComment(qc: QueryClient, issues: IssuesData, orgId: string, issueId: string, commentId: string) {
  const res = await command<CommentAddedJSON>('issues.RestoreComment', { orgId, issueId, commentId })
  const { issueRevision, ...entry } = res.result
  patchEntry(qc, orgId, issueId, commentId, () => entry)
  noteOwn(issues, orgId, issueId, issueRevision)
}

// The issue revision each of this tab's comment writes made: the timeline
// already shows it, so re-reading for it would only drop a trashed
// comment's Undo.
const ownRevisions = new Map<string, number>()

function noteOwn(issues: IssuesData, orgId: string, issueId: string, revision: number) {
  ownRevisions.set(issueId, revision)
  issues.noteRevision(orgId, issueId, revision)
}

/** Whether the issue's move from `from` to `to` was this tab's own comment write alone. */
export function ownCommentStep(issueId: string, from: number, to: number) {
  return to === from + 1 && ownRevisions.get(issueId) === to
}

function patchEntry(qc: QueryClient, orgId: string, issueId: string, id: string, fn: (x: TimelineEntry) => TimelineEntry) {
  qc.setQueryData<Pages>(commentsKeys.timeline(orgId, issueId), (d) =>
    d ? { ...d, pages: d.pages.map((p) => ({ ...p, entries: p.entries.map((x) => (x.id === id ? fn(x) : x)) })) } : d)
}

/** An event's wording: "changed the status", "created the issue", … */
export function eventText(e: TimelineEntryJSON): string {
  if (e.action === 'create') return 'created the issue'
  if (e.command === 'history.RestoreVersion') return 'restored a version'
  if (e.command?.startsWith('links.')) return e.command.includes('Unlink') ? 'removed a link' : 'added a link'
  if (e.command === 'issues.ClaimIssue') return 'claimed the issue'
  if (e.command === 'issues.ReleaseIssue') return 'released the issue'
  if (e.command === 'issues.SetChoicesDone') return e.changes?.some((c) => c.field === 'choicesDone' && !c.to) ? 'reopened the choices' : 'finished choosing'
  const names: Record<string, string> = {
    title: 'title', status: 'status', type: 'type', priority: 'priority', assignee: 'assignee', labels: 'labels',
    dueDate: 'due date', parent: 'parent', description: 'description', links: 'links', rank: 'place', claim: 'claim', choicesDone: 'choices',
  }
  const fields = (e.changedFields ?? []).map((f) => (f.startsWith('custom:') ? f.slice(7) : (names[f] ?? f)))
  if (!fields.length) return 'updated the issue'
  return `changed the ${fields.join(', ')}`
}

// ---- custom attributes ------------------------------------------------------

/** The longest attribute and option names, and text values (FR-49). */
export const MAX_ATTRIBUTE_NAME = 30
export const MAX_OPTION = 30
export const MAX_OPTIONS = 50
export const MAX_TEXT_VALUE = 500

export const ATTRIBUTE_TYPE_NAME: Record<AttributeType, string> = { text: 'Text', number: 'Number', select: 'Select', date: 'Date', user: 'Person' }

/** A level's custom attributes: the org's (no workspace), or a workspace's with the org's. */
export function useAttributes(orgId: string, workspaceId?: string) {
  return useQuery({
    queryKey: commentsKeys.attributes(orgId, workspaceId),
    queryFn: ({ signal }) => getAttributes(orgId, workspaceId, signal),
    staleTime: 0,
  })
}

/** UI copy for a refused attribute command or value. */
export function attributeErrorCopy(err: { code: string; details?: Record<string, unknown> }): string {
  const reason = err.details?.reason
  if (err.code === 'conflict' && reason === 'limit') return 'A project can have at most 20 custom attributes.'
  if (err.code === 'validation') {
    if (reason === 'name_taken') return 'An attribute with that name already applies here.'
    if (reason === 'name_empty') return 'Give it a name.'
    if (reason === 'name_long') return `Names can be up to ${MAX_ATTRIBUTE_NAME} characters.`
    if (reason === 'options') return `Give 1–${MAX_OPTIONS} options of up to ${MAX_OPTION} characters, each once.`
    if (reason === 'attribute') return 'That attribute no longer applies here.'
    if (reason === 'attribute_value') {
      switch (err.details?.type) {
        case 'number':
          return 'Use a number.'
        case 'select':
          return 'Choose one of its options.'
        case 'date':
          return 'Use a real date.'
        case 'user':
          return 'That person isn’t a member of this project.'
        default:
          return `Use up to ${MAX_TEXT_VALUE} characters.`
      }
    }
  }
  if (err.code === 'forbidden') return 'Only an admin can change attributes here.'
  if (err.code === 'not_found') return 'That attribute isn’t there any more.'
  return 'Couldn’t save. Try again.'
}

/** Refetches the level lists and every issue read of the org (each carries its attributes). */
async function attributesChanged(qc: QueryClient, orgId: string) {
  await Promise.all([
    qc.invalidateQueries({ queryKey: ['attributes', orgId] }),
    qc.invalidateQueries({ queryKey: issuesKeys.all(orgId) }),
  ])
}

const level = (workspaceId?: string) => (workspaceId ? { workspaceId } : {})

export async function defineAttribute(qc: QueryClient, orgId: string, workspaceId: string | undefined, name: string, type: AttributeType, options: string[]) {
  const res = await command<AttributeDefJSON>('issues.DefineAttribute', {
    orgId, ...level(workspaceId), attributeId: newId(), name: name.trim(), type, ...(type === 'select' ? { options } : {}),
  })
  await attributesChanged(qc, orgId)
  return res.result
}

export async function renameAttribute(qc: QueryClient, orgId: string, workspaceId: string | undefined, attributeId: string, name: string) {
  await command('issues.RenameAttribute', { orgId, ...level(workspaceId), attributeId, name: name.trim() })
  await attributesChanged(qc, orgId)
}

export async function setAttributeOptions(qc: QueryClient, orgId: string, workspaceId: string | undefined, attributeId: string, options: string[]) {
  await command('issues.SetAttributeOptions', { orgId, ...level(workspaceId), attributeId, options })
  await attributesChanged(qc, orgId)
}

export async function deleteAttribute(qc: QueryClient, orgId: string, workspaceId: string | undefined, attributeId: string) {
  await command('issues.DeleteAttribute', { orgId, ...level(workspaceId), attributeId })
  await attributesChanged(qc, orgId)
}
