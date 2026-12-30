import { Dialog, DropdownMenu } from 'radix-ui'
import { useCallback, useContext, useEffect, useId, useRef, useState, type ReactNode } from 'react'
import { focusMovedOn } from './focus'
import { announce } from './announce'
import { IS_MAC } from './commands/catalog'
import { useCommands } from './commands/registry'
import { SafeModeContext, useAppearance, usePersonalAppearance, useSingleKeysOn, useUpdateAppearance, useUpdateSingleKeyShortcuts } from '../data/preferences'
import { useSession } from '../data/queries'
import { CloseIcon, MoonIcon, SunIcon } from './icons'
import { OPTIONS } from './themeOptions'
import { useResolvedTheme } from './theme'
import menu from './menu.module.css'
import avatar from './userAvatar.module.css'
import button from './button.module.css'
import dialog from './dialog.module.css'
import switchTrack from './switchTrack.module.css'
import themeSwitch from './ThemeSwitch.module.css'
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

/** Notes under the avatar menu's switches (EXPERIENCE Voice and Tone; FEN-178). */
export const SAFE_MODE_NOTE = 'Ignores custom themes and images'
export const SINGLE_KEYS_NOTE = 'C, S, J, K without a modifier'

/** A switch row: the name over a faint note (described by it, so the name stays short), then the track. */
function SwitchLabel({ name, note, noteId }: { name: string; note: string; noteId: string }) {
  return (
    <>
      <span className={styles.switchName}>
        {name}
        <span className={styles.switchNote} id={noteId} aria-hidden="true">{note}</span>
      </span>
      <span className={`${switchTrack.track} ${styles.switchTrack}`} aria-hidden="true" />
    </>
  )
}

function SafeModeSwitch({ asItem = false }: { asItem?: boolean }) {
  const { enabled, toggle } = useContext(SafeModeContext)
  const noteId = useId()
  const label = <SwitchLabel name="Safe mode" note={SAFE_MODE_NOTE} noteId={noteId} />
  return asItem ? (
    <DropdownMenu.CheckboxItem className={menu.menuItem} checked={enabled} aria-describedby={noteId} onSelect={(e) => e.preventDefault()} onCheckedChange={toggle}>
      {label}
    </DropdownMenu.CheckboxItem>
  ) : (
    <button type="button" className={`${menu.menuItem} ${menu.menuButton}`} data-focus-ring="inset" role="switch" aria-checked={enabled} aria-describedby={noteId} onClick={toggle}>{label}</button>
  )
}

/**
 * The personal Single-key shortcuts switch (FR-55, WCAG 2.1.4) in the avatar
 * menu and sheet: on unless turned off; show the pending choice while saving.
 */
function SingleKeysSwitch({ asItem = false }: { asItem?: boolean }) {
  const userId = useSession().data?.user?.id
  const on = useSingleKeysOn()
  const update = useUpdateSingleKeyShortcuts(userId)
  const noteId = useId()
  const change = () => { if (userId) update.mutate(!on) }
  const label = <SwitchLabel name="Single-key shortcuts" note={SINGLE_KEYS_NOTE} noteId={noteId} />
  return asItem ? (
    <DropdownMenu.CheckboxItem className={menu.menuItem} checked={on} aria-describedby={noteId} data-testid="single-keys-switch"
      onSelect={(e) => e.preventDefault()} onCheckedChange={change}>
      {label}
    </DropdownMenu.CheckboxItem>
  ) : (
    <button type="button" className={`${menu.menuItem} ${menu.menuButton}`} data-focus-ring="inset" role="switch" aria-checked={on} aria-describedby={noteId}
      data-testid="single-keys-switch" onClick={change}>{label}</button>
  )
}

export function RailThemeButton() {
  const theme = useResolvedTheme(usePersonalAppearance())
  const update = useUpdateAppearance(useSession().data?.user?.id)
  return (
    <button type="button" className={button.iconButton} aria-label={`Theme: ${theme === 'dark' ? 'Dark' : 'Light'}`}
      aria-pressed={theme === 'dark'} onClick={() => update.mutate({ appearance: theme === 'dark' ? 'light' : 'dark' })}>
      {theme === 'dark' ? <MoonIcon size={16} /> : <SunIcon size={16} />}
    </button>
  )
}

/** The avatar menu's Preferences group (FEN-178): Appearance as a 3-way icon switch, then the Safe mode and Single-key shortcuts switches. */
export function AppearanceMenu() {
  const choice = usePersonalAppearance()
  const update = useUpdateAppearance(useSession().data?.user?.id)
  return (
    <>
      <div className={styles.appearanceRow}>
        <span className={styles.appearanceName} aria-hidden="true">Appearance</span>
        <DropdownMenu.RadioGroup className={themeSwitch.themeSwitch} data-testid="theme-switch" aria-label="Appearance" value={choice}>
          {OPTIONS.map(({ value, label, Icon }) => (
            <DropdownMenu.RadioItem key={value} className={`${themeSwitch.themeOption} ${styles.themeSegment}`} value={value} aria-label={label}
              title={label} textValue={label} onSelect={(event) => {
                event.preventDefault()
                update.mutate({ appearance: value })
              }}>
              <Icon size={14} />
            </DropdownMenu.RadioItem>
          ))}
        </DropdownMenu.RadioGroup>
      </div>
      <SafeModeSwitch asItem />
      <SingleKeysSwitch asItem />
    </>
  )
}

/**
 * The phone's avatar sheet: header, then the caller's switch, destinations and
 * settings, then the avatar menu's groups (FEN-178): Account (the caller's
 * items), Preferences (Appearance, Safe mode, Single-key shortcuts with a
 * hardware keyboard), then the footer (Sign out).
 */
export function AccountSheet({ children, account, footer, openPalette, entry = 'standalone' }: { openPalette?: () => void; children?: ReactNode; account?: ReactNode; footer?: ReactNode; entry?: string }) {
  const launchPalette = useRef(false)
  const trigger = useRef<HTMLButtonElement>(null)
  const [openOn, setOpenOn] = useState<string | null>(null)
  const heading = useRef<HTMLHeadingElement>(null)
  const user = useSession().data?.user
  const choice = usePersonalAppearance()
  const update = useUpdateAppearance(user?.id)
  // Single-key shortcuts need a hardware keyboard: offered where a fine pointer is too (EXPERIENCE Avatar sheet).
  const keyboard = typeof matchMedia === 'function' && matchMedia('(any-pointer: fine)').matches
  if (!user) return null
  return (
    <Dialog.Root open={openOn === entry} onOpenChange={(open) => setOpenOn(open ? entry : null)}>
      <Dialog.Trigger ref={trigger} className={avatar.userAvatar} data-avatar="" aria-label={`@${user.username}, account settings`}>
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
            if (!moved && document.activeElement === document.body) document.getElementById('content')?.focus()
          }}>
          <span className={styles.sheetGrab} aria-hidden="true" />
          <div className={`${dialog.sheetHead} ${styles.accountHead}`}>
            <Dialog.Title ref={heading} className={styles.sheetTitle} tabIndex={-1}>
              <span className={`${avatar.userAvatar} ${styles.titleAvatar}`} aria-hidden="true">{[...user.username][0]?.toUpperCase()}</span>
              <span>{user.username}<small>@{user.username}</small></span>
            </Dialog.Title>
            <Dialog.Close className={`${button.iconButton} ${styles.closeButton}`} aria-label="Close"><CloseIcon size={18} /></Dialog.Close>
          </div>
          {openPalette && (
            <Dialog.Close className={`${menu.menuItem} ${menu.menuButton}`} data-focus-ring="inset" onClick={() => { launchPalette.current = true }}>
              Command palette
            </Dialog.Close>
          )}
          {children}
          {account && (
            <>
              <div className={menu.menuLabel} data-testid="menu-label">Account</div>
              {account}
            </>
          )}
          <div className={menu.menuLabel} data-testid="menu-label">Preferences</div>
          <fieldset>
            <legend className={styles.appearanceLegend}>Appearance</legend>
            {OPTIONS.map(({ value, label, Icon }) => (
              <label className={menu.menuItem} key={value}>
                <Icon size={16} /> {label}
                <input type="radio" name="appearance" checked={choice === value} onChange={() => update.mutate({ appearance: value })} />
              </label>
            ))}
          </fieldset>
          <SafeModeSwitch />
          {keyboard && <SingleKeysSwitch />}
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
