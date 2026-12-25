import { useSingleKeysOn } from '../../data/preferences'
import type { EditMode } from './useEditMode'
import { Kbd } from '../../ui/Kbd'
import bar from '../../ui/barButton.module.css'
import styles from './EditButton.module.css'

/** The Edit control of an issue or page: `E` Edit in read mode, `Esc` Done in edit mode, styled as Save version. */
export function EditButton({ edit }: { edit: EditMode }) {
  const singleKeys = useSingleKeysOn()
  return (
    <button
      ref={edit.button}
      type="button"
      className={`${bar.barButton} ${styles.editButton}`}
      onClick={edit.editing ? edit.leave : edit.enter}
      aria-keyshortcuts={edit.editing ? 'Escape' : singleKeys ? 'E' : undefined}
      data-testid="edit-toggle"
    >
      {(edit.editing || singleKeys) && <Kbd aria-hidden="true">{edit.editing ? 'Esc' : 'E'}</Kbd>} {edit.editing ? 'Done' : 'Edit'}
    </button>
  )
}
