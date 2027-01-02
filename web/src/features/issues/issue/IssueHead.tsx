import { useCallback, type ReactNode, type RefObject } from 'react'
import type { IssueRow } from '../../../data/issues'
import { useIssues } from '../../../data/issuesHooks'
import { linkedPages } from '../../../data/links'
import { useIssueLinks } from '../../../data/linksHooks'
import { ItemTitle } from '../../edit'
import { ItemMeta } from '../../meta'
import styles from './IssueHead.module.css'

/** The issue's title, a field in edit mode, and its meta line or what stands there instead. */
export function IssueHead({ orgId, issue, editing, commitRef, headingRef, onTyping, line, subIssues }: {
  orgId: string
  issue: IssueRow
  editing: boolean
  commitRef: RefObject<() => void>
  headingRef: RefObject<HTMLHeadingElement | null>
  onTyping: (typed: string | null) => void
  /** What stands under the title in place of the meta line. */
  line?: ReactNode
  subIssues: number
}) {
  const issues = useIssues()
  // A refused title shows under it; the title has already reverted.
  const onRefused = useCallback(
    (show: (message: string) => void) =>
      issues.onEvent((e) => {
        if (e.kind === 'rejected' && !e.create && e.id === issue.id && e.field === 'title') show(e.message)
      }),
    [issues, issue.id],
  )
  return (
    <div className={styles.itemHead}>
      <ItemTitle
        kind="issue"
        value={issue.title}
        editing={editing}
        onSave={(title, opts) => issues.setTitle(orgId, issue.id, title, opts)}
        onRefused={onRefused}
        commitRef={commitRef}
        headingRef={headingRef}
        onTyping={onTyping}
        onEnter={(field) => field.blur()}
      />
      {line ?? <IssueMeta orgId={orgId} issue={issue} subIssues={subIssues} />}
    </div>
  )
}

/** The meta line with the issue's counts. An issue the server hasn't has none, nor any line. */
function IssueMeta({ orgId, issue, subIssues }: { orgId: string; issue: IssueRow; subIssues: number }) {
  if (!issue.key || issue.pending || issue.failed) return null
  return <CountedMeta orgId={orgId} issue={issue} subIssues={subIssues} />
}

function CountedMeta({ orgId, issue, subIssues }: { orgId: string; issue: IssueRow; subIssues: number }) {
  const links = useIssueLinks(orgId, issue.id).data
  return <ItemMeta row={issue} counts={{ subIssues, pages: links && linkedPages(links).length }} testId="issue-meta" />
}
