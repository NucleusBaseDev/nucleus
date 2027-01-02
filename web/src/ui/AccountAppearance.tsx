import { Dialog } from 'radix-ui'
import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react'
import { contentBox } from './contentBox'
import { IconButton } from './Button'
import { focusMovedOn } from './focus'
import { announce } from './announce'
import { IS_MAC } from './commands/catalog'
import { useCommands } from './commands/registry'
import { SafeModeContext, useAppearance, usePersonalAppearance, useUpdateAppearance } from '../data/preferences'
import { useSession } from '../data/queries'
import { CloseIcon, MoonIcon, SunIcon } from './icons'
import { useResolvedTheme } from './theme'
import menu from './menu.module.css'
import avatar from './userAvatar.module.css'
import dialog from './dialog.module.css'
import styles from './AccountAppearance.module.css'

export function SafeModeProvider({ children }: { children: ReactNode }) {
  const id = useSession().data?.user?.id
  const saved = useAppearance(id)
  const { mutate } = useUpdateAppearance(id)
  const [local, setLocal] = useState<{ id: string; enabled: boolean }>()
  const enabled = local && local.id === id ? local.enabled : saved.data?.safeMode ?? false
  const toggle = useCallback(() => {
    if (!id) return
    const next = { id, enabled: !enabled }
    setLocal(next)
    mutate({ safeMode: next.enabled }, {
      onSuccess: () => setLocal((value) => value === next ? undefined : value),
      // Keep recovery available when the server cannot save the preference.
      onError: () => setLocal((value) => value === next ? { id, enabled: true } : value),
    })
  }, [enabled, id, mutate])
  useCommands({ 'theme.safe': toggle })
  useEffect(() => {
    if (enabled) announce('Safe mode ignores custom themes and images until you turn it off.')
  }, [enabled])
  useEffect(() => {
    // Recovery works even while typing, with a sheet open or single-key shortcuts off.
    const recover = (e: KeyboardEvent) => {
      if (e.isComposing || e.repeat || e.altKey || !e.shiftKey || e.key.toLowerCase() !== 'l') return
      if (IS_MAC ? !e.metaKey || e.ctrlKey : !e.ctrlKey || e.metaKey) return
      e.preventDefault()
      e.stopPropagation()
      toggle()
    }
    window.addEventListener('keydown', recover, true)
    return () => window.removeEventListener('keydown', recover, true)
  }, [toggle])
  return <SafeModeContext.Provider value={{ enabled, suppress: enabled || !saved.data, toggle }}>{children}</SafeModeContext.Provider>
}

/** What the Safe mode switch does (EXPERIENCE Voice and Tone). */
export const SAFE_MODE_NOTE = 'Ignores custom themes and images'

/** Switches between light and dark for the user. */
export function RailThemeButton() {
  const theme = useResolvedTheme(usePersonalAppearance())
  const update = useUpdateAppearance(useSession().data?.user?.id)
  return (
    <IconButton aria-label={`Theme: ${theme === 'dark' ? 'Dark' : 'Light'}`}
      aria-pressed={theme === 'dark'} onClick={() => update.mutate({ appearance: theme === 'dark' ? 'light' : 'dark' })}>
      {theme === 'dark' ? <MoonIcon size={16} /> : <SunIcon size={16} />}
    </IconButton>
  )
}

/** The phone's avatar sheet: who is signed in, the command palette, the caller's entries, and a footer (Sign out). */
export function AccountSheet({ children, footer, openPalette, entry = 'standalone' }: { openPalette?: () => void; children?: ReactNode; footer?: ReactNode; entry?: string }) {
  const launchPalette = useRef(false)
  const trigger = useRef<HTMLButtonElement>(null)
  const [openOn, setOpenOn] = useState<string | null>(null)
  const heading = useRef<HTMLHeadingElement>(null)
  const user = useSession().data?.user
  if (!user) return null
  return (
    <Dialog.Root open={openOn === entry} onOpenChange={(open) => setOpenOn(open ? entry : null)}>
      <Dialog.Trigger ref={trigger} className={avatar.userAvatar} data-avatar="" aria-label={`@${user.username}, account menu`}>
        {[...user.username][0]?.toUpperCase()}
      </Dialog.Trigger>
      <Dialog.Portal>
        <Dialog.Overlay className={dialog.scrim} />
        <Dialog.Content className={styles.accountSheet} data-menu="sheet" aria-describedby={undefined}
          onOpenAutoFocus={(event) => {
            event.preventDefault()
            heading.current?.focus()
          }}
          onCloseAutoFocus={(event) => {
            const moved = focusMovedOn(event, trigger.current)
            if (moved) event.preventDefault()
            // Close the sheet first so the palette can restore focus to the avatar.
            if (launchPalette.current && openPalette) {
              launchPalette.current = false
              event.preventDefault()
              if (!moved) trigger.current?.focus()
              openPalette()
              return
            }
            if (!openOn || openOn === entry) return
            setOpenOn(null)
            event.preventDefault()
            if (!moved && document.activeElement === document.body) contentBox()?.focus()
          }}>
          <span className={styles.sheetGrab} aria-hidden="true" />
          <div className={`${dialog.sheetHead} ${styles.accountHead}`}>
            <Dialog.Title ref={heading} className={styles.sheetTitle} tabIndex={-1}>
              <span className={`${avatar.userAvatar} ${styles.titleAvatar}`} aria-hidden="true">{[...user.username][0]?.toUpperCase()}</span>
              <span>{user.username}<small>@{user.username}</small></span>
            </Dialog.Title>
            <Dialog.Close asChild>
              <IconButton aria-label="Close"><CloseIcon size={18} /></IconButton>
            </Dialog.Close>
          </div>
          {openPalette && (
            <Dialog.Close className={`${menu.menuItem} ${menu.menuButton}`} data-focus-ring="inset" onClick={() => { launchPalette.current = true }}>
              Command palette
            </Dialog.Close>
          )}
          {children}
          {footer && (
            <>
              <div className={menu.separator} role="separator" />
              {footer}
            </>
          )}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
