import { useEffect, useRef } from 'react'
import { MoreMenu, type MoreAction } from '../../ui/MoreMenu'
import type { Versioning } from '../history'
import type { EditMode } from './useEditMode'
import bar from '../../ui/barButton.module.css'

/**
 * A phone item's controls (FEN-263, FEN-269): Done while editing, and the "⋯"
 * menu with Edit, Save version, History and what the item adds (`more`). A
 * role that may not edit is offered History only.
 */
export function ItemMenu({ edit, canEdit, v, paused, more = [] }: {
  edit: EditMode
  canEdit: boolean
  /** Undefined while the item has no versions: the server has not confirmed it. */
  v: Versioning | undefined
  /** A newer version waits: no version can be saved. */
  paused: boolean
  more?: MoreAction[]
}) {
  const { editing, enter, leave, button } = edit
  // The panel opens under the content: bring it into view when it was asked for here.
  const asked = useRef(false)
  const open = !!v?.open
  useEffect(() => {
    if (!open || !asked.current) return
    asked.current = false
    document.querySelector('[data-testid="history-panel"]')?.scrollIntoView({ block: 'start' })
  }, [open])
  const toggleHistory = () => {
    asked.current = !open
    v?.toggle()
  }

  return (
    <>
      {editing && (
        <button type="button" className={bar.barButton} onClick={leave} data-testid="edit-toggle">
          Done
        </button>
      )}
      <MoreMenu
        buttonRef={button}
        actions={[
          ...(canEdit && !editing ? [{ label: 'Edit', run: enter, testId: 'edit-toggle' }] : []),
          ...(v && !v.readOnly ? [{ label: 'Save version', run: () => void v.save(), disabled: paused, testId: 'save-version' }] : []),
          ...(v ? [{ label: 'History', run: toggleHistory, checked: open, testId: 'history-toggle' }] : []),
          ...more,
        ]}
      />
    </>
  )
}
