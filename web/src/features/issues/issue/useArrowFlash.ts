import { useEffect, useRef, useState } from 'react'

/** The previous or next arrow lights up for a moment when its key is pressed. */
export function useArrowFlash() {
  const [flash, setFlash] = useState<1 | -1>()
  const timer = useRef<ReturnType<typeof setTimeout> | undefined>(undefined)
  useEffect(() => () => clearTimeout(timer.current), [])
  const flashArrow = (direction: 1 | -1) => {
    clearTimeout(timer.current)
    setFlash(direction)
    timer.current = setTimeout(() => setFlash(undefined), 300)
  }
  return { flash, flashArrow }
}
