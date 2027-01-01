import { useSyncExternalStore } from 'react'
import { showMessage } from './showMessage'

let refused: string | null = null
let closeMessage = () => {}
const listeners = new Set<() => void>()

function setRefused(line: string | null) {
  refused = line
  for (const l of listeners) l()
}

/** Copies a line of ui/agentLine.ts and says so. Where the browser refuses, the line is shown to copy by hand (ui/CopyByHand.tsx). */
export async function copyForAgent(line: string) {
  try {
    // Without https there is no clipboard at all.
    await navigator.clipboard.writeText(line)
  } catch {
    // An earlier copy's message would say that this one worked.
    closeMessage()
    setRefused(line)
    return
  }
  closeMessage = showMessage({ text: 'Copied for your agent' })
}

export const closeCopyByHand = () => setRefused(null)

/** The line the browser refused to copy, until it is closed. */
export const useRefusedCopy = () =>
  useSyncExternalStore(
    (l) => {
      listeners.add(l)
      return () => listeners.delete(l)
    },
    () => refused,
  )
