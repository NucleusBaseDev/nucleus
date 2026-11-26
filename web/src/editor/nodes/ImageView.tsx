import { NodeViewWrapper, type ReactNodeViewProps } from '@tiptap/react'
import { BlockHandle } from '../BlockHandle'
import { ImageIcon } from '../icons'
import { imageSource } from '../schema/model'

/** Image: an https src loads; an uploaded file (nucleus://file) shows its frame until file serving lands. */
export function ImageView({ node, editor, getPos, selected }: ReactNodeViewProps) {
  const { src, alt, title } = node.attrs as { src: string; alt: string; title: string }
  const source = imageSource(src)
  return (
    <NodeViewWrapper className="nb-block nb-image" data-handled="" data-active={selected || undefined}>
      <BlockHandle editor={editor} getPos={getPos} name="Image" />
      <figure className="nb-image-figure" contentEditable={false}>
        {source.kind === 'https' ? (
          <img className="nb-image-img" src={source.url} alt={alt} loading="lazy" decoding="async" referrerPolicy="no-referrer" draggable={false} />
        ) : (
          <div className="nb-image-frame" role="img" aria-label={alt || 'Image'}>
            <ImageIcon />
            <span>{source.kind === 'file' ? 'Uploaded image' : 'Image not shown'}</span>
            {alt && <span className="nb-image-alt">{alt}</span>}
          </div>
        )}
        {title && <figcaption className="nb-image-caption">{title}</figcaption>}
      </figure>
    </NodeViewWrapper>
  )
}
