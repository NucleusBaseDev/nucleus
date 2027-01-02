import { useRouterState } from '@tanstack/react-router'
import { Dialog } from 'radix-ui'
import { useEffect, useMemo, useRef, useState, type ComponentType, type ReactNode, type RefObject } from 'react'
import { IconButton } from './Button'
import { CopyByHand } from './CopyByHand'
import { CloseIcon, MenuIcon } from './icons'
import { Lockup } from './Logo'
import { MessageHost } from './MessageHost'
import { contentBox } from './contentBox'
import { PanelToggle } from './PanelToggle'
import { PhoneHeaderContext } from './phoneHeader'
import { useCommands } from './commands/registry'
import { TopBarContext } from './topBar'
import { useIsPhone } from './useIsPhone'
import { usePanelShown } from './usePanelShown'
import dialog from './dialog.module.css'
import srOnly from './srOnly.module.css'
import styles from './AppFrame.module.css'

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
    if (railVisible && document.querySelector('nav[data-rail]')?.contains(document.activeElement)) {
      document.querySelector<HTMLButtonElement>('[data-testid="navigation-panel-toggle"]')?.focus()
    }
    setRailVisible(!railVisible)
  }
  useCommands({ 'nav.toggle': () => (phone ? setOpenOn(path) : toggleRail()) })
  const [start, setStart] = useState<HTMLDivElement | null>(null)
  const [end, setEnd] = useState<HTMLDivElement | null>(null)
  const [side, setSide] = useState<HTMLDivElement | null>(null)
  const [banner, setBanner] = useState<HTMLDivElement | null>(null)
  const topBar = useMemo(() => ({ start, end, side, banner }), [start, end, side, banner])
  const [phoneBack, setPhoneBack] = useState<HTMLDivElement | null>(null)
  const [phoneTitle, setPhoneTitle] = useState<HTMLDivElement | null>(null)
  const phoneHeader = useMemo(() => ({ back: phoneBack, title: phoneTitle }), [phoneBack, phoneTitle])
  const strip = useRef<HTMLDivElement>(null)
  useStripRoom(strip, phone)
  const open = openOn === path
  const setOpen = (o: boolean) => setOpenOn(o ? path : null)

  if (phone) {
    return (
      <div className={`${styles.appFrame} ${styles.phoneFrame}`} data-testid="frame-phone">
        <a className={styles.skipLink} href="#content">
          Skip to content
        </a>
        <header className={styles.phoneHeader} data-testid="phone-header">
          <div className={styles.phoneBack} ref={setPhoneBack} />
          <Dialog.Root open={open} onOpenChange={setOpen}>
            <Dialog.Trigger asChild>
              <IconButton aria-label="Open navigation" data-testid="open-rail">
                <MenuIcon size={18} />
              </IconButton>
            </Dialog.Trigger>
            <Dialog.Portal>
              <Dialog.Overlay className={dialog.scrim} />
              <Dialog.Content
                className={`${styles.railPanel} ${styles.railSheet}`}
                data-rail=""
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
                  if (!active || active === document.body) contentBox()?.focus()
                }}
              >
                <div className={dialog.sheetHead}>
                  <Dialog.Title className={srOnly.srOnly}>Navigation</Dialog.Title>
                  <span className={styles.sheetGrab} aria-hidden="true" />
                  <Dialog.Close asChild>
                    <IconButton aria-label="Close">
                      <CloseIcon size={18} />
                    </IconButton>
                  </Dialog.Close>
                </div>
                <nav aria-label="Workspace" className={styles.railBody}>
                  {rail}
                </nav>
              </Dialog.Content>
            </Dialog.Portal>
          </Dialog.Root>
          <div className={styles.phoneTitle} data-phone-title="" ref={setPhoneTitle} />
          <span className={styles.phoneBrand}>
            <Lockup size={20} />
          </span>
          {header}
          {account}
        </header>
        <main className={styles.contentBox} data-content-box="" id="content" tabIndex={-1}>
          <PhoneHeaderContext.Provider value={phoneHeader}>{children}</PhoneHeaderContext.Provider>
        </main>
        <div className={styles.messagePlace}><MessageHost /></div>
        <CopyByHand />
        <Navigation openDrawer={(from) => {
          alternateOpener.current = from
          setOpen(true)
        }} />
      </div>
    )
  }

  return (
    <div className={styles.appFrame} data-rail-hidden={!railVisible || undefined}>
      <a className={styles.skipLink} href="#content">
        Skip to content
      </a>
      <nav className={styles.railPanel} data-rail="" aria-label="Workspace" inert={!railVisible}>
        <div className={styles.railBody}>{rail}</div>
      </nav>
      <main className={styles.contentBox} data-content-box="" id="content" tabIndex={-1}>
        {/* A slim bar across the top of the box, above the strip (an AI page's banner); empty otherwise. */}
        <div className={styles.topBanner} ref={setBanner} />
        {/* The top strip, kept at the top while the box scrolls: the screen fills it (ui/ScreenHeader, ui/ItemHeader). */}
        <div className={styles.topBar} data-top-bar="" data-testid="top-bar" ref={strip}>
          <div className={styles.topBarRow}>
            <PanelToggle side="left" className={styles.railToggle} shown={railVisible} onToggle={toggleRail} />
            {header}
            <div className={styles.topBarStart} data-testid="top-bar-start" ref={setStart} />
            <div className={styles.topBarEnd} data-testid="top-bar-end" ref={setEnd} />
            <div className={styles.topBarSide} data-testid="top-bar-side" ref={setSide} />
          </div>
        </div>
        <TopBarContext.Provider value={topBar}>{children}</TopBarContext.Provider>
      </main>
      <div className={styles.messagePlace}><MessageHost /></div>
      <CopyByHand />
    </div>
  )
}

/**
 * Keeps what takes the focus, or is scrolled to, below the strip: its height,
 * which grows where its buttons take a line of their own, becomes the content
 * box's --strip-room.
 */
function useStripRoom(strip: RefObject<HTMLDivElement | null>, phone: boolean) {
  useEffect(() => {
    const el = strip.current
    if (!el || typeof ResizeObserver === 'undefined') return
    const observer = new ResizeObserver(() => el.parentElement!.style.setProperty('--strip-room', `${el.offsetHeight}px`))
    observer.observe(el)
    return () => observer.disconnect()
  }, [strip, phone])
}
