import { Link, useRouterState } from '@tanstack/react-router'
import { useCan } from '../../data/access'
import { useKbContext } from '../../data/kbContext'
import { useKbTree } from '../../data/kbHooks'
import { useSession } from '../../data/queries'
import { requestHeadingFocus } from '../../ui/focus'
import { Lockup } from '../../ui/Logo'
import { ProjectList } from '../issues'
import { useTodayCount } from '../today'
import { KnowledgeSection } from './rail/KnowledgeSection'
import { RailNav } from './rail/RailNav'
import { WorkspaceAccount } from './rail/WorkspaceAccount'
import { updateTreeUi, useTreeUi } from './treeUi'
import { ContextSwitcher } from './WorkspaceMenu'
import styles from './KbRail.module.css'

/** The floating rail (DESIGN Frame & navigation): left-aligned lockup (a link to Today), the context row, the nav rows, Projects, Knowledge with the tree, footer. */
export function KbRail() {
  const { orgId, ws } = useKbContext()
  const root = useSession().data?.user?.root
  // Knowledge shows only to those who may read it (a project-only grant does not reach it).
  const canRead = useCan(orgId, { workspaceId: ws.id, kbId: ws.kbId }, 'read_only')
  const { model } = useKbTree(orgId, ws.kbEnabled && canRead ? ws.id : undefined)
  const ui = useTreeUi(orgId)
  const onToday = useRouterState({ select: (s) => s.location.pathname.endsWith('/today') || s.location.pathname.replace(/\/$/, '') === `/o/${orgId}` })
  const todayCount = useTodayCount(onToday)

  return (
    <>
      <div className={styles.railTop}>
        {/* A link to Today of this workspace that looks like a plain logo. */}
        <Link className={styles.railLogo} to="/o/$orgId/w/$wsId/today" params={{ orgId, wsId: ws.id }} aria-label="Today" data-testid="rail-logo" onClick={requestHeadingFocus}>
          <Lockup size={36} />
        </Link>
        <ContextSwitcher />
      </div>

      <RailNav onToday={onToday} todayCount={todayCount} root={!!root} />

      {/* Projects and Knowledge scroll together, the rest of the rail stays put. */}
      <div className={styles.railScroll} data-testid="rail-scroll">
        <ProjectList collapsed={ui.projectsCollapsed} onCollapse={(collapsed) => updateTreeUi(orgId, () => ({ projectsCollapsed: collapsed }))} />
        <KnowledgeSection model={model} canRead={canRead} />
      </div>

      <WorkspaceAccount />
    </>
  )
}
