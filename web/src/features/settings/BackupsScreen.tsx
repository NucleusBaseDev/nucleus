import { useSession } from '../../data/queries'
import { Backup } from './Backup'
import { SettingsScreen } from './SettingsScreen'
import hint from '../../ui/hint.module.css'

/** Settings › Backups (FR-83): root only, also before there is an organization. */
export function BackupsScreen() {
  const user = useSession().data?.user
  return (
    <SettingsScreen title="Backups" testId="backups-screen">
      {user && (user.root ? <Backup /> : <p className={hint.quietNote}>Only root makes backups.</p>)}
    </SettingsScreen>
  )
}
