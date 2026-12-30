import { useCommands, type Handler } from '../../../ui/commands/registry'
import type { RowAttribute } from '../list/useRowPicker'

/** The keys of a project's list and board: C adds an issue, ↑ ↓ J K move between them, A, L and P open a row's pickers. */
export function useProjectCommands({ canEdit, addIssue, move, openPicker }: {
  canEdit: boolean
  addIssue: () => unknown
  move: (delta: number) => Handler
  openPicker: (which: RowAttribute) => unknown
}) {
  useCommands({
    'list.add': canEdit && (() => void addIssue()),
    'list.next': move(1),
    'list.prev': move(-1),
    'list.assignee': () => openPicker('assignee'),
    'list.labels': () => openPicker('labels'),
    'list.priority': () => openPicker('priority'),
  })
}
