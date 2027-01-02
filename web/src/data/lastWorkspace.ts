// The workspace each user had open last in an organization, in this browser:
// where the avatar menu opens the organization again. Only its id is kept; whether the user can
// still see it is decided when it opens.

declare module '@tanstack/react-router' {
  interface HistoryState {
    /** The address names the workspace used last: when it is gone, the first one opens in its place. */
    orFirstWorkspace?: true
  }
}

const keyOf = (userId: string, orgId: string) => `nucleus.workspace.last.${userId}.${orgId}`

/** None when nothing was opened yet, or the browser refuses its storage. */
export function lastWorkspace(userId: string, orgId: string): string | undefined {
  try {
    return localStorage.getItem(keyOf(userId, orgId)) || undefined
  } catch {
    return undefined
  }
}

export function rememberWorkspace(userId: string, orgId: string, workspaceId: string) {
  try {
    localStorage.setItem(keyOf(userId, orgId), workspaceId)
  } catch {
    // Not remembered: the organization opens its first workspace.
  }
}
