import { Extension } from '@tiptap/core'
import { Fragment, Slice, type Node as PMNode } from '@tiptap/pm/model'
import { Plugin, PluginKey, type EditorState, type Transaction } from '@tiptap/pm/state'
import { Mapping } from '@tiptap/pm/transform'
import { v7 as uuidv7 } from 'uuid'
import { BLOCK_ID_RE, BLOCK_TYPES } from './model'

const blockTypes = new Set<string>(BLOCK_TYPES)

/** Marks a non-text inline node may carry (doc: no link or code on references, none on hard breaks). */
const inlineMarks: Record<string, Set<string> | undefined> = {
  hardBreak: new Set(),
  pageLink: new Set(['bold', 'italic', 'strike', 'highlight']),
  sectionLink: new Set(['bold', 'italic', 'strike', 'highlight']),
  issueRef: new Set(['bold', 'italic', 'strike', 'highlight']),
}

export const blockIdKey = new PluginKey('blockId')

export function newBlockId(): string {
  return uuidv7()
}

/** Where each block id sat in the previous state, mapped into the new document. */
export interface IdOrigin {
  old: EditorState
  mapping: Mapping
}

function previousHolders(origin: IdOrigin | undefined, ids: Set<string>): Map<string, number> {
  const out = new Map<string, number>()
  if (!origin || ids.size === 0) return out
  origin.old.doc.descendants((node, pos) => {
    if (node.isText) return false
    const id = node.attrs.id
    if (typeof id === 'string' && ids.has(id) && !out.has(id)) {
      const r = origin.mapping.mapResult(pos, 1)
      if (!r.deleted) out.set(id, r.pos)
    }
    return !node.isTextblock
  })
  return out
}

/**
 * One transaction that gives every block without a valid, unique id a fresh
 * UUIDv7 and drops marks the doc does not allow on inline nodes. When two
 * blocks share an id, the block that held it before the change keeps it (a
 * copy inserted above the original never takes its id); without that
 * history, the first in document order keeps it. Null when nothing changes.
 */
export function normalizeIds(state: EditorState, origin?: IdOrigin): Transaction | null {
  const tr = state.tr
  const holders = new Map<string, number[]>()
  const invalid: number[] = []
  state.doc.descendants((node, pos) => {
    if (node.isText) return false
    const name = node.type.name
    if (blockTypes.has(name)) {
      const id = node.attrs.id
      if (typeof id !== 'string' || !BLOCK_ID_RE.test(id)) invalid.push(pos)
      else holders.set(id, [...(holders.get(id) ?? []), pos])
      // Code blocks hold only text; nothing inline to check.
      return name !== 'codeBlock'
    }
    const allowed = inlineMarks[name]
    if (allowed) {
      for (const m of node.marks) if (!allowed.has(m.type.name)) tr.removeNodeMark(pos, m)
    }
    return false
  })
  const shared = new Set([...holders].filter(([, ps]) => ps.length > 1).map(([id]) => id))
  const before = previousHolders(origin, shared)
  for (const id of shared) {
    const ps = holders.get(id)!
    const keep = ps.includes(before.get(id) ?? -1) ? before.get(id)! : ps[0]
    for (const p of ps) if (p !== keep) invalid.push(p)
  }
  for (const pos of invalid) tr.setNodeAttribute(pos, 'id', newBlockId())
  if (!tr.docChanged) return null
  return tr.setMeta(blockIdKey, true)
}

/** A copy of the fragment with every block id cleared, so pasted blocks get fresh ids. */
function clearIds(fragment: Fragment): Fragment {
  const nodes: PMNode[] = []
  fragment.forEach((node) => {
    if (node.isText || !blockTypes.has(node.type.name)) {
      nodes.push(node.isText || node.isLeaf ? node : node.copy(clearIds(node.content)))
      return
    }
    nodes.push(node.type.create({ ...node.attrs, id: null }, clearIds(node.content), node.marks))
  })
  return Fragment.from(nodes)
}

/**
 * Block ids (AD-7): a global `id` attribute on every block type, not copied
 * on split and not read from pasted HTML, plus a plugin that issues fresh
 * UUIDv7s for new, split, pasted and duplicated blocks in the same
 * dispatch.
 */
export const BlockId = Extension.create({
  name: 'blockId',

  addGlobalAttributes() {
    return [
      {
        types: [...BLOCK_TYPES],
        attributes: {
          id: {
            default: null,
            keepOnSplit: false,
            parseHTML: () => null,
            renderHTML: () => ({}),
          },
        },
      },
    ]
  },

  addProseMirrorPlugins() {
    return [
      new Plugin({
        key: blockIdKey,
        appendTransaction: (trs, old, state) => {
          if (!trs.some((t) => t.docChanged)) return null
          const mapping = new Mapping()
          trs.forEach((t) => mapping.appendMapping(t.mapping))
          return normalizeIds(state, { old, mapping })
        },
        props: {
          // Pasted and copied blocks get fresh ids; a block dragged within the editor keeps its own.
          transformPasted: (slice, view) =>
            view.dragging?.move ? slice : new Slice(clearIds(slice.content), slice.openStart, slice.openEnd),
        },
      }),
    ]
  },
})
