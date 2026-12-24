import { useKb, type TreeModel } from '../../../data/kbHooks'
import { announce } from '../../../ui/announce'
import type { useKbActions } from '../actions'
import { MoveDialog } from '../MoveDialog'
import { PurposeDialog } from '../PurposeDialog'
import { TemplatePicker } from '../TemplatePicker'
import type { TreeDialogState } from './useTreeDialogs'

/** The dialogs a row's menu opens: a folder's purpose, a new page's template, and "Move to…". Closing one gives its row focus back. */
export function TreeDialogs({ orgId, model, actions, dialogs, focusRow, clearError }: {
  orgId: string
  model: TreeModel
  actions: ReturnType<typeof useKbActions>
  dialogs: TreeDialogState
  focusRow: (id: string) => void
  clearError: (id: string) => void
}) {
  const kb = useKb()
  const { moving, setMoving, describing, setDescribing, picking, setPicking } = dialogs
  return (
    <>
      {describing && (
        <PurposeDialog
          name={describing.name}
          purpose={model.folders.get(describing.id)?.purpose ?? ''}
          onClose={() => {
            setDescribing(null)
            focusRow(describing.id)
          }}
          onSave={(purpose) => {
            clearError(describing.id)
            kb.setFolderPurpose(orgId, describing.id, purpose)
            announce(purpose ? `Saved the purpose of ${describing.name}` : `Cleared the purpose of ${describing.name}`)
          }}
        />
      )}
      {picking && (
        <TemplatePicker
          folder={picking.name}
          templates={actions.templates()}
          onPick={(t) => {
            // The new page takes focus; Escape and Cancel give it back to the folder.
            setPicking(null)
            if (t) actions.newPageFrom(picking.id, t)
            else actions.newPage(picking.id)
          }}
          onClose={() => {
            setPicking(null)
            focusRow(picking.id)
          }}
        />
      )}
      {moving && (
        <MoveDialog
          model={model}
          node={moving}
          onClose={() => {
            setMoving(null)
            focusRow(moving.id)
          }}
          onMove={(folderId) => {
            clearError(moving.id)
            actions.move(moving.kind, moving.id, moving.name, folderId)
          }}
        />
      )}
    </>
  )
}
