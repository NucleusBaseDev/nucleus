import { Extension, type Editor } from '@tiptap/core'
import { Fragment, type Node as PMNode } from '@tiptap/pm/model'
import { setBlockType, wrapIn } from '@tiptap/pm/commands'
import { wrapInList } from '@tiptap/pm/schema-list'
import { Plugin, PluginKey, TextSelection, type EditorState } from '@tiptap/pm/state'
import { newTable } from './blocks'
import { newBlockId } from './schema/blockId'
import { CALLOUT_TYPES, type CalloutType } from './schema/model'

// The `/` insert menu (FR-22): typed at an empty line or after a space, it
// filters as you type; ↑/↓ choose, Enter inserts, Esc closes and keeps the
// `/` as text.

export interface SlashItem {
  id: string
  label: string
  group: 'Text' | 'Lists' | 'Blocks' | 'Callouts'
  keywords: string[]
  /** Short glyph for the 26px tile. */
  glyph: string
  /** Markdown shortcut, shown as a mono hint. */
  hint?: string
  /** Whether the item can apply at the caret in this state. */
  available: (state: EditorState) => boolean
  run: (editor: Editor) => void
}

const calloutLabel: Record<CalloutType, string> = {
  NOTE: 'Note',
  TIP: 'Tip',
  IMPORTANT: 'Important',
  WARNING: 'Warning',
  CAUTION: 'Caution',
}
export const calloutName = (t: string) => calloutLabel[t as CalloutType] ?? 'Note'

/**
 * Where a new block goes for the caret: it replaces the empty paragraph
 * the caret is in when it may, else it goes after the nearest ancestor that
 * can hold it. Null when nothing can hold it.
 */
function insertTarget(state: EditorState, frag: Fragment): { from: number; to: number } | null {
  const { $from } = state.selection
  const block = $from.parent
  const d = $from.depth
  if (block.type.name === 'paragraph' && block.content.size === 0 && d >= 1) {
    const i = $from.index(d - 1)
    if ($from.node(d - 1).canReplace(i, i + 1, frag)) return { from: $from.before(d), to: $from.after(d) }
  }
  for (let depth = d; depth >= 1; depth--) {
    const i = $from.index(depth - 1) + 1
    if ($from.node(depth - 1).canReplace(i, i, frag)) return { from: $from.after(depth), to: $from.after(depth) }
  }
  return null
}

/** Insert blocks at insertTarget; the caret lands `caret` positions in (searching forward for text). */
function insertBlock(editor: Editor, nodes: PMNode[], caret = 1) {
  const { state, view } = editor
  const frag = Fragment.from(nodes)
  const at = insertTarget(state, frag)
  if (!at) return
  const tr = state.tr.replaceWith(at.from, at.to, frag)
  tr.setSelection(TextSelection.near(tr.doc.resolve(Math.min(at.from + caret, tr.doc.content.size)), 1))
  view.dispatch(tr.scrollIntoView())
}

const p = (state: EditorState) => state.schema.nodes.paragraph.create()
const canInsert = (make: (s: EditorState) => PMNode[]) => (s: EditorState) => insertTarget(s, Fragment.from(make(s))) !== null
const canSetBlock = (name: string, attrs?: Record<string, unknown>) => (s: EditorState) => setBlockType(s.schema.nodes[name], attrs)(s)

const tableBlocks = (s: EditorState) => [newTable(s)]
const dividerBlocks = (s: EditorState) => [s.schema.nodes.horizontalRule.create(), p(s)]
const toggleBlocks = (s: EditorState, id: string | null = null) => [s.schema.nodes.toggle.create({ id }, [s.schema.nodes.toggleSummary.create(), p(s)])]
const calloutBlocks = (type: string) => (s: EditorState) => [s.schema.nodes.callout.create({ type }, [p(s)])]
const codeBlocks = (s: EditorState) => [s.schema.nodes.codeBlock.create({ language: '' })]

export const SLASH_ITEMS: SlashItem[] = [
  {
    id: 'paragraph',
    label: 'Text',
    group: 'Text',
    keywords: ['paragraph', 'plain'],
    glyph: 'T',
    available: canSetBlock('paragraph'),
    run: (e) => e.chain().focus().setNode('paragraph').run(),
  },
  ...[1, 2, 3].map(
    (level): SlashItem => ({
      id: `heading${level}`,
      label: `Heading ${level}`,
      group: 'Text',
      keywords: [`h${level}`, 'title', 'heading'],
      glyph: `H${level}`,
      hint: `${'#'.repeat(level)}`,
      available: canSetBlock('heading', { level }),
      run: (e) => e.chain().focus().setNode('heading', { level }).run(),
    }),
  ),
  {
    id: 'quote',
    label: 'Quote',
    group: 'Text',
    keywords: ['blockquote'],
    glyph: '”',
    hint: '>',
    available: (s) => wrapIn(s.schema.nodes.blockquote)(s),
    run: (e) => e.chain().focus().wrapIn('blockquote').run(),
  },
  {
    id: 'bulletList',
    label: 'Bulleted list',
    group: 'Lists',
    keywords: ['bullet', 'unordered', 'ul'],
    glyph: '•',
    hint: '-',
    available: (s) => wrapInList(s.schema.nodes.bulletList)(s),
    run: (e) => e.chain().focus().toggleBulletList().run(),
  },
  {
    id: 'orderedList',
    label: 'Numbered list',
    group: 'Lists',
    keywords: ['ordered', 'number', 'ol'],
    glyph: '1.',
    hint: '1.',
    available: (s) => wrapInList(s.schema.nodes.orderedList)(s),
    run: (e) => e.chain().focus().toggleOrderedList().run(),
  },
  {
    id: 'taskList',
    label: 'Check list',
    group: 'Lists',
    keywords: ['task', 'todo', 'checkbox'],
    glyph: '☐',
    hint: '[]',
    available: (s) => wrapInList(s.schema.nodes.taskList)(s),
    run: (e) => e.chain().focus().toggleTaskList().run(),
  },
  {
    id: 'table',
    label: 'Table',
    group: 'Blocks',
    keywords: ['grid', 'rows', 'columns'],
    glyph: '▦',
    available: canInsert(tableBlocks),
    run: (e) => insertBlock(e, tableBlocks(e.state)),
  },
  {
    id: 'codeBlock',
    label: 'Code block',
    group: 'Blocks',
    keywords: ['code', 'snippet', 'pre'],
    glyph: '{}',
    hint: '```',
    available: (s) => canSetBlock('codeBlock', { language: '' })(s) || canInsert(codeBlocks)(s),
    // An empty line becomes the code block; a line with content keeps it
    // (code holds plain text only, so chips, links and breaks would be lost)
    // and the code block goes after it.
    run: (e) => {
      const { $from } = e.state.selection
      if ($from.parent.content.size === 0 && e.can().setNode('codeBlock', { language: '' })) {
        e.chain().focus().setNode('codeBlock', { language: '' }).run()
      } else insertBlock(e, codeBlocks(e.state))
    },
  },
  {
    id: 'divider',
    label: 'Divider',
    group: 'Blocks',
    keywords: ['rule', 'line', 'hr', 'separator'],
    glyph: '—',
    hint: '---',
    available: canInsert(dividerBlocks),
    run: (e) => insertBlock(e, dividerBlocks(e.state), 2),
  },
  {
    id: 'toggle',
    label: 'Toggle',
    group: 'Blocks',
    keywords: ['collapse', 'details', 'disclosure'],
    glyph: '▸',
    available: canInsert((s) => toggleBlocks(s)),
    run: (e) => {
      const id = newBlockId()
      e.storage.toggle.open.add(id)
      insertBlock(e, toggleBlocks(e.state, id))
    },
  },
  ...CALLOUT_TYPES.map(
    (type): SlashItem => ({
      id: `callout${type}`,
      label: `${calloutLabel[type]} callout`,
      group: 'Callouts',
      keywords: ['callout', 'alert', 'admonition', type.toLowerCase()],
      glyph: '!',
      available: canInsert(calloutBlocks(type)),
      run: (e) => insertBlock(e, calloutBlocks(type)(e.state)),
    }),
  ),
]

/**
 * Items that match the query and can apply at the caret: label prefix
 * matches first, then label or keyword matches.
 */
export function filterSlashItems(query: string, state: EditorState): SlashItem[] {
  const q = query.trim().toLowerCase()
  const usable = SLASH_ITEMS.filter((it) => it.available(state))
  if (!q) return usable
  const words = (it: SlashItem) => [it.label.toLowerCase(), ...it.keywords]
  const prefix = usable.filter((it) => it.label.toLowerCase().startsWith(q))
  const rest = usable.filter((it) => !prefix.includes(it) && words(it).some((w) => w.includes(q) || w.split(' ').some((x) => x.startsWith(q))))
  return [...prefix, ...rest]
}

export interface SlashState {
  active: boolean
  /** Position of the `/`. */
  from: number
  query: string
  index: number
}

const closed: SlashState = { active: false, from: 0, query: '', index: 0 }

export const slashKey = new PluginKey<SlashState>('slash')

type SlashMeta = { open: number } | { close: true } | { index: number }

function triggerAllowed(state: EditorState, from: number, to: number): boolean {
  if (from !== to) return false
  const $from = state.doc.resolve(from)
  const parent = $from.parent
  if (!parent.inlineContent || parent.type.spec.code) return false
  const before = parent.textBetween(0, $from.parentOffset, undefined, '￼')
  return before === '' || /\s$/.test(before)
}

/** Remove the `/query` text and run the item. */
export function runSlashItem(editor: Editor, item: SlashItem) {
  const s = slashKey.getState(editor.state)
  if (!s?.active) return
  const tr = editor.state.tr.delete(s.from, editor.state.selection.head).setMeta(slashKey, { close: true })
  editor.view.dispatch(tr)
  item.run(editor)
  editor.view.focus()
}

export function closeSlash(editor: Editor) {
  editor.view.dispatch(editor.state.tr.setMeta(slashKey, { close: true }))
}

export function setSlashIndex(editor: Editor, index: number) {
  editor.view.dispatch(editor.state.tr.setMeta(slashKey, { index }))
}

export const SlashCommand = Extension.create({
  name: 'slashCommand',
  // Ahead of every keymap so ↑/↓/Enter/Esc reach the open menu first.
  priority: 1000,

  addProseMirrorPlugins() {
    const editor = this.editor
    return [
      new Plugin<SlashState>({
        key: slashKey,
        state: {
          init: () => closed,
          apply(tr, prev, _old, state) {
            const meta = tr.getMeta(slashKey) as SlashMeta | undefined
            if (meta && 'close' in meta) return closed
            if (meta && 'open' in meta) return filterSlashItems('', state).length ? { active: true, from: meta.open, query: '', index: 0 } : closed
            if (!prev.active) return prev
            const from = tr.mapping.map(prev.from)
            const sel = state.selection
            const $from = state.doc.resolve(from)
            if (
              !sel.empty ||
              sel.head <= from ||
              state.doc.textBetween(from, Math.min(from + 1, state.doc.content.size)) !== '/' ||
              !$from.sameParent(sel.$head)
            )
              return closed
            const query = state.doc.textBetween(from + 1, sel.head, '\n', '￼')
            if (query.length > 40 || /[\n￼]/.test(query)) return closed
            const count = filterSlashItems(query, state).length
            // Nothing matches or applies here: the menu closes and the text stays.
            if (count === 0) return closed
            let index = meta && 'index' in meta ? meta.index : query === prev.query ? prev.index : 0
            index = ((index % count) + count) % count
            return { active: true, from, query, index }
          },
        },
        props: {
          handleTextInput(view, from, to, text) {
            if (text !== '/' || slashKey.getState(view.state)?.active || !triggerAllowed(view.state, from, to)) return false
            view.dispatch(view.state.tr.insertText('/', from, to).setMeta(slashKey, { open: from }))
            return true
          },
          handleKeyDown(view, event) {
            const s = slashKey.getState(view.state)
            if (!s?.active) return false
            const items = filterSlashItems(s.query, view.state)
            if (event.key === 'Escape') {
              closeSlash(editor)
              return true
            }
            if (items.length === 0) return false
            if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
              setSlashIndex(editor, s.index + (event.key === 'ArrowDown' ? 1 : -1))
              return true
            }
            if (event.key === 'Enter' || event.key === 'Tab') {
              runSlashItem(editor, items[s.index])
              return true
            }
            return false
          },
          handleDOMEvents: {
            blur: (view) => {
              // Leaving the editor closes the menu (a click on an item keeps focus; see SlashMenu).
              if (slashKey.getState(view.state)?.active) setTimeout(() => !view.hasFocus() && !view.isDestroyed && closeSlash(editor))
              return false
            },
          },
        },
      }),
    ]
  },
})
