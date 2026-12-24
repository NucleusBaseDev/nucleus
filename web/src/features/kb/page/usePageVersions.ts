import { useRef } from 'react'
import { useKb } from '../../../data/kbHooks'
import { useVersioning } from '../../history'
import type { PageDraft } from './usePageDraft'

/** The page's versions. ⌘S and Restore first save the name and the text still being typed; the title registers how in `commitTitle`. */
export function usePageVersions({ orgId, pageId, canEdit, draft }: { orgId: string; pageId: string; canEdit: boolean; draft: PageDraft }) {
  const kb = useKb()
  const commitTitle = useRef<() => void>(() => {})
  const v = useVersioning({
    orgId,
    kind: 'page',
    itemId: pageId,
    flush: () => {
      commitTitle.current()
      draft.flush()
    },
    revision: () => kb.pageMeta(orgId, pageId)?.revision,
    isPaused: () => !!kb.staleOf(pageId),
    readOnly: !canEdit,
    onRestored: draft.restartEditor,
  })
  return { v, commitTitle }
}
