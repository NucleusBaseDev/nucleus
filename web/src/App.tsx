import { QueryClientProvider, type QueryClient } from '@tanstack/react-query'
import { RouterProvider, type RouterHistory } from '@tanstack/react-router'
import { MotionConfig } from 'motion/react'
import { useEffect, useState } from 'react'
import { onUnauthenticated } from './data/client'
import { useKb } from './data/kbHooks'
import { usePointerFocus } from './data/preferences'
import { createQueryClient, forgetSession, useSession } from './data/queries'
import { createAppRouter } from './router'
import { safeDestination } from './features/auth/destination'
import { FocusDot } from './ui/FocusDot'
import { Announcer } from './ui/Announcer'

export function App({ history, queryClient }: { history?: RouterHistory; queryClient?: QueryClient }) {
  const [qc] = useState(() => queryClient ?? createQueryClient())
  const [router] = useState(() => createAppRouter(qc, history))
  // An expired or revoked session: forget everything, back to the login.
  useEffect(() => {
    onUnauthenticated(() => {
      forgetSession(qc)
      if (router.state.location.pathname !== '/login') void router.navigate({ to: '/login', search: { redirect: safeDestination(router.state.location.href) } })
    })
    return () => onUnauthenticated(undefined)
  }, [qc, router])
  return (
    <QueryClientProvider client={qc}>
      <PreferenceFocus />
      <ProtectOutstandingCommands />
      <FocusDot />
      <MotionConfig reducedMotion="user">
        <RouterProvider router={router} />
        <Announcer />
      </MotionConfig>
    </QueryClientProvider>
  )
}

function ProtectOutstandingCommands() {
  const kb = useKb()
  useEffect(() => {
    const protect = () => kb.queue.protectTarget('')
    const beforeUnload = (event: BeforeUnloadEvent) => {
      if (!protect()) { event.preventDefault(); event.returnValue = true }
    }
    window.addEventListener('beforeunload', beforeUnload)
    window.addEventListener('pagehide', protect)
    return () => {
      window.removeEventListener('beforeunload', beforeUnload)
      window.removeEventListener('pagehide', protect)
    }
  }, [kb])
  return null
}

function PreferenceFocus() {
  const session = useSession()
  const preference = usePointerFocus(session.data?.user?.id)
  useEffect(() => {
    document.documentElement.dataset.pointerFocus = !preference.isError && preference.data?.enabled ? 'on' : 'off'
    return () => { delete document.documentElement.dataset.pointerFocus }
  }, [preference.data?.enabled, preference.isError, session.data?.user?.id])
  useEffect(() => {
    let pointerTarget: EventTarget | null = null
    let timer: ReturnType<typeof setTimeout> | undefined
    const clearFocus = () => { delete document.documentElement.dataset.pointerFocused }
    const markPointerFocus = () => {
      document.documentElement.dataset.pointerFocused = 'true'
      document.documentElement.dataset.inputModality = 'pointer'
    }
    const pointer = (event: PointerEvent) => {
      pointerTarget = event.target
      if (pointerTarget instanceof Element && (pointerTarget === document.activeElement || document.activeElement?.contains(pointerTarget))) {
        markPointerFocus()
      }
      clearTimeout(timer)
      timer = setTimeout(() => { pointerTarget = null }, 0)
    }
    const focus = (event: FocusEvent) => {
      clearFocus()
      if (pointerTarget instanceof Element && event.target instanceof Element &&
          (pointerTarget === event.target || pointerTarget.contains(event.target) || event.target.contains(pointerTarget))) {
        markPointerFocus()
      }
    }
    const keyboard = () => {
      pointerTarget = null
      clearFocus()
      document.documentElement.dataset.inputModality = 'keyboard'
    }
    document.addEventListener('pointerdown', pointer, true)
    document.addEventListener('focusin', focus, true)
    document.addEventListener('keydown', keyboard, true)
    return () => {
      clearTimeout(timer)
      clearFocus()
      document.removeEventListener('pointerdown', pointer, true)
      document.removeEventListener('focusin', focus, true)
      document.removeEventListener('keydown', keyboard, true)
      delete document.documentElement.dataset.inputModality
    }
  }, [])
  return null
}
