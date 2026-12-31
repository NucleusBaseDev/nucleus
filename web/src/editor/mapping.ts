import { getSchema, type JSONContent } from '@tiptap/core'
import type { Schema } from '@tiptap/pm/model'
import { schemaExtensions } from './schema'
import { newBlockId } from './schema/blockId'
import { BLOCK_ID_RE, BLOCK_TYPES, SCHEMA_VERSION, type Doc, type DocNode } from './schema/model'

const blockTypes = new Set<string>(BLOCK_TYPES)

function withIds(nodes: DocNode[] | undefined, seen: Set<string>): DocNode[] | undefined {
  if (!nodes) return undefined
  return nodes.map((n) => {
    const out: DocNode = { ...n }
    if (blockTypes.has(n.type)) {
      const id = n.attrs?.id
      const fresh = typeof id !== 'string' || !BLOCK_ID_RE.test(id) || seen.has(id)
      const kept = fresh ? newBlockId() : (id as string)
      seen.add(kept)
      out.attrs = { ...n.attrs, id: kept }
    }
    if (n.content) out.content = withIds(n.content, seen)
    if (n.marks) out.marks = n.marks.map((m) => ({ ...m, ...(m.attrs ? { attrs: { ...m.attrs } } : {}) }))
    return out
  })
}

/**
 * A doc tree as editor content. The tree is the editor's JSON with a
 * `doc` root instead of `schemaVersion`; blocks missing a valid, unique id
 * get a fresh one (corpus trees may omit ids). An empty tree (every new
 * page) starts as one empty paragraph, so the caret has a line to type in
 * and `/` works at once.
 */
export function docToEditor(doc: Doc): JSONContent {
  const content = doc.content.length ? doc.content : [{ type: 'paragraph' }]
  return { type: 'doc', content: withIds(content, new Set()) as JSONContent[] }
}

/** Takes the kind off lists of things to do: the doc leaves it out there, the editor says null. */
function dropNoChoice(nodes: DocNode[]) {
  for (const n of nodes) {
    if (n.type === 'taskList' && n.attrs?.choice === null) delete n.attrs.choice
    if (n.content) dropNoChoice(n.content)
  }
}

/** The editor's JSON as a doc tree: the same nodes under `schemaVersion`. */
export function editorToDoc(json: JSONContent): Doc {
  const content = structuredClone(json.content ?? []) as DocNode[]
  dropNoChoice(content)
  return { schemaVersion: SCHEMA_VERSION, content }
}

/** Tables in the doc shape: the first row header cells, later rows body cells, rows padded to one width. */
function normalizeTables(nodes: DocNode[] | undefined): DocNode[] | undefined {
  return nodes?.map((n) => {
    if (n.type !== 'table') return n.content ? { ...n, content: normalizeTables(n.content) } : n
    const rows = (n.content ?? []).filter((r) => r.type === 'tableRow')
    const width = Math.max(1, ...rows.map((r) => r.content?.length ?? 0))
    return {
      ...n,
      content: rows.map((r, i) => {
        const type = i === 0 ? 'tableHeader' : 'tableCell'
        const cells = (r.content ?? []).map((c) => ({ ...c, type }))
        while (cells.length < width) cells.push({ type })
        return { ...r, content: cells }
      }),
    }
  })
}

let schema: Schema | undefined

/**
 * The tree ready to load, or null when the editor schema rejects it (an
 * unknown type, a bad attr, content in the wrong place). Ragged tables are
 * normalized to the doc shape first.
 */
export function loadableDoc(doc: Doc): Doc | null {
  const fixed: Doc = { ...doc, content: normalizeTables(doc.content) ?? [] }
  try {
    schema ??= getSchema(schemaExtensions())
    schema.nodeFromJSON(docToEditor(fixed)).check()
    return fixed
  } catch {
    return null
  }
}

/** A parsed doc tree, or null when the value is not one (shape only; the server validates fully). */
export function asDoc(value: unknown): Doc | null {
  if (typeof value !== 'object' || value === null) return null
  const v = value as Partial<Doc>
  if (v.schemaVersion !== SCHEMA_VERSION || !Array.isArray(v.content)) return null
  return v as Doc
}
