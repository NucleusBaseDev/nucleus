import { NodeViewWrapper, type ReactNodeViewProps } from '@tiptap/react'
import { useRef, useState, type KeyboardEvent, type RefObject } from 'react'
import { BlockHandle } from '../BlockHandle'
import { useEditable } from '../editable'
import { useEditorFiles } from '../files'
import { ImageIcon } from '../icons'
import { imageSource } from '../schema/model'
import { IconButton } from '../../ui/Button'
import { classes } from '../../ui/classes'
import { ExpandIcon } from '../../ui/icons'
import { ImageViewer } from '../../ui/ImageViewer'
import block from '../block.module.css'
import styles from './ImageView.module.css'

/**
 * Image: an https src loads with no referrer; an uploaded file
 * (nucleus://file) loads from /files through the item the editor shows.
 * Without the host's files, or when the file can't be read, it shows a frame.
 */
export function ImageView({ node, editor, getPos, selected }: ReactNodeViewProps) {
  const { src, alt, title } = node.attrs as { src: string; alt: string; title: string }
  const files = useEditorFiles()
  const source = imageSource(src)
  const url = source.kind === 'https' ? source.url : source.kind === 'file' && files ? files.url(source.fileId) : ''
  const [failed, setFailed] = useState('')
  const show = url && failed !== url
  return (
    <NodeViewWrapper className={block.block} data-testid="image-block" data-wide="content" data-handled="" data-active={selected || undefined}>
      <BlockHandle editor={editor} getPos={getPos} name="Image" />
      <figure className={classes(styles.imageFigure, block.ring)} contentEditable={false}>
        {show ? (
          <Picture url={url} alt={alt} title={title} uploaded={source.kind === 'file'} onError={() => setFailed(url)} />
        ) : (
          <div className={styles.imageFrame} role="img" aria-label={alt || 'Image'}>
            <ImageIcon />
            <span>{source.kind === 'file' ? (url ? 'Image unavailable' : 'Uploaded image') : 'Image not shown'}</span>
            {alt && <span className={styles.imageAlt}>{alt}</span>}
          </div>
        )}
        {title && <figcaption className={styles.imageCaption}>{title}</figcaption>}
      </figure>
    </NodeViewWrapper>
  )
}

type PictureProps = { url: string; alt: string; title: string; uploaded: boolean; onError: () => void }

/**
 * The image and its full-size view. While reading, the image itself is the
 * button that opens it; while editing a click selects the block, so a button
 * in its corner does. One image element serves both, so changing the mode
 * doesn't load it again.
 */
function Picture({ url, alt, title, uploaded, onError }: PictureProps) {
  const editable = useEditable()
  const [open, setOpen] = useState(false)
  const [scalable, setScalable] = useState(false)
  const opener = useRef<HTMLElement>(null)
  const show = () => setOpen(true)
  const label = alt ? `Open image: ${alt}` : 'Open image'
  const onKeyDown = (e: KeyboardEvent) => {
    if (e.key !== 'Enter' && e.key !== ' ') return
    e.preventDefault()
    show()
  }
  const asButton = { ref: opener as RefObject<HTMLSpanElement>, role: 'button', tabIndex: 0, 'aria-label': label, 'aria-haspopup': 'dialog', onClick: show, onKeyDown } as const
  return (
    <>
      <span className={styles.picture} data-scalable={scalable || undefined} {...(editable ? {} : asButton)}>
        <img
          className={styles.imagePicture}
          src={url}
          alt={alt}
          loading="lazy"
          decoding="async"
          referrerPolicy="no-referrer"
          draggable={false}
          onLoad={(e) => setScalable((was) => was || collapsed(e.currentTarget))}
          onError={onError}
          data-testid={uploaded ? 'uploaded-image' : undefined}
        />
        {editable && (
          <span className={styles.open}>
            <IconButton ref={opener as RefObject<HTMLButtonElement>} aria-label={label} aria-haspopup="dialog" onClick={show}>
              <ExpandIcon />
            </IconButton>
          </span>
        )}
      </span>
      {open && <ImageViewer url={url} description={alt} caption={title} scalable={scalable} opener={opener} onClose={() => setOpen(false)} />}
    </>
  )
}

/**
 * Whether the box as large as its image left no room for it: a drawing without
 * a size of its own is as wide as the box it is in, so neither gives a width.
 */
const collapsed = (img: HTMLImageElement) => img.getClientRects().length > 0 && img.offsetWidth === 0
