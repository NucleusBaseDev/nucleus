import { DropdownMenu } from 'radix-ui'
import { useRef, useState, type ReactNode } from 'react'
import { AppearanceMenu } from '../../../ui/AccountAppearance'
import { SignOutIcon } from '../../../ui/icons'

/** The avatar and its menu: who is signed in, their account (`children`), preferences, and Sign out. */
export function AvatarMenu({ username, onCloseAutoFocus, onSignOut, children }: {
  username: string
  onCloseAutoFocus: (e: Event) => void
  onSignOut: () => void
  children: ReactNode
}) {
  const avatar = useRef<HTMLButtonElement>(null)
  const [place, setPlace] = useState<{ width: number; alignOffset: number; sideOffset: number } | null>(null)
  const initial = [...username][0]?.toUpperCase()
  // Measured before the menu opens, so it mounts in place: as wide as the rail, its
  // edges flush with the rail's, just above the footer's hairline.
  const measure = () => {
    const rail = avatar.current?.closest('.rail')
    const foot = avatar.current?.closest('.rail-foot')
    if (!avatar.current || !rail || !foot) return
    const a = avatar.current.getBoundingClientRect()
    const r = rail.getBoundingClientRect()
    const f = foot.getBoundingClientRect()
    const next = { width: r.width, alignOffset: a.right - r.right, sideOffset: a.top - f.top + 6 }
    setPlace((p) => (p && p.width === next.width && p.alignOffset === next.alignOffset && p.sideOffset === next.sideOffset ? p : next))
  }
  return (
    <DropdownMenu.Root>
      <DropdownMenu.Trigger ref={avatar} onPointerDownCapture={measure} onKeyDownCapture={measure} className="avatar" aria-label={`${username} (@${username}), account menu`} data-testid="avatar">
        {initial}
      </DropdownMenu.Trigger>
      <DropdownMenu.Portal>
        <DropdownMenu.Content
          className="menu avatar-menu"
          align="end"
          side="top"
          sideOffset={place?.sideOffset ?? 8}
          alignOffset={place?.alignOffset ?? 0}
          avoidCollisions={false}
          style={place ? { width: place.width } : undefined}
          data-testid="avatar-menu"
          onCloseAutoFocus={onCloseAutoFocus}
        >
          <DropdownMenu.Label className="avatar-menu-head" data-testid="account-name">
            <span className="avatar avatar-static" aria-hidden="true">{initial}</span>
            <span className="avatar-menu-who">
              <span className="avatar-menu-name">{username}</span>
              <span className="avatar-menu-handle">@{username}</span>
            </span>
          </DropdownMenu.Label>
          <DropdownMenu.Separator className="menu-sep" />
          <DropdownMenu.Label className="menu-label">Account</DropdownMenu.Label>
          {children}
          <DropdownMenu.Label className="menu-label">Preferences</DropdownMenu.Label>
          <AppearanceMenu />
          <DropdownMenu.Separator className="menu-sep" />
          <DropdownMenu.Item className="menu-item menu-signout" onSelect={onSignOut}>
            <SignOutIcon size={16} /> Sign out
          </DropdownMenu.Item>
        </DropdownMenu.Content>
      </DropdownMenu.Portal>
    </DropdownMenu.Root>
  )
}
