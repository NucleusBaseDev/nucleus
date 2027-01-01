import { Extension, type Editor } from '@tiptap/core'
import type { ResolvedPos } from '@tiptap/pm/model'
import { Plugin, PluginKey, type EditorState, type Transaction } from '@tiptap/pm/state'
import { caretMenuProps } from './caretMenu'
import { insertLink } from './insertLink'
import type { FindSuggestions, LinkSuggestion, SuggestionKind } from './links'
import { slashKey } from './slash'

// Links while typing: [[ suggests pages and @ issues. The plugin follows what
// is typed after the trigger; LinkSuggestMenu.tsx shows the matches. With no
// match the list is hidden and the keys do what they always do, but the
// trigger is still followed, so deleting back to a match shows it again.

const TRIGGERS: Record<SuggestionKind, string> = { page: '[[', issue: '@' }
/** Longer than any name (50 characters), with room for words that match by path. */
const MAX_QUERY = 60
/** What an @ may follow: nothing, a space, an opening bracket or a quote. */
const BEFORE_AT = /(^|[\s([{"'“‘«„‚])$/

export interface SuggestState {
  active: boolean
  kind: SuggestionKind
  /** Position of the trigger's first character. */
  from: number
  query: string
  index: number
}

const closed: SuggestState = { active: false, kind: 'page', from: 0, query: '', index: 0 }

export const suggestKey = new PluginKey<SuggestState>('linkSuggest')

type SuggestMeta = { open: { kind: SuggestionKind; from: number } } | { close: true } | { index: number }

/** Which list the text up to the caret opens, when its last character was just typed. */
export function triggerAtEnd(text: string): SuggestionKind | null {
  if (text.endsWith('[[') && !text.endsWith('[[[')) return 'page'
  return text.endsWith('@') && BEFORE_AT.test(text.slice(0, -1)) ? 'issue' : null
}

/** Whether what was typed after the trigger can still name an item. */
export function followsQuery(kind: SuggestionKind, query: string): boolean {
  if (query.length > MAX_QUERY || /^\s|[\n\uFFFC]/.test(query)) return false
  return kind === 'issue' || !query.includes(']]')
}

/** The block's text before a position; a line break counts as a space, a chip as something to not start after. */
const textBefore = ($pos: ResolvedPos) =>
  $pos.parent.textBetween(0, $pos.parentOffset, undefined, (leaf) => (leaf.type.name === 'hardBreak' ? '\n' : '\uFFFC'))

function inCode(state: EditorState, $pos: ResolvedPos): boolean {
  if (!$pos.parent.inlineContent || $pos.parent.type.spec.code) return true
  return (state.storedMarks ?? $pos.marks()).some((m) => m.type.spec.code || m.type.name === 'code')
}

/** The state after a change: the query up to the caret, or closed once the caret or the trigger is gone. */
function follow(prev: SuggestState, state: EditorState): SuggestState {
  const { empty, $head, head } = state.selection
  const trigger = TRIGGERS[prev.kind]
  const start = prev.from + trigger.length
  if (!empty || head < start || !state.doc.resolve(prev.from).sameParent($head) || inCode(state, $head)) return closed
  if (state.doc.textBetween(prev.from, start) !== trigger) return closed
  const query = state.doc.textBetween(start, head, '\n', '\uFFFC')
  if (!followsQuery(prev.kind, query)) return closed
  return { ...prev, query, index: query === prev.query ? prev.index : 0 }
}

function applySuggest(tr: Transaction, prev: SuggestState, state: EditorState): SuggestState {
  const meta = tr.getMeta(suggestKey) as SuggestMeta | undefined
  if (meta && 'close' in meta) return closed
  if (meta && 'open' in meta) return follow({ ...closed, active: true, ...meta.open }, state)
  // The / menu takes over: one list at a time.
  const slash = tr.getMeta(slashKey) as object | undefined
  if (!prev.active || (slash && 'open' in slash)) return closed
  const next = follow({ ...prev, from: tr.mapping.map(prev.from) }, state)
  return next.active && meta && 'index' in meta ? { ...next, index: meta.index } : next
}

/** Each editor's way to find items, from its host's links. */
const finders = new WeakMap<Editor, FindSuggestions>()

export function setSuggestionFinder(editor: Editor, find: FindSuggestions | undefined) {
  if (find) finders.set(editor, find)
  else finders.delete(editor)
}

function matches(editor: Editor, s: SuggestState): LinkSuggestion[] | undefined {
  return finders.get(editor)?.(s.kind, s.query)
}

export function closeSuggest(editor: Editor) {
  editor.view.dispatch(editor.state.tr.setMeta(suggestKey, { close: true }))
}

export function setSuggestIndex(editor: Editor, index: number) {
  editor.view.dispatch(editor.state.tr.setMeta(suggestKey, { index }))
}

/** Replaces the trigger and what was typed after it with a link. */
export function pickSuggestion(editor: Editor, pick: LinkSuggestion) {
  const s = suggestKey.getState(editor.state)
  if (s?.active) insertLink(editor, { from: s.from, to: editor.state.selection.head }, pick)
}

/** The highlighted option; the list may have become shorter since it was chosen. */
export const highlighted = (s: SuggestState, count: number) => Math.min(s.index, count - 1)

function menuKeys(editor: Editor) {
  const now = () => {
    const s = suggestKey.getState(editor.state) ?? closed
    const items = matches(editor, s) ?? []
    return { items, at: highlighted(s, items.length) }
  }
  return caretMenuProps({
    active: (state) => !!suggestKey.getState(state)?.active,
    count: (state) => matches(editor, suggestKey.getState(state) ?? closed)?.length,
    move: (step) => {
      const { items, at } = now()
      setSuggestIndex(editor, (at + step + items.length) % items.length)
    },
    pick: () => {
      const { items, at } = now()
      pickSuggestion(editor, items[at])
    },
    close: () => closeSuggest(editor),
  })
}

/** Whether the open / menu, or a list that still has matches with this text, keeps what is typed for itself. */
function taken(editor: Editor, state: EditorState, text: string): boolean {
  const s = suggestKey.getState(state)
  if (slashKey.getState(state)?.active) return true
  return !!s?.active && !!matches(editor, { ...s, query: s.query + text })?.length
}

/** Added only to editors whose host supplies links. */
export const LinkSuggestions = Extension.create({
  name: 'linkSuggestions',
  // Ahead of every keymap, like the / menu.
  priority: 1000,

  addProseMirrorPlugins() {
    const editor = this.editor
    return [
      new Plugin<SuggestState>({
        key: suggestKey,
        state: { init: () => closed, apply: (tr, prev, _old, state) => applySuggest(tr, prev, state) },
        props: {
          ...menuKeys(editor),
          // Only typed text comes here (soft keyboards and composition too), so pasted and loaded text opens nothing.
          handleTextInput(view, from, _to, text, insertText) {
            const $from = view.state.doc.resolve(from)
            if (inCode(view.state, $from)) return false
            const kind = triggerAtEnd(textBefore($from) + text)
            if (!kind || taken(editor, view.state, text)) return false
            const open = { kind, from: from + text.length - TRIGGERS[kind].length }
            view.dispatch(insertText().setMeta(suggestKey, { open }))
            return true
          },
        },
      }),
    ]
  },
})
