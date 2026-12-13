import { NodeViewWrapper, type ReactNodeViewProps } from '@tiptap/react'
import { useId } from 'react'
import { BlockHandle } from '../BlockHandle'
import { useEditorFiles, type EditorFiles } from '../files'
import { FileIcon } from '../icons'

/** Attachment card: file tile, name, mono size · type, and Download (FR-27). */
export function AttachmentView({ node, editor, getPos, selected }: ReactNodeViewProps) {
  const fileId = typeof node.attrs.fileId === 'string' ? node.attrs.fileId : ''
  const files = useEditorFiles()
  return (
    <NodeViewWrapper className="nb-block nb-attachment" data-handled="" data-active={selected || undefined}>
      <BlockHandle editor={editor} getPos={getPos} name="Attachment" />
      {files && fileId ? <Card files={files} fileId={fileId} /> : <Unavailable fileId={fileId} />}
    </NodeViewWrapper>
  )
}

function Card({ files, fileId }: { files: EditorFiles; fileId: string }) {
  const meta = files.useFile(fileId)
  if (meta === null) return <Unavailable fileId={fileId} missing />
  return (
    <div className="nb-attachment-card" contentEditable={false} data-testid="attachment-card" aria-busy={meta === undefined || undefined}>
      <span className="nb-attachment-tile" aria-hidden="true">
        <FileIcon />
      </span>
      <span className="nb-attachment-text">
        <span className="nb-attachment-name">{meta?.name ?? 'Attachment'}</span>
        <span className="nb-attachment-meta">{meta ? [meta.size, meta.type].filter(Boolean).join(' · ') : 'Loading…'}</span>
      </span>
      <a
        className="nb-ghost nb-attachment-download"
        href={files.url(fileId)}
        download={meta?.name ?? ''}
        aria-label={meta ? `Download ${meta.name}` : 'Download'}
        data-testid="attachment-download"
      >
        Download
      </a>
    </div>
  )
}

/** The card without a file to offer: no host files (a preview elsewhere), or the file is gone or not readable here. */
function Unavailable({ fileId, missing = false }: { fileId: string; missing?: boolean }) {
  const why = useId()
  return (
    <div className="nb-attachment-card" contentEditable={false} data-testid="attachment-card" data-unavailable="">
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
        {missing ? 'This file is gone or you don’t have access to it.' : 'This file can’t be downloaded here.'}
      </span>
    </div>
  )
}
