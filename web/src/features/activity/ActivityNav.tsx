import { Link, useRouterState } from '@tanstack/react-router'
import { requestHeadingFocus } from '../../ui/focus'
import { ActivityIcon, PanelRightIcon } from '../../ui/icons'
import { useKbContext } from '../../data/kbContext'
import { useActivityPanel } from './panelState'
import './activity.css'

/**
 * The rail's Activity nav item (EXPERIENCE rail order: after Search): the
 * workspace's feed as a screen, with a button that opens it as a panel beside
 * the current screen instead. The button shows while the row is hovered or
 * focus is inside it, or while the panel is open (FEN-177); Tab still reaches it.
 */
export function ActivityNav() {
  const { orgId, ws } = useKbContext()
  const path = useRouterState({ select: (s) => s.location.pathname })
  const here = path.endsWith(`/w/${ws.id}/activity`)
  const [open, setOpen] = useActivityPanel()
  return (
    <div className="nav-row nav-row-activity" data-current={here || undefined}>
      <Link
        className="nav-item"
        to="/o/$orgId/w/$wsId/activity"
        params={{ orgId, wsId: ws.id }}
        aria-current={here ? 'page' : undefined}
        onClick={() => {
          setOpen(false)
          requestHeadingFocus()
        }}
        data-testid="nav-activity"
      >
        <ActivityIcon size={17} />
        <span>Activity</span>
      </Link>
      {!here && (
        <button
          type="button"
          className="nav-row-btn"
          aria-label="Open activity beside this screen"
          aria-pressed={open}
          title="Open activity beside this screen"
          onClick={() => setOpen(!open)}
          data-testid="activity-panel-toggle"
        >
          <PanelRightIcon size={14} />
        </button>
      )}
    </div>
  )
}
