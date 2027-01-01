import { Extension } from '@tiptap/core'
import { NodeSelection, Plugin, PluginKey, Selection, TextSelection, type EditorState } from '@tiptap/pm/state'
import type { EditorView } from '@tiptap/pm/view'
import { moveBlock, movableBlockPos } from './blocks'
import { HANDLE_TYPES } from './schema/model'
import { boxesOf, canTick, tick } from './schema/taskItem'

const IS_MAC = typeof navigator !== 'undefined' && /Mac|iPhone|iPad|iPod/.test(navigator.platform)

function spaceOnBox(event: KeyboardEvent): HTMLInputElement | null {
  const t = event.target
  return t instanceof HTMLInputElement && (t.type === 'checkbox' || t.type === 'radio') && event.key === ' ' ? t : null
}

const STEPS: Record<string, number> = { ArrowDown: 1, ArrowRight: 1, ArrowUp: -1, ArrowLeft: -1 }

/** The box an arrow key goes to in a choose-one list, round its ends. */
function arrowToBox(event: KeyboardEvent): HTMLInputElement | null {
  const t = event.target
  const step = STEPS[event.key]
  if (!step || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey || !(t instanceof HTMLInputElement) || t.type !== 'radio') return null
  const list = t.closest('ul')
  if (!list) return null
  const boxes = boxesOf(list)
  return boxes[(boxes.indexOf(t) + step + boxes.length) % boxes.length]
}

/** Where the item of a box is, null when it is gone. */
function itemPos(view: EditorView, box: HTMLInputElement): number | null {
  const content = box.closest('li')?.querySelector(':scope > div')
  if (!content) return null
  const $p = view.state.doc.resolve(view.posAtDOM(content, 0))
  for (let d = $p.depth; d > 0; d--) if ($p.node(d).type.name === 'taskItem') return $p.before(d)
  return null
}

/** Position of the block with a handle that holds (or is) the selection. */
function handledBlockPos(state: EditorState): number | null {
  const sel = state.selection
  if (sel instanceof NodeSelection && HANDLE_TYPES.has(sel.node.type.name)) return sel.from
  const { $from } = sel
  for (let d = $from.depth; d > 0; d--) if (HANDLE_TYPES.has($from.node(d).type.name)) return $from.before(d)
  return null
}

/**
 * Toolbar requests, sent as cancelable events on the editor element; the
 * toolbar calls preventDefault() when it handled one.
 */
export const TOOLBAR_FOCUS = 'nucleus-toolbar-focus'
export const TOOLBAR_LINK = 'nucleus-toolbar-link'
export const TOOLBAR_DISMISS = 'nucleus-toolbar-dismiss'
/** Esc with nothing left to close: a host with an edit mode leaves it and calls preventDefault(). */
export const EDITOR_EXIT = 'nucleus-editor-exit'

/** The address of the link at an event's target, '' for none. */
const linkAt = (target: EventTarget | null) => (target as HTMLElement | null)?.closest?.('a[href]')?.getAttribute('href') ?? ''

function ask(dom: HTMLElement, type: string): boolean {
  return !dom.dispatchEvent(new Event(type, { cancelable: true }))
}

/**
 * Editor-wide keys (EXPERIENCE Interaction Primitives): Alt+↑/↓ (alias
 * ⌘⇧↑/↓) move the block, Alt+F10 enters the floating toolbar, ⌘⇧K adds a
 * link, and Esc steps out: the toolbar, then the host's edit mode (without
 * one: the selection, then the editor).
 */
export const EditorKeys = Extension.create({
  name: 'editorKeys',
  priority: 500,

  addProseMirrorPlugins() {
    const editor = this.editor
    return [
      // Firefox can leave a click just below the last block with the caret
      // in the editor element itself, between blocks. ProseMirror takes that
      // as a text cursor outside any text block, and typing there starts a
      // new paragraph. Move such a cursor into the nearest text block.
      new Plugin({
        key: new PluginKey('cursorInText'),
        appendTransaction: (_trs, _old, state) => {
          const sel = state.selection
          if (!(sel instanceof TextSelection) || !sel.empty || sel.$head.parent.inlineContent) return null
          const near = Selection.near(sel.$head, -1)
          return near.eq(sel) ? null : state.tr.setSelection(near)
        },
      }),
      new Plugin({
        key: new PluginKey('checkboxKeys'),
        props: {
          // ⌘-click (Ctrl-click off Mac) opens a URL link in a new tab; a plain click edits.
          handleClick: (view, _pos, event) => {
            const mod = IS_MAC ? event.metaKey : event.ctrlKey
            const href = linkAt(event.target)
            if (!view.editable || !mod || !/^https?:\/\//i.test(href)) return false
            window.open(href, '_blank', 'noopener,noreferrer')
            return true
          },
          handleDOMEvents: {
            // Read-only text refuses drops, so a dragged file is not opened over the app either.
            dragover: (view, event) => {
              if (view.editable) return false
              event.preventDefault()
              if (event.dataTransfer) event.dataTransfer.dropEffect = 'none'
              return true
            },
            drop: (view, event) => {
              if (view.editable) return false
              event.preventDefault()
              return true
            },
            // Read-only text: no link navigates the app's own tab. Web and relative addresses
            // open in a new tab on any click (or Enter); mail and in-page anchors are the browser's.
            click: (view, event) => {
              const href = linkAt(event.target)
              if (view.editable || !href || /^(mailto:|#)/i.test(href)) return false
              event.preventDefault()
              if (!/^nucleus:/i.test(href)) window.open(href, '_blank', 'noopener,noreferrer')
              return true
            },
            // Space on a focused check box toggles it with one transaction and
            // keeps focus on the box. The native toggle (and TipTap's handler,
            // which moves focus to the text a frame later) is suppressed so a
            // key press always toggles exactly once.
            // In a choose-one list the arrow keys move and choose, as in any
            // radio group; a reader who can't choose only moves.
            keydown: (view, event) => {
              const to = arrowToBox(event)
              const box = to ?? spaceOnBox(event)
              if (!box) return false
              event.preventDefault()
              to?.focus()
              const pos = itemPos(view, box)
              if (pos === null || !canTick(editor)) return true
              tick(editor, pos, !!to || !view.state.doc.nodeAt(pos)!.attrs.checked)
              return true
            },
            keyup: (_view, event) => {
              if (!spaceOnBox(event)) return false
              event.preventDefault()
              return true
            },
          },
        },
      }),
    ]
  },

  addKeyboardShortcuts() {
    const move = (dir: -1 | 1) => () => {
      const { state, view } = this.editor
      const pos = movableBlockPos(state)
      if (pos === null) return true
      moveBlock(state, view.dispatch, pos, dir)
      return true
    }
    const dom = () => this.editor.view.dom
    return {
      'Alt-ArrowUp': move(-1),
      'Alt-ArrowDown': move(1),
      'Mod-Shift-ArrowUp': move(-1),
      'Mod-Shift-ArrowDown': move(1),
      'Alt-F10': () => ask(dom(), TOOLBAR_FOCUS),
      // Shift+F10 opens the block menu of a table, image, code block, attachment or embed.
      'Shift-F10': ({ editor }) => {
        const pos = handledBlockPos(editor.state)
        if (pos === null) return false
        const dom = editor.view.nodeDOM(pos) as HTMLElement | null
        const menu = dom?.querySelector('[data-action-menu]')
        if (!menu) return false
        menu.dispatchEvent(new Event('nucleus-open-menu'))
        return true
      },
      // With the caret already at the end of a block that ends in a chip,
      // Firefox (Windows, Linux) selects the chip on End, so the next key
      // would replace it. There End has nothing to do.
      End: ({ editor }) => {
        const { $cursor } = editor.state.selection as TextSelection
        return !!$cursor && $cursor.parentOffset === $cursor.parent.content.size
      },
      'Mod-Shift-k': () => {
        ask(dom(), TOOLBAR_LINK)
        return true
      },
      Escape: ({ editor }) => {
        if (ask(dom(), TOOLBAR_DISMISS) || ask(dom(), EDITOR_EXIT)) return true
        const { selection } = editor.state
        if (!selection.empty) {
          editor.view.dispatch(editor.state.tr.setSelection(TextSelection.near(selection.$head)))
          return true
        }
        editor.commands.blur()
        return true
      },
    }
  },
})
