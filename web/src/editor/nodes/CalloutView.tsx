import { NodeViewContent, NodeViewWrapper, type ReactNodeViewProps } from '@tiptap/react'
import { SparkIcon } from '../icons'
import { calloutName } from '../slash'
import { classes } from '../../ui/classes'
import block from '../block.module.css'
import styles from './CalloutView.module.css'

/** Callout: accent wash, inset ring, icon tile; its type is a GitHub alert kind. */
export function CalloutView({ node }: ReactNodeViewProps) {
  const name = calloutName(node.attrs.type as string)
  return (
    <NodeViewWrapper className={classes(block.block, styles.calloutBox)} data-callout={node.attrs.type as string} role="note" aria-label={name}>
      <span className={styles.calloutIcon} contentEditable={false} aria-hidden="true">
        <SparkIcon />
      </span>
      <div className={styles.calloutMain}>
        <span className={styles.calloutLabel} contentEditable={false} aria-hidden="true">
          {name}
        </span>
        <NodeViewContent className={styles.calloutBody} />
      </div>
    </NodeViewWrapper>
  )
}
