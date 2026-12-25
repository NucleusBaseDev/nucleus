import { useState } from 'react'
import { useIssues } from '../../../data/issuesHooks'
import { useKbContext } from '../../../data/kbContext'

/** The attributes with a picker on a list row. */
export type RowAttribute = 'assignee' | 'labels' | 'priority'

export type OpenRowPicker = { rowId: string; which: RowAttribute }

/** The link of the row with this `data-picker-row`; of another copy of its issue when that row is gone, as when its label was removed. */
export function rowOpener(rowId: string, issueId: string) {
  return (
    document.querySelector<HTMLElement>(`[data-picker-row="${rowId}"] a[data-issue-opener]`) ??
    document.querySelector<HTMLElement>(`[data-issue-id="${issueId}"] a[data-issue-opener]`)
  )
}

/** The picker a key opened on a list row, if any. */
export function useRowPicker(canEdit: boolean) {
  const { orgId } = useKbContext()
  const issues = useIssues()
  const [picker, setPicker] = useState<OpenRowPicker | null>(null)
  /** Opens the attribute's picker on the row that holds focus; false without such a row, so the key stays the page's. */
  const openPicker = (which: RowAttribute) => {
    const here = canEdit ? document.activeElement?.closest<HTMLElement>('[data-testid="issue-list"] [data-testid="issue-row"]') : null
    const r = here?.dataset.issueId ? issues.issue(orgId, here.dataset.issueId) : undefined
    if (!here?.dataset.pickerRow || !r?.key || r.pending || r.failed) return false
    setPicker({ rowId: here.dataset.pickerRow, which })
  }
  return { picker, openPicker, closePicker: () => setPicker(null) }
}
