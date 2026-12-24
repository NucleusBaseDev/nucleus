import { useEffect } from 'react'
import { useKb } from '../../../data/kbHooks'
import { announce } from '../../../ui/announce'
import { useSafeReload } from '../../history'
import type { PageDraft } from './usePageDraft'

/** What happens when the page changes elsewhere while it is open: shown at once, or a choice about this tab's own edits. */
export function usePageChanges({ orgId, pageId, draft, editing }: { orgId: string; pageId: string; draft: PageDraft; editing: boolean }) {
  const kb = useKb()
  const { discard, restartEditor, hasUnsaved } = draft
  // Changed elsewhere since the held copy: shown at once in read mode (edit mode
  // waits, as a rebuild would drop the caret). Edits of this tab's own meet the
  // changed-page notice when they save.
  const incoming = kb.incomingOf(pageId)
  useEffect(() => {
    if (incoming && !editing && !hasUnsaved() && kb.adoptIncoming(orgId, pageId)) restartEditor()
  }, [incoming, editing, kb, orgId, pageId, hasUnsaved, restartEditor])
  const kept = kb.keptNoticeOf(pageId)
  useEffect(() => {
    if (kept) announce(`Your edits were kept as version ${kept}.`)
  }, [kept])

  const stale = kb.staleOf(pageId)
  const reload = useSafeReload(stale, kb.queue.storageFailed, () => kb.keepStale(orgId, pageId), () => {
    discard()
    kb.reloadStale(orgId, pageId)
    restartEditor()
  })
  /** Keeps the edits a newer save left behind as a version of their own. */
  const keepEdits = () => {
    draft.flush()
    if (!kb.keepStale(orgId, pageId)) announce('The original revision is unavailable. Copy your text to preserve it.', 'assertive')
  }
  return {
    stale,
    /** The number of the version this tab's edits were kept as, until dismissed. */
    kept,
    reload,
    keepEdits,
  }
}
