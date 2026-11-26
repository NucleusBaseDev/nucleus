import { NodeViewContent, NodeViewWrapper, type ReactNodeViewProps } from '@tiptap/react'
import { SparkIcon } from '../icons'
import { calloutName } from '../slash'

/** Callout: accent wash, inset ring, icon tile; its type is a GitHub alert kind. */
export function CalloutView({ node }: ReactNodeViewProps) {
  const name = calloutName(node.attrs.type as string)
  return (
    <NodeViewWrapper className="nb-block nb-callout" data-callout={node.attrs.type as string} role="note" aria-label={name}>
      <span className="nb-callout-icon" contentEditable={false} aria-hidden="true">
        <SparkIcon />
      </span>
      <div className="nb-callout-main">
        <span className="nb-callout-label" contentEditable={false} aria-hidden="true">
          {name}
        </span>
        <NodeViewContent className="nb-callout-body" />
      </div>
    </NodeViewWrapper>
  )
}
