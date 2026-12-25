import { Link, useRouterState } from '@tanstack/react-router'
import { useKbContext } from '../../../data/kbContext'
import { KeyIcon, UserIcon } from '../../../ui/icons'
import { MenuEntry, type Leave } from './MenuEntry'
import menu from '../../../ui/menu.module.css'

/** The user's own account: Profile & password, then Access tokens with its count. */
export function AccountLinks({ sheet = false, activeTokens, leave }: { sheet?: boolean; activeTokens: number | undefined; leave: Leave }) {
  const { orgId } = useKbContext()
  const onTokensScreen = useRouterState({ select: (s) => /^\/settings\/tokens\/?$/.test(s.location.pathname) })
  return (
    <>
      <MenuEntry sheet={sheet} onClick={leave}>
        <Link to="/settings/password" search={{ org: orgId }} data-testid="menu-password">
          <UserIcon size={16} /> Profile &amp; password
        </Link>
      </MenuEntry>
      <MenuEntry sheet={sheet} onClick={onTokensScreen ? undefined : leave}>
        <Link to="/settings/tokens" search={{ org: orgId }} aria-label={activeTokens === undefined ? 'Access tokens' : `Access tokens (${activeTokens})`}>
          <KeyIcon size={16} /> Access tokens
          {activeTokens !== undefined && (
            <span className={menu.menuCount} data-testid="token-count">
              {activeTokens}
            </span>
          )}
        </Link>
      </MenuEntry>
    </>
  )
}
