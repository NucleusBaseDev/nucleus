/** Why the choices can't be marked as done now, if anything keeps them. */
export function choicesHeldBy({ stale, restoring, unsaved }: { stale: boolean; restoring: boolean; unsaved: boolean }): string | undefined {
  if (stale) return 'A newer version waits. Reload it first.'
  if (restoring) return 'A version is being restored.'
  return unsaved ? 'Your last change couldn’t be saved.' : undefined
}
