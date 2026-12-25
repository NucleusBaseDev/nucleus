// Marks a read-only editor with what changed between two versions: the tree it
// shows is already merged (features/history/docDiff), so these are decorations
// only and the schema stays the document's own.

import { Extension } from '@tiptap/core'
import type { Node as PMNode } from '@tiptap/pm/model'
import { Plugin, PluginKey } from '@tiptap/pm/state'
import { Decoration, DecorationSet } from '@tiptap/pm/view'
import srOnly from '../ui/srOnly.module.css'
import './diffMarks.css'

/**
 * One change in the merged tree. `path` is the child indices from the root to a
 * block; `from` and `to`, where given, are editor offsets inside that block's
 * text. Without them the whole block was added or removed.
 */
export type DiffMark =
  | { kind: 'added' | 'removed'; path: number[]; from?: number; to?: number }
  | { kind: 'formatted'; path: number[]; from: number; to: number; note: string }
  | { kind: 'changed'; path: number[]; note: string }

const TAGS = { added: 'ins', removed: 'del' } as const
const WORDS = { added: 'Added', removed: 'Removed' } as const

/** The block at a path of child indices, with where it starts. */
function blockAt(doc: PMNode, path: number[]): { node: PMNode; pos: number } | null {
  let node = doc
  let start = 0
  let pos = 0
  for (const index of path) {
    if (index >= node.childCount) return null
    pos = start
    for (let i = 0; i < index; i++) pos += node.child(i).nodeSize
    node = node.child(index)
    start = pos + 1
  }
  return { node, pos }
}

/** Words for assistive technology only, placed in the text. */
const spoken = (at: number, words: string) =>
  Decoration.widget(
    at,
    () => {
      const span = document.createElement('span')
      span.className = srOnly.srOnly
      span.dataset.spoken = ''
      span.textContent = ` (${words}) `
      return span
    },
    { side: -1, key: `${at}:${words}` },
  )

function decorate(doc: PMNode, marks: DiffMark[]): DecorationSet {
  const out: Decoration[] = []
  const edited = new Set<number>()
  // Screen readers do not announce ins and del: each run says which it is.
  const text = (from: number, to: number, kind: 'added' | 'removed') =>
    out.push(spoken(from, WORDS[kind]), Decoration.inline(from, to, { class: `diff-${kind}`, nodeName: TAGS[kind] }))
  for (const mark of marks) {
    const found = blockAt(doc, mark.path)
    if (!found) continue
    const { node, pos } = found
    const around = (attrs: Record<string, string>) => out.push(Decoration.node(pos, pos + node.nodeSize, attrs))
    if (mark.kind === 'changed') {
      around({ class: 'diff-block-edited', 'data-diff-block': 'edited', 'data-diff-note': mark.note })
    } else if (mark.from === undefined) {
      // A whole block: its box is marked, and all of its text as inserted or deleted.
      const kind = mark.kind as 'added' | 'removed'
      // A block with no text to strike or underline says what happened in words (a row cannot hold them).
      const silent = !node.textContent && node.type.name !== 'tableRow'
      around({ class: `diff-block-${kind}`, 'data-diff-block': kind, ...(silent ? { 'data-diff-note': WORDS[kind] } : {}) })
      if (node.isTextblock && node.content.size) text(pos + 1, pos + 1 + node.content.size, kind)
      node.descendants((child, at) => {
        if (child.isTextblock && child.content.size) text(pos + 1 + at + 1, pos + 1 + at + 1 + child.content.size, kind)
      })
    } else {
      const [from, to] = [pos + 1 + mark.from, pos + 1 + mark.to!]
      if (!edited.has(pos)) {
        edited.add(pos)
        around({ class: 'diff-block-edited', 'data-diff-block': 'edited' })
      }
      if (mark.kind === 'formatted') {
        out.push(Decoration.inline(from, to, { class: 'diff-formatted', 'data-diff-formatted': '', 'data-diff-note': mark.note, 'data-focus-ring': 'self', tabindex: '0' }))
        out.push(spoken(to, mark.note))
      } else text(from, to, mark.kind)
    }
  }
  return DecorationSet.create(doc, out)
}

const key = new PluginKey<DecorationSet>('versionDiff')

/** Shows `marks` on the editor's content, with every toggle block open so no change hides in one. */
export const versionDiff = (marks: DiffMark[]) =>
  Extension.create({
    name: 'versionDiff',
    addProseMirrorPlugins() {
      const editor = this.editor
      return [
        new Plugin({
          key,
          state: {
            init: (_, state) => {
              state.doc.descendants((node) => {
                if (node.type.name === 'toggle') editor.storage.toggle.open.add(node.attrs.id as string)
              })
              return decorate(state.doc, marks)
            },
            apply: (tr, set) => set.map(tr.mapping, tr.doc),
          },
          props: {
            decorations(state) {
              return key.getState(state)
            },
            handleDOMEvents: {
              // Esc closes a formatting change's tooltip, and goes no further.
              keydown: (_, event) => {
                const on = event.target
                if (event.key !== 'Escape' || !(on instanceof HTMLElement) || !on.hasAttribute('data-diff-formatted')) return false
                event.preventDefault()
                on.blur()
                return true
              },
            },
          },
        }),
      ]
    },
  })
