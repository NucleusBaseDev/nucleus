import { Extension, type Editor } from '@tiptap/core'
import type { Node as PMNode } from '@tiptap/pm/model'
import { Plugin, PluginKey } from '@tiptap/pm/state'
import { Decoration, DecorationSet, type EditorView } from '@tiptap/pm/view'
import { iconButtonLook } from '../ui/buttonLook'
import { classes } from '../ui/classes'
import { COPY_PATH } from '../ui/copyPath'
import type { LinkHeading } from './links'
import { BLOCK_SHOWN, headingsOf } from './outline'
import styles from './headingCopy.module.css'

/** What a heading's button does with it. */
export type CopyHeading = (heading: LinkHeading) => void

/** Each editor's, without one while nothing can be copied. */
const handlers = new WeakMap<Editor, CopyHeading>()

/** Gives the headings their buttons, or takes them away. */
export function setCopyHeading(editor: Editor, copy: CopyHeading | undefined) {
  const had = handlers.has(editor)
  if (copy) handlers.set(editor, copy)
  else handlers.delete(editor)
  // A transaction that changes nothing has them drawn again.
  if (had !== !!copy) editor.view.dispatch(editor.state.tr)
}

const SVG = 'http://www.w3.org/2000/svg'

function icon() {
  const svg = document.createElementNS(SVG, 'svg')
  const shape = { width: '16', height: '16', viewBox: '0 0 24 24', fill: 'none', stroke: 'currentColor', 'stroke-width': '1.8', 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': 'true' }
  for (const [name, value] of Object.entries(shape)) svg.setAttribute(name, value)
  svg.appendChild(document.createElementNS(SVG, 'path')).setAttribute('d', COPY_PATH)
  return svg
}

/** A heading's button, in a box without height that stands after the heading: no part of it, its name or what is copied from the text. */
function draw(editor: Editor, heading: LinkHeading) {
  const box = document.createElement('div')
  box.className = styles.place
  box.dataset.headingCopy = heading.id
  box.dataset.level = String(heading.level)
  const button = document.createElement('button')
  button.type = 'button'
  button.tabIndex = -1
  button.className = classes(iconButtonLook('small'), styles.button)
  button.setAttribute('aria-label', 'Copy this heading for an agent')
  // All of them have the same name: which heading it is.
  button.setAttribute('aria-description', heading.text)
  button.append(icon())
  button.addEventListener('click', () => handlers.get(editor)?.(heading))
  box.append(button)
  return box
}

function buttonsFor(editor: Editor, doc: PMNode) {
  const headings = new Map(headingsOf(doc).map((h) => [h.id, h]))
  const out: Decoration[] = []
  doc.descendants((node, pos) => {
    const heading = node.type.name === 'heading' && headings.get(node.attrs.id as string)
    if (heading) {
      out.push(Decoration.widget(pos + node.nodeSize, () => draw(editor, heading), {
        side: -1, key: JSON.stringify(heading), ignoreSelection: true, stopEvent: () => true,
      }))
    }
    return !node.isTextblock
  })
  return DecorationSet.create(doc, out)
}

/** Puts the button after the last word of its heading, and after the count of a choice list (prose.css). */
function place(box: HTMLElement) {
  const heading = box.previousElementSibling
  if (!heading) return
  const text = document.createRange()
  text.selectNodeContents(heading)
  const edge = heading.getBoundingClientRect()
  const last = [...text.getClientRects()].reduce((a, b) => (b.bottom > a.bottom + 1 || (b.bottom > a.bottom - 1 && b.right > a.right) ? b : a), new DOMRect(edge.left, edge.top))
  const count = getComputedStyle(heading, '::after')
  const counted = heading.hasAttribute('data-choice-count') ? parseFloat(count.marginLeft) + parseFloat(count.width) : 0
  // A count without room on the line is on the next one.
  const end = last.right + counted > edge.right + 0.5 ? edge.left + counted : last.right + counted
  box.style.setProperty('--text-end', `${end - box.getBoundingClientRect().left}px`)
}

const STEPS: Record<string, (at: number, count: number) => number> = {
  ArrowDown: (at, count) => Math.min(at + 1, count - 1),
  ArrowUp: (at) => Math.max(at - 1, 0),
  Home: () => 0,
  End: (_, count) => count - 1,
}

const boxOf = (target: EventTarget | null) => (target instanceof Element ? target.closest<HTMLElement>('[data-heading-copy]') : null)

/** The boxes whose button shows (headingCopy.module.css). */
const SHOWN = ':is(h1, h2, h3, h4, h5, h6):hover + [data-heading-copy], [data-heading-copy]:is(:hover, :focus-within)'

/** The buttons are one Tab stop: the arrow keys, Home and End go from heading to heading. */
class Buttons {
  private readonly heard = new AbortController()
  private frame = 0
  private readonly dom: HTMLElement

  constructor(view: EditorView) {
    this.dom = view.dom
    const { signal } = this.heard
    this.dom.addEventListener('mouseover', this.onOver, { signal })
    this.dom.addEventListener('focusin', this.onFocus, { signal })
    this.dom.addEventListener('keydown', this.onKey, { signal })
    // Who was brought to a heading finds its button next.
    this.dom.addEventListener(BLOCK_SHOWN, (e) => {
      const button = this.shown().find((b) => boxOf(b)!.dataset.headingCopy === (e as CustomEvent<string>).detail)
      if (button) this.stopAt(button)
    }, { signal })
    window.addEventListener('resize', () => this.placeShown(), { signal })
    this.update()
  }

  /** After the toggles are drawn open or closed: the Tab stop is never on a hidden heading. */
  update() {
    cancelAnimationFrame(this.frame)
    this.frame = requestAnimationFrame(() => {
      const shown = this.shown()
      if (shown.length && !shown.some((b) => b.tabIndex === 0)) this.stopAt(shown[0])
      this.placeShown()
    })
  }

  /** The button that shows, when its heading changed or it was drawn under a pointer that rests there. */
  private placeShown() {
    for (const box of this.dom.querySelectorAll<HTMLElement>(SHOWN)) place(box)
  }

  destroy() {
    cancelAnimationFrame(this.frame)
    this.heard.abort()
  }

  /** Without those in a closed toggle. */
  private shown() {
    return [...this.dom.querySelectorAll<HTMLButtonElement>('[data-heading-copy] > button')].filter((b) => b.getClientRects().length)
  }

  private stopAt(button: HTMLButtonElement) {
    for (const b of this.dom.querySelectorAll<HTMLButtonElement>('[data-heading-copy] > button')) b.tabIndex = b === button ? 0 : -1
  }

  private readonly onOver = (e: Event) => {
    const box = (e.target as Element).closest('h1, h2, h3, h4, h5, h6')?.nextElementSibling
    if (box instanceof HTMLElement && box.dataset.headingCopy) place(box)
  }

  private readonly onFocus = (e: Event) => {
    const box = boxOf(e.target)
    if (!box) return
    place(box)
    this.stopAt(e.target as HTMLButtonElement)
  }

  private readonly onKey = (e: KeyboardEvent) => {
    const step = STEPS[e.key]
    if (!step || !boxOf(e.target) || e.altKey || e.ctrlKey || e.metaKey || e.shiftKey) return
    e.preventDefault()
    const shown = this.shown()
    shown[step(shown.indexOf(e.target as HTMLButtonElement), shown.length)]?.focus()
  }
}

/**
 * A "Copy for agent" button after each heading, while reading: in the text that
 * is being written it would be in the way. Only decorations, as the counts of
 * the choice lists are.
 */
export const HeadingCopy = Extension.create({
  name: 'headingCopy',
  addProseMirrorPlugins() {
    const { editor } = this
    let drawn: { doc: PMNode; set: DecorationSet } | undefined
    return [
      new Plugin({
        key: new PluginKey('headingCopy'),
        props: {
          decorations({ doc }) {
            if (editor.options.editable || !handlers.has(editor)) return null
            if (drawn?.doc !== doc) drawn = { doc, set: buttonsFor(editor, doc) }
            return drawn.set
          },
        },
        view: (view) => new Buttons(view),
      }),
    ]
  },
})
