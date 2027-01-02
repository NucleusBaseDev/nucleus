import { Popover } from 'radix-ui'
import { IconButton } from '../../ui/Button'
import { InfoIcon } from '../../ui/icons'
import menu from '../../ui/menu.module.css'
import styles from './LevelScreen.module.css'

/** What the levels of the path do to each other, behind a button at its end (FEN-275). */
export function LevelHelp() {
  return (
    <Popover.Root>
      <Popover.Trigger asChild>
        <IconButton size="small" aria-label="How levels work" data-testid="level-help">
          <InfoIcon size={16} />
        </IconButton>
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Content className={`${menu.popup} ${styles.levelHelp}`} aria-label="How levels work" align="end" sideOffset={4} collisionPadding={12}>
          <p>A level inherits each setting from the level above unless it sets its own. A lock applies to every level below.</p>
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  )
}
