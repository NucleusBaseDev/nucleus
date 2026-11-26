import { QueryClient, useQuery } from '@tanstack/react-query'
import { health } from './client'

export function createQueryClient() {
  return new QueryClient({
    defaultOptions: { queries: { retry: 1, refetchOnWindowFocus: false } },
  })
}

export function useHealth() {
  return useQuery({ queryKey: ['health'], queryFn: ({ signal }) => health(signal) })
}
