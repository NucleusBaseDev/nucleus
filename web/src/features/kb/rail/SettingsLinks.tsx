import { Link } from '@tanstack/react-router'
import { useKbContext } from '../../../data/kbContext'
import { MenuEntry, type Leave } from './MenuEntry'
import type { AccountRights } from './useAccountRights'

/** Readable level settings (FR-19) or Overview, Members, Users, and the Accessibility page. */
export function SettingsLinks({ sheet = false, rights, leave }: { sheet?: boolean; rights: AccountRights; leave: Leave }) {
  const { orgId, ws } = useKbContext()
  const project = rights.projectLevel
  return (
    <>
      {rights.instanceLevel && (
        <MenuEntry sheet={sheet} onClick={leave}>
          <Link to="/settings/level" search={{ org: orgId, level: 'instance' }} data-testid="menu-settings-instance">Instance</Link>
        </MenuEntry>
      )}
      {rights.orgLevel && (
        <MenuEntry sheet={sheet} onClick={leave}>
          <Link to="/settings/level" search={{ org: orgId, level: 'org' }} data-testid="menu-settings-org">Organization</Link>
        </MenuEntry>
      )}
      {rights.workspaceLevel && (
        <MenuEntry sheet={sheet} onClick={leave}>
          <Link to="/settings/level" search={{ org: orgId, level: 'workspace', id: ws.id }} data-testid="menu-settings-workspace">Workspace</Link>
        </MenuEntry>
      )}
      {project && (
        <MenuEntry sheet={sheet} onClick={leave}>
          <Link to="/settings/level" search={{ org: orgId, level: 'project', id: project.id }} data-testid="menu-settings-project">Project {project.keyPrefix}</Link>
        </MenuEntry>
      )}
      {rights.members && (
        <MenuEntry sheet={sheet} onClick={leave}>
          <Link to="/settings/members" search={{ org: orgId }}>Members</Link>
        </MenuEntry>
      )}
      {rights.users && (
        <MenuEntry sheet={sheet} onClick={leave}>
          <Link to="/settings/users" search={{ org: orgId }}>Users</Link>
        </MenuEntry>
      )}
      {rights.overview && (
        <MenuEntry sheet={sheet} onClick={leave}>
          <Link to="/settings/level" search={{ org: orgId }} data-testid="menu-settings-overview">Overview</Link>
        </MenuEntry>
      )}
      <MenuEntry sheet={sheet} onClick={leave}>
        <Link to="/settings/accessibility" search={{ org: orgId }} data-testid="menu-accessibility">Accessibility</Link>
      </MenuEntry>
    </>
  )
}
