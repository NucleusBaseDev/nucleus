// The rows and keys of the knowledge base in the query cache (AD-16): each
// row once (`folder`, `pageMeta`, `pageContent`, `pageAi`), and the tree as ids only.

import type { Doc } from '../editor/schema/model'
import type { AINoteJSON, FolderJSON, PageMetaJSON } from './client'

/** A row's optimistic state: a create the server has not confirmed, or one it refused. */
type RowState = { pending?: boolean; failed?: string; commandId?: string }

/** Fields a row this tab created does not have until the server answers. */
type Unset = 'createdBy' | 'createdAt' | 'purpose' | 'tag'
type PageUnset = Exclude<Unset, 'purpose'> | 'isTemplate'
export type FolderRow = Omit<FolderJSON, Unset> & Partial<Pick<FolderJSON, Unset>> & RowState
export type PageMetaRow = Omit<PageMetaJSON, PageUnset> & Partial<Pick<PageMetaJSON, PageUnset>> & RowState
/** A page's tree as this tab has it, and the last content_revision the server acknowledged for it. */
export type PageContent = { content: Doc; contentRevision: number }
/** What the server knows about a page's AI tag; null for a page without one. */
export type PageAi = AINoteJSON | null
/** tree(workspace): ids only (AD-16); the rows live under their own keys. */
export type TreeIds = { workspaceId: string; homeFolderId: string; folderIds: string[]; pageIds: string[] }

export const kbKeys = {
  all: (orgId: string) => ['kb', orgId] as const,
  folder: (orgId: string, id: string) => ['kb', orgId, 'folder', id] as const,
  pageMeta: (orgId: string, id: string) => ['kb', orgId, 'pageMeta', id] as const,
  pageContent: (orgId: string, id: string) => ['kb', orgId, 'pageContent', id] as const,
  pageAi: (orgId: string, id: string) => ['kb', orgId, 'pageAi', id] as const,
  tree: (orgId: string, wsId: string) => ['kb', orgId, 'tree', wsId] as const,
}

export const EMPTY_DOC: Doc = { schemaVersion: 1, content: [] }

/** What the screens announce about folders and pages. */
export type KbEvent =
  | { kind: 'rejected'; orgId: string; id: string; name: string; message: string; create: boolean }
  | { kind: 'created'; orgId: string; id: string; name: string }
