import { Extension, type Editor } from '@tiptap/core'
import { Fragment, type Node as PMNode } from '@tiptap/pm/model'
import { setBlockType, wrapIn } from '@tiptap/pm/commands'
import { wrapInList } from '@tiptap/pm/schema-list'
import { Plugin, PluginKey, TextSelection, type EditorState } from '@tiptap/pm/state'
import { newTable } from './blocks'
import { openFilePicker } from './files'
import { openLinkPicker } from './links'
import { newBlockId } from './schema/blockId'
import { CALLOUT_TYPES, type CalloutType } from './schema/model'

// The `/` insert menu (FR-22): typed at an empty line or after a space, it
// filters as you type; ↑/↓ choose, Enter inserts, Esc closes and keeps the
// `/` as text.

export interface SlashItem {
  id: string
  label: string
  group: 'Text' | 'Lists' | 'Blocks' | 'Callouts' | 'Links'
  keywords: string[]
  /** Short glyph for the 26px tile. */
  glyph: string
  /** Markdown shortcut, shown as a mono hint. */
  hint?: string
  /** Whether the item can apply at the caret in this state. */
  available: (state: EditorState) => boolean
  /** Runs the item; query is what was typed after the item's keyword (`/issue squ` → "squ"), for pickers. */
  run: (editor: Editor, query?: string) => void
  /** Offered only when the editor's host supplies links (story 8). */
  needsLinks?: boolean
  /** Offered only when the editor's host supplies files (uploads). */
  needsFiles?: boolean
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

/** Inline references fit where text does (not in code). */
const canInline = (s: EditorState) => s.selection.$from.parent.inlineContent && !s.selection.$from.parent.type.spec.code

const tableBlocks = (s: EditorState) => [newTable(s)]
const dividerBlocks = (s: EditorState) => [s.schema.nodes.horizontalRule.create(), p(s)]
const toggleBlocks = (s: EditorState, id: string | null = null) => [s.schema.nodes.toggle.create({ id }, [s.schema.nodes.toggleSummary.create(), p(s)])]
const calloutBlocks = (type: string) => (s: EditorState) => [s.schema.nodes.callout.create({ type }, [p(s)])]
const codeBlocks = (s: EditorState, language = '') => [s.schema.nodes.codeBlock.create({ language })]

/** An empty line becomes the code block; a line with content keeps it (code holds plain text only, so chips, links and breaks would be lost) and the code block goes after it. */
function insertCode(e: Editor, language: string) {
  const { $from } = e.state.selection
  if ($from.parent.content.size === 0 && e.can().setNode('codeBlock', { language })) {
    e.chain().focus().setNode('codeBlock', { language }).run()
  } else insertBlock(e, codeBlocks(e.state, language))
}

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
    run: (e) => insertCode(e, ''),
  },
  {
    id: 'mermaid',
    label: 'Mermaid diagram',
    group: 'Blocks',
    keywords: ['diagram', 'chart', 'flowchart', 'sequence', 'graph'],
    glyph: '◇',
    available: (s) => canSetBlock('codeBlock', { language: 'mermaid' })(s) || canInsert((st) => codeBlocks(st, 'mermaid'))(s),
    run: (e) => insertCode(e, 'mermaid'),
  },
  {
    id: 'htmlBlock',
    label: 'HTML block',
    group: 'Blocks',
    keywords: ['html', 'interactive', 'embed'],
    glyph: '</>',
    available: canInsert((s) => [s.schema.nodes.htmlBlock.create()]),
    run: (e) => insertBlock(e, [e.state.schema.nodes.htmlBlock.create()]),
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
  {
    id: 'image',
    label: 'Image',
    group: 'Blocks',
    keywords: ['picture', 'photo', 'upload', 'screenshot'],
    glyph: '▣',
    available: canInsert((s) => [s.schema.nodes.image.create({ src: '' })]),
    needsFiles: true,
    run: (e) => openFilePicker(e.view.dom, { kind: 'image' }),
  },
  {
    id: 'file',
    label: 'File',
    group: 'Blocks',
    keywords: ['attachment', 'upload', 'document', 'pdf'],
    glyph: '⎘',
    available: canInsert((s) => [s.schema.nodes.attachment.create({ fileId: '' })]),
    needsFiles: true,
    run: (e) => openFilePicker(e.view.dom, { kind: 'file' }),
  },
  {
    id: 'linkPage',
    label: 'Link to page',
    group: 'Links',
    keywords: ['page', 'link', 'section', 'reference'],
    glyph: '↗',
    available: canInline,
    needsLinks: true,
    run: (e, query) => openLinkPicker(e.view.dom, { mode: 'page', query }),
  },
  {
    id: 'linkIssue',
    label: 'Link to issue',
    group: 'Links',
    keywords: ['issue', 'link', 'reference', 'task'],
    glyph: '◎',
    available: canInline,
    needsLinks: true,
    run: (e, query) => openLinkPicker(e.view.dom, { mode: 'issue', query }),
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

/** `/issue squats` or `/page setup`: a link item's keyword, then the picker's first filter text. */
const LINK_QUERY = /^(issue|page)\s+(.*)$/i

/** What a link item's picker starts filtered by, from the slash query. */
export function pickerQuery(query: string): string | undefined {
  return LINK_QUERY.exec(query.trimStart())?.[2]
}

/**
 * Items that match the query and can apply at the caret: label prefix
 * matches first, then label or keyword matches. Link items appear only
 * with links on, Image and File only with files on; `/issue …` and
 * `/page …` keep their item.
 */
export function filterSlashItems(query: string, state: EditorState, links = false, files = false): SlashItem[] {
  const q = query.trim().toLowerCase()
  const usable = SLASH_ITEMS.filter((it) => (links || !it.needsLinks) && (files || !it.needsFiles) && it.available(state))
  const m = LINK_QUERY.exec(query.trimStart())
  if (links && m) return usable.filter((it) => it.id === (m[1].toLowerCase() === 'issue' ? 'linkIssue' : 'linkPage'))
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
  editor.view.focus()
  item.run(editor, pickerQuery(s.query))
}

/** Whether the editor's host supplies links (pickers and live chips). */
export function linksOn(editor: Editor): boolean {
  const ext = editor.extensionManager.extensions.find((x) => x.name === 'slashCommand')
  return !!(ext?.options as { links?: boolean } | undefined)?.links
}

/** Whether the `/` menu offers uploads (the host supplies files). */
export function slashFilesOn(editor: Editor): boolean {
  const ext = editor.extensionManager.extensions.find((x) => x.name === 'slashCommand')
  return !!(ext?.options as { files?: boolean } | undefined)?.files
}

export function closeSlash(editor: Editor) {
  editor.view.dispatch(editor.state.tr.setMeta(slashKey, { close: true }))
}

export function setSlashIndex(editor: Editor, index: number) {
  editor.view.dispatch(editor.state.tr.setMeta(slashKey, { index }))
}

export const SlashCommand = Extension.create<{ links: boolean; files: boolean }>({
  name: 'slashCommand',

  addOptions() {
    return { links: false, files: false }
  },
  // Ahead of every keymap so ↑/↓/Enter/Esc reach the open menu first.
  priority: 1000,

  addProseMirrorPlugins() {
    const editor = this.editor
    const links = this.options.links
    const files = this.options.files
    const pickHighlighted = (state: EditorState, event: Event) => {
      const s = slashKey.getState(state)
      if (!s?.active || (event as KeyboardEvent).shiftKey) return false
      const items = filterSlashItems(s.query, state, links, files)
      if (!items.length) return false
      event.preventDefault()
      runSlashItem(editor, items[s.index])
      return true
    }
    return [
      new Plugin<SlashState>({
        key: slashKey,
        state: {
          init: () => closed,
          apply(tr, prev, _old, state) {
            const meta = tr.getMeta(slashKey) as SlashMeta | undefined
            if (meta && 'close' in meta) return closed
            if (meta && 'open' in meta) return filterSlashItems('', state, links, files).length ? { active: true, from: meta.open, query: '', index: 0 } : closed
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
            const count = filterSlashItems(query, state, links, files).length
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
            const items = filterSlashItems(s.query, view.state, links, files)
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
            // Enter picks the highlighted item before ProseMirror sees it:
            // Chrome on Android drops Enter keydowns (it waits for a DOM
            // change), and soft keyboards may send only keyCode 229 or a
            // beforeinput insertParagraph.
            keydown: (view, event) => {
              if (event.key !== 'Enter' && event.keyCode !== 13) return false
              return pickHighlighted(view.state, event)
            },
            beforeinput: (view, event) => {
              const type = (event as InputEvent).inputType
              if (type !== 'insertParagraph' && type !== 'insertLineBreak') return false
              return pickHighlighted(view.state, event)
            },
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
