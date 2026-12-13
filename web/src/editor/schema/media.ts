import { Node } from '@tiptap/core'
import { Plugin, PluginKey } from '@tiptap/pm/state'
import { UUID_RE, imageSource, isVideoURL, safeURL } from './model'

// Media blocks: image (an uploaded file or an https URL), attachment (an
// uploaded file's card) and video embed (a pasted YouTube, Vimeo or Loom
// link becomes one). Uploads come from `/`, paste and drop (editor/files.ts);
// a pasted https image URL alone on an empty line becomes an image. HTML
// pasted from elsewhere makes an image only of an https `<img>` (loaded with
// no referrer); attachments and embeds parse only from the editor's own
// clipboard HTML.

/** An https URL whose path names a raster image: pasted alone, it becomes an image block. */
export function isImageURL(text: string): boolean {
  if (!/^https:\/\/\S+$/i.test(text)) return false
  try {
    const u = new URL(text)
    return u.protocol === 'https:' && /\.(png|jpe?g|gif|webp|avif)$/i.test(u.pathname)
  } catch {
    return false
  }
}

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
      {
        // A web page's image (FR-28): https only, never a data:, http or file reference.
        tag: 'img[src]',
        getAttrs: (el) => {
          const img = el as HTMLElement
          const src = img.getAttribute('src') ?? ''
          if (imageSource(src).kind !== 'https' || !safeURL(src)) return false
          // Tracking pixels and spacers (email HTML) are not images anyone pasted on purpose.
          const tiny = (v: string | null) => v !== null && /^\s*\d+(?:\.\d+)?(?:px)?\s*$/i.test(v) && parseFloat(v) <= 2
          if (tiny(img.getAttribute('width')) || tiny(img.getAttribute('height'))) return false
          const line = (s: string | null | undefined) => (s ?? '').replace(/[\r\n]+/g, ' ')
          return { src, alt: line(img.getAttribute('alt')), title: line(img.getAttribute('title')) }
        },
      },
    ]
  },

  addProseMirrorPlugins() {
    return [
      new Plugin({
        key: new PluginKey('imageURLPaste'),
        props: {
          // A lone https image URL pasted on an empty line becomes an image
          // (loaded with no referrer); anywhere else it pastes as usual.
          handlePaste: (view, event) => {
            const text = event.clipboardData?.getData('text/plain').trim() ?? ''
            if (!isImageURL(text)) return false
            const { state } = view
            const { $from, empty } = state.selection
            const d = $from.depth
            if (!empty || $from.parent.type.name !== 'paragraph' || $from.parent.content.size !== 0 || d < 1) return false
            const image = state.schema.nodes.image.create({ src: text, alt: '', title: '' })
            if (!$from.node(d - 1).canReplaceWith($from.index(d - 1), $from.index(d - 1) + 1, image.type)) return false
            const pos = $from.before()
            view.dispatch(state.tr.replaceWith(pos, pos + $from.parent.nodeSize, image).scrollIntoView())
            return true
          },
        },
      }),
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
