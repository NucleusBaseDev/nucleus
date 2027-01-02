import { useRef, useState } from 'react'

const join = (keys: string[]) => keys.join('\n')

/**
 * The order of a list's rows, shown at once and then saved. Moves made while
 * one is being saved go out together after it. When a save is refused, the
 * rows go back and `onRefused` hears why.
 */
export function useRowOrder(keys: string[], saveOrder: (keys: string[]) => Promise<string | null>, onRefused: (why: string) => void) {
  const [wanted, setWanted] = useState<string[] | null>(null)
  const [saving, setSaving] = useState(false)
  const next = useRef<string[] | null>(null)
  // What was saved has arrived, or someone else has changed the order.
  const [seen, setSeen] = useState(join(keys))
  if (join(keys) !== seen) {
    setSeen(join(keys))
    if (!saving) setWanted(null)
  }
  const shown = wanted && join([...wanted].sort()) === join([...keys].sort()) ? wanted : keys

  const put = async (order: string[]) => {
    setWanted(order)
    next.current = order
    if (saving) return
    setSaving(true)
    while (next.current) {
      const now: string[] = next.current
      next.current = null
      const refused = await saveOrder(now)
      if (refused === null) continue
      next.current = null
      onRefused(refused)
    }
    setSaving(false)
    // The list has what was saved by now, and maybe someone else's order after it.
    setWanted(null)
  }
  return { shown, put }
}
