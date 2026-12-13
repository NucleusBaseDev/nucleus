import { Extension, type Editor } from '@tiptap/core'
import { DOMSerializer } from '@tiptap/pm/model'
import { AllSelection, Plugin, PluginKey, TextSelection, type EditorState } from '@tiptap/pm/state'
import type { EditorView } from '@tiptap/pm/view'
import { docToEditor, loadableDoc } from './mapping'
import type { Doc } from './schema/model'
import { announce } from '../ui/announce'

// Pasting Markdown and web HTML (FR-28, AD-8). Markdown text is converted by
// the server, through internal/doc's one parser, and inserted as if its
// blocks had been pasted. Clipboard HTML from elsewhere is cleaned in an
// inert document before the schema parses it: no script, style or embedded
// object survives, and of the styling only bold, italic and strike-through
// remain; copies from ProseMirror editors, this one included, are cleaned
// too. The editor's own copies (data-pm-slice) are never converted as
// Markdown; files, a lone image or video link and anything pasted into code
// keep their own handling.

/** Converts pasted Markdown into a tree; the editor's host supplies it from the data layer. */
export type PasteMarkdown = (markdown: string, signal: AbortSignal) => Promise<Doc>

/** How long the server has to convert a paste before the text goes in as it is. */
export const PASTE_TIMEOUT_MS = 5000

/** Pasted text longer than this goes in as plain text (the server's Markdown limit). */
const MAX_MARKDOWN = 4 << 20

const converters = new WeakMap<Editor, PasteMarkdown>()

/** Connects an editor to its host's Markdown conversion (Editor.tsx); without one, Markdown pastes as plain text. */
export function setPasteMarkdown(editor: Editor, convert: PasteMarkdown | undefined) {
  if (convert) converters.set(editor, convert)
  else converters.delete(editor)
}

// ---- detection ------------------------------------------------------------------

const MARKDOWN_LINES = [
  /^ {0,3}#{1,6}[ \t]+\S/, // ATX heading
  /^\s*(?:[-*+]|\d{1,9}[.)])[ \t]+\S/, // list or task item
  /^ {0,3}(?:```|~~~)/, // fence
  /^\s*\|?(?:\s*:?-+:?\s*\|)+\s*(?::?-+:?\s*)?$/, // table separator row
  /^ {0,3}>/, // blockquote
]
const MARKDOWN_LINK = /\[[^\]\n]+\]\([^)\s]+(?:\s+"[^"\n]*")?\)/

/** Whether plain text reads as Markdown: a line that is a heading, list or task item, fence, table separator or quote, or a `[text](url)` link. */
export function looksLikeMarkdown(text: string): boolean {
  if (MARKDOWN_LINK.test(text)) return true
  return text.split(/\r\n?|\n/).some((line) => MARKDOWN_LINES.some((re) => re.test(line)))
}

const STRUCTURE = 'h1,h2,h3,h4,h5,h6,ul,ol,table,pre,blockquote,a[href],img,hr,strong,b,em,i,code,s,del,mark'

const TAG = /<[a-z][^>]*>/gi
const STYLE_ATTR = /([\s"'/])style(?=[\s/>=])/gi
/** Where a pasted element's `style` is kept, unapplied. */
const STYLE = 'data-nb-style'

/**
 * An inert document for clipboard HTML: nothing in it loads or runs. Inline
 * `style` attributes are renamed in the tags first: a browser checks them
 * against the app's CSP even in an inert document (WebKit for DOMParser,
 * Chromium for the document ProseMirror parses in), and reports each one.
 */
function inert(html: string): Document {
  const unstyled = html.replace(TAG, (tag) => tag.replace(STYLE_ATTR, `$1${STYLE}`))
  const doc = new DOMParser().parseFromString(unstyled, 'text/html')
  // The rename also hit the word in attribute values (a title, an alt): put it back.
  for (const el of doc.querySelectorAll('*')) {
    for (const { name, value } of [...el.attributes]) {
      if (name !== STYLE && value.includes(STYLE)) el.setAttribute(name, value.replaceAll(STYLE, 'style'))
    }
  }
  return doc
}

function declarations(el: Element): Map<string, string> {
  const found = new Map<string, string>()
  for (const d of (el.getAttribute(STYLE) ?? '').split(';')) {
    const at = d.indexOf(':')
    if (at > 0) found.set(d.slice(0, at).trim().toLowerCase(), d.slice(at + 1).trim().toLowerCase())
  }
  return found
}

/** A font-weight without `!important`. */
const weightOf = (weight: string | undefined) => (weight ?? '').replace(/!\s*important\s*$/, '').trim()

/** Whether a font-weight means bold: bold, bolder or 600 and over. */
function isBold(weight: string | undefined): boolean {
  const w = weightOf(weight)
  return w === 'bold' || w === 'bolder' || (/^\d+$/.test(w) && Number(w) >= 600)
}

/** Whether a font-weight means not bold: normal, lighter or under 600. */
function notBold(weight: string | undefined): boolean {
  const w = weightOf(weight)
  return w === 'normal' || w === 'lighter' || (/^\d+$/.test(w) && Number(w) < 600)
}

/** Elements whose own tag already makes them bold, or that the schema reads as bold. */
const BOLD_TAGS = /^(?:H[1-6]|TH|B|STRONG)$/

/** Google Docs wraps a whole copy in a `<b style="font-weight:normal">`, which is not bold. */
function isDocsWrapper(el: Element): boolean {
  return el.tagName === 'B' && notBold(declarations(el).get('font-weight'))
}

/**
 * Whether clipboard HTML carries structure the schema keeps (headings,
 * lists, tables, code, quotes, links, images, rules or text marks), so it
 * pastes as HTML. Editors such as VS Code put only styled div, span and br
 * there; their text/plain is the better source.
 */
export function isStructuredHTML(html: string): boolean {
  if (!html.trim()) return false
  return [...inert(html).body.querySelectorAll(STRUCTURE)].some((el) => !isDocsWrapper(el))
}

// ---- cleaning ---------------------------------------------------------------------

const DROPPED =
  'script,style,link,meta,noscript,template,iframe,frame,frameset,object,embed,applet,svg,math,canvas,audio,video,source,track,form,input,button,select,option,optgroup,textarea,datalist,output,base,title'

/** Moves an element's children into a new `tag` element inside it. */
function wrapChildren(el: Element, tag: string) {
  const wrap = el.ownerDocument.createElement(tag)
  while (el.firstChild) wrap.appendChild(el.firstChild)
  el.appendChild(wrap)
}

/**
 * Turns the styling the schema keeps (bold, italic, strike-through) into
 * elements, and a bold element styled not bold into its children. The style
 * itself is dropped, so the editor never parses an inline style.
 */
function unstyle(el: Element) {
  const style = declarations(el)
  el.removeAttribute(STYLE)
  const weight = style.get('font-weight')
  if ((el.tagName === 'B' || el.tagName === 'STRONG') && notBold(weight)) {
    el.replaceWith(...el.childNodes)
    return
  }
  if (isBold(weight) && !BOLD_TAGS.test(el.tagName)) wrapChildren(el, 'strong')
  if (/^(?:italic|oblique)/.test(style.get('font-style') ?? '')) wrapChildren(el, 'em')
  if (/line-through/.test(`${style.get('text-decoration') ?? ''} ${style.get('text-decoration-line') ?? ''}`)) wrapChildren(el, 's')
}

/**
 * Clipboard HTML from elsewhere, made safe to parse: scripts, styles,
 * embedded content, form controls and comments go; event handler
 * attributes go; inline styles go, their bold, italic and strike-through
 * kept as elements; `class` keeps only `language-*` (a code block's
 * language). Copies from any ProseMirror editor, this one included, are
 * cleaned too: the schema's parse rules read only tags, data-* attributes,
 * links, image attributes and a code block's `language-*` class, all kept.
 */
export function cleanPastedHTML(html: string): string {
  const doc = inert(html)
  for (const el of doc.querySelectorAll(DROPPED)) el.remove()
  const comments = doc.createTreeWalker(doc, NodeFilter.SHOW_COMMENT)
  const drop: Node[] = []
  while (comments.nextNode()) drop.push(comments.currentNode)
  for (const c of drop) c.parentNode?.removeChild(c)
  for (const el of doc.body.querySelectorAll('*')) {
    for (const { name } of [...el.attributes]) {
      if (name.startsWith('on') || name === 'style' || name === 'srcset' || name === 'formaction' || name === 'xlink:href') el.removeAttribute(name)
    }
    const cls = el.getAttribute('class')
    if (cls !== null) {
      const kept = cls.split(/\s+/).filter((c) => c.startsWith('language-'))
      if (kept.length) el.setAttribute('class', kept.join(' '))
      else el.removeAttribute('class')
    }
  }
  for (const el of [...doc.body.querySelectorAll(`[${STYLE}]`)].reverse()) unstyle(el)
  return doc.body.innerHTML
}

// ---- Markdown paste ---------------------------------------------------------------

/** A tree as HTML the editor's own parse rules read back exactly. */
export function treeHTML(state: EditorState, doc: Doc): string {
  const node = state.schema.nodeFromJSON(docToEditor(doc))
  const html = document.implementation.createHTMLDocument('')
  const box = html.createElement('div')
  box.appendChild(DOMSerializer.fromSchema(state.schema).serializeFragment(node.content, { document: html }))
  return box.innerHTML
}

/** Whether a paste may go through the Markdown conversion: Markdown-looking text, no structured HTML, not the editor's own copy, outside code, over text. */
export function markdownPaste(state: EditorState, data: Pick<DataTransfer, 'getData'>): string | null {
  const sel = state.selection
  if (!(sel instanceof TextSelection || sel instanceof AllSelection) || sel.$from.parent.type.spec.code || sel.$to.parent.type.spec.code) return null
  const html = data.getData('text/html') ?? ''
  if (html && (html.includes('data-pm-slice') || isStructuredHTML(html))) return null
  const text = data.getData('text/plain') ?? ''
  if (!text.trim() || text.length > MAX_MARKDOWN || !looksLikeMarkdown(text)) return null
  return text
}

type Range = { id: number; from: number; to: number }
type PasteMeta = { add: Range } | { remove: number }
const pasteKey = new PluginKey<Range[]>('markdownPaste')
let pasteSeq = 0

/** Our own converted HTML skips the cleaner: it is the editor's schema output already. */
let trusted = false

/** How many Markdown pastes are being converted in the editor: a host holds back a send (a comment's Post) until none are. */
export function pastesPending(state: EditorState): number {
  return pasteKey.getState(state)?.length ?? 0
}

/** Says a converted paste went nowhere: its editor closed or left edit mode first. */
function notAdded() {
  announce('The pasted text wasn’t added: the editor closed before it was ready.', 'assertive')
}

function finish(view: EditorView, id: number, insert: (view: EditorView) => void) {
  if (view.isDestroyed) return notAdded()
  const range = pasteKey.getState(view.state)?.find((r) => r.id === id)
  const tr = view.state.tr.setMeta(pasteKey, { remove: id } satisfies PasteMeta)
  if (!range || !view.editable) {
    view.dispatch(tr)
    notAdded()
    return
  }
  const doc = tr.doc
  const from = Math.min(range.from, doc.content.size)
  const to = Math.max(from, Math.min(range.to, doc.content.size))
  // A paste over the whole document (⌘A) replaces the whole document again.
  const all = from === 0 && to === doc.content.size
  view.dispatch(tr.setSelection(all ? new AllSelection(doc) : TextSelection.between(doc.resolve(from), doc.resolve(to))))
  insert(view)
}

/**
 * Converts pasted Markdown through the host and inserts the result where the
 * paste was made (that range follows later edits). It goes in through
 * ProseMirror's own paste, so it fits its context, takes fresh block ids
 * and undoes in one step. A failure, or no answer within PASTE_TIMEOUT_MS,
 * pastes the text as plain text instead.
 */
function convertAndInsert(view: EditorView, convert: PasteMarkdown, text: string) {
  const id = ++pasteSeq
  const { from, to } = view.state.selection
  view.dispatch(view.state.tr.setMeta(pasteKey, { add: { id, from, to } } satisfies PasteMeta))
  const abort = new AbortController()
  const timer = setTimeout(() => abort.abort(), PASTE_TIMEOUT_MS)
  const asText = (v: EditorView) => v.pasteText(text)
  convert(text, abort.signal)
    .then(
      (doc) => {
        let html: string | null = null
        try {
          const loadable = loadableDoc(doc)
          if (loadable && !view.isDestroyed) html = treeHTML(view.state, loadable)
        } catch {
          html = null
        }
        finish(view, id, (v) => {
          if (html === null) return asText(v)
          trusted = true
          try {
            v.pasteHTML(html)
          } finally {
            trusted = false
          }
        })
      },
      () => finish(view, id, asText),
    )
    .finally(() => clearTimeout(timer))
}

/** Markdown and web HTML paste; registered after FileUploads. */
export const MarkdownPaste = Extension.create({
  name: 'markdownPaste',

  addProseMirrorPlugins() {
    const editor = this.editor
    return [
      new Plugin<Range[]>({
        key: pasteKey,
        state: {
          init: () => [],
          apply(tr, ranges) {
            const meta = tr.getMeta(pasteKey) as PasteMeta | undefined
            let next = tr.docChanged
              ? ranges.map((r) => {
                  const from = tr.mapping.map(r.from, 1)
                  return { id: r.id, from, to: Math.max(from, tr.mapping.map(r.to, -1)) }
                })
              : ranges
            if (meta && 'add' in meta) next = [...next, meta.add]
            else if (meta && 'remove' in meta) next = next.filter((r) => r.id !== meta.remove)
            return next
          },
        },
        props: {
          transformPastedHTML: (html) => (trusted ? html : cleanPastedHTML(html)),
          handlePaste: (view, event) => {
            const convert = converters.get(editor)
            if (!view.editable || !convert || !event.clipboardData) return false
            const text = markdownPaste(view.state, event.clipboardData)
            if (text === null) return false
            event.preventDefault()
            convertAndInsert(view, convert, text)
            return true
          },
        },
      }),
    ]
  },
})
