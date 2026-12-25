import { Extension } from '@tiptap/core'
import { Plugin, PluginKey, TextSelection, type EditorState } from '@tiptap/pm/state'
import type { EditorView } from '@tiptap/pm/view'
import { watchLayout } from './useRelayout'
import styles from './Caret.module.css'

// Smooth caret (FR-23): a 2px accent bar that glides to each new caret
// position. It is positioned in the same update that paints the text, and
// the glide is a compositor-only transform transition shorter than a
// keystroke interval, so it never delays input or trails the text by more
// than the glide. Under reduce-motion it jumps (Caret.module.css). The native
// caret is hidden only while this one is shown.

/** Glide when typing (short, so it lands before the next key) and when navigating. */
const GLIDE_TYPING_MS = 60
const GLIDE_MOVE_MS = 110

class CaretView {
  private view: EditorView
  private el: HTMLDivElement
  private shown = false
  private blink = false
  private lastX = NaN
  private lastY = NaN
  private lastH = NaN
  private readonly onFocusChange = () => this.update(this.view, null)
  private readonly unwatch: () => void

  constructor(view: EditorView) {
    this.view = view
    this.el = document.createElement('div')
    this.el.className = styles.caret
    this.el.setAttribute('aria-hidden', 'true')
    this.el.dataset.testid = 'caret'
    view.dom.parentElement?.appendChild(this.el)
    view.dom.addEventListener('focus', this.onFocusChange)
    view.dom.addEventListener('blur', this.onFocusChange)
    // Layout can move the caret without a transaction (a toggle opens, an image loads, a scroller scrolls).
    this.unwatch = watchLayout(view.dom, () => this.update(this.view, null))
    this.update(view, null)
  }

  update(view: EditorView, prev: EditorState | null) {
    this.view = view
    const host = view.dom.parentElement
    if (host && this.el.parentElement !== host) host.appendChild(this.el)
    const sel = view.state.selection
    const show = !!host && view.editable && view.hasFocus() && sel instanceof TextSelection && sel.empty
    if (!show || !host) {
      this.setShown(false)
      return
    }
    let rect: { left: number; top: number; bottom: number }
    try {
      rect = view.coordsAtPos(sel.head, 1)
    } catch {
      this.setShown(false)
      return
    }
    const box = host.getBoundingClientRect()
    const x = rect.left - box.left + host.scrollLeft
    const y = rect.top - box.top + host.scrollTop
    const h = Math.max(1, rect.bottom - rect.top)
    if (x !== this.lastX || y !== this.lastY || h !== this.lastH) {
      const typing = !!prev && prev.doc !== view.state.doc
      // A first appearance never glides in from the previous spot.
      const glide = this.shown ? (typing ? GLIDE_TYPING_MS : GLIDE_MOVE_MS) : 0
      this.el.style.setProperty('--caret-glide', `${glide}ms`)
      this.el.style.transform = `translate(${x}px, ${y}px)`
      this.el.style.height = `${h}px`
      this.lastX = x
      this.lastY = y
      this.lastH = h
      // Restart the blink by swapping between two identical animations (no reflow).
      this.blink = !this.blink
      this.el.dataset.blink = this.blink ? 'a' : 'b'
    }
    this.setShown(true)
  }

  private setShown(on: boolean) {
    if (on === this.shown) return
    this.shown = on
    this.el.dataset.shown = on ? 'true' : 'false'
    this.view.dom.toggleAttribute('data-custom-caret', on)
  }

  destroy() {
    this.view.dom.removeEventListener('focus', this.onFocusChange)
    this.view.dom.removeEventListener('blur', this.onFocusChange)
    this.unwatch()
    this.view.dom.removeAttribute('data-custom-caret')
    this.el.remove()
  }
}

export const SmoothCaret = Extension.create({
  name: 'smoothCaret',

  addProseMirrorPlugins() {
    return [new Plugin({ key: new PluginKey('smoothCaret'), view: (view) => new CaretView(view) })]
  },
})
