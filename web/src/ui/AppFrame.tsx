import { useRouterState } from '@tanstack/react-router'
import { Dialog } from 'radix-ui'
import { useMemo, useRef, useState, type ComponentType, type ReactNode } from 'react'
import { CloseIcon, MenuIcon } from './icons'
import { Lockup } from './Logo'
import { PanelToggle } from './PanelToggle'
import { useCommands } from './commands/registry'
import { TopBarContext } from './topBar'
import { useIsPhone } from './useIsPhone'
import { usePanelShown } from './usePanelShown'
import './frame.css'

/**
 * The desktop frame (DESIGN Frame & navigation): the floating rail beside
 * the content box, inset by the frame margin. Below 600 px the content box
 * fills the screen and the rail opens as a sheet from the header's menu
 * button; the sheet closes when a choice in it navigates.
 */
export function AppFrame({ rail, header, account, navigation: Navigation, children }: {
  rail: ReactNode
  header?: ReactNode
  account: ReactNode
  navigation: ComponentType<{ openDrawer: (from: HTMLButtonElement) => void }>
  children: ReactNode
}) {
  const phone = useIsPhone()
  const alternateOpener = useRef<HTMLButtonElement | null>(null)
  // The history entry (not the path), so coming back to a screen it was
  // opened on, through a new navigation, does not open it again.
  const path = useRouterState({ select: (s) => s.location.state.__TSR_key ?? s.location.pathname })
  // The sheet is open for the screen it was opened on: navigating closes it.
  const [openOn, setOpenOn] = useState<string | null>(null)
  const [railVisible, setRailVisible] = usePanelShown('navigation')
  // On the phone [ only opens the sheet: once open, the dialog owns the keys and Esc closes it.
  const toggleRail = () => {
    if (railVisible && document.querySelector('.frame > .rail')?.contains(document.activeElement)) {
      document.querySelector<HTMLButtonElement>('.frame-rail-toggle')?.focus()
    }
    setRailVisible(!railVisible)
  }
  useCommands({ 'nav.toggle': () => (phone ? setOpenOn(path) : toggleRail()) })
  const [start, setStart] = useState<HTMLDivElement | null>(null)
  const [end, setEnd] = useState<HTMLDivElement | null>(null)
  const [side, setSide] = useState<HTMLDivElement | null>(null)
  const [banner, setBanner] = useState<HTMLDivElement | null>(null)
  const topBar = useMemo(() => ({ start, end, side, banner }), [start, end, side, banner])
  const open = openOn === path
  const setOpen = (o: boolean) => setOpenOn(o ? path : null)

  if (phone) {
    return (
      <div className="frame frame-phone">
        <a className="skip-link" href="#content">
          Skip to content
        </a>
        <header className="phone-header">
          <Dialog.Root open={open} onOpenChange={setOpen}>
            <Dialog.Trigger className="icon-btn" aria-label="Open navigation" data-testid="open-rail">
              <MenuIcon size={18} />
            </Dialog.Trigger>
            <Dialog.Portal>
              <Dialog.Overlay className="sheet-scrim" />
              <Dialog.Content
                className="sheet rail"
                aria-describedby={undefined}
                // Closed by navigating: focus stays where the new screen put it (a new page's title), else the content.
                onCloseAutoFocus={(e) => {
                  const opener = alternateOpener.current
                  alternateOpener.current = null
                  if (openOn === null || openOn === path) {
                    if (opener?.isConnected) {
                      e.preventDefault()
                      opener.focus()
                    }
                    return
                  }
                  setOpenOn(null)
                  e.preventDefault()
                  const active = document.activeElement
                  if (!active || active === document.body) document.getElementById('content')?.focus()
                }}
              >
                <div className="sheet-head">
                  <Dialog.Title className="sr-only">Navigation</Dialog.Title>
                  <span className="sheet-grab" aria-hidden="true" />
                  <Dialog.Close className="icon-btn" aria-label="Close">
                    <CloseIcon size={18} />
                  </Dialog.Close>
                </div>
                <nav aria-label="Workspace" className="rail-body">
                  {rail}
                </nav>
              </Dialog.Content>
            </Dialog.Portal>
          </Dialog.Root>
          <span className="phone-brand">
            <Lockup size={20} />
          </span>
          {header}
          {account}
        </header>
        <main className="content-box" id="content" tabIndex={-1}>
          {children}
        </main>
        <Navigation openDrawer={(from) => {
          alternateOpener.current = from
          setOpen(true)
        }} />
      </div>
    )
  }

  return (
    <div className="frame" data-rail-hidden={!railVisible || undefined}>
      <a className="skip-link" href="#content">
        Skip to content
      </a>
      <nav className="rail" aria-label="Workspace" inert={!railVisible}>
        <div className="rail-body">{rail}</div>
      </nav>
      <main className="content-box" id="content" tabIndex={-1}>
        {/* A slim bar across the top of the box, above the row (an AI page's banner); empty otherwise. */}
        <div className="top-banner" ref={setBanner} />
        {/* One row, kept at the top while the box scrolls: the screen fills it (ui/topBar). */}
        <div className="top-bar">
          <div className="top-bar-row">
            <PanelToggle side="left" className="frame-rail-toggle" shown={railVisible} onToggle={toggleRail} />
            {header}
            <div className="top-bar-start" ref={setStart} />
            <div className="top-bar-end" ref={setEnd} />
            <div className="top-bar-side" ref={setSide} />
          </div>
        </div>
        <TopBarContext.Provider value={topBar}>{children}</TopBarContext.Provider>
      </main>
    </div>
  )
}
