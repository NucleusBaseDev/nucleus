import { NodeViewWrapper, type ReactNodeViewProps } from '@tiptap/react'
import type { KeyboardEvent, MouseEvent } from 'react'
import { StatusIcon } from '../../ui/StatusIcon'
import { useEditable } from '../editable'
import { IssueIcon, PageIcon } from '../icons'
import { useEditorLinks, type EditorLinks, type LinkTarget } from '../links'
import styles from './ChipView.module.css'

/**
 * Page link, section link and issue reference chips (EXPERIENCE Inline link
 * chip / Inline issue chip). With the editor's links they render the
 * target's current row from the title index: the page name with its
 * document glyph, or the issue's live status icon, mono key and title (a
 * done-category issue turns neutral with its title struck). A target that
 * is gone shows "Missing page" or "Missing issue". Click opens the target.
 * Without links (no host screen) they show the stored label.
 */
export function ChipView(props: ReactNodeViewProps) {
  const links = useEditorLinks()
  if (!links) return <StoredChip {...props} />
  return props.node.type.name === 'issueRef' ? <IssueChip {...props} links={links} /> : <PageChip {...props} links={links} />
}

function StoredChip({ node, selected }: ReactNodeViewProps) {
  const text = (node.attrs.text as string) || 'Untitled'
  const type = node.type.name
  const issue = type === 'issueRef'
  const name = issue ? `Issue ${text}` : type === 'sectionLink' ? `Section link: ${text}` : `Page link: ${text}`
  return (
    <NodeViewWrapper as="span" className={styles.chip} data-type={type} data-active={selected || undefined}>
      <span className={styles.chipInner} data-chip="" contentEditable={false} role="link" aria-label={name} aria-disabled="true">
        {issue ? <IssueIcon /> : <PageIcon />}
        {issue ? <code className={styles.chipKey} data-testid="chip-key">{text}</code> : <span>{text}</span>}
      </span>
    </NodeViewWrapper>
  )
}

// In editable text the caret reaches a chip (Enter on the selected one opens
// it); in read-only text the chip is a tab stop of its own.
function opener(links: EditorLinks, target: LinkTarget | null, editable: boolean) {
  const open = (e: MouseEvent | KeyboardEvent) => {
    if (!target) return
    e.preventDefault()
    links.open(target)
  }
  return {
    onClick: open,
    ...(!editable && target
      ? {
          tabIndex: 0,
          onKeyDown: (e: KeyboardEvent) => {
            if (e.key === 'Enter' && !e.defaultPrevented) open(e)
          },
        }
      : {}),
  }
}

function PageChip({ node, selected, links }: ReactNodeViewProps & { links: EditorLinks }) {
  const editable = useEditable()
  const pageId = node.attrs.pageId as string
  const blockId = node.type.name === 'sectionLink' ? (node.attrs.blockId as string) : undefined
  const page = links.usePage(pageId)
  // A section link shows its heading's current text, or "Missing section" once the heading is gone.
  const heading = links.useHeading(pageId, blockId)
  const label = (node.attrs.text as string) || ''
  const missing = page === null
  const name = page?.name ?? (missing ? 'Missing page' : label || 'Page')
  const section = !blockId || missing ? '' : heading === null ? 'Missing section' : (heading?.text ?? label)
  const aria = missing ? 'Missing page' : section ? `Section link: ${name}, ${section}` : `Page link: ${name}`
  return (
    <NodeViewWrapper
      as="span"
      className={styles.chip}
      data-type={node.type.name}
      data-active={selected || undefined}
      data-missing={missing ? '' : undefined}
      data-missing-section={blockId && heading === null && !missing ? '' : undefined}
      data-testid="page-chip"
    >
      <span
        className={styles.chipInner}
        data-chip=""
        contentEditable={false}
        role="link"
        aria-label={aria}
        aria-disabled={missing || undefined}
        {...opener(links, missing ? null : { kind: 'page', id: pageId, blockId }, editable)}
      >
        <PageIcon />
        <span>{name}</span>
        {section && <span className={styles.chipSection} data-testid="chip-section">§ {section}</span>}
      </span>
    </NodeViewWrapper>
  )
}

function IssueChip({ node, selected, links }: ReactNodeViewProps & { links: EditorLinks }) {
  const editable = useEditable()
  const issueId = node.attrs.issueId as string
  const issue = links.useIssue(issueId)
  const missing = issue === null
  const done = issue?.category === 'done'
  const stored = (node.attrs.text as string) || ''
  const aria = issue ? `${issue.key} ${issue.title}, ${issue.statusName}` : missing ? 'Missing issue' : `Issue ${stored}`
  return (
    <NodeViewWrapper
      as="span"
      className={styles.chip}
      data-type="issueRef"
      data-active={selected || undefined}
      data-done={done ? '' : undefined}
      data-missing={missing ? '' : undefined}
      data-testid="issue-chip"
    >
      <span
        className={styles.chipInner}
        data-chip=""
        contentEditable={false}
        role="link"
        aria-label={aria}
        aria-disabled={missing || undefined}
        {...opener(links, missing ? null : { kind: 'issue', id: issueId }, editable)}
      >
        {issue ? <StatusIcon category={issue.category} label={null} size={13} /> : <IssueIcon />}
        {issue ? (
          <>
            <code className={styles.chipKey} data-testid="chip-key">{issue.key}</code>
            <span className={styles.chipTitle} data-testid="chip-title">{issue.title}</span>
          </>
        ) : (
          <span>{missing ? 'Missing issue' : stored}</span>
        )}
      </span>
    </NodeViewWrapper>
  )
}
