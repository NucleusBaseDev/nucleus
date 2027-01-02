import { useCallback, useRef, useState } from 'react'
import { announce } from '../../ui/announce'

/** Saves one change: null when it went through, else why not. */
export type Save = (change: () => Promise<unknown>, done?: string) => Promise<string | null>

/**
 * Sends the changes of a list one after another, so that each builds on the
 * one before it. `done` is announced; a refusal comes back in the words of
 * `copy`, for the place that shows it.
 */
export function useSaves(copy: (err: unknown) => string): { busy: boolean; save: Save } {
  const [running, setRunning] = useState(0)
  const last = useRef<Promise<unknown>>(Promise.resolve())
  const save = useCallback<Save>((change, done) => {
    setRunning((n) => n + 1)
    const answer = last.current.then(async () => {
      try {
        await change()
        if (done) announce(done)
        return null
      } catch (err) {
        return copy(err)
      } finally {
        setRunning((n) => n - 1)
      }
    })
    last.current = answer
    return answer
  }, [copy])
  return { busy: running > 0, save }
}
