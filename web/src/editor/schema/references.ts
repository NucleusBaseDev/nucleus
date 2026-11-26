import { Node } from '@tiptap/core'
import { UUID_RE } from './model'

// Inline references (AD-9). Each keeps the label last written in `text`;
// the chip shows it. Pickers to insert them come in story 8.

const oneLine = (s: string | null) => (s ?? '').replace(/[\r\n]+/g, ' ')

function uuidAttr(el: HTMLElement, name: string): string | false {
  const v = el.getAttribute(name) ?? ''
  return UUID_RE.test(v) ? v : false
}

/** pageLink{pageId,text} */
export const PageLink = Node.create({
  name: 'pageLink',
  group: 'inline',
  inline: true,
  atom: true,
  selectable: true,

  addAttributes() {
    return {
      pageId: { default: null, rendered: false },
      text: { default: '', rendered: false },
    }
  },

  parseHTML() {
    return [
      {
        tag: 'span[data-page-link]',
        getAttrs: (el) => {
          const pageId = uuidAttr(el as HTMLElement, 'data-page-link')
          return pageId ? { pageId, text: oneLine((el as HTMLElement).textContent) } : false
        },
      },
    ]
  },

  renderHTML({ node }) {
    return ['span', { 'data-page-link': node.attrs.pageId as string }, node.attrs.text as string]
  },

  renderText({ node }) {
    return node.attrs.text as string
  },
})

/** sectionLink{pageId,blockId,text} */
export const SectionLink = Node.create({
  name: 'sectionLink',
  group: 'inline',
  inline: true,
  atom: true,
  selectable: true,

  addAttributes() {
    return {
      pageId: { default: null, rendered: false },
      blockId: { default: null, rendered: false },
      text: { default: '', rendered: false },
    }
  },

  parseHTML() {
    return [
      {
        tag: 'span[data-section-link]',
        getAttrs: (el) => {
          const e = el as HTMLElement
          const pageId = uuidAttr(e, 'data-section-link')
          const blockId = uuidAttr(e, 'data-block')
          return pageId && blockId ? { pageId, blockId, text: oneLine(e.textContent) } : false
        },
      },
    ]
  },

  renderHTML({ node }) {
    return [
      'span',
      { 'data-section-link': node.attrs.pageId as string, 'data-block': node.attrs.blockId as string },
      node.attrs.text as string,
    ]
  },

  renderText({ node }) {
    return node.attrs.text as string
  },
})

/** issueRef{issueId,text}: `text` is the issue key as last written. */
export const IssueRef = Node.create({
  name: 'issueRef',
  group: 'inline',
  inline: true,
  atom: true,
  selectable: true,

  addAttributes() {
    return {
      issueId: { default: null, rendered: false },
      text: { default: '', rendered: false },
    }
  },

  parseHTML() {
    return [
      {
        tag: 'span[data-issue-ref]',
        getAttrs: (el) => {
          const issueId = uuidAttr(el as HTMLElement, 'data-issue-ref')
          return issueId ? { issueId, text: oneLine((el as HTMLElement).textContent) } : false
        },
      },
    ]
  },

  renderHTML({ node }) {
    return ['span', { 'data-issue-ref': node.attrs.issueId as string }, node.attrs.text as string]
  },

  renderText({ node }) {
    return node.attrs.text as string
  },
})
