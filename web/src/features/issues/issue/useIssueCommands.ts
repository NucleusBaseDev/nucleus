import { useCommands } from '../../../ui/commands/registry'
import type { Picker } from './useAttributePicker'

/** The issue's keys: J and K step to its neighbours; for an editor, a letter opens each attribute's picker. */
export function useIssueCommands({ go, canEdit, openPicker }: { go: (delta: 1 | -1, key?: KeyboardEvent) => void; canEdit: boolean; openPicker: (which: Picker) => void }) {
  useCommands({
    'issue.next': (event) => go(1, event),
    'issue.prev': (event) => go(-1, event),
    'issue.status': canEdit && (() => openPicker('status')),
    'issue.type': canEdit && (() => openPicker('type')),
    'issue.priority': canEdit && (() => openPicker('priority')),
    'issue.assignee': canEdit && (() => openPicker('assignee')),
    'issue.labels': canEdit && (() => openPicker('labels')),
    'issue.due': canEdit && (() => openPicker('due')),
  })
}
