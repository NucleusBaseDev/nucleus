import { Dialog, DropdownMenu } from 'radix-ui'
import { useCallback, useContext, useEffect, useRef, useState, type ReactNode } from 'react'
import { announce } from './announce'
import { IS_MAC } from './commands/catalog'
import { useCommands } from './commands/registry'
import { SafeModeContext, useAppearance, usePersonalAppearance, useUpdateAppearance } from '../data/preferences'
import { useSession } from '../data/queries'
import { CloseIcon, MoonIcon, SunIcon } from './icons'
import { OPTIONS } from './themeOptions'
import { useResolvedTheme } from './theme'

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

function SafeModeSwitch({ menu = false }: { menu?: boolean }) {
  const { enabled, toggle } = useContext(SafeModeContext)
  const label = <>Safe mode<span className="safe-track" aria-hidden="true" /></>
  return menu ? (
    <DropdownMenu.CheckboxItem className="menu-item" checked={enabled} onSelect={(e) => e.preventDefault()} onCheckedChange={toggle}>
      {label}
    </DropdownMenu.CheckboxItem>
  ) : (
    <button type="button" className="menu-item safe-mode" role="switch" aria-checked={enabled} onClick={toggle}>{label}</button>
  )
}

export function RailThemeButton() {
  const theme = useResolvedTheme(usePersonalAppearance())
  const update = useUpdateAppearance(useSession().data?.user?.id)
  return (
    <button type="button" className="icon-btn" aria-label={`Theme: ${theme === 'dark' ? 'Dark' : 'Light'}`}
      aria-pressed={theme === 'dark'} onClick={() => update.mutate({ appearance: theme === 'dark' ? 'light' : 'dark' })}>
      {theme === 'dark' ? <MoonIcon size={16} /> : <SunIcon size={16} />}
    </button>
  )
}

export function AppearanceMenu() {
  const choice = usePersonalAppearance()
  const update = useUpdateAppearance(useSession().data?.user?.id)
  return (
    <>
      <div className="appearance-row">
        <DropdownMenu.Label className="menu-label">Appearance</DropdownMenu.Label>
        <DropdownMenu.RadioGroup className="theme-switch" aria-label="Appearance" value={choice}>
          {OPTIONS.map(({ value, label, Icon }) => (
            <DropdownMenu.RadioItem key={value} className="theme-switch-option" value={value} aria-label={label}
              title={label} textValue={label} onSelect={(event) => {
                event.preventDefault()
                update.mutate({ appearance: value })
              }}>
              <Icon size={16} />
            </DropdownMenu.RadioItem>
          ))}
        </DropdownMenu.RadioGroup>
      </div>
      <SafeModeSwitch menu />
    </>
  )
}

export function AccountSheet({ children, footer, openPalette, entry = 'standalone' }: { openPalette?: () => void; children?: ReactNode; footer?: ReactNode; entry?: string }) {
  const launchPalette = useRef(false)
  const trigger = useRef<HTMLButtonElement>(null)
  const [openOn, setOpenOn] = useState<string | null>(null)
  const heading = useRef<HTMLHeadingElement>(null)
  const user = useSession().data?.user
  const choice = usePersonalAppearance()
  const update = useUpdateAppearance(user?.id)
  if (!user) return null
  return (
    <Dialog.Root open={openOn === entry} onOpenChange={(open) => setOpenOn(open ? entry : null)}>
      <Dialog.Trigger ref={trigger} className="avatar" aria-label={`@${user.username}, account settings`}>
        {[...user.username][0]?.toUpperCase()}
      </Dialog.Trigger>
      <Dialog.Portal>
        <Dialog.Overlay className="sheet-scrim" />
        <Dialog.Content className="account-sheet" aria-describedby={undefined}
          onOpenAutoFocus={(event) => {
            event.preventDefault()
            heading.current?.focus()
          }}
          onCloseAutoFocus={(event) => {
            // Close the sheet first so the palette can restore focus to the avatar.
            if (launchPalette.current && openPalette) {
              launchPalette.current = false
              event.preventDefault()
              trigger.current?.focus()
              openPalette()
              return
            }
            if (!openOn || openOn === entry) return
            setOpenOn(null)
            event.preventDefault()
            if (document.activeElement === document.body) document.getElementById('content')?.focus()
          }}>
          <span className="account-grab" aria-hidden="true" />
          <div className="sheet-head">
            <Dialog.Title ref={heading} tabIndex={-1}>
              <span className="avatar" aria-hidden="true">{[...user.username][0]?.toUpperCase()}</span>
              <span>{user.username}<small>@{user.username}</small></span>
            </Dialog.Title>
            <Dialog.Close className="icon-btn" aria-label="Close"><CloseIcon size={18} /></Dialog.Close>
          </div>
          {openPalette && (
            <Dialog.Close className="menu-item" onClick={() => { launchPalette.current = true }}>
              Command palette
            </Dialog.Close>
          )}
          {children}
          <fieldset>
            <legend className="menu-label">Appearance</legend>
            {OPTIONS.map(({ value, label, Icon }) => (
              <label className="menu-item" key={value}>
                <Icon size={16} /> {label}
                <input type="radio" name="appearance" checked={choice === value} onChange={() => update.mutate({ appearance: value })} />
              </label>
            ))}
          </fieldset>
          <SafeModeSwitch />
          {footer}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
