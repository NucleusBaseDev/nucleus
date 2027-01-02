import { useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { signOut, useSession } from '../../../data/queries'
import { announce } from '../../../ui/announce'
import { PhoneAccount } from './PhoneAccount'
import { RailFoot } from './RailFoot'

/** The signed-in user's menus: the rail's footer, or with `sheet` the phone's avatar sheet. */
export function WorkspaceAccount({ sheet = false }: { sheet?: boolean }) {
  const qc = useQueryClient()
  const navigate = useNavigate()
  const user = useSession().data?.user
  const onSignOut = async () => {
    try {
      await signOut(qc)
      void navigate({ to: '/login' })
    } catch {
      announce('Couldn’t sign out. Try again.', 'assertive')
    }
  }
  if (!user) return null
  return sheet ? <PhoneAccount onSignOut={() => void onSignOut()} /> : <RailFoot username={user.username} onSignOut={() => void onSignOut()} />
}
