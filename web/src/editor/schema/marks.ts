import { Mark, markInputRule, markPasteRule } from '@tiptap/core'
import { safeURL } from './model'

declare module '@tiptap/core' {
  interface Commands<ReturnType> {
    nucleusLink: {
      /** Set a link on the selection (extended to the whole link when the caret is inside one). */
      setNucleusLink: (href: string) => ReturnType
      unsetNucleusLink: () => ReturnType
    }
  }
}

/**
 * link{href,title}. Highest priority so the schema ranks it first, matching
 * the canonical mark order (link, bold, italic, strike, highlight, code).
 */
export const Link = Mark.create({
  name: 'link',
  priority: 1000,
  inclusive: false,

  addAttributes() {
    return {
      href: { default: null, parseHTML: (el) => el.getAttribute('href') },
      title: { default: '', parseHTML: (el) => (el.getAttribute('title') ?? '').replace(/[\r\n]+/g, ' ') },
    }
  },

  parseHTML() {
    return [
      {
        tag: 'a[href]',
        getAttrs: (el) => {
          const href = (el as HTMLElement).getAttribute('href') ?? ''
          return href !== '' && safeURL(href) ? null : false
        },
      },
    ]
  },

  renderHTML({ HTMLAttributes }) {
    const { href, title } = HTMLAttributes as { href: string; title: string }
    return ['a', { href, title: title || null, rel: 'noopener noreferrer nofollow' }, 0]
  },

  addCommands() {
    return {
      setNucleusLink:
        (href) =>
        ({ chain }) =>
          safeURL(href) && href !== ''
            ? chain().extendMarkRange('link').setMark('link', { href, title: '' }).run()
            : false,
      unsetNucleusLink:
        () =>
        ({ chain }) =>
          chain().unsetMark('link', { extendEmptyMarkRange: true }).run(),
    }
  },
})

/** highlight, `==x==` in Markdown. */
export const Highlight = Mark.create({
  name: 'highlight',

  parseHTML() {
    return [{ tag: 'mark' }]
  },

  renderHTML() {
    return ['mark', 0]
  },

  addKeyboardShortcuts() {
    return { 'Mod-Shift-h': () => this.editor.commands.toggleMark(this.name) }
  },

  addInputRules() {
    return [markInputRule({ find: /(?:^|\s)(==(?!\s+==)((?:[^=]+))==(?!\s+==))$/, type: this.type })]
  },

  addPasteRules() {
    return [markPasteRule({ find: /(?:^|\s)(==(?!\s+==)((?:[^=]+))==(?!\s+==))/g, type: this.type })]
  },
})

/**
 * code. Unlike TipTap's default it combines with the other marks, since the
 * doc allows `**`code`**`.
 */
export const Code = Mark.create({
  name: 'code',
  excludes: 'code',
  code: true,

  parseHTML() {
    return [{ tag: 'code' }]
  },

  renderHTML() {
    return ['code', 0]
  },

  addKeyboardShortcuts() {
    return { 'Mod-e': () => this.editor.commands.toggleMark(this.name) }
  },

  addInputRules() {
    return [markInputRule({ find: /(^|[^`])`([^`]+)`(?!`)$/, type: this.type })]
  },
})
