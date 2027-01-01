import { Popover } from 'radix-ui'
import { useRef, useState, type Ref, type RefObject } from 'react'
import type { AINoteJSON } from '../../../data/client'
import { IconButton } from '../../../ui/Button'
import { classes } from '../../../ui/classes'
import { DateText } from '../../../ui/DateText'
import { useKeepFocus } from '../../../ui/focus'
import { SparkIcon } from '../../../ui/icons'
import { useScrolledAway } from '../../../ui/useScrolledAway'
import menu from '../../../ui/menu.module.css'
import styles from './AiBanner.module.css'

/** What the banner says, and the mark that stands for it. */
function AiNote() {
  return (
    <>
      <SparkIcon size={14} />
      <span className={styles.says}>Only AI is expected to change this page.</span>
    </>
  )
}

/** Whether there is anything to say about who tagged the page or when an agent wrote it. */
const known = (facts: AINoteJSON | undefined): facts is AINoteJSON => !!(facts?.taggedBy || facts?.lastEditAt)

/** "Tagged by {name} · last AI edit {time}": what isn't known is left out. `tabStop`: the keyboard stops at the time. */
function AiFacts({ facts: { taggedBy, lastEditAt }, tabStop }: { facts: AINoteJSON; tabStop?: boolean }) {
  return (
    <span className={styles.facts} data-testid="ai-facts">
      {taggedBy && <span className={styles.by}>Tagged by {taggedBy}</span>}
      {taggedBy && lastEditAt && <span className={styles.dot}>{' · '}</span>}
      {lastEditAt && (
        <span className={styles.edited}>
          {taggedBy ? 'last' : 'Last'} AI edit <DateText at={lastEditAt} afterWord tabStop={tabStop} />
        </span>
      )}
    </span>
  )
}

type Facts = {
  /** Who tagged the page and when an agent last wrote it, as far as the server knows. */
  facts?: AINoteJSON
}

/**
 * Says that a page is AI-tagged. `phone`: at the top of the page itself, as
 * there is no top strip to stand over, and without the facts, which the mark
 * shows. It is no live region: new facts are not announced.
 */
export function AiBanner({ phone, facts, ref }: Facts & { phone: boolean; ref?: Ref<HTMLParagraphElement> }) {
  return (
    <p ref={ref} className={styles.aiBanner} role="note" data-phone={phone || undefined} data-testid="ai-banner">
      <AiNote />
      {!phone && known(facts) && <AiFacts facts={facts} tabStop />}
    </p>
  )
}

/** Stands for the banner in the page's header once that has scrolled away (FEN-292), and shows what it says. */
export function AiMark({ banner, facts }: Facts & { banner: RefObject<HTMLElement | null> }) {
  const away = useScrolledAway(banner, { behindHeader: false })
  const [open, setOpen] = useState(false)
  // Its note stays while it is read.
  return away || open ? <MarkButton open={open} setOpen={setOpen} facts={facts} /> : null
}

function MarkButton({ open, setOpen, facts }: Facts & { open: boolean; setOpen: (open: boolean) => void }) {
  const button = useRef<HTMLButtonElement>(null)
  useKeepFocus(button)
  return (
    <Popover.Root open={open} onOpenChange={setOpen}>
      <Popover.Trigger asChild>
        <IconButton ref={button} size="small" className={styles.mark} aria-label="About the AI tag" data-item-mark="" data-testid="ai-mark">
          <SparkIcon size={15} />
        </IconButton>
      </Popover.Trigger>
      <Popover.Portal>
        <Popover.Content className={classes(menu.popup, styles.note)} aria-label="AI tag" align="start" sideOffset={4} collisionPadding={8} data-testid="ai-note">
          <AiNote />
          {known(facts) && <AiFacts facts={facts} />}
        </Popover.Content>
      </Popover.Portal>
    </Popover.Root>
  )
}
