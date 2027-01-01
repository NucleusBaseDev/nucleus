import { useRouterState } from '@tanstack/react-router'
import type { ReactNode } from 'react'
import { useNeedsYou } from '../../../data/todayHooks'

/**
 * Where an issue stands among those that wait for the user: "1 of 2 to check",
 * and "1 left to check" on the one that an Accept opened. `otherwise`: it isn't
 * one of them, such as one assigned to someone else.
 */
export function CheckPosition({ workspaceId, issueId, otherwise }: { workspaceId: string; issueId: string; otherwise: ReactNode }) {
  const needs = useNeedsYou(workspaceId)
  const afterAccept = useRouterState({ select: (s) => s.location.state.afterAccept })
  const at = needs?.items.findIndex((i) => i.issue.id === issueId) ?? -1
  if (!needs || at < 0) return otherwise
  return afterAccept ? `${needs.count} left to check` : `${at + 1} of ${needs.count} to check`
}
