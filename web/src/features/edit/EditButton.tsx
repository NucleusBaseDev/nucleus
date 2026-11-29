import type { EditMode } from './useEditMode'
import './edit.css'

/** The Edit control of an issue or page: Edit (`E`) in read mode, Done (`Esc`) in edit mode. */
export function EditButton({ edit }: { edit: EditMode }) {
  return (
    <button
      ref={edit.button}
      type="button"
      className="btn-ghost btn-small edit-toggle"
      onClick={edit.editing ? edit.leave : edit.enter}
      aria-keyshortcuts={edit.editing ? 'Escape' : 'E'}
      data-testid="edit-toggle"
    >
      {edit.editing ? 'Done' : 'Edit'} <kbd aria-hidden="true">{edit.editing ? 'Esc' : 'E'}</kbd>
    </button>
  )
}
