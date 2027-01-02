import { lastWorkspace } from '../../../data/lastWorkspace'
import { useKbContext } from '../../../data/kbContext'
import { useOrgs, useSession } from '../../../data/queries'

/** One organization the user can switch to, and the workspace it opens: the one in use, or the one they used last there. */
export type OrganizationChoice = { id: string; name: string; current: boolean; wsId?: string }

/** The organizations to choose from, none when there is only one, and whether the user may create another (FR-11). */
export function useOrganizations(): { choices: OrganizationChoice[]; creates: boolean } {
  const { orgId, ws } = useKbContext()
  const user = useSession().data?.user
  const orgs = useOrgs().data ?? []
  const choices = orgs.length < 2 ? [] : orgs.map((o) => {
    const current = o.id === orgId
    return { id: o.id, name: o.name, current, wsId: current ? ws.id : user && lastWorkspace(user.id, o.id) }
  })
  return { choices, creates: !!(user?.root || user?.createsOrgs) }
}
