import { useSingleKeysOn } from '../data/preferences'
import { IconButton } from './Button'
import { classes } from './classes'
import { PanelLeftIcon, PanelRightIcon } from './icons'
import styles from './PanelToggle.module.css'

const PANELS = {
  left: { name: 'navigation', keys: '[', Icon: PanelLeftIcon },
  right: { name: 'side panel', keys: ']', Icon: PanelRightIcon },
} as const

/**
 * The navigation and side-panel toggles (DESIGN components.panel-toggle):
 * matching icon buttons whose glyph shows the side they hide, named Hide or
 * Show. A panel that opens over the content has the button that hides it in it.
 */
export function PanelToggle({ side, shown, onToggle, className, within = false, moved = false }: {
  side: keyof typeof PANELS
  shown: boolean
  onToggle: () => void
  className?: string
  /** It is in the panel that it hides. */
  within?: boolean
  /** The one in the panel stands for it: it keeps its place, unseen. */
  moved?: boolean
}) {
  const singleKeys = useSingleKeysOn()
  const { name, keys, Icon } = PANELS[side]
  const testId = side === 'left' ? 'navigation-panel' : 'side-panel'
  return (
    <IconButton
      className={classes(className, moved && styles.moved)}
      aria-label={`${shown ? 'Hide' : 'Show'} ${name}`}
      aria-expanded={shown}
      aria-keyshortcuts={singleKeys && !within ? keys : undefined}
      data-testid={within ? `${testId}-close` : `${testId}-toggle`}
      data-panel-close={within ? '' : undefined}
      onClick={onToggle}
    >
      <Icon />
    </IconButton>
  )
}
