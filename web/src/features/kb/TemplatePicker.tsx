import { Dialog } from 'radix-ui'
import { useRef, type KeyboardEvent } from 'react'
import type { TemplateEntry } from '../../data/kbHooks'
import { CloseIcon, PageIcon } from '../../ui/icons'
import '../issues/issues.css'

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
        <Dialog.Overlay className="sheet-scrim" />
        <Dialog.Content
          className="dialog move-dialog"
          aria-describedby={undefined}
          data-testid="template-picker"
          // Not autoFocus: on the phone the rail sheet still traps focus while this mounts.
          onOpenAutoFocus={(e) => {
            e.preventDefault()
            blank.current?.focus()
          }}
        >
          <div className="dialog-head">
            <Dialog.Title className="dialog-title">New page in {folder}</Dialog.Title>
            <Dialog.Close className="icon-btn" aria-label="Close">
              <CloseIcon size={16} />
            </Dialog.Close>
          </div>
          <ul className="move-list" aria-label="Start from" onKeyDown={onKeyDown}>
            <li>
              <button ref={blank} type="button" className="move-choice" onClick={() => pick(null)}>
                <PageIcon size={15} />
                <span>Blank page</span>
              </button>
            </li>
            {templates.map((t) => (
              <li key={t.id}>
                <button type="button" className="move-choice template-choice" onClick={() => pick(t)}>
                  <PageIcon size={15} />
                  <span className="template-name">{t.name}</span>
                  <span className="template-path">{t.path.length ? t.path.join(' / ') : 'Home'}</span>
                </button>
              </li>
            ))}
          </ul>
          {!templates.length && <p className="kb-empty">No templates in this workspace.</p>}
          <div className="dialog-actions">
            <Dialog.Close className="btn-ghost" type="button">
              Cancel
            </Dialog.Close>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}
