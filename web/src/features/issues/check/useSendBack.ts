import { useQueryClient, type QueryClient } from '@tanstack/react-query'
import { useEffect, useRef, useState } from 'react'
import { ApiError } from '../../../data/client'
import { addComment, commentErrorCopy, trashComment } from '../../../data/comments'
import type { IssueRow, ProjectRow } from '../../../data/issues'
import { useIssues } from '../../../data/issuesHooks'
import { useSession } from '../../../data/queries'
import { newBlockId } from '../../../editor/schema/blockId'
import { SCHEMA_VERSION, type Doc } from '../../../editor/schema/model'
import { showMessage } from '../../../ui/showMessage'
import { useOfferUndo } from '../../undo'
import { changeStatus } from '../status'
import { checked } from '../undoOffer'
import { sentBackStatus } from './statuses'

/** Typed text as a comment: a paragraph for each line that says something. */
export const textToDoc = (text: string): Doc => ({
  schemaVersion: SCHEMA_VERSION,
  content: text.split('\n').map((line) => line.trim()).filter(Boolean)
    .map((line) => ({ type: 'paragraph', attrs: { id: newBlockId() }, content: [{ type: 'text', text: line }] })),
})

/** Texts that were refused after their issue was left, by issue. */
const unsent = new WeakMap<QueryClient, Map<string, string>>()

/**
 * Sends an issue back with what is missing: first the comment, and only once
 * that is saved the status, `to`. Undo takes back both. `text` stays until it is
 * saved, also when the issue is left while it is on its way and it is refused.
 */
export function useSendBack(orgId: string, issue: IssueRow, project: ProjectRow) {
  const qc = useQueryClient()
  const issues = useIssues()
  const offerUndo = useOfferUndo()
  const user = useSession().data?.user
  const [text, setText] = useState(() => unsent.get(qc)?.get(issue.id) ?? '')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const to = sentBackStatus(project.statuses ?? [])
  const left = useRef(false)
  useEffect(() => {
    left.current = false
    return () => { left.current = true }
  }, [])

  /** Answers whether it was sent. */
  const send = async (): Promise<boolean> => {
    if (busy || !to || !text.trim()) return false
    setBusy(true)
    setError('')
    unsent.get(qc)?.delete(issue.id)
    let commentId: string
    try {
      commentId = (await addComment(qc, issues, orgId, issue.id, textToDoc(text), { id: user?.id ?? '', name: user?.username ?? '' })).id
    } catch (err) {
      if (left.current) {
        unsent.set(qc, (unsent.get(qc) ?? new Map<string, string>()).set(issue.id, text))
        showMessage({ text: `${issue.key ?? issue.title} couldn’t be sent back. Open it to find your text and try again.`, urgent: true })
      }
      setError(commentErrorCopy(err instanceof ApiError ? err : { code: 'unavailable' }))
      setBusy(false)
      return false
    }
    setText('')
    setBusy(false)
    const now = issues.issue(orgId, issue.id) ?? issue
    const key = now.key ?? now.title
    if (now.statusId === to.id) {
      showMessage({ text: `Comment added to ${key}` })
      return true
    }
    const removeComment = () => trashComment(qc, issues, orgId, issue.id, commentId)
      .catch(() => showMessage({ text: `${key} is back, but its comment couldn’t be removed.`, urgent: true }))
    offerUndo(() => changeStatus(issues, orgId, now, project, to), {
      ...checked(now, `${key} sent back to ${to.name}`),
      verb: 'Send back',
      alsoUndo: () => void removeComment(),
      onRefused: () => showMessage({ text: `${key} couldn’t be moved to ${to.name}. Your comment is saved.`, urgent: true }),
    })
    return true
  }
  return { to, text, setText, busy, error, send }
}
