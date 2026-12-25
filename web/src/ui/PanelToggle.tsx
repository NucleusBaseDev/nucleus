import { useSingleKeysOn } from '../data/preferences'
import { classes } from './classes'
import { PanelLeftIcon, PanelRightIcon } from './icons'
import button from './button.module.css'

const PANELS = {
  left: { name: 'navigation', keys: '[', Icon: PanelLeftIcon },
  right: { name: 'side panel', keys: ']', Icon: PanelRightIcon },
} as const

/**
 * The navigation and side-panel toggles (DESIGN components.panel-toggle):
 * matching icon buttons whose glyph shows the side they hide, named Hide or
 * Show.
 */
export function PanelToggle({ side, shown, onToggle, className }: { side: keyof typeof PANELS; shown: boolean; onToggle: () => void; className?: string }) {
  const singleKeys = useSingleKeysOn()
  const { name, keys, Icon } = PANELS[side]
  return (
    <button
      type="button"
      className={classes(button.iconButton, className)}
      aria-label={`${shown ? 'Hide' : 'Show'} ${name}`}
      aria-expanded={shown}
      aria-keyshortcuts={singleKeys ? keys : undefined}
      data-testid={side === 'left' ? 'navigation-panel-toggle' : 'side-panel-toggle'}
      onClick={onToggle}
    >
      <Icon />
    </button>
  )
}
