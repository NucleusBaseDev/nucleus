import { Button } from '../../ui/Button'
import { MoreMenu } from '../../ui/MoreMenu'
import { useIsPhone } from '../../ui/useIsPhone'
import { EditButton } from './EditButton'
import { ItemMenu, type ItemMenuProps } from './ItemMenu'
import { saveVersion } from './saveVersion'

/**
 * The controls of an issue or page in its header: Edit, History and the "⋯"
 * menu with Save version and the item's own actions (phone: all in the menu).
 * Who may not edit has History only.
 */
export function ItemControls(props: ItemMenuProps) {
  const { edit, canEdit, v, paused, more = [] } = props
  if (useIsPhone()) return <ItemMenu {...props} />
  return (
    <>
      {canEdit && <EditButton edit={edit} />}
      {v && (
        <Button kind="quiet" size="small" aria-pressed={v.open} onClick={v.toggle} data-testid="history-toggle">
          History
        </Button>
      )}
      <MoreMenu actions={[...(v && !v.readOnly ? [{ ...saveVersion(v, paused), keys: '⌘S' }] : []), ...more]} />
    </>
  )
}
