import { DropdownMenu } from 'radix-ui'
import { useRef, type RefObject } from 'react'
import { IconButton } from '../../../ui/Button'
import { ChevronDownIcon, ChevronRightIcon, MoreIcon, PlusIcon } from '../../../ui/icons'
import { SteadyMenuContent } from '../../../ui/SteadyMenu'
import menu from '../../../ui/menu.module.css'
import section from '../../../ui/railSection.module.css'

/**
 * The Knowledge header: its collapse button and, for editors (`editable`),
 * Home's "⋯" and "+" menus. A chosen action runs once its menu has closed, so
 * the rename field, dialog or page title it opens keeps focus.
 */
export function KnowledgeHead({ collapsed, onToggle, editable, moreRef, addRef, onEditPurpose, onNewPage, onNewFolder }: {
  collapsed: boolean
  onToggle: () => void
  editable: boolean
  moreRef: RefObject<HTMLButtonElement | null>
  addRef: RefObject<HTMLButtonElement | null>
  onEditPurpose: () => void
  onNewPage: () => void
  onNewFolder: () => void
}) {
  const after = useRef<(() => void) | null>(null)
  const later = (run: () => void) => () => {
    after.current = run
  }
  const onCloseAutoFocus = (e: Event) => {
    const run = after.current
    after.current = null
    if (run) {
      e.preventDefault()
      run()
    }
  }
  return (
    <div className={section.railHead}>
      <button type="button" className={section.railToggle} aria-expanded={!collapsed} aria-label={`Knowledge — ${collapsed ? 'expand' : 'collapse'}`} onClick={onToggle}>
        {collapsed ? <ChevronRightIcon size={12} /> : <ChevronDownIcon size={12} />}
        <span>Knowledge</span>
      </button>
      {editable && (
        <span className={section.railActions}>
          <DropdownMenu.Root>
            <DropdownMenu.Trigger asChild>
              <IconButton size="small" aria-label="More actions for Home" ref={moreRef}>
                <MoreIcon size={14} />
              </IconButton>
            </DropdownMenu.Trigger>
            <DropdownMenu.Portal>
              <SteadyMenuContent className={menu.popup} align="end" sideOffset={4} onCloseAutoFocus={onCloseAutoFocus}>
                <DropdownMenu.Item className={menu.menuItem} onSelect={later(onEditPurpose)}>
                  Edit purpose…
                </DropdownMenu.Item>
              </SteadyMenuContent>
            </DropdownMenu.Portal>
          </DropdownMenu.Root>
          <DropdownMenu.Root>
            <DropdownMenu.Trigger asChild>
              <IconButton size="small" aria-label="New in Knowledge" ref={addRef}>
                <PlusIcon size={13} />
              </IconButton>
            </DropdownMenu.Trigger>
            <DropdownMenu.Portal>
              <SteadyMenuContent className={menu.popup} align="end" sideOffset={4} onCloseAutoFocus={onCloseAutoFocus}>
                <DropdownMenu.Item className={menu.menuItem} onSelect={later(onNewPage)}>
                  New page
                </DropdownMenu.Item>
                <DropdownMenu.Item className={menu.menuItem} onSelect={later(onNewFolder)}>
                  New folder
                </DropdownMenu.Item>
              </SteadyMenuContent>
            </DropdownMenu.Portal>
          </DropdownMenu.Root>
        </span>
      )}
    </div>
  )
}
