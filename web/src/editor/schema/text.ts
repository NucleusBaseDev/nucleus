import { Node, mergeAttributes, textblockTypeInputRule, wrappingInputRule } from '@tiptap/core'
import { OrderedList as BaseOrderedList } from '@tiptap/extension-list'

/** Inline content without hard breaks: headings and toggle summaries are one line. */
export const ONE_LINE = '(text | pageLink | sectionLink | issueRef)*'

declare module '@tiptap/core' {
  interface Commands<ReturnType> {
    nucleusHeading: {
      setHeading: (attrs: { level: number }) => ReturnType
    }
  }
}

/** heading{level 1–6}. The `/` menu offers 1–3; stored levels 4–6 load and keep. */
export const Heading = Node.create({
  name: 'heading',
  group: 'block',
  content: ONE_LINE,
  defining: true,

  addAttributes() {
    return {
      level: { default: 1, rendered: false },
    }
  },

  parseHTML() {
    return [1, 2, 3, 4, 5, 6].map((level) => ({ tag: `h${level}`, attrs: { level } }))
  },

  renderHTML({ node, HTMLAttributes }) {
    const level = Math.min(6, Math.max(1, Number(node.attrs.level) || 1))
    return [`h${level}`, mergeAttributes(HTMLAttributes), 0]
  },

  addCommands() {
    return {
      setHeading:
        (attrs) =>
        ({ commands }) =>
          commands.setNode(this.name, attrs),
    }
  },

  addKeyboardShortcuts() {
    return {
      'Mod-Alt-1': () => this.editor.commands.toggleNode(this.name, 'paragraph', { level: 1 }),
      'Mod-Alt-2': () => this.editor.commands.toggleNode(this.name, 'paragraph', { level: 2 }),
      'Mod-Alt-3': () => this.editor.commands.toggleNode(this.name, 'paragraph', { level: 3 }),
    }
  },

  addInputRules() {
    return [
      textblockTypeInputRule({
        find: /^(#{1,3})\s$/,
        type: this.type,
        getAttributes: (match) => ({ level: match[1].length }),
      }),
    ]
  },
})

/** blockquote: any blocks, possibly none (an empty quote is a valid tree). */
export const Blockquote = Node.create({
  name: 'blockquote',
  group: 'block',
  content: 'block*',
  defining: true,

  parseHTML() {
    return [{ tag: 'blockquote' }]
  },

  renderHTML({ HTMLAttributes }) {
    return ['blockquote', mergeAttributes(HTMLAttributes), 0]
  },

  addInputRules() {
    return [wrappingInputRule({ find: /^\s*>\s$/, type: this.type })]
  },
})

/** orderedList{start}: TipTap's list without its `type` attribute, which the doc does not have. */
export const OrderedList = BaseOrderedList.extend({
  addAttributes() {
    return {
      start: {
        default: 1,
        parseHTML: (el: HTMLElement) => {
          const n = parseInt(el.getAttribute('start') ?? '1', 10)
          return Number.isFinite(n) && n >= 0 && n <= 999999999 ? n : 1
        },
      },
    }
  },
})
