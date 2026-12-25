import { Link, useRouterState } from '@tanstack/react-router'
import { useKbContext } from '../../../data/kbContext'
import { AccountSheet } from '../../../ui/AccountAppearance'
import { ActivityIcon, AuditIcon, SignOutIcon, TrashIcon } from '../../../ui/icons'
import { openPalette } from '../../palette'
import { ContextSwitcher } from '../WorkspaceMenu'
import { AccountLinks } from './AccountLinks'
import { SettingsLinks } from './SettingsLinks'
import type { AccountRights } from './useAccountRights'
import { useLeaveMenu } from './useLeaveMenu'
import menu from '../../../ui/menu.module.css'

/** The phone's avatar sheet, with what the rail's footer and nav rows offer on the desktop. */
export function PhoneAccount({ root, rights, activeTokens, onSignOut }: { root: boolean; rights: AccountRights; activeTokens: number | undefined; onSignOut: () => void }) {
  const { orgId, ws } = useKbContext()
  const { leave } = useLeaveMenu()
  const entry = useRouterState({ select: (s) => s.location.state.__TSR_key ?? s.location.pathname })
  return (
    <AccountSheet entry={entry} openPalette={openPalette} account={<AccountLinks sheet activeTokens={activeTokens} leave={leave} />} footer={
      <button type="button" className={`${menu.menuItem} ${menu.menuButton}`} data-focus-ring="inset" onClick={onSignOut}>
        <SignOutIcon size={16} /> Sign out
      </button>
    }>
      <div className={menu.menuLabel} data-testid="menu-label">Switch</div>
      <ContextSwitcher />
      <Link className={menu.menuItem} data-focus-ring="inset" to="/o/$orgId/w/$wsId/activity" params={{ orgId, wsId: ws.id }} onClick={leave}>
        <ActivityIcon size={16} /> Activity
      </Link>
      {rights.trash && (
        <Link className={menu.menuItem} data-focus-ring="inset" to="/o/$orgId/w/$wsId/trash" params={{ orgId, wsId: ws.id }} onClick={leave}>
          <TrashIcon size={16} /> Trash
        </Link>
      )}
      {root && <Link className={menu.menuItem} data-focus-ring="inset" to="/audit" search={{ org: orgId }} onClick={leave}><AuditIcon size={16} /> Audit log</Link>}
      <div className={menu.menuLabel} data-testid="menu-label">Settings</div>
      <SettingsLinks sheet rights={rights} leave={leave} />
    </AccountSheet>
  )
}
