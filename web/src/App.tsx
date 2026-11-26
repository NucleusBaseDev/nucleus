import { QueryClientProvider } from '@tanstack/react-query'
import { RouterProvider } from '@tanstack/react-router'
import { useState } from 'react'
import { createQueryClient } from './data/queries'
import { createAppRouter } from './router'

export function App({ router }: { router?: ReturnType<typeof createAppRouter> }) {
  const [queryClient] = useState(createQueryClient)
  const [appRouter] = useState(() => router ?? createAppRouter())
  return (
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={appRouter} />
    </QueryClientProvider>
  )
}
