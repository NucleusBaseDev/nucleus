import { useCallback, useEffect, useRef, useState, type RefObject } from 'react'
import { useIssueDetail, useIssues, useIssuesVersion } from '../../../data/issuesHooks'
import type { Doc } from '../../../editor/schema/model'
import { announce } from '../../../ui/announce'
import { AUTOSAVE_MS, useSaveOnLeave } from '../../../ui/useSaveOnLeave'
import { useSafeReload } from '../../history'

/**
 * The description while it is edited: autosaved with the page rules (a pause
 * in typing, leaving the screen, hiding or closing the tab), and what happens
 * when it changed elsewhere. `flushRef` is given the save, for ⌘S and Restore.
 */
export function useDescriptionDraft({ orgId, issueId, editing, flushRef }: { orgId: string; issueId: string; editing: boolean; flushRef: RefObject<() => void> }) {
  const issues = useIssues()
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
    if (incoming && !editing && !pending.current && issues.adoptIncoming(orgId, issueId)) setEditorKey((k) => k + 1)
  }, [incoming, editing, issues, orgId, issueId])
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
  /** Keeps the edits a newer save left behind as a version of their own. */
  const keepEdits = () => {
    flush()
    if (!issues.keepStale(orgId, issueId)) announce('The original revision is unavailable. Copy your text to preserve it.', 'assertive')
  }

  return {
    detail,
    /** Changes when the editor must start again from the held description. */
    editorKey,
    /** Edits not handed to the command queue yet. */
    dirty,
    stale,
    /** The number of the version this tab's edits were kept as, until dismissed. */
    kept,
    reload,
    onChange,
    keepEdits,
  }
}
