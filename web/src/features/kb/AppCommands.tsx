import { useNavigate } from '@tanstack/react-router'
import { atLeast, roleFor, useAccess, useCan } from '../../data/access'
import { useOrgProjects } from '../../data/issuesHooks'
import { useKbTree } from '../../data/kbHooks'
import { useSession } from '../../data/queries'
import { useCommands, useDynamicCommands } from '../../ui/commands/registry'
import { requestHeadingFocus } from '../../ui/focus'
import { useCurrentPrefix } from '../../ui/currentProject'
import { requestQuickAdd } from '../issues'
import { useKbContext } from '../../data/kbContext'
import { useKbActions } from './actions'
import { openShortcuts, usePaletteOpen } from '../palette'
import { useOtherWorkspaces } from './workspaces/useOtherWorkspaces'

/** The organization-wide commands (FR-54), and the way to every workspace, other organizations' too. */
export function AppCommands() {
  const { orgId, org, ws } = useKbContext()
  const navigate = useNavigate()

  // New page: in this workspace's Home, for its editors.
  const kbScope = { workspaceId: ws.id, kbId: ws.kbId }
  const canWritePages = useCan(orgId, kbScope) && ws.kbEnabled
  const { model } = useKbTree(orgId, canWritePages ? ws.id : undefined)
  const kb = useKbActions(model)

  // New issue: the open project's quick add, else the first project here the user can edit.
  const root = !!useSession().data?.user?.root
  const access = useAccess(root ? undefined : orgId)
  const { projects } = useOrgProjects(orgId, org.workspaces)
  const prefix = useCurrentPrefix()
  const editable = projects.filter((p) => root || atLeast(roleFor(access.data, { workspaceId: p.workspaceId, projectId: p.id }), 'editor'))
  const target = editable.find((p) => p.keyPrefix === prefix) ?? editable.find((p) => p.workspaceId === ws.id) ?? editable[0]

  useCommands({
    'shortcuts.show': openShortcuts,
    'page.new': canWritePages && !!model && (() => kb.newPage(model!.homeId)),
    'issue.new':
      !!target &&
      (() => {
        requestQuickAdd(target.id)
        if (target.keyPrefix !== prefix || /\/issue\//.test(window.location.pathname))
          void navigate({ to: '/o/$orgId/p/$projectKey', params: { orgId, projectKey: target.keyPrefix } })
      }),
  })

  const others = useOtherWorkspaces(orgId, usePaletteOpen())
  const open = (to: { orgId: string; wsId: string }) => () => {
    requestHeadingFocus()
    void navigate({ to: '/o/$orgId/w/$wsId', params: to })
  }
  useDynamicCommands([
    ...org.workspaces
      .filter((w) => w.id !== ws.id)
      .map((w) => ({ id: `workspace:${w.id}`, title: `Switch to ${w.name}`, group: 'Navigation' as const, run: open({ orgId, wsId: w.id }) })),
    // Found by name, without filling the list for people with many organizations.
    ...others.map((w) => ({
      id: `workspace:${w.id}`,
      title: `Switch to ${w.name} in ${w.orgName}`,
      group: 'Navigation' as const,
      whenTyped: true,
      run: open({ orgId: w.orgId, wsId: w.id }),
    })),
  ])
  return null
}
