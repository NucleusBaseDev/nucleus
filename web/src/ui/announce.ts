/**
 * The one announcer service (Conventions: Live regions). Every aria-live
 * message goes through announce(); <Announcer/> (ui/Announcer.tsx) is
 * mounted once in App and renders the live regions.
 */
export type Politeness = 'polite' | 'assertive'
type Listener = (text: string, politeness: Politeness) => void

let listener: Listener | undefined
let queued: { text: string; politeness: Politeness }[] = []

export function announce(text: string, politeness: Politeness = 'polite') {
  if (listener) listener(text, politeness)
  else queued.push({ text, politeness })
}

/** Connects the live regions; returns the disconnect. */
export function subscribeAnnouncer(l: Listener) {
  listener = l
  const q = queued
  queued = []
  for (const m of q) l(m.text, m.politeness)
  return () => {
    if (listener === l) listener = undefined
  }
}
