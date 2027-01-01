import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { placeTip, watchDates, type Tip } from './dateTipWatch'
import styles from './DateTip.module.css'

/**
 * The full date of a DateText, on hover, keyboard focus or a long press (DESIGN
 * Tooltip). The app has one for all its dates, so a long list doesn't carry a
 * tooltip in each row. Screen readers have the full date in the text already.
 */
export function DateTip() {
  const [tip, setTip] = useState<Tip | null>(null)
  const box = useRef<HTMLDivElement>(null)
  useEffect(() => watchDates(setTip, () => box.current), [])
  useLayoutEffect(() => {
    if (tip && box.current) placeTip(box.current, tip.date)
  }, [tip])
  if (!tip) return null
  return createPortal(
    <div ref={box} className={styles.tip} role="tooltip" aria-hidden="true" data-testid="date-tip">
      {tip.date.dataset.fullDate}
    </div>,
    document.body,
  )
}
