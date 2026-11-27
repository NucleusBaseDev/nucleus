import { QueryClientProvider, type QueryClient } from '@tanstack/react-query'
import { RouterProvider, type RouterHistory } from '@tanstack/react-router'
import { MotionConfig } from 'motion/react'
import { useEffect, useState } from 'react'
import { onUnauthenticated } from './data/client'
import { createQueryClient, forgetSession } from './data/queries'
import { createAppRouter } from './router'
import { Announcer } from './ui/Announcer'

export function App({ history, queryClient }: { history?: RouterHistory; queryClient?: QueryClient }) {
  const [qc] = useState(() => queryClient ?? createQueryClient())
  const [router] = useState(() => createAppRouter(qc, history))
  // An expired or revoked session: forget everything, back to the login.
  useEffect(() => {
    onUnauthenticated(() => {
      forgetSession(qc)
      if (router.state.location.pathname !== '/login') void router.navigate({ to: '/login' })
    })
    return () => onUnauthenticated(undefined)
  }, [qc, router])
  return (
    <QueryClientProvider client={qc}>
      <MotionConfig reducedMotion="user">
        <RouterProvider router={router} />
        <Announcer />
      </MotionConfig>
    </QueryClientProvider>
  )
}
