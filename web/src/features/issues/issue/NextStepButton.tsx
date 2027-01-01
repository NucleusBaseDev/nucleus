import { useLayoutEffect, useRef } from 'react'
import { Button } from '../../../ui/Button'
import type { ButtonSize } from '../../../ui/buttonLook'
import { isRepeat } from '../check/isRepeat'
import type { Step } from './nextStep'
import styles from './StatusStep.module.css'

/** What gets the focus when the button goes: the status it stood beside, else the title. */
function beside(issueId: string) {
  const view = document.querySelector(`[data-open-issue="${CSS.escape(issueId)}"]`)
  return view?.querySelector<HTMLElement>('[data-testid="issue-status"]') ?? view?.querySelector<HTMLElement>('#issue-title')
}

/** Moves the issue to its next status. Its words change with the status; the button and its focus stay. */
export function NextStepButton({ issueId, step, size, className, onStep }: { issueId: string; step: Step; size?: ButtonSize; className?: string; onStep: (to: Step['to']) => void }) {
  const button = useRef<HTMLButtonElement>(null)
  useLayoutEffect(() => {
    const el = button.current
    return () => {
      if (!el || el !== document.activeElement) return
      // What takes its place is drawn first. Whoever has taken the focus by then keeps it.
      requestAnimationFrame(() => {
        if (document.activeElement === document.body) beside(issueId)?.focus({ preventScroll: true })
      })
    }
  }, [issueId])
  return (
    <Button
      ref={button}
      size={size}
      className={className}
      onClick={(e) => { if (!isRepeat(e)) onStep(step.to) }}
      // A key held down is one press, too.
      onKeyDown={(e) => { if (e.repeat && e.key === 'Enter') e.preventDefault() }}
      data-testid="next-step"
    >
      <span className={styles.name}>{step.words}</span>
    </Button>
  )
}
