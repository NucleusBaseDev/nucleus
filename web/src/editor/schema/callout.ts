import { Node, mergeAttributes } from '@tiptap/core'
import { CALLOUT_TYPES } from './model'

/** callout{type}: a GitHub alert (`> [!NOTE]`) holding any blocks. */
export const Callout = Node.create({
  name: 'callout',
  group: 'block',
  content: 'block*',
  defining: true,

  addAttributes() {
    return {
      type: {
        default: 'NOTE',
        parseHTML: (el: HTMLElement) => {
          const t = el.getAttribute('data-callout') ?? ''
          return (CALLOUT_TYPES as readonly string[]).includes(t) ? t : 'NOTE'
        },
        renderHTML: (attrs) => ({ 'data-callout': attrs.type }),
      },
    }
  },

  parseHTML() {
    return [{ tag: 'div[data-callout]' }]
  },

  renderHTML({ HTMLAttributes }) {
    return ['div', mergeAttributes(HTMLAttributes), 0]
  },
})
