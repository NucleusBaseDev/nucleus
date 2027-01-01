import { useNavigate, useRouterState } from '@tanstack/react-router'

/** Goes back to the Today that the issue was opened from; undefined when it was opened from elsewhere. */
export function useBackToToday(orgId: string): (() => void) | undefined {
  const navigate = useNavigate()
  const fromToday = useRouterState({ select: (s) => s.location.state.fromToday })
  if (!fromToday) return undefined
  const { wsId, start } = fromToday
  const state = { goesBack: true } as const
  return () => void (start ? navigate({ to: '/o/$orgId', params: { orgId }, state }) : navigate({ to: '/o/$orgId/w/$wsId/today', params: { orgId, wsId }, state }))
}
