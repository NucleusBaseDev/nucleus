import { useCallback, useEffect, useRef, useState } from 'react'
import { useKb } from '../../../data/kbHooks'
import type { Doc } from '../../../editor/schema/model'
import { AUTOSAVE_MS, useSaveOnLeave } from '../../../ui/useSaveOnLeave'

export type PageDraft = ReturnType<typeof usePageDraft>

/** The page while it is edited: autosaved at a pause in typing, on leaving the page, and when the tab is hidden or closed. */
export function usePageDraft(orgId: string, pageId: string) {
  const kb = useKb()
  const [editorKey, setEditorKey] = useState(0)
  const [dirty, setDirty] = useState(false)
  // Edits not saved yet, and all the editor holds: both are read from it only when needed.
  const pending = useRef<(() => Doc) | null>(null)
  const latest = useRef<(() => Doc) | null>(null)
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)
  useEffect(() => kb.registerEditorSnapshot(pageId, () => pending.current?.()), [kb, pageId])

  const flush = useCallback(
    (keepalive = false) => {
      clearTimeout(timer.current)
      const read = pending.current
      pending.current = null
      setDirty(false)
      if (read) {
        if (kb.staleOf(pageId)) kb.updateStaleContent(orgId, pageId, read())
        else kb.updateContent(orgId, pageId, read(), { keepalive })
      }
      if (keepalive) return kb.queue.protectTarget(pageId)
      return true
    },
    [kb, orgId, pageId],
  )
  useSaveOnLeave(flush)

  const onChange = (read: () => Doc) => {
    latest.current = read
    if (kb.staleOf(pageId)) {
      pending.current = null
      clearTimeout(timer.current)
      kb.updateStaleContent(orgId, pageId, read())
      return
    }
    pending.current = read
    setDirty(true)
    clearTimeout(timer.current)
    timer.current = setTimeout(() => flush(), AUTOSAVE_MS)
  }

  /** Forgets the edits, without saving them. */
  const discard = () => {
    clearTimeout(timer.current)
    pending.current = null
    latest.current = null
    setDirty(false)
  }
  const restartEditor = useCallback(() => {
    pending.current = null
    latest.current = null
    setEditorKey((k) => k + 1)
  }, [])
  const hasUnsaved = useCallback(() => !!pending.current, [])
  const typed = () => latest.current?.()

  return {
    /** Edits not handed to the command queue yet. */
    dirty,
    hasUnsaved,
    /** What the editor holds; undefined when nothing was typed since it started. */
    typed,
    onChange,
    flush,
    discard,
    /** Changes when the editor must start again from the held page. */
    editorKey,
    restartEditor,
  }
}
