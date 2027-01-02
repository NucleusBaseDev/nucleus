import { Link } from '@tanstack/react-router'
import { DropdownMenu } from 'radix-ui'
import { useRef, useState } from 'react'
import { keepMovedFocus, requestHeadingFocusFrom } from '../../../ui/focus'
import { PlusIcon, SignOutIcon } from '../../../ui/icons'
import { OrganizationLink } from './OrganizationLink'
import { useOrganizations } from './useOrganizations'
import menu from '../../../ui/menu.module.css'
import avatarStyles from '../../../ui/userAvatar.module.css'
import styles from './AvatarMenu.module.css'

/** The avatar and its menu: who is signed in, their organizations (with more than one), New organization and Sign out. */
export function AvatarMenu({ username, onSignOut }: { username: string; onSignOut: () => void }) {
  const avatar = useRef<HTMLButtonElement>(null)
  const [place, setPlace] = useState<{ width: number; alignOffset: number; sideOffset: number } | null>(null)
  const initial = [...username][0]?.toUpperCase()
  // Measured before the menu opens, so it mounts in place: as wide as the rail, its
  // edges flush with the rail's, just above the footer's hairline.
  const measure = () => {
    const rail = avatar.current?.closest('[data-rail]')
    const foot = avatar.current?.closest('[data-rail-foot]')
    if (!avatar.current || !rail || !foot) return
    const a = avatar.current.getBoundingClientRect()
    const r = rail.getBoundingClientRect()
    const f = foot.getBoundingClientRect()
    const next = { width: r.width, alignOffset: a.right - r.right, sideOffset: a.top - f.top + 6 }
    setPlace((p) => (p && p.width === next.width && p.alignOffset === next.alignOffset && p.sideOffset === next.sideOffset ? p : next))
  }
  return (
    <DropdownMenu.Root>
      <DropdownMenu.Trigger ref={avatar} onPointerDownCapture={measure} onKeyDownCapture={measure} className={avatarStyles.userAvatar} aria-label={`${username} (@${username}), account menu`} data-testid="avatar">
        {initial}
      </DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <DropdownMenu.Content
          className={`${menu.popup} ${styles.avatarMenu}`}
          data-menu="account"
          align="end"
          side="top"
          sideOffset={place?.sideOffset ?? 8}
          alignOffset={place?.alignOffset ?? 0}
          avoidCollisions={false}
          style={place ? { width: place.width } : undefined}
          data-testid="avatar-menu"
          onCloseAutoFocus={keepMovedFocus}
        >
          <DropdownMenu.Label className={styles.menuHead} data-testid="account-name">
            <span className={`${avatarStyles.userAvatar} ${styles.staticAvatar}`} aria-hidden="true">{initial}</span>
            <span className={styles.who}>
              <span className={styles.fullName}>{username}</span>
              <span className={styles.handle}>@{username}</span>
            </span>
          </DropdownMenu.Label>
          <DropdownMenu.Separator className={menu.separator} />
          <Organizations />
          <DropdownMenu.Item className={menu.menuItem} onSelect={onSignOut}>
            <SignOutIcon size={16} /> Sign out
          </DropdownMenu.Item>
        </DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  )
}

function Organizations() {
  const { choices, creates } = useOrganizations()
  if (!choices.length && !creates) return null
  return (
    <>
      {choices.length > 0 && (
        <>
          <DropdownMenu.Label className={menu.menuLabel} aria-hidden="true">Organizations</DropdownMenu.Label>
          <DropdownMenu.Group className={styles.organizations} aria-label="Organizations">
            {choices.map((c) => (
              <DropdownMenu.Item key={c.id} asChild textValue={c.name}>
                <OrganizationLink choice={c} />
              </DropdownMenu.Item>
            ))}
          </DropdownMenu.Group>
        </>
      )}
      {creates && (
        <DropdownMenu.Item className={menu.menuItem} asChild>
          <Link to="/new-org" onClick={requestHeadingFocusFrom}><PlusIcon size={16} /> New organization</Link>
        </DropdownMenu.Item>
      )}
      <DropdownMenu.Separator className={menu.separator} />
    </>
  )
}
