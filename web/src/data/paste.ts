// Pasted Markdown (FR-28, AD-8): the server converts it with internal/doc's
// parser, the one the MCP writes use, so a paste reads exactly as an agent's
// write of the same text would. Nothing is stored; the editor inserts the
// tree it gets back.

import type { Doc } from '../editor/schema/model'
import type { PastedJSON } from './api.gen'
import { ApiError, postRaw } from './client'

/** Markdown text as a tree with fresh block ids; rejects on any refusal, network failure or abort. */
export async function markdownToDoc(markdown: string, signal?: AbortSignal): Promise<Doc> {
  const r = await postRaw<PastedJSON>(
    '/api/v1/paste/markdown',
    new Blob([markdown], { type: 'text/markdown' }),
    'text/markdown; charset=utf-8',
    signal,
  )
  const doc = r?.doc as Partial<Doc> | undefined
  if (!doc || typeof doc !== 'object' || doc.schemaVersion !== 1 || !Array.isArray(doc.content)) {
    throw new ApiError(0, 'validation', 'the paste conversion returned no tree')
  }
  return doc as Doc
}
