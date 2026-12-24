import { useEffect, useRef } from 'react'
import type { PageMetaRow } from '../../../data/kb'
import type { TreeModel } from '../../../data/kbHooks'
import { expand } from '../treeUi'

/** Opening a page (or moving it) opens the folders above it, once. */
export function useRevealPage(orgId: string, model: TreeModel, page: PageMetaRow | undefined) {
  const revealed = useRef('')
  useEffect(() => {
    if (!page) return
    const chain: string[] = []
    const seen = new Set<string>()
    for (let f = model.folders.get(page.folderId); f && f.parentId && !seen.has(f.id); f = model.folders.get(f.parentId)) {
      seen.add(f.id)
      chain.push(f.id)
    }
    // Re-revealed when the page or any folder above it moves.
    const key = `${page.id}:${chain.join('/')}`
    if (revealed.current === key) return
    revealed.current = key
    if (chain.length) expand(orgId, ...chain)
  }, [page, model, orgId])
}
