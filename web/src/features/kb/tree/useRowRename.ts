import { nameProblem } from '../../../data/kb'
import { useKb, type TreeNode } from '../../../data/kbHooks'
import { announce } from '../../../ui/announce'
import { updateTreeUi } from '../treeUi'

/** Renaming a row in place. A name the server would refuse is not sent: the row keeps the old one and says why. */
export function useRowRename({ orgId, canEdit, focusRow, showError, clearError }: {
  orgId: string
  canEdit: boolean
  focusRow: (id: string) => void
  showError: (id: string, message: string) => void
  clearError: (id: string) => void
}) {
  const kb = useKb()
  const startRename = (id: string) => {
    if (!canEdit) return
    clearError(id)
    updateTreeUi(orgId, () => ({ renaming: id, focus: id }))
  }
  const commitRename = (r: TreeNode, value: string, refocus: boolean) => {
    updateTreeUi(orgId, () => ({ renaming: null }))
    clearError(r.id)
    const name = value.trim()
    if (name !== r.name) {
      const problem = nameProblem(name)
      if (problem) {
        showError(r.id, problem)
        announce(problem, 'assertive')
      } else if (r.kind === 'folder') kb.renameFolder(orgId, r.id, name)
      else kb.renamePage(orgId, r.id, name)
    }
    if (refocus) focusRow(r.id)
  }
  return { startRename, commitRename }
}
