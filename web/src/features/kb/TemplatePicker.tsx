import { Dialog } from 'radix-ui'
import { useRef, type KeyboardEvent } from 'react'
import type { TemplateEntry } from '../../data/kbHooks'
import { Button, IconButton } from '../../ui/Button'
import { CloseIcon, PageIcon } from '../../ui/icons'
import section from '../../ui/railSection.module.css'
import choice from './choiceList.module.css'
import dialog from '../../ui/dialog.module.css'
import styles from './TemplatePicker.module.css'

/**
 * "New page" when the workspace has templates (FR-36): a blank page first,
 * then each template with its folder's path. Choosing one creates the page
 * and opens it; Escape or Cancel (onClose) closes it with nothing created.
 */
export function TemplatePicker({
  folder,
  templates,
  onPick,
  onClose,
}: {
  folder: string
  templates: TemplateEntry[]
  onPick: (template: TemplateEntry | null) => void
  onClose: () => void
}) {
  const blank = useRef<HTMLButtonElement>(null)
  const onKeyDown = (e: KeyboardEvent<HTMLUListElement>) => {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return
    e.preventDefault()
    const items = [...e.currentTarget.querySelectorAll<HTMLButtonElement>('button')]
    const i = items.indexOf(document.activeElement as HTMLButtonElement)
    items[(i + (e.key === 'ArrowDown' ? 1 : -1) + items.length) % items.length]?.focus()
  }
  // onPick closes the picker itself: the new page, not the opener, takes focus.
  const pick = (t: TemplateEntry | null) => onPick(t)

  return (
    <Dialog.Root open onOpenChange={(o) => !o && onClose()}>
      <Dialog.Portal>
        <Dialog.Overlay className={dialog.scrim} />
        <Dialog.Content
          className={dialog.dialogBox}
          aria-describedby={undefined}
          data-testid="template-picker"
          // Not autoFocus: on the phone the rail sheet still traps focus while this mounts.
          onOpenAutoFocus={(e) => {
            e.preventDefault()
            blank.current?.focus()
          }}
        >
          <div className={dialog.dialogHead}>
            <Dialog.Title className={dialog.dialogTitle}>New page in {folder}</Dialog.Title>
            <Dialog.Close asChild>
              <IconButton aria-label="Close">
                <CloseIcon size={16} />
              </IconButton>
            </Dialog.Close>
          </div>
          <ul className={choice.choiceList} aria-label="Start from" onKeyDown={onKeyDown}>
            <li>
              <button ref={blank} type="button" className={choice.choiceRow} onClick={() => pick(null)}>
                <PageIcon size={15} />
                <span>Blank page</span>
              </button>
            </li>
            {templates.map((t) => (
              <li key={t.id}>
                <button type="button" className={choice.choiceRow} onClick={() => pick(t)}>
                  <PageIcon size={15} />
                  <span className={styles.templateName}>{t.name}</span>
                  <span className={styles.templatePath}>{t.path.length ? t.path.join(' / ') : 'Home'}</span>
                </button>
              </li>
            ))}
          </ul>
          {!templates.length && <p className={section.emptyNote}>No templates in this workspace.</p>}
          <div className={dialog.dialogActions}>
            <Dialog.Close asChild>
              <Button>
                Cancel
              </Button>
            </Dialog.Close>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
