import { Link } from '@tanstack/react-router'
import { DropdownMenu } from 'radix-ui'
import { useKbContext } from '../../../data/kbContext'
import { IconButton } from '../../../ui/Button'
import { iconButtonLook } from '../../../ui/buttonLook'
import { RailThemeButton } from '../../../ui/AccountAppearance'
import { requestHeadingFocus } from '../../../ui/focus'
import { GearIcon, TrashIcon } from '../../../ui/icons'
import { AccountLinks } from './AccountLinks'
import { AvatarMenu } from './AvatarMenu'
import { SettingsLinks } from './SettingsLinks'
import type { AccountRights } from './useAccountRights'
import { useLeaveMenu } from './useLeaveMenu'
import menu from '../../../ui/menu.module.css'
import styles from './RailFoot.module.css'

/** The rail's footer: the workspace's trash, the Settings menu, the theme button, and the avatar menu. */
export function RailFoot({ username, rights, activeTokens, onSignOut }: { username: string; rights: AccountRights; activeTokens: number | undefined; onSignOut: () => void }) {
  const { orgId, ws } = useKbContext()
  const { leave, onCloseAutoFocus } = useLeaveMenu()
  return (
    <div className={styles.railFoot} data-rail-foot="">
      {rights.trash && (
        <Link className={iconButtonLook()} to="/o/$orgId/w/$wsId/trash" params={{ orgId, wsId: ws.id }}
          aria-label="Workspace trash" title="Workspace trash" onClick={requestHeadingFocus}>
          <TrashIcon size={16} />
        </Link>
      )}
      <DropdownMenu.Root>
        <DropdownMenu.Trigger asChild>
          <IconButton aria-label="Settings" title="Settings" data-testid="settings-menu">
            <GearIcon size={16} />
          </IconButton>
        </DropdownMenu.Trigger>
        <DropdownMenu.Portal>
          <DropdownMenu.Content className={menu.popup} align="start" side="top" sideOffset={8} onCloseAutoFocus={onCloseAutoFocus}>
            <DropdownMenu.Label className={menu.menuLabel}>Settings</DropdownMenu.Label>
            <SettingsLinks rights={rights} leave={leave} />
          </DropdownMenu.Content>
        </DropdownMenu.Portal>
      </DropdownMenu.Root>
      <RailThemeButton />
      <AvatarMenu username={username} onCloseAutoFocus={onCloseAutoFocus} onSignOut={onSignOut}>
        <AccountLinks activeTokens={activeTokens} leave={leave} />
      </AvatarMenu>
    </div>
  )
}
