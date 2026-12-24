import type { Tag } from '../../../data/client'
import { useKb, type TreeNode } from '../../../data/kbHooks'
import { announce } from '../../../ui/announce'
import type { useKbActions } from '../actions'
import type { RowMenuItem } from './RowMenu'
import type { TreeDialogState } from './useTreeDialogs'
import { storedOf } from './visibleRows'

/** What a row's "⋯" menu offers, for a folder and for a page. */
export function useRowItems({ orgId, actions, dialogs, startRename, focusRow, clearError }: {
  orgId: string
  actions: ReturnType<typeof useKbActions>
  dialogs: TreeDialogState
  startRename: (id: string) => void
  focusRow: (id: string) => void
  clearError: (id: string) => void
}) {
  const kb = useKb()
  // An action that stays on the row gives it focus back.
  const act = (r: TreeNode, fn: () => void) => () => {
    clearError(r.id)
    fn()
    focusRow(r.id)
  }
  // An item with its own tag can only lose it; an untagged one (an inherited
  // tag included) can be given one.
  const tagItems = (r: TreeNode, own: Tag | undefined): RowMenuItem[] => {
    const set = (tag: 'ai' | 'non_ai') =>
      act(r, () => {
        kb.setTag(orgId, r.kind, r.id, tag)
        announce(`Marked ${r.name} as ${tag === 'ai' ? 'AI' : 'Non-AI'}`)
      })
    if (!own) {
      return [
        { label: 'Mark AI', run: set('ai') },
        { label: 'Mark Non-AI', run: set('non_ai') },
      ]
    }
    return [
      {
        label: 'Remove tag',
        run: act(r, () => {
          kb.removeTag(orgId, r.kind, r.id)
          announce(`Removed the tag from ${r.name}`)
        }),
      },
    ]
  }
  const templateItem = (r: TreeNode, on: boolean): RowMenuItem => ({
    label: 'Use as template',
    checked: on,
    run: act(r, () => {
      kb.setPageTemplate(orgId, r.id, !on)
      announce(on ? `${r.name} is no longer a template` : `${r.name} is now a template`)
    }),
  })
  // "New page" in a folder: the picker when the workspace has templates.
  const newPageIn = (r: TreeNode) => () => {
    if (actions.templates().length) dialogs.setPicking(r)
    else actions.newPage(r.id)
  }

  return (r: TreeNode): RowMenuItem[] => {
    const stored = storedOf(r)
    const rename = { label: 'Rename', run: () => startRename(r.id) }
    const move = { label: 'Move to…', run: () => dialogs.setMoving(r) }
    if (r.kind === 'page') return [rename, move, templateItem(r, !!stored.isTemplate), ...tagItems(r, stored.tag)]
    return [
      { label: 'New page', run: newPageIn(r) },
      { label: 'New folder', run: () => actions.newFolder(r.id) },
      rename,
      move,
      { label: 'Set purpose…', run: () => dialogs.setDescribing(r) },
      ...tagItems(r, stored.tag),
    ]
  }
}
