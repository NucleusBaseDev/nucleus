import { QueryClient } from '@tanstack/react-query'
import { describe, expect, it, vi } from 'vitest'
import type { Doc } from '../editor/schema/model'
import * as client from './client'
import { ApiError, type TimelineEntryJSON } from './client'
import { addComment, attributeErrorCopy, commentErrorCopy, commentsKeys, emptyComment, eventText, restoreComment, trashComment } from './comments'
import type { IssuesData } from './issues'

const ORG = 'org'
const ISSUE = 'issue'
const doc = (text: string): Doc => ({ schemaVersion: 1, content: [{ type: 'paragraph', content: text ? [{ type: 'text', text }] : [] }] }) as Doc
const event = (id: string, at: string): TimelineEntryJSON => ({ kind: 'event', id, at, actorId: 'u', actorLabel: 'Ana', actorKind: 'user', command: 'issues.SetStatus', action: 'update', changedFields: ['status'] })

function setup() {
  const qc = new QueryClient()
  qc.setQueryData(commentsKeys.timeline(ORG, ISSUE), { pages: [{ issueId: ISSUE, entries: [event('e2', '2026-12-02T00:00:00Z'), event('e1', '2026-12-01T00:00:00Z')] }], pageParams: [undefined] })
  const revisions: number[] = []
  const issues = { noteRevision: (_o: string, _i: string, r: number) => revisions.push(r) } as unknown as IssuesData
  const entries = () => (qc.getQueryData(commentsKeys.timeline(ORG, ISSUE)) as { pages: { entries: { id: string; pending?: boolean; trashed?: boolean }[] }[] }).pages[0].entries
  return { qc, issues, revisions, entries }
}

describe('comments data layer', () => {
  it('shows a posted comment at once and replaces it with the server entry', async () => {
    const s = setup()
    const spy = vi.spyOn(client, 'command').mockImplementation(async (_name, payload) => {
      const p = payload as { commentId: string }
      expect(s.entries()[0]).toMatchObject({ id: p.commentId, pending: true })
      return { commandId: 'c', result: { kind: 'comment', id: p.commentId, at: 'now', actorId: 'u', actorLabel: 'Ana', actorKind: 'user', canTrash: true, issueRevision: 7 } } as never
    })
    try {
      const entry = await addComment(s.qc, s.issues, ORG, ISSUE, doc('Hi'), { id: 'u', name: 'Ana' })
      expect(spy).toHaveBeenCalledWith('issues.AddComment', expect.objectContaining({ orgId: ORG, issueId: ISSUE, content: doc('Hi') }))
      expect(s.entries()[0]).toEqual(entry)
      expect(s.entries()[0].pending).toBeUndefined()
      expect(s.revisions).toEqual([7])
    } finally {
      spy.mockRestore()
    }
  })

  it('takes a refused comment out again', async () => {
    const s = setup()
    const spy = vi.spyOn(client, 'command').mockRejectedValue(new ApiError(403, 'forbidden', 'no'))
    try {
      await expect(addComment(s.qc, s.issues, ORG, ISSUE, doc('Hi'), { id: 'u', name: 'Ana' })).rejects.toThrow()
      expect(s.entries().map((e) => e.id)).toEqual(['e2', 'e1'])
    } finally {
      spy.mockRestore()
    }
  })

  it('marks a trashed comment once the server agrees, and Undo brings it back', async () => {
    const s = setup()
    s.qc.setQueryData(commentsKeys.timeline(ORG, ISSUE), { pages: [{ issueId: ISSUE, entries: [{ ...event('c1', 'now'), kind: 'comment' }] }], pageParams: [undefined] })
    const spy = vi.spyOn(client, 'command').mockResolvedValue({ commandId: 'c', result: { commentId: 'c1', issueId: ISSUE, trashUnitId: 't', issueRevision: 9 } } as never)
    try {
      await trashComment(s.qc, s.issues, ORG, ISSUE, 'c1')
      expect(s.entries()).toMatchObject([{ id: 'c1', trashed: true }])
      expect(s.revisions).toEqual([9])
      spy.mockResolvedValue({ commandId: 'c', result: { kind: 'comment', id: 'c1', at: 'now', actorId: 'u', actorLabel: 'Ana', actorKind: 'user', canTrash: true, issueRevision: 10 } } as never)
      await restoreComment(s.qc, s.issues, ORG, ISSUE, 'c1')
      expect(spy).toHaveBeenLastCalledWith('issues.RestoreComment', { orgId: ORG, issueId: ISSUE, commentId: 'c1' })
      expect(s.entries()[0].trashed).toBeUndefined()
      expect(s.revisions).toEqual([9, 10])
    } finally {
      spy.mockRestore()
    }
  })

  it('words events, empty comments and refusals', () => {
    expect(eventText(event('e', 'now'))).toBe('changed the status')
    expect(eventText({ ...event('e', 'now'), changedFields: ['custom:Team'] })).toBe('changed the Team')
    expect(eventText({ ...event('e', 'now'), changedFields: ['status', 'claim'] })).toMatch(/status.*claim/)
    expect(eventText({ ...event('e', 'now'), command: 'issues.ClaimIssue', changedFields: ['claim'] })).toBe('claimed the issue')
    expect(eventText({ ...event('e', 'now'), command: 'issues.ReleaseIssue', changedFields: ['claim'] })).toBe('released the issue')
    const choices = { ...event('e', 'now'), command: 'issues.SetChoicesDone', changedFields: ['choicesDone'] }
    expect(eventText({ ...choices, changes: [{ field: 'choicesDone', from: null, to: { text: 'Ana' } }] })).toBe('finished choosing')
    expect(eventText({ ...choices, changes: [{ field: 'choicesDone', from: { text: 'Ana' }, to: null }] })).toBe('reopened the choices')
    expect(eventText({ ...event('e', 'now'), action: 'create' })).toBe('created the issue')
    expect(emptyComment(doc(''))).toBe(true)
    expect(emptyComment(doc('  '))).toBe(true)
    expect(emptyComment(doc('x'))).toBe(false)
    expect(commentErrorCopy({ code: 'forbidden', details: { reason: 'comment_author' } })).toBe('Only its author or an admin can trash this comment.')
    expect(attributeErrorCopy({ code: 'conflict', details: { reason: 'limit' } })).toMatch(/at most 20/)
    expect(attributeErrorCopy({ code: 'validation', details: { reason: 'attribute_value', type: 'number' } })).toBe('Use a number.')
  })
})
