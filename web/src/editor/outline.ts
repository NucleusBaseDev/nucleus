import type { Editor } from '@tiptap/core'
import { TextSelection } from '@tiptap/pm/state'
import type { Node as PMNode } from '@tiptap/pm/model'
import type { LinkHeading } from './links'
import { setTogglesOpen } from './schema/toggle'

/** A document's headings, and a way to them. */
export interface EditorOutline {
  headings: LinkHeading[]
  /** A heading as it is drawn. It has no size while a closed toggle hides it. */
  elementOf: (id: string) => HTMLElement | null
  /** Scrolls to a heading and gives it the focus, for who reads on from there. */
  goTo: (id: string) => void
}

/** Sent on the editor's element, and up from it, once a block was scrolled to: its id. */
export const BLOCK_SHOWN = 'nucleus:block-shown'

function textOf(heading: PMNode) {
  let text = ''
  heading.descendants((n) => {
    text += n.isText ? n.text : String(n.attrs.text ?? '')
  })
  return text.trim() || 'Untitled heading'
}

/** The headings in the order they are read, those in toggles and callouts included. */
export function headingsOf(doc: PMNode): LinkHeading[] {
  const found: LinkHeading[] = []
  doc.descendants((n) => {
    if (n.type.name === 'heading' && n.attrs.id) found.push({ id: n.attrs.id as string, level: n.attrs.level as number, text: textOf(n) })
    return !n.isTextblock
  })
  return found
}

function positionOf(doc: PMNode, id: string) {
  let at = -1
  doc.descendants((n, pos) => {
    if (at >= 0) return false
    if (n.attrs.id === id) at = pos
    return at < 0
  })
  return at
}

function elementAt(editor: Editor, id: string) {
  const at = editor.isDestroyed ? -1 : positionOf(editor.state.doc, id)
  const dom = at < 0 ? null : editor.view.nodeDOM(at)
  return dom instanceof HTMLElement ? dom : null
}

/** Reading, the block itself takes the focus until it goes elsewhere; editing, the caret goes to it. */
function focusBlock(editor: Editor, id: string, dom: HTMLElement) {
  if (editor.isEditable) {
    const { doc, tr } = editor.state
    editor.view.dispatch(tr.setSelection(TextSelection.near(doc.resolve(positionOf(doc, id) + 1))))
    editor.view.focus()
    return
  }
  dom.tabIndex = -1
  dom.focus({ preventScroll: true })
  dom.addEventListener('blur', () => dom.removeAttribute('tabindex'), { once: true })
}

/** Scrolls to a block, opening the toggles it is in, and marks it for a moment. One that is gone changes nothing. */
export function showBlock(editor: Editor, id: string, { focus = false } = {}) {
  const at = positionOf(editor.state.doc, id)
  if (at < 0) return
  const around = editor.state.doc.resolve(at)
  const toggles: string[] = []
  for (let depth = around.depth; depth > 0; depth--) {
    const node = around.node(depth)
    if (node.type.name === 'toggle' && node.attrs.id) toggles.push(node.attrs.id as string)
  }
  if (toggles.length) setTogglesOpen(editor, toggles, true)
  // Once the toggles are drawn open.
  requestAnimationFrame(() => {
    const dom = elementAt(editor, id)
    if (!dom) return
    if (focus) focusBlock(editor, id, dom)
    dom.scrollIntoView({ block: 'start' })
    dom.setAttribute('data-target', '')
    setTimeout(() => dom.removeAttribute('data-target'), 1600)
    dom.dispatchEvent(new CustomEvent<string>(BLOCK_SHOWN, { bubbles: true, detail: id }))
  })
}

/** Calls `onOutline` with the headings now, and after each change to them. Returns what stops it. */
export function watchOutline(editor: Editor, onOutline: (outline: EditorOutline) => void) {
  let last: string | undefined
  // Asked for at each step of scrolling, and found by a walk through the document: kept while it is the one on the screen.
  const drawn = new Map<string, HTMLElement>()
  const elementOf = (id: string) => {
    const known = drawn.get(id)
    if (known?.isConnected) return known
    const dom = elementAt(editor, id)
    if (dom) drawn.set(id, dom)
    return dom
  }
  const read = () => {
    const headings = headingsOf(editor.state.doc)
    const now = JSON.stringify(headings)
    if (now === last) return
    last = now
    onOutline({ headings, elementOf, goTo: (id) => showBlock(editor, id, { focus: true }) })
  }
  const onTransaction = ({ transaction }: { transaction: { docChanged: boolean } }) => {
    if (transaction.docChanged) read()
  }
  read()
  editor.on('transaction', onTransaction)
  return () => {
    editor.off('transaction', onTransaction)
  }
}
