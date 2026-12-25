import { NodeViewWrapper, type ReactNodeViewProps } from '@tiptap/react'
import { useState } from 'react'
import { BlockHandle } from '../BlockHandle'
import { useEditorFiles } from '../files'
import { ImageIcon } from '../icons'
import { imageSource } from '../schema/model'
import { classes } from '../../ui/classes'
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
    <NodeViewWrapper className={block.block} data-testid="image-block" data-handled="" data-active={selected || undefined}>
      <BlockHandle editor={editor} getPos={getPos} name="Image" />
      <figure className={classes(styles.imageFigure, block.ring)} contentEditable={false}>
        {show ? (
          <img
            className={styles.imagePicture}
            src={url}
            alt={alt}
            loading="lazy"
            decoding="async"
            referrerPolicy="no-referrer"
            draggable={false}
            onError={() => setFailed(url)}
            data-testid={source.kind === 'file' ? 'uploaded-image' : undefined}
          />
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
