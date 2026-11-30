import { NodeViewWrapper, type ReactNodeViewProps } from '@tiptap/react'
import { useId } from 'react'
import { BlockHandle } from '../BlockHandle'
import { FileIcon } from '../icons'

/** Attachment card: file tile, name, mono id, Download (files are served once uploads land). */
export function AttachmentView({ node, editor, getPos, selected }: ReactNodeViewProps) {
  const fileId = typeof node.attrs.fileId === 'string' ? node.attrs.fileId : ''
  const why = useId()
  return (
    <NodeViewWrapper className="nb-block nb-attachment" data-handled="" data-active={selected || undefined}>
      <BlockHandle editor={editor} getPos={getPos} name="Attachment" />
      <div className="nb-attachment-card" contentEditable={false}>
        <span className="nb-attachment-tile" aria-hidden="true">
          <FileIcon />
        </span>
        <span className="nb-attachment-text">
          <span className="nb-attachment-name">Attachment</span>
          <span className="nb-attachment-meta">{fileId ? `file ${fileId.slice(0, 8)}` : 'missing file'}</span>
        </span>
        <button type="button" className="nb-ghost" disabled aria-describedby={why}>
          Download
        </button>
        <span id={why} className="nb-attachment-unavailable">
          Downloads arrive with file uploads.
        </span>
      </div>
    </NodeViewWrapper>
  )
}
