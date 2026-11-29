import { useRouterState } from '@tanstack/react-router'
import { Dialog } from 'radix-ui'
import { useState, type ReactNode } from 'react'
import { CloseIcon, MenuIcon } from './icons'
import { Lockup } from './Logo'
import { PanelToggle } from './PanelToggle'
import { usePanelShortcut } from './shortcuts'
import { useIsPhone } from './useIsPhone'
import './frame.css'

/**
 * The desktop frame (DESIGN Frame & navigation): the floating rail beside
 * the content box, inset by the frame margin. Below 600 px the content box
 * fills the screen and the rail opens as a sheet from the header's menu
 * button; the sheet closes when a choice in it navigates.
 */
export function AppFrame({ rail, header, children }: { rail: ReactNode; header?: ReactNode; children: ReactNode }) {
  const phone = useIsPhone()
  const path = useRouterState({ select: (s) => s.location.pathname })
  // The sheet is open for the screen it was opened on: navigating closes it.
  const [openOn, setOpenOn] = useState<string | null>(null)
  const [railVisible, setRailVisible] = useState(true)
  usePanelShortcut('l', () => phone ? setOpenOn((v) => v === path ? null : path) : setRailVisible((v) => !v))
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
                  if (openOn === null || openOn === path) return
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
        </header>
        <main className="content-box" id="content" tabIndex={-1}>
          {children}
        </main>
      </div>
    )
  }

  return (
    <div className="frame" data-rail-hidden={!railVisible || undefined}>
      <a className="skip-link" href="#content">
        Skip to content
      </a>
      <nav className="rail" aria-label="Workspace" hidden={!railVisible}>
        <div className="rail-body">{rail}</div>
      </nav>
      <main className="content-box" id="content" tabIndex={-1}>
        {/* A zero-height anchor that keeps the toggle at the box's top left while it scrolls. */}
        <div className="frame-corner">
          <PanelToggle side="left" className="frame-rail-toggle" shown={railVisible} onToggle={() => setRailVisible((v) => !v)} />
        </div>
        {children}
      </main>
    </div>
  )
}
