import { useLayoutEffect, useRef } from 'react'

/** Opening an issue (and J/K): the view starts at the top with focus on the title, whose ref this returns. */
export function useFocusOnOpen(issueId: string) {
  const heading = useRef<HTMLHeadingElement>(null)
  useLayoutEffect(() => {
    const box = document.getElementById('content')
    if (box) box.scrollTop = 0
    heading.current?.focus({ preventScroll: true })
  }, [issueId])
  return heading
}
