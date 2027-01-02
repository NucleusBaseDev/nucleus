import { useRouterState } from '@tanstack/react-router'
import { Dialog } from 'radix-ui'
import { useEffect, useMemo, useRef, useState, type ComponentType, type ReactNode, type RefObject } from 'react'
import { flushSync } from 'react-dom'
import { IconButton } from './Button'
import { classes } from './classes'
import { CopyByHand } from './CopyByHand'
import { CloseIcon, MenuIcon } from './icons'
import { useKeyboardView } from './keyboardView'
import { MessageHost } from './MessageHost'
import { contentBox } from './contentBox'
import { PanelToggle } from './PanelToggle'
import { PhoneHeaderContext } from './phoneHeader'
import { LeaveRailContext, PhoneMenuContext } from './phoneMenu'
import { useCommands } from './commands/registry'
import { TopBarContext } from './topBar'
import { useHoldPlace } from './useHoldPlace'
import { useIsPhone } from './useIsPhone'
import { useModalPanel } from './useModalPanel'
import { usePanelShown } from './usePanelShown'
import dialog from './dialog.module.css'
import srOnly from './srOnly.module.css'
import styles from './AppFrame.module.css'

/**
 * The frame around every screen (DESIGN Frame & navigation). On a wide screen:
 * the floating rail beside the content box, inset by the frame margin. On a
 * tablet the rail opens over the content instead. On the phone the content box
 * fills the screen under one header row, which the screens fill
 * (ui/phoneHeader.ts), and the rail opens as a sheet from its Menu button.
 * What opens over the content closes when a choice in it navigates.
 *
 * The content box and the screen in it are the same elements at every width, so
 * that turning a phone or resizing the window keeps what is being typed.
 */
export function AppFrame({ rail, header, navigation: Navigation, children }: {
  rail: ReactNode
  /** The tile of the top strip. The phone has it in its menu. */
  header?: ReactNode
  /** The phone's tab bar, and what was opened from it. It draws the bar only where it is `shown`. */
  navigation: ComponentType<{ shown: boolean; openDrawer: (from: HTMLButtonElement) => void }>
  children: ReactNode
}) {
  const phone = useIsPhone()
  // The history entry (not the path), so coming back to a screen it was
  // opened on, through a new navigation, does not open it again.
  const path = useRouterState({ select: (s) => s.location.state.__TSR_key ?? s.location.pathname })
  // The phone's sheet is open for the screen it was opened on: navigating closes it.
  const [openOn, setOpenOn] = useState<string | null>(null)
  if (!phone && openOn !== null) setOpenOn(null)
  const [railShown, setRailShown, railOver] = usePanelShown('navigation', path)
  const toggleRail = () => {
    if (railShown && document.querySelector('[data-rail]')?.contains(document.activeElement)) stripToggle()?.focus()
    setRailShown(!railShown)
  }
  // [ only opens the phone's sheet and a tablet's rail: once open, they own the keys and Esc closes them.
  useCommands({ 'nav.toggle': () => (phone ? setOpenOn(path) : toggleRail()) })
  const [start, setStart] = useState<HTMLDivElement | null>(null)
  const [end, setEnd] = useState<HTMLDivElement | null>(null)
  const [side, setSide] = useState<HTMLDivElement | null>(null)
  const [banner, setBanner] = useState<HTMLDivElement | null>(null)
  const topBar = useMemo(() => ({ start, end, side, banner }), [start, end, side, banner])
  const [back, setBack] = useState<HTMLDivElement | null>(null)
  const [title, setTitle] = useState<HTMLDivElement | null>(null)
  const [actions, setActions] = useState<HTMLDivElement | null>(null)
  const phoneRow = useMemo(() => ({ back, title, actions }), [back, title, actions])
  const strip = useRef<HTMLDivElement>(null)
  useStripRoom(strip, phone)
  const box = useRef<HTMLElement>(null)
  useHoldPlace(box)
  // Projects in the tab bar opens the phone's menu too.
  const opener = useRef<HTMLButtonElement | null>(null)
  const view = useKeyboardView()
  const keyboard = phone ? view : undefined

  return (
    <div
      className={classes(styles.appFrame, phone && styles.phoneFrame)}
      data-app-frame=""
      data-testid={phone ? 'frame-phone' : undefined}
      data-rail-hidden={(!phone && !railShown) || undefined}
      data-rail-over={(!phone && railOver) || undefined}
      data-keyboard={keyboard && ''}
      style={keyboard && { height: keyboard.height, top: keyboard.top }}
    >
      <a className={styles.skipLink} href="#content">
        Skip to content
      </a>
      {phone ? (
        <header className={styles.phoneHeader} data-phone-header="" data-testid="phone-header">
          <div className={styles.phoneBack} ref={setBack} />
          <PhoneMenu rail={rail} open={openOn === path} onOpen={(open) => setOpenOn(open ? path : null)} here={openOn === null || openOn === path} openerRef={opener} />
          <div className={styles.phoneTitle} data-phone-title="" ref={setTitle} />
          <div className={styles.phoneActions} data-testid="phone-actions" ref={setActions} />
        </header>
      ) : (
        <Rail shown={railShown} over={railOver} onHide={() => setRailShown(false)}>{rail}</Rail>
      )}
      <main key="content" className={styles.contentBox} data-content-box="" id="content" tabIndex={-1} ref={box}>
        {/* A slim bar across the top of the box, above the strip (an AI page's banner); empty otherwise. */}
        {!phone && <div key="banner" className={styles.topBanner} ref={setBanner} />}
        {/* The top strip, kept at the top while the box scrolls: the screen fills it (ui/ScreenHeader, ui/ItemHeader). */}
        {!phone && (
          <div key="strip" className={styles.topBar} data-top-bar="" data-testid="top-bar" ref={strip}>
            <div className={styles.topBarRow}>
              <PanelToggle side="left" className={styles.railToggle} shown={railShown} moved={railOver && railShown} onToggle={toggleRail} />
              {header}
              <div className={styles.topBarStart} data-testid="top-bar-start" ref={setStart} />
              <div className={styles.topBarEnd} data-testid="top-bar-end" ref={setEnd} />
              <div className={styles.topBarSide} data-testid="top-bar-side" ref={setSide} />
            </div>
          </div>
        )}
        <TopBarContext.Provider key="screen" value={phone ? null : topBar}>
          <PhoneHeaderContext.Provider value={phone ? phoneRow : null}>{children}</PhoneHeaderContext.Provider>
        </TopBarContext.Provider>
      </main>
      <div className={styles.messagePlace} data-message-place=""><MessageHost /></div>
      <CopyByHand />
      <Navigation shown={phone} openDrawer={(from) => {
        opener.current = from
        setOpenOn(path)
      }} />
    </div>
  )
}

const stripToggle = () => document.querySelector<HTMLButtonElement>('[data-testid="navigation-panel-toggle"]')

/** The rail beside the content, or `over` it with a scrim behind it: then it has the button that hides it, for it lies over the strip's. */
function Rail({ shown, over, onHide, children }: { shown: boolean; over: boolean; onHide: () => void; children: ReactNode }) {
  const panel = useRef<HTMLDivElement>(null)
  const open = over && shown
  const close = useModalPanel(panel, { open, onClose: onHide, toggle: stripToggle })
  // What comes next finds the rail closed, and the button that shows it with the focus.
  const leave = (then: () => void) => {
    flushSync(close)
    stripToggle()?.focus()
    then()
  }
  return (
    <>
      {open && <div className={dialog.scrim} data-testid="rail-scrim" />}
      <div ref={panel} className={styles.railPanel} data-rail="" inert={!shown} {...(open ? { role: 'dialog', 'aria-modal': true, 'aria-label': 'Navigation' } : {})}>
        {open && <PanelToggle side="left" className={styles.railClose} shown within onToggle={close} />}
        <nav className={styles.railBody} aria-label="Workspace">
          <LeaveRailContext.Provider value={over ? leave : null}>{children}</LeaveRailContext.Provider>
        </nav>
      </div>
    </>
  )
}

/** The phone's Menu button, and the rail as a sheet over the screen. */
function PhoneMenu({ rail, open, onOpen, here, openerRef }: {
  rail: ReactNode
  open: boolean
  onOpen: (open: boolean) => void
  /** The screen the menu was opened on is still the open one. */
  here: boolean
  /** What opened it, where that isn't the Menu button. */
  openerRef: RefObject<HTMLButtonElement | null>
}) {
  const menuButton = useRef<HTMLButtonElement>(null)
  const next = useRef<(() => void) | null>(null)
  const leaveMenu = (then: () => void) => {
    next.current = then
    onOpen(false)
  }
  return (
    <Dialog.Root open={open} onOpenChange={onOpen}>
      <Dialog.Trigger asChild>
        <IconButton ref={menuButton} aria-label="Menu" data-testid="open-rail">
          <MenuIcon size={20} />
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
            e.preventDefault()
            const from = openerRef.current?.isConnected ? openerRef.current : menuButton.current
            const then = next.current
            openerRef.current = null
            next.current = null
            if (here && from?.isConnected) {
              from.focus()
              then?.()
              return
            }
            onOpen(false)
            const active = document.activeElement
            if (!active || active === document.body) contentBox()?.focus()
          }}
        >
          <div className={dialog.sheetHead}>
            <Dialog.Title className={srOnly.srOnly}>Menu</Dialog.Title>
            <Dialog.Close asChild>
              <IconButton aria-label="Close">
                <CloseIcon size={18} />
              </IconButton>
            </Dialog.Close>
          </div>
          <nav aria-label="Workspace" className={styles.railBody}>
            <PhoneMenuContext.Provider value={leaveMenu}>{rail}</PhoneMenuContext.Provider>
          </nav>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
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
