// Only an untouched document's first session read may trigger an unattended
// upgrade. A draft can outlive focus, or be restored after a refused write.
let startup = true
let pending = false
let writes = 0
const listeners = new Set<() => void>()

export function watchStartup() {
  const events = ['pointerdown', 'keydown', 'input', 'change', 'click', 'submit', 'drop', 'paste']
  const interacted = () => {
    startup = false
    for (const event of events) document.removeEventListener(event, interacted, true)
  }
  for (const event of events) document.addEventListener(event, interacted, true)
}

export function offerUpgrade(initialSession: boolean) {
  startup &&= initialSession
  pending = true
  notify()
}

export function automaticUpgrade() {
  return startup && pending && !writes
}

export function subscribeUpgrade(listener: () => void) {
  listeners.add(listener)
  return () => { listeners.delete(listener) }
}

export function upgradeState() {
  return !pending ? 'current' : writes ? 'writing' : 'ready'
}

function notify() {
  for (const listener of listeners) listener()
}

// Includes raw uploads and direct mutations such as comments and sign-out.
// Queue adoption, durable deletes and session cleanup have their own barrier.
export async function trackWrite<T>(write: () => Promise<T>) {
  startup = false
  writes++
  notify()
  try { return await write() } finally {
    writes--
    notify()
  }
}
