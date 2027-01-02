import { atLeast, editsIn, roleFor } from '../../data/access'
import { NotFound } from '../../ui/NotFound'
import { WorkspaceTrash } from '../trash'
import { ContainerPicker } from './ContainerPicker'
import { NotLoaded } from './NotLoaded'
import { SettingsScreen } from './SettingsScreen'
import { useSettingsPlace } from './settingsPlace'
import { ContainerTrash } from './TrashSettings'
import hint from '../../ui/hint.module.css'

/**
 * Settings › Trash (FR-20, FR-21, FR-69): what was deleted in a workspace, for
 * its editors, and its deleted projects, for its admins; at the organization,
 * its deleted workspaces. An editor of one project or knowledge base has the
 * workspace's trash too, without a level whose settings they can open.
 */
export function TrashScreen() {
  const { orgId, search, levels } = useSettingsPlace()
  const { root, org, access, projects, chosen, loading, retry } = levels
  const isAdmin = (workspaceId?: string) => root || atLeast(roleFor(access, { workspaceId }), 'admin')
  // A workspace's address holds whether or not its settings can be opened: the trash itself says who may see it.
  const named = search.level === 'workspace' ? search.id : chosen?.at.workspaceId
  const workspace = org?.workspaces.find((w) => w.id === named)
  // The instance has nothing here: deleted organizations are on the Organizations screen.
  const atOrg = search.level === 'org' || search.level === 'instance'
  const fallback = !search.level ? org?.workspaces.find((w) => root || editsIn(access, w, projects)) ?? org?.workspaces[0] : undefined
  const ws = workspace ?? fallback
  const known = atOrg ? org && chosen : ws

  let body
  if (loading) body = <p className={hint.quietNote}>Loading…</p>
  else if (!orgId) body = <p className={hint.quietNote}>Open Trash from an organization.</p>
  else if (retry && !org) body = <NotLoaded what="Trash" onRetry={retry} />
  else if (!known) return search.level === 'workspace' ? <NotFound item="workspace" id={search.id} /> : <NotFound />
  else if (atOrg)
    body = isAdmin() ? <ContainerTrash orgId={orgId} level="org" scopeId={orgId} /> : <p className={hint.quietNote}>Only an admin of the organization sees its deleted workspaces.</p>
  else if (ws)
    body = (
      <>
        <WorkspaceTrash key={ws.id} orgId={orgId} workspace={ws} />
        {isAdmin(ws.id) && <ContainerTrash orgId={orgId} level="workspace" scopeId={ws.id} />}
      </>
    )
  return (
    <SettingsScreen title="Trash" path={<ContainerPicker />} lead="Nothing here expires: it stays until someone restores it or deletes it permanently." testId="trash-screen">
      {body}
    </SettingsScreen>
  )
}
