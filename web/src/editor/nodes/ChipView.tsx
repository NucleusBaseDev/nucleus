import { NodeViewWrapper, type ReactNodeViewProps } from '@tiptap/react'
import { IssueIcon, PageIcon } from '../icons'

/** Page link, section link and issue reference chips: they show the stored label (`text`). */
export function ChipView({ node, selected }: ReactNodeViewProps) {
  const text = (node.attrs.text as string) || 'Untitled'
  const type = node.type.name
  const issue = type === 'issueRef'
  const name = issue ? `Issue ${text}` : type === 'sectionLink' ? `Section link: ${text}` : `Page link: ${text}`
  return (
    <NodeViewWrapper as="span" className={`nb-chip${issue ? ' nb-chip-issue' : ''}`} data-type={type} data-active={selected || undefined}>
      <span className="nb-chip-inner" contentEditable={false} role="link" aria-label={name} aria-disabled="true">
        {issue ? <IssueIcon /> : <PageIcon />}
        {issue ? <code className="nb-chip-key">{text}</code> : <span>{text}</span>}
      </span>
    </NodeViewWrapper>
  )
}
