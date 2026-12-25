import { useState } from 'react'
import { useIssues } from '../../../data/issuesHooks'
import { useKbContext } from '../../../data/kbContext'

/** The attributes with a picker on a list row. */
export type RowAttribute = 'assignee' | 'labels' | 'priority'

/** The picker a key opened on a list row, if any. */
export function useRowPicker(canEdit: boolean) {
  const { orgId } = useKbContext()
  const issues = useIssues()
  const [picker, setPicker] = useState<{ id: string; which: RowAttribute } | null>(null)
  /** Opens the attribute's picker on the row that holds focus; false without such a row, so the key stays the page's. */
  const openPicker = (which: RowAttribute) => {
    const here = canEdit ? document.activeElement?.closest<HTMLElement>('[data-testid="issue-list"] [data-testid="issue-row"]') : null
    const r = here?.dataset.issueId ? issues.issue(orgId, here.dataset.issueId) : undefined
    if (!r?.key || r.pending || r.failed) return false
    setPicker({ id: r.id, which })
  }
  return { picker, openPicker, closePicker: () => setPicker(null) }
}
