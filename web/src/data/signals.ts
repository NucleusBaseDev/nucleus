// How a data class tells the screens about its local state (what isn't in the
// query cache): a version that moves on with each change, and events such as
// a refusal to announce.

export class Signals<Event> {
  private readonly listeners = new Set<() => void>()
  private readonly eventListeners = new Set<(e: Event) => void>()
  private version = 0

  subscribe(fn: () => void) {
    this.listeners.add(fn)
    return () => {
      this.listeners.delete(fn)
    }
  }
  snapshot() {
    return this.version
  }
  notify() {
    this.version++
    for (const l of this.listeners) l()
  }
  onEvent(fn: (e: Event) => void) {
    this.eventListeners.add(fn)
    return () => {
      this.eventListeners.delete(fn)
    }
  }
  emit(e: Event) {
    for (const l of this.eventListeners) l(e)
  }
}
