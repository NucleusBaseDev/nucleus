// Reading one page: its query, which starts from this tab's own unsent
// work, and the read after a restore.

import { queryOptions, type QueryClient } from '@tanstack/react-query'
import type { Doc } from '../editor/schema/model'
import type { ChoiceMarks } from './choiceMarks'
import { ApiError, getPage, type PageChoicesJSON, type PageJSON } from './client'
import type { CreatePageP } from './kbCreates'
import { EMPTY_DOC, kbKeys, type PageAi, type PageContent } from './kbRows'
import type { KbTree } from './kbTree'
import type { PageDrafts } from './pageDrafts'
import type { CommandQueue } from './queue'
import { retryOnce, storedEditsKnown } from './reads'

type Deps = { qc: QueryClient; queue: CommandQueue; tree: KbTree; drafts: PageDrafts; choices: ChoiceMarks<PageChoicesJSON> }

export class PageRead {
  private readonly deps: Deps

  constructor(deps: Deps) {
    this.deps = deps
  }

  query(orgId: string, pageId: string) {
    const { queue, tree, drafts } = this.deps
    return queryOptions({
      queryKey: kbKeys.pageContent(orgId, pageId),
      queryFn: async ({ signal }): Promise<PageContent> => {
        // Stored, unsent edits must be known before the editor starts from the server's tree.
        await storedEditsKnown(queue)
        const pending = drafts.pendingContent(pageId)
        const created = queue.find((e) => e.target === pageId && !!e.create)
        if (created) {
          const p = created.payload as CreatePageP
          // Not on the server yet: the optimistic create is the page. A copy of
          // a template has no content here: wait for the server's copy.
          if (!p.templateId) return { content: pending ?? p.content ?? EMPTY_DOC, contentRevision: drafts.acked.get(pageId) ?? 0 }
          await createSettled(queue, created.commandId)
        }
        const { content, ...meta } = this.row(orgId, await getPage(orgId, pageId, signal))
        const live = drafts.takeLiveRead(pageId)
        tree.setPageMeta(orgId, { ...meta })
        queue.reapply((e) => e.target === pageId && e.name !== 'kb.UpdatePageContent')
        return drafts.received(orgId, pageId, { content: content as Doc, contentRevision: meta.contentRevision }, live)
      },
      staleTime: Infinity,
      retry: retryOnce,
    })
  }

  /** Keeps what the read says about the AI tag and the choices beside the page's row, and returns the rest. */
  private row(orgId: string, { ai, choicesDone, ...page }: PageJSON) {
    this.deps.qc.setQueryData<PageAi>(kbKeys.pageAi(orgId, page.id), ai ?? null)
    this.deps.choices.received(orgId, page.id, choicesDone, page.content as Doc)
    return page
  }

  /** Reads the page again from the server (after a restore): the tree, the counters and the row. */
  async reload(orgId: string, pageId: string) {
    const { content, ...meta } = this.row(orgId, await getPage(orgId, pageId))
    this.deps.tree.setPageMeta(orgId, { ...meta })
    this.deps.drafts.replace(orgId, pageId, { content: content as Doc, contentRevision: meta.contentRevision })
  }
}

/** Resolves once the queued create is acknowledged; a refused (failed) create throws its error. */
function createSettled(queue: CommandQueue, commandId: string): Promise<void> {
  return new Promise((resolve, reject) => {
    const check = () => {
      const e = queue.find((x) => x.commandId === commandId)
      if (!e) return true
      if (e.state !== 'failed') return false
      const err = e.error ?? { code: 'unavailable', message: 'failed' }
      reject(new ApiError(400, err.code, err.message, err.details))
      return true
    }
    if (check()) return resolve()
    const stop = queue.subscribe(() => {
      if (check()) {
        stop()
        resolve()
      }
    })
  })
}
