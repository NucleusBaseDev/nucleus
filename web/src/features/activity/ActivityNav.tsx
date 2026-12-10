import { Link, useRouterState } from '@tanstack/react-router'
import { requestHeadingFocus } from '../../ui/focus'
import { ActivityIcon, PanelRightIcon } from '../../ui/icons'
import { useKbContext } from '../kb/context'
import { useActivityPanel } from './panelState'
import './activity.css'

/**
 * The rail's Activity nav item (EXPERIENCE rail order: after the project
 * dropdown): the workspace's feed as a screen, with a button that opens it
 * as a panel over the current screen instead.
 */
export function ActivityNav() {
  const { orgId, ws } = useKbContext()
  const path = useRouterState({ select: (s) => s.location.pathname })
  const here = path.endsWith(`/w/${ws.id}/activity`)
  const [open, setOpen] = useActivityPanel()
  return (
    <div className="nav-row">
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
        <ActivityIcon size={16} />
        <span>Activity</span>
      </Link>
      {!here && (
        <button
          type="button"
          className="icon-btn nav-row-btn"
          aria-label="Open activity beside this screen"
          aria-pressed={open}
          title="Open activity beside this screen"
          onClick={() => setOpen(!open)}
          data-testid="activity-panel-toggle"
        >
          <PanelRightIcon size={15} />
        </button>
      )}
    </div>
  )
}
