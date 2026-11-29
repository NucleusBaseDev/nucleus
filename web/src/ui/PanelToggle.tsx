import { PanelLeftIcon, PanelRightIcon } from './icons'

const PANELS = {
  left: { name: 'navigation', keys: 'Meta+Alt+Shift+L Control+Alt+Shift+L', Icon: PanelLeftIcon },
  right: { name: 'side panel', keys: 'Meta+Alt+Shift+R Control+Alt+Shift+R', Icon: PanelRightIcon },
} as const

/**
 * The navigation and side-panel toggles (DESIGN components.panel-toggle):
 * matching icon buttons whose glyph shows the side they hide, named Hide or
 * Show.
 */
export function PanelToggle({ side, shown, onToggle, className }: { side: keyof typeof PANELS; shown: boolean; onToggle: () => void; className?: string }) {
  const { name, keys, Icon } = PANELS[side]
  return (
    <button
      type="button"
      className={className ? `icon-btn panel-toggle ${className}` : 'icon-btn panel-toggle'}
      aria-label={`${shown ? 'Hide' : 'Show'} ${name}`}
      aria-expanded={shown}
      aria-keyshortcuts={keys}
      onClick={onToggle}
    >
      <Icon />
    </button>
  )
}
