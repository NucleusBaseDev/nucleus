import type { ReactNode } from 'react'
import type { MoreAction } from '../../../ui/MoreMenu'
import { CheckPosition } from '../check/CheckPosition'
import type { useIssueSteps } from './useIssueSteps'

type Steps = ReturnType<typeof useIssueSteps>

/** The issue waits for a person: its place among those that wait for the user is shown, if it has one. */
export type Checking = { workspaceId: string; issueId: string }

/** The place in the view the issue was opened from, as "5 of 42"; nothing until it is known. */
export function stepPosition({ place }: Steps, checking?: Checking): ReactNode {
  const inView = place && (place.position ? `${place.position} of ${place.count}` : 'Not in this view')
  return checking ? <CheckPosition {...checking} otherwise={inView} /> : inView
}

/** Why there is no previous or next issue to go to; undefined while there is one. */
export function noStep({ place }: Steps, delta: 1 | -1) {
  if (!place) return 'The list isn’t loaded.'
  if (delta < 0) return place.previous ? undefined : 'This is the first issue.'
  return place.next ? undefined : 'This is the last issue.'
}

/** The previous and next issue for the phone's "⋯" menu, under the issue's place among them. */
export function stepActions(steps: Steps, checking?: Checking): MoreAction[] {
  const position = stepPosition(steps, checking)
  return [
    { label: 'Previous issue', heading: position && <span data-testid="issue-position">{position}</span>, run: () => steps.go(-1), reason: noStep(steps, -1), testId: 'issue-previous' },
    { label: 'Next issue', run: () => steps.go(1), reason: noStep(steps, 1), testId: 'issue-next' },
  ]
}
