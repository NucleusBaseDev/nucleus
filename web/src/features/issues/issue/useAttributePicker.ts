import { useState } from 'react'
import type { IssueRow, ProjectRow } from '../../../data/issues'

/** The attributes with a picker. */
export type Picker = 'status' | 'type' | 'priority' | 'assignee' | 'labels' | 'due' | 'parent'

/** The open attribute picker, if any. `open` is for a key; a click on the attribute sets it itself. */
export function useAttributePicker({ issue, project, canEdit, statusAbove, showPanel }: { issue: IssueRow; project: ProjectRow; canEdit: boolean; statusAbove: boolean; showPanel: (then: () => void) => void }) {
  const [picker, setPicker] = useState<Picker | null>(null)
  const open = (which: Picker) => {
    if (!canEdit || (which === 'status' && !project.statuses?.some((s) => s.id === issue.statusId)) || (which === 'type' && !project.types?.length)) return
    // The attribute controls live in the side panel, which may be remembered as hidden, or on the phone in a sheet. The phone's status stands over the title.
    if (which === 'status' && statusAbove) setPicker(which)
    else showPanel(() => setPicker(which))
  }
  return { picker, setPicker, open }
}
