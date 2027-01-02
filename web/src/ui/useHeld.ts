import { useState } from 'react'

/** The value, but while `held` the one it had before: so that what the reader is using stays where it is. */
export function useHeld<T>(value: T, held: boolean): T {
  const [last, setLast] = useState(value)
  if (!held && last !== value) setLast(value)
  return held ? last : value
}
