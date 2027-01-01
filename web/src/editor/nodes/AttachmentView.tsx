import { NodeViewWrapper, type ReactNodeViewProps } from '@tiptap/react'
import { useId } from 'react'
import { BlockHandle } from '../BlockHandle'
import { useEditorFiles, type EditorFiles } from '../files'
import { FileIcon } from '../icons'
import { Button } from '../../ui/Button'
import { buttonLook } from '../../ui/buttonLook'
import { classes } from '../../ui/classes'
import block from '../block.module.css'
import styles from './AttachmentView.module.css'

/** Attachment card: file tile, name, size · type, and Download (FR-27). */
export function AttachmentView({ node, editor, getPos, selected }: ReactNodeViewProps) {
  const fileId = typeof node.attrs.fileId === 'string' ? node.attrs.fileId : ''
  const files = useEditorFiles()
  return (
    <NodeViewWrapper className={block.block} data-testid="attachment-block" data-handled="" data-active={selected || undefined}>
      <BlockHandle editor={editor} getPos={getPos} name="Attachment" />
      {files && fileId ? <Card files={files} fileId={fileId} /> : <Unavailable fileId={fileId} />}
    </NodeViewWrapper>
  )
}

function Card({ files, fileId }: { files: EditorFiles; fileId: string }) {
  const meta = files.useFile(fileId)
  if (meta === null) return <Unavailable fileId={fileId} missing />
  return (
    <div className={classes(styles.attachmentCard, block.ring)} contentEditable={false} data-testid="attachment-card" aria-busy={meta === undefined || undefined}>
      <span className={styles.attachmentTile} aria-hidden="true">
        <FileIcon />
      </span>
      <span className={styles.attachmentText}>
        <span className={styles.attachmentName} data-testid="attachment-name">{meta?.name ?? 'Attachment'}</span>
        <span className={styles.attachmentMeta} data-testid="attachment-meta">{meta ? [meta.size, meta.type].filter(Boolean).join(' · ') : 'Loading…'}</span>
      </span>
      <a
        className={buttonLook('normal', 'small')}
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
    <div className={classes(styles.attachmentCard, block.ring)} contentEditable={false} data-testid="attachment-card" data-unavailable="">
      <span className={styles.attachmentTile} aria-hidden="true">
        <FileIcon />
      </span>
      <span className={styles.attachmentText}>
        <span className={styles.attachmentName} data-testid="attachment-name">Attachment</span>
        <span className={styles.attachmentMeta} data-testid="attachment-meta">{fileId ? `file ${fileId.slice(0, 8)}` : 'missing file'}</span>
      </span>
      <Button size="small" aria-disabled="true" aria-describedby={why}>
        Download
      </Button>
      <span id={why} className={styles.attachmentProblem}>
        {missing ? 'This file is gone or you don’t have access to it.' : 'This file can’t be downloaded here.'}
      </span>
    </div>
  )
}
