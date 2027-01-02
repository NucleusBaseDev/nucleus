import { CheckIcon } from '../../../ui/icons'
import { WorkspaceTile } from './WorkspaceTile'
import menu from '../../../ui/menu.module.css'
import styles from './PlaceName.module.css'

/** What a workspace's or organization's menu entry shows: its tile, its name, and a check on the current one. The entry takes `placeEntry` and `aria-current`. */
export function PlaceName({ id, name, current }: { id: string; name: string; current: boolean }) {
  return (
    <>
      <WorkspaceTile id={id} name={name} />
      <span className={styles.name}>{name}</span>
      {current && (
        <span className={menu.choiceCheck}>
          <CheckIcon size={15} />
        </span>
      )}
    </>
  )
}
