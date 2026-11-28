import { Node } from '@tiptap/core'
import { Plugin, PluginKey } from '@tiptap/pm/state'
import { UUID_RE, imageSource, isVideoURL, safeURL } from './model'

// Blocks that render and round-trip but are not inserted from `/` yet:
// image (no upload), attachment (no upload), video embed (a pasted
// YouTube, Vimeo or Loom link becomes one). They parse only from the
// editor's own clipboard HTML, so pasting from elsewhere never creates them.

/** image{src,alt,title}. */
export const Image = Node.create({
  name: 'image',
  group: 'block',
  atom: true,
  draggable: true,
  selectable: true,

  addAttributes() {
    return {
      src: { default: null, rendered: false },
      alt: { default: '', rendered: false },
      title: { default: '', rendered: false },
    }
  },

  parseHTML() {
    return [
      {
        tag: 'figure[data-image]',
        getAttrs: (el) => {
          const img = (el as HTMLElement).querySelector('img')
          const src = img?.getAttribute('src') ?? img?.getAttribute('data-src') ?? ''
          if (!src || !safeURL(src)) return false
          const line = (s: string | null | undefined) => (s ?? '').replace(/[\r\n]+/g, ' ')
          return { src, alt: line(img?.getAttribute('alt')), title: line(img?.getAttribute('title')) }
        },
      },
    ]
  },

  renderHTML({ node }) {
    const { src, alt, title } = node.attrs as { src: string; alt: string; title: string }
    // Only an https src is put where the browser loads it: a nucleus://file
    // src would be fetched (and refused by the CSP) wherever this HTML is
    // built, e.g. when ProseMirror renders without the React node view.
    const at = imageSource(src).kind === 'https' ? { src } : { 'data-src': src }
    return ['figure', { 'data-image': '' }, ['img', { ...at, alt, title: title || null }]]
  },
})

/** attachment{fileId}: a file card; the file lives in its own entity. */
export const Attachment = Node.create({
  name: 'attachment',
  group: 'block',
  atom: true,
  draggable: true,
  selectable: true,

  addAttributes() {
    return { fileId: { default: null, rendered: false } }
  },

  parseHTML() {
    return [
      {
        tag: 'div[data-attachment]',
        getAttrs: (el) => {
          const id = (el as HTMLElement).getAttribute('data-attachment') ?? ''
          return UUID_RE.test(id) ? { fileId: id } : false
        },
      },
    ]
  },

  renderHTML({ node }) {
    return ['div', { 'data-attachment': node.attrs.fileId as string }, 'Attachment']
  },
})

/** videoEmbed{url}: a YouTube, Vimeo or Loom link shown as a 16:9 player. */
export const VideoEmbed = Node.create({
  name: 'videoEmbed',
  group: 'block',
  atom: true,
  draggable: true,
  selectable: true,

  addAttributes() {
    return { url: { default: null, rendered: false } }
  },

  parseHTML() {
    return [
      {
        tag: 'div[data-video-embed]',
        getAttrs: (el) => {
          const url = (el as HTMLElement).getAttribute('data-video-embed') ?? ''
          return isVideoURL(url) ? { url } : false
        },
      },
    ]
  },

  renderHTML({ node }) {
    const url = node.attrs.url as string
    return ['div', { 'data-video-embed': url }, ['a', { href: url }, url]]
  },

  addProseMirrorPlugins() {
    return [
      new Plugin({
        key: new PluginKey('videoPaste'),
        props: {
          // A pasted allowlisted link becomes an embed: alone in an empty
          // paragraph it replaces it, inside text it stays a link.
          handlePaste: (view, event) => {
            const text = event.clipboardData?.getData('text/plain').trim() ?? ''
            if (!isVideoURL(text)) return false
            const { state } = view
            const { $from, empty } = state.selection
            if ($from.parent.type.name !== 'paragraph') return false
            // Only where an embed may stand: not, say, as the first block of a list item.
            const d = $from.depth
            const fits = d >= 1 && $from.node(d - 1).canReplaceWith($from.index(d - 1), $from.index(d - 1) + 1, state.schema.nodes.videoEmbed)
            if (empty && $from.parent.content.size === 0 && fits) {
              const pos = $from.before()
              const embed = state.schema.nodes.videoEmbed.create({ url: text })
              view.dispatch(state.tr.replaceWith(pos, pos + $from.parent.nodeSize, embed).scrollIntoView())
              return true
            }
            const link = state.schema.marks.link.create({ href: text, title: '' })
            view.dispatch(state.tr.replaceSelectionWith(state.schema.text(text, [link]), false).scrollIntoView())
            return true
          },
        },
      }),
    ]
  },
})
