import { useSingleKeysOn } from '../../data/preferences'
import { Button } from '../../ui/Button'
import type { EditMode } from './useEditMode'
import { Kbd } from '../../ui/Kbd'

/** The Edit control of an issue or page: Edit with its key (`E`) in read mode, Done with `Esc` in edit mode. */
export function EditButton({ edit }: { edit: EditMode }) {
  const singleKeys = useSingleKeysOn()
  return (
    <Button
      ref={edit.button}
      kind="quiet"
      size="small"
      onClick={edit.editing ? edit.leave : edit.enter}
      aria-keyshortcuts={edit.editing ? 'Escape' : singleKeys ? 'E' : undefined}
      data-testid="edit-toggle"
    >
      {edit.editing ? 'Done' : 'Edit'} {(edit.editing || singleKeys) && <Kbd aria-hidden="true">{edit.editing ? 'Esc' : 'E'}</Kbd>}
    </Button>
  )
}
