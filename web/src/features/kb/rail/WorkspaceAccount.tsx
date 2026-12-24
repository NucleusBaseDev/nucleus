import { useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { signOut, useSession } from '../../../data/queries'
import { useActiveTokenCount } from '../../../data/tokens'
import { announce } from '../../../ui/announce'
import { PhoneAccount } from './PhoneAccount'
import { RailFoot } from './RailFoot'
import { useAccountRights } from './useAccountRights'

/** The signed-in user's menus: the rail's footer, or with `sheet` the phone's avatar sheet. */
export function WorkspaceAccount({ sheet = false }: { sheet?: boolean }) {
  const qc = useQueryClient()
  const navigate = useNavigate()
  const user = useSession().data?.user
  // Asked for here, so the count is there when a menu opens.
  const activeTokens = useActiveTokenCount()
  const rights = useAccountRights()
  const onSignOut = async () => {
    try {
      await signOut(qc)
      void navigate({ to: '/login' })
    } catch {
      announce('Couldn’t sign out. Try again.', 'assertive')
    }
  }
  if (!user) return null
  const shared = { rights, activeTokens, onSignOut: () => void onSignOut() }
  return sheet ? <PhoneAccount root={!!user.root} {...shared} /> : <RailFoot username={user.username} {...shared} />
}
