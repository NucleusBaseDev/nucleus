/** Why a name can't be saved, or nothing. `others` are the names it may not repeat. */
export function nameProblem(name: string, others: readonly string[]): string | null {
  if (!name) return 'Give it a name.'
  const same = (other: string) => other.toLowerCase() === name.toLowerCase()
  return others.some(same) ? 'This name is already in the list.' : null
}
