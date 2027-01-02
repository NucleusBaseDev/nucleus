import { Link, useRouterState } from '@tanstack/react-router'
import { Dialog } from 'radix-ui'
import { useKbContext } from '../../../data/kbContext'
import { AccountSheet } from '../../../ui/AccountAppearance'
import { requestHeadingFocus, requestHeadingFocusFrom } from '../../../ui/focus'
import { ActivityIcon, PlusIcon, SignOutIcon } from '../../../ui/icons'
import { openPalette } from '../../palette'
import { ContextSwitcher } from '../WorkspaceMenu'
import { OrganizationLink } from './OrganizationLink'
import { useOrganizations } from './useOrganizations'
import menu from '../../../ui/menu.module.css'

/** The phone's avatar sheet, until the phone menu takes its place (FEN-330): the palette, the workspace switcher, the organizations, Activity and Sign out. Settings is in the phone menu. */
export function PhoneAccount({ onSignOut }: { onSignOut: () => void }) {
  const { orgId, ws } = useKbContext()
  const entry = useRouterState({ select: (s) => s.location.state.__TSR_key ?? s.location.pathname })
  return (
    <AccountSheet entry={entry} openPalette={openPalette} footer={
      <button type="button" className={`${menu.menuItem} ${menu.menuButton}`} data-focus-ring="inset" onClick={onSignOut}>
        <SignOutIcon size={16} /> Sign out
      </button>
    }>
      <div className={menu.menuLabel}>Workspace</div>
      <ContextSwitcher />
      <Organizations />
      <Link className={menu.menuItem} data-focus-ring="inset" to="/o/$orgId/w/$wsId/activity" params={{ orgId, wsId: ws.id }} onClick={requestHeadingFocus}>
        <ActivityIcon size={16} /> Activity
      </Link>
    </AccountSheet>
  )
}

function Organizations() {
  const { orgId, ws } = useKbContext()
  const { choices, creates } = useOrganizations()
  const onToday = useRouterState({ select: (s) => s.location.pathname === `/o/${orgId}/w/${ws.id}/today` })
  return (
    <>
      {choices.length > 0 && (
        <div role="group" aria-label="Organizations">
          <div className={menu.menuLabel} aria-hidden="true">Organizations</div>
          {choices.map((c) => {
            const link = <OrganizationLink key={c.id} choice={c} data-focus-ring="inset" />
            // Going somewhere closes the sheet; where the user is already, choosing it does.
            return c.current && onToday ? <Dialog.Close key={c.id} asChild>{link}</Dialog.Close> : link
          })}
        </div>
      )}
      {creates && (
        <Link className={menu.menuItem} data-focus-ring="inset" to="/new-org" onClick={requestHeadingFocusFrom}>
          <PlusIcon size={16} /> New organization
        </Link>
      )}
    </>
  )
}
