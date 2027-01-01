import { Dialog } from 'radix-ui'
import { useMemo, type KeyboardEvent } from 'react'
import type { TreeModel, TreeNode } from '../../data/kbHooks'
import { IconButton } from '../../ui/Button'
import { CloseIcon, FolderIcon } from '../../ui/icons'
import section from '../../ui/railSection.module.css'
import choice from './choiceList.module.css'
import dialog from '../../ui/dialog.module.css'
import styles from './MoveDialog.module.css'

type Choice = { id: string; name: string; depth: number; current: boolean }

/**
 * "Move to…" (EXPERIENCE Interaction Primitives): the keyboard and touch
 * route for every tree drag. Lists Home and every folder; a folder never
 * offers itself or a folder inside it.
 */
export function MoveDialog({ model, node, onMove, onClose }: { model: TreeModel; node: TreeNode; onMove: (folderId: string) => void; onClose: () => void }) {
  const choices = useMemo(() => {
    const out: Choice[] = [{ id: model.homeId, name: 'Home', depth: 0, current: node.parentId === model.homeId }]
    const walk = (folderId: string, depth: number) => {
      for (const n of model.children(folderId)) {
        if (n.kind !== 'folder' || (node.kind === 'folder' && n.id === node.id)) continue
        out.push({ id: n.id, name: n.name, depth, current: n.id === node.parentId })
        walk(n.id, depth + 1)
      }
    }
    walk(model.homeId, 1)
    return out
  }, [model, node])

  const onKeyDown = (e: KeyboardEvent<HTMLUListElement>) => {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
    e.preventDefault()
    const items = [...e.currentTarget.querySelectorAll<HTMLButtonElement>('button:not([disabled])')]
    const i = items.indexOf(document.activeElement as HTMLButtonElement)
    items[(i + (e.key === 'ArrowDown' ? 1 : -1) + items.length) % items.length]?.focus()
  }

  return (
    <Dialog.Root open onOpenChange={(o) => !o && onClose()}>
      <Dialog.Portal>
        <Dialog.Overlay className={dialog.scrim} />
        <Dialog.Content className={dialog.dialogBox} aria-describedby={undefined}>
          <div className={dialog.dialogHead}>
            <Dialog.Title className={dialog.dialogTitle}>Move “{node.name}” to…</Dialog.Title>
            <Dialog.Close asChild>
              <IconButton aria-label="Close" autoFocus={!choices.some((c) => !c.current)}>
                <CloseIcon size={16} />
              </IconButton>
            </Dialog.Close>
          </div>
          {!choices.some((c) => !c.current) && <p className={section.emptyNote}>No other folders</p>}
          <ul className={choice.choiceList} aria-label="Folders" onKeyDown={onKeyDown}>
            {choices.map((c, i) => (
              <li key={c.id}>
                <button
                  type="button"
                  className={choice.choiceRow}
                  style={{ paddingLeft: 12 + c.depth * 16 }}
                  disabled={c.current}
                  autoFocus={i === choices.findIndex((x) => !x.current)}
                  onClick={() => {
                    onMove(c.id)
                    onClose()
                  }}
                >
                  <FolderIcon size={15} />
                  <span>{c.name}</span>
                  {c.current && <span className={styles.currentMark}>Current</span>}
                </button>
              </li>
            ))}
          </ul>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
