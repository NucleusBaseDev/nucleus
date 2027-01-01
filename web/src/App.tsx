import { QueryClientProvider, type QueryClient } from '@tanstack/react-query'
import { RouterProvider, type RouterHistory } from '@tanstack/react-router'
import { MotionConfig } from 'motion/react'
import { useEffect, useState, useSyncExternalStore } from 'react'
import { Button } from './ui/Button'
import { automaticUpgrade, subscribeUpgrade, upgradeState } from './data/build'
import { canWrite } from './data/epoch'
import { onUnauthenticated } from './data/client'
import { useKb } from './data/kbHooks'
import { createQueryClient, forgetSession, useSession } from './data/queries'
import { createAppRouter } from './router'
import { safeDestination } from './features/auth/destination'
import { Announcer } from './ui/Announcer'
import { DateTip } from './ui/DateTip'
import { dismissMessage, viewChanged } from './ui/showMessage'
import notice from './ui/notice.module.css'
import styles from './App.module.css'

export function App({ history, queryClient }: { history?: RouterHistory; queryClient?: QueryClient }) {
  const [qc] = useState(() => queryClient ?? createQueryClient())
  const [router] = useState(() => createAppRouter(qc, history))
  // An expired or revoked session: forget everything, back to the login.
  useEffect(() => {
    onUnauthenticated(() => {
      forgetSession(qc)
      dismissMessage()
      if (router.state.location.pathname !== '/login') void router.navigate({ to: '/login', search: { redirect: safeDestination(router.state.location.href) } })
    })
    return () => onUnauthenticated(undefined)
  }, [qc, router])
  // A message about the last action belongs to the view it was shown in.
  useEffect(() => router.subscribe('onBeforeNavigate', (e) => {
    if (e.pathChanged) viewChanged()
  }), [router])
  return (
    <QueryClientProvider client={qc}>
      <NavigationFocus />
      <ProtectOutstandingCommands />
      <UpgradeNotice />
      <MotionConfig reducedMotion="user">
        <RouterProvider router={router} />
        <Announcer />
        <DateTip />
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

function NavigationFocus() {
  useEffect(() => {
    const root = document.documentElement
    const clear = () => root.removeAttribute('data-navigation-focus')
    const keyboard = (event: KeyboardEvent) => {
      root.toggleAttribute('data-navigation-focus', ['Tab', 'ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight'].includes(event.key))
    }
    document.addEventListener('pointerdown', clear, true)
    document.addEventListener('keydown', keyboard, true)
    return () => {
      clear()
      document.removeEventListener('pointerdown', clear, true)
      document.removeEventListener('keydown', keyboard, true)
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
    <div className={`${notice.notice} ${styles.buildNotice}`} data-testid="build-notice" role="status">
      <span>
        {attempt > 0
          ? 'Reload paused to check for pending saves. Save your drafts, then choose Reload again.'
          : 'Nucleus has an update. Save your drafts before reloading.'}
      </span>
      <Button kind="main" size="small" busy={writing} disabled={ready?.version !== version} onClick={reload}>Reload</Button>
    </div>
  )
}
