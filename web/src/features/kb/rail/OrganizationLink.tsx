import { Link, useRouterState } from '@tanstack/react-router'
import type { ComponentPropsWithRef } from 'react'
import { classes } from '../../../ui/classes'
import { requestHeadingFocusFrom } from '../../../ui/focus'
import { PlaceName } from '../workspaces/PlaceName'
import type { OrganizationChoice } from './useOrganizations'
import menu from '../../../ui/menu.module.css'
import entry from '../workspaces/placeEntry.module.css'

/** A menu entry that opens an organization: Today of the workspace used last there, else of its first one. */
export function OrganizationLink({ choice: { id, name, current, wsId }, onClick, ...rest }: { choice: OrganizationChoice } & Omit<ComponentPropsWithRef<'a'>, 'href' | 'children'>) {
  const path = useRouterState({ select: (s) => s.location.pathname.replace(/\/$/, '') })
  // Where the user is already: nothing opens, so there is no step for Back and no heading that waits for the focus.
  const open = path === `/o/${id}/w/${wsId}/today`
  const props = {
    ...rest,
    className: classes(menu.menuItem, entry.placeEntry),
    'aria-current': current ? 'true' as const : undefined,
    onClick: (e: React.MouseEvent<HTMLAnchorElement>) => {
      if (!open) requestHeadingFocusFrom(e)
      onClick?.(e)
    },
    children: <PlaceName id={id} name={name} current={current} />,
  }
  return wsId
    ? <Link {...props} to="/o/$orgId/w/$wsId/today" params={{ orgId: id, wsId }} replace={open} state={current ? undefined : { orFirstWorkspace: true }} />
    : <Link {...props} to="/o/$orgId" params={{ orgId: id }} />
}
