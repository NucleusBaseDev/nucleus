import { useRouter } from '@tanstack/react-router'
import { Dialog } from 'radix-ui'
import { useLayoutEffect, useRef, type MouseEvent } from 'react'
import { IconButton } from '../../../ui/Button'
import { classes } from '../../../ui/classes'
import { CloseIcon } from '../../../ui/icons'
import { useIsPhone } from '../../../ui/useIsPhone'
import { useScrolls } from '../../../ui/useScrolls'
import { nestHeadings, type HeadingEntry } from './nestHeadings'
import type { PageOutlineState } from './usePageOutline'
import dialog from '../../../ui/dialog.module.css'
import section from '../../../ui/itemSection.module.css'
import styles from './PageOutline.module.css'

const TITLE = 'On this page'

type Props = { orgId: string; pageId: string; outline: PageOutlineState }

/** The page's headings at the top of its right column (DESIGN Outline). */
export function PageOutline({ onChoose, ...props }: Props & { onChoose: (id: string) => void }) {
  return (
    <nav className={styles.outline} aria-labelledby="outline-label" data-testid="page-outline">
      <h2 className={classes(section.sectionLabel, styles.label)} id="outline-label">{TITLE}</h2>
      <HeadingList {...props} onChoose={onChoose} />
    </nav>
  )
}

/**
 * The same list over the page, opened from its "⋯" menu where the right column
 * doesn't show it: a sheet from the foot of a phone, a dialog elsewhere. The
 * focus goes to the chosen heading, else back to what had it.
 */
export function PageOutlineDialog(props: Props) {
  const { headings, open, setOpen, opener, choose } = props.outline
  const phone = useIsPhone()
  const chosen = useRef<string | null>(null)
  const title = useRef<HTMLHeadingElement>(null)
  return (
    <Dialog.Root open={open && headings.length > 0} onOpenChange={setOpen}>
      <Dialog.Portal>
        <Dialog.Overlay className={dialog.scrim} />
        <Dialog.Content
          className={phone ? styles.sheet : classes(dialog.dialogBox, styles.dialog)}
          aria-describedby={undefined}
          data-testid="outline-dialog"
          onOpenAutoFocus={(e) => {
            e.preventDefault()
            title.current?.focus()
          }}
          onCloseAutoFocus={(e) => {
            e.preventDefault()
            const id = chosen.current
            chosen.current = null
            if (id) choose(id)
            else opener.current?.focus()
          }}
        >
          {phone && <span className={styles.grab} aria-hidden="true" />}
          <div className={classes(dialog.dialogHead, styles.listHead)}>
            <Dialog.Title className={section.sectionLabel} ref={title} tabIndex={-1}>{TITLE}</Dialog.Title>
            <Dialog.Close asChild>
              <IconButton aria-label="Close" size="small"><CloseIcon size={18} /></IconButton>
            </Dialog.Close>
          </div>
          <HeadingList
            {...props}
            onChoose={(id) => {
              chosen.current = id
              setOpen(false)
            }}
          />
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  )
}

/** A long list scrolls on its own, and keeps the marked heading in view. */
function HeadingList({ orgId, pageId, outline, onChoose }: Props & { onChoose: (id: string) => void }) {
  const { headings, current } = outline
  const box = useRef<HTMLDivElement>(null)
  const content = useRef<HTMLDivElement>(null)
  const scrolls = useScrolls(box, content)
  useLayoutEffect(() => {
    const marked = box.current?.querySelector('[aria-current]')
    if (!box.current || !marked) return
    // Only this list moves, never what is around it.
    const [list, link] = [box.current.getBoundingClientRect(), marked.getBoundingClientRect()]
    if (link.top < list.top) box.current.scrollTop -= list.top - link.top + link.height
    else if (link.bottom > list.bottom) box.current.scrollTop += link.bottom - list.bottom + link.height
  }, [box, current, headings, scrolls])
  return (
    <div ref={box} className={styles.list} data-scrolls={scrolls || undefined} data-testid="outline-list">
      <div ref={content}>
        <Entries entries={nestHeadings(headings)} depth={0} {...{ orgId, pageId, current, onChoose }} />
      </div>
    </div>
  )
}

type EntriesProps = { entries: HeadingEntry[]; depth: number; orgId: string; pageId: string; current: string | undefined; onChoose: (id: string) => void }

/** One level of the headings, each with those under it. */
function Entries({ entries, depth, ...rest }: EntriesProps) {
  const { orgId, pageId, current, onChoose } = rest
  const router = useRouter()
  const choose = (e: MouseEvent, id: string) => {
    // The browser's own ways to open a link elsewhere.
    if (e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return
    e.preventDefault()
    onChoose(id)
  }
  return (
    <ul className={styles.entries}>
      {entries.map(({ id, text, under }) => (
        <li key={id}>
          <a
            className={styles.entry}
            href={router.buildLocation({ to: '/o/$orgId/page/$pageId', params: { orgId, pageId }, search: { heading: id } }).href}
            style={{ ['--depth' as string]: depth }}
            aria-current={id === current ? 'location' : undefined}
            data-depth={depth}
            data-focus-ring="inset"
            onClick={(e) => choose(e, id)}
          >
            {text}
          </a>
          {under.length > 0 && <Entries entries={under} depth={depth + 1} {...rest} />}
        </li>
      ))}
    </ul>
  )
}
