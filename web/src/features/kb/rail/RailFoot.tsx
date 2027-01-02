import { RailThemeButton } from '../../../ui/AccountAppearance'
import { AvatarMenu } from './AvatarMenu'
import { SettingsLink } from './SettingsLink'
import styles from './RailFoot.module.css'

/** The rail's footer: Settings, the theme button, and the avatar menu. */
export function RailFoot({ username, onSignOut }: { username: string; onSignOut: () => void }) {
  return (
    <div className={styles.railFoot} data-rail-foot="">
      <SettingsLink />
      <RailThemeButton />
      <AvatarMenu username={username} onSignOut={onSignOut} />
    </div>
  )
}
