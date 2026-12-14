import { QueryClientProvider, type QueryClient } from '@tanstack/react-query'
import { RouterProvider, type RouterHistory } from '@tanstack/react-router'
import { MotionConfig } from 'motion/react'
import { useEffect, useState, useSyncExternalStore } from 'react'
import { automaticUpgrade, subscribeUpgrade, upgradeState } from './data/build'
import { canWrite } from './data/epoch'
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
      <UpgradeNotice />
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
  // Even accounts without an organization must adopt persisted work before
  // an upgrade can decide that this tab has nothing left to save.
  const userId = useSession().data?.user?.id
  useEffect(() => {
    if (userId) void kb.start(userId)
  }, [kb, userId])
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

function UpgradeNotice() {
  const state = useSyncExternalStore(subscribeUpgrade, upgradeState)
  const userId = useSession().data?.user?.id
  return userId && state !== 'current' ? <PendingUpgrade key={userId} writing={state === 'writing'} /> : null
}

function PendingUpgrade({ writing }: { writing: boolean }) {
  const { queue } = useKb()
  const version = useSyncExternalStore((fn) => queue.subscribe(fn), () => queue.snapshot())
  const [ready, setReady] = useState<{ version: number; stillDrained: () => boolean }>()
  const [attempt, setAttempt] = useState(0)
  useEffect(() => {
    if (writing) return
    return queue.whenDrained((stillDrained) => {
      if (!canWrite() || upgradeState() !== 'ready') return
      if (automaticUpgrade()) window.location.reload()
      else setReady({ version: queue.snapshot(), stillDrained })
    })
  }, [queue, version, writing, attempt])

  // Never schedule a delayed reload on behalf of a click. If new work
  // arrives, the user must choose Reload again once it has settled.
  const reload = () => {
    if (ready?.stillDrained() && upgradeState() === 'ready' && canWrite()) window.location.reload()
    else {
      setReady(undefined)
      setAttempt((n) => n + 1)
    }
  }
  return (
    <div className="notice build-notice" role="status">
      <span>Nucleus has an update. Save your drafts before reloading.</span>
      <button className="btn-small-primary" type="button" disabled={writing || ready?.version !== version} onClick={reload}>Reload</button>
    </div>
  )
}
