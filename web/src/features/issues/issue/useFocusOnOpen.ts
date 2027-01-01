import { useLayoutEffect, useRef } from 'react'

/** Opening an issue (and J/K): focus is on the title, whose ref this returns. */
export function useFocusOnOpen(issueId: string) {
  const heading = useRef<HTMLHeadingElement>(null)
  useLayoutEffect(() => {
    heading.current?.focus({ preventScroll: true })
  }, [issueId])
  return heading
}
