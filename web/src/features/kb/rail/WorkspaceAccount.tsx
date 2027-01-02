import { useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { signOut, useSession } from '../../../data/queries'
import { announce } from '../../../ui/announce'
import { RailFoot } from './RailFoot'

/** The signed-in user's part of the rail: its footer. */
export function WorkspaceAccount() {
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
  return <RailFoot username={user.username} onSignOut={() => void onSignOut()} />
}
